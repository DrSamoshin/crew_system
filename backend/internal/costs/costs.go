package costs

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ActionCreateCost is the operationId of adding a cost, recorded as its action.
const ActionCreateCost = "createCost"

// The kinds of a cost.
const (
	OneOff    = "one_off"
	Recurring = "recurring"
)

const maxCostName = 100

var (
	// ErrName is returned for an empty or too long name of a cost.
	ErrName = errors.New("costs: a cost needs a name of 1 to 100 characters")
	// ErrAmount is returned for a malformed amount: up to 10 digits and 2 decimals.
	ErrAmount = errors.New("costs: an amount has up to 10 digits and 2 decimals")
	// ErrKind is returned for an unknown kind, or a one-off cost with a period or an end.
	ErrKind = errors.New("costs: a cost is one-off, with no period and no end, or recurring")
	// ErrPeriod is returned for a recurring cost whose period is not 1, 3, 6 or 12 months.
	ErrPeriod = errors.New("costs: a recurring cost repeats every 1, 3, 6 or 12 months")
	// ErrDates is returned for an end before the start.
	ErrDates = errors.New("costs: a cost ends on or after the day it starts")
	// ErrCategoryUnknown is returned for a category that is not one of the organisation's.
	ErrCategoryUnknown = errors.New("costs: the category is not one of the organisation's")
	// ErrCategoryHidden is returned for a hidden category: it is not offered.
	ErrCategoryHidden = errors.New("costs: the category is hidden")
	// ErrPointClosed is returned for a cost of a point dated on or after its closing date.
	ErrPointClosed = errors.New("costs: the point is closed on that day")
	// ErrMustEndBy is returned for a recurring cost of a closed point with no end or one after the
	// point's last day; EndByError carries the day.
	ErrMustEndBy = errors.New("costs: a recurring cost of a closed point ends by the point's last day")
)

// EndByError refuses a recurring cost of a closed point that runs past the point's last day, the
// day before its closing date, and names that day. errors.Is sees ErrMustEndBy. See
// docs/operations/economics/costs.md#closing-a-point.
type EndByError struct {
	LastDay time.Time
}

func (e *EndByError) Error() string {
	return fmt.Sprintf("%s: %s", ErrMustEndBy, e.LastDay.Format(time.DateOnly))
}

func (e *EndByError) Unwrap() error { return ErrMustEndBy }

// Params are the error's parameters for the answer with a code: the point's last day.
func (e *EndByError) Params() map[string]any {
	return map[string]any{"last_day": e.LastDay.Format(time.DateOnly)}
}

// periods are how often a recurring cost repeats, in months, as the database keeps them.
var periods = map[int]int16{1: 1, 3: 3, 6: 6, 12: 12}

var amountFormat = regexp.MustCompile(`^[0-9]{1,10}(\.[0-9]{1,2})?$`)

// Cost is a cost as entered. PointID is not valid and PointName empty for a shared cost;
// PeriodMonths is 0 and EndsOn nil for a one-off cost, EndsOn nil too while a recurring cost
// continues. A cost that names an item has EquipmentID and its name, and is charged where the item
// stands: PointID is that place — in a month, of the days counted; read alone, of its first day.
type Cost struct {
	ID            pgtype.UUID
	PointID       pgtype.UUID
	PointName     string
	EquipmentID   pgtype.UUID
	EquipmentName string
	CategoryID    pgtype.UUID
	CategoryName  string
	Name          string
	Kind          string
	PeriodMonths  int
	// Amount is once, or per period, as billed.
	Amount decimal.Decimal
	// VATRate is the percentage of VAT within the amount, nil for a cost entered without a rate.
	VATRate  *decimal.Decimal
	StartsOn time.Time
	EndsOn   *time.Time
}

func firstOf(year int, month time.Month) time.Time {
	return time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
}

func day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// InMonth is what falls on a month of the cost, rounded half-up to cents: a one-off cost dated in
// it in full; a recurring cost its amount / period × days of the cost in the month / days of the
// month, so a year's insurance is spread evenly and a month it starts or ends in is counted by
// calendar days. See docs/operations/economics/costs.md#one-concept-two-kinds and
// docs/operations/economics/costs-tables.md#costs.
func InMonth(c Cost, year int, month time.Month) decimal.Decimal {
	first := firstOf(year, month)
	last := first.AddDate(0, 1, -1)
	from := day(c.StartsOn)
	if c.Kind == OneOff {
		if from.Before(first) || from.After(last) {
			return decimal.Zero
		}
		return c.Amount.Round(2)
	}
	if c.PeriodMonths <= 0 {
		return decimal.Zero
	}
	to := last
	if c.EndsOn != nil && day(*c.EndsOn).Before(to) {
		to = day(*c.EndsOn)
	}
	if from.Before(first) {
		from = first
	}
	if to.Before(from) {
		return decimal.Zero
	}
	days := int64(to.Sub(from).Hours()/24) + 1
	return c.Amount.Mul(decimal.NewFromInt(days)).
		DivRound(decimal.NewFromInt(int64(c.PeriodMonths)*int64(last.Day())), 2)
}

// MonthCost is a cost that reaches a month, with what falls on the month.
type MonthCost struct {
	Cost
	InMonth decimal.Decimal
}

// Filter narrows the costs of a month: to one point, to the shared costs, to one category. A zero
// filter keeps everything.
type Filter struct {
	PointID    pgtype.UUID
	Shared     bool
	CategoryID pgtype.UUID
}

// Month is the costs that reach a month within the reader's reach, and their total: the sum of the
// rows, each rounded to cents.
type Month struct {
	Costs []MonthCost
	Total decimal.Decimal
}

// reach is where the subject reads costs: everything, shared costs included, with org.costs.view;
// with point.costs.view only, the points the role reaches and no shared costs.
type reach struct {
	all    bool
	shared bool
	points map[pgtype.UUID]bool
}

// has reports whether the reach holds a cost of the point, or a shared cost when pointID is not
// valid. Once a cost can name equipment, a row with no point of its own is not necessarily shared.
func (r reach) has(pointID pgtype.UUID) bool {
	if !pointID.Valid {
		return r.shared
	}
	return r.all || r.points[pointID]
}

func readReach(s *access.Subject) (reach, error) {
	if _, err := s.Can(access.OrgCostsView, access.OrgResource{ID: s.OrgID}); err == nil {
		return reach{all: true, shared: true}, nil
	} else if !errors.Is(err, access.ErrNotFound) {
		return reach{}, err
	}
	all, points, _ := s.PointsWith(access.PointCostsView)
	if !all && len(points) == 0 {
		return reach{}, access.ErrNotFound
	}
	r := reach{all: all, points: map[pgtype.UUID]bool{}}
	for _, p := range points {
		r.points[p] = true
	}
	return r, nil
}

func date(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := day(d.Time)
	return &t
}

// MonthCosts reads the costs that reach a month: a one-off cost dated in it, a recurring cost valid
// on any of its days. It needs costs.view: org.costs.view reads everything, point.costs.view the
// costs of the points the role reaches and no shared costs. A filter on a point or on the shared
// costs outside the reader's reach is not found.
func MonthCosts(ctx context.Context, conn db.DBTX, s *access.Subject, year int, month time.Month,
	f Filter) (Month, error) {
	r, err := readReach(s)
	if err != nil {
		return Month{}, err
	}
	if (f.PointID.Valid || f.Shared) && !r.has(f.PointID) {
		return Month{}, access.ErrNotFound
	}
	q := db.New(conn)
	if f.PointID.Valid {
		// A reader who reaches every point still finds only the organisation's own.
		if _, err := q.PointForCost(ctx, db.PointForCostParams{OrgID: s.OrgID, ID: f.PointID}); errors.Is(err, pgx.ErrNoRows) {
			return Month{}, access.ErrNotFound
		} else if err != nil {
			return Month{}, fmt.Errorf("costs: find the point: %w", err)
		}
	}
	first := firstOf(year, month)
	rows, err := q.CostsReachingMonth(ctx, db.CostsReachingMonthParams{OrgID: s.OrgID,
		First: pgtype.Date{Time: first, Valid: true}, Last: pgtype.Date{Time: first.AddDate(0, 1, -1), Valid: true}})
	if err != nil {
		return Month{}, fmt.Errorf("costs: read the month: %w", err)
	}
	var places map[pgtype.UUID][]itemPlace
	var byCreation map[pgtype.UUID]int
	for _, row := range rows {
		if row.EquipmentID.Valid {
			if places, byCreation, err = orgItems(ctx, q, s.OrgID); err != nil {
				return Month{}, err
			}
			break
		}
	}
	out := Month{Costs: []MonthCost{}, Total: decimal.Zero}
	for _, row := range rows {
		if f.CategoryID.Valid && row.CategoryID != f.CategoryID {
			continue
		}
		amount, err := decimal.NewFromString(row.Amount)
		if err != nil {
			return Month{}, fmt.Errorf("costs: read the amount %q: %w", row.Amount, err)
		}
		vat, err := economics.ReadRate(row.VatRate)
		if err != nil {
			return Month{}, err
		}
		c := Cost{ID: row.ID, PointID: row.PointID, PointName: row.PointName.String, EquipmentID: row.EquipmentID,
			EquipmentName: row.EquipmentName.String, CategoryID: row.CategoryID, CategoryName: row.CategoryName,
			Name: row.Name, Kind: row.Kind, PeriodMonths: int(row.PeriodMonths.Int16), Amount: amount, VATRate: vat,
			StartsOn: day(row.StartsOn.Time), EndsOn: date(row.EndsOn)}
		parts := []MonthCost{{Cost: c, InMonth: InMonth(c, year, month)}}
		if c.EquipmentID.Valid {
			// Charged where the item stands on each day of the month.
			parts = itemParts(c, places[c.EquipmentID], byCreation, year, month)
		}
		for _, m := range parts {
			if !r.has(m.PointID) || (f.PointID.Valid && m.PointID != f.PointID) || (f.Shared && m.PointID.Valid) {
				continue
			}
			out.Costs = append(out.Costs, m)
			out.Total = out.Total.Add(m.InMonth)
		}
	}
	return out, nil
}

// Draft is what a cost is added from. PointID is not valid for a shared cost, nor for one that names
// an item by EquipmentID.
type Draft struct {
	PointID      pgtype.UUID
	EquipmentID  pgtype.UUID
	CategoryID   pgtype.UUID
	Name         string
	Kind         string
	PeriodMonths int
	Amount       string
	VAT          economics.Entry
	StartsOn     time.Time
	EndsOn       *time.Time
}

// check trims and validates a draft and returns its amount.
func check(d *Draft) (decimal.Decimal, error) {
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" || utf8.RuneCountInString(d.Name) > maxCostName {
		return decimal.Zero, ErrName
	}
	if !amountFormat.MatchString(d.Amount) {
		return decimal.Zero, ErrAmount
	}
	amount, err := decimal.NewFromString(d.Amount)
	if err != nil {
		return decimal.Zero, ErrAmount
	}
	d.StartsOn = day(d.StartsOn)
	if d.EndsOn != nil {
		end := day(*d.EndsOn)
		d.EndsOn = &end
	}
	switch d.Kind {
	case OneOff:
		if d.PeriodMonths != 0 || d.EndsOn != nil {
			return decimal.Zero, ErrKind
		}
	case Recurring:
		if _, ok := periods[d.PeriodMonths]; !ok {
			return decimal.Zero, ErrPeriod
		}
		if d.EndsOn != nil && d.EndsOn.Before(d.StartsOn) {
			return decimal.Zero, ErrDates
		}
	default:
		return decimal.Zero, ErrKind
	}
	return amount, nil
}

func request(d Draft) map[string]any {
	req := map[string]any{"point_id": d.PointID, "category_id": d.CategoryID, "name": d.Name,
		"kind": d.Kind, "amount": d.Amount, "starts_on": d.StartsOn.Format(time.DateOnly)}
	if d.EquipmentID.Valid {
		req["equipment_id"] = d.EquipmentID
	}
	if d.VAT.On && d.VAT.Rate != nil {
		req["vat_rate"] = *d.VAT.Rate
	}
	if d.PeriodMonths != 0 {
		req["period_months"] = d.PeriodMonths
	}
	if d.EndsOn != nil {
		req["ends_on"] = d.EndsOn.Format(time.DateOnly)
	}
	return req
}

func dateValue(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

// CreateCost adds a one-off or recurring cost, of a point, shared, or naming an item, in a shown
// category of the organisation. A point's cost may be dated before the point opens, and is refused on
// or after its closing date; a recurring cost of a closed point ends by its last day. A cost that
// names an item starts on or after the day it was bought and is charged where the item stands on each
// day, the same rules applying at each place. It needs costs.edit on the cost's point, at every place
// of its item on its days, or org.costs.edit for a shared cost, and is recorded. See
// docs/operations/economics/costs.md.
func CreateCost(ctx context.Context, conn audit.Beginner, s *access.Subject, d Draft, now time.Time) (Cost, error) {
	if d.EquipmentID.Valid && d.PointID.Valid {
		return Cost{}, errors.New("costs: a cost names a point or an item, not both")
	}
	// Whether only a platform role allowed it is known for an item's cost once its places are read.
	var g access.Grant
	if d.EquipmentID.Valid {
		if err := anyEdit(s); err != nil {
			return Cost{}, err
		}
	} else {
		var err error
		if g, err = canEdit(s, d.PointID); err != nil {
			return Cost{}, err
		}
	}
	amount, err := check(&d)
	if err != nil {
		return Cost{}, err
	}
	op := audit.Operation{Action: ActionCreateCost, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: d.PointID, Request: request(d)}
	var created Cost
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		where, err := fits(ctx, q, s.OrgID, d.PointID, d.EquipmentID, d.Kind, d.StartsOn, d.EndsOn)
		if err != nil {
			return err
		}
		if d.EquipmentID.Valid {
			via, err := canEditAll(s, where.reach)
			if err != nil {
				return err
			}
			if via {
				change.ViaPlatformRole()
			}
		}
		category, err := q.CategoryForCost(ctx, db.CategoryForCostParams{OrgID: s.OrgID, ID: d.CategoryID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCategoryUnknown
		}
		if err != nil {
			return fmt.Errorf("costs: find the category: %w", err)
		}
		if !category.IsActive {
			return ErrCategoryHidden
		}
		vat, err := economics.RateFor(ctx, q, s.OrgID, d.StartsOn, d.VAT, nil)
		if err != nil {
			return err
		}
		vatRate, err := economics.StoredRate(vat)
		if err != nil {
			return err
		}
		var numeric pgtype.Numeric
		if err := numeric.Scan(amount.StringFixed(2)); err != nil {
			return fmt.Errorf("costs: the amount: %w", err)
		}
		months, ok := periods[d.PeriodMonths]
		period := pgtype.Int2{Int16: months, Valid: ok}
		id, err := q.InsertCost(ctx, db.InsertCostParams{OrgID: s.OrgID, PointID: d.PointID,
			EquipmentID: d.EquipmentID, CategoryID: d.CategoryID, Name: d.Name, Kind: d.Kind, PeriodMonths: period, Amount: numeric,
			VatRate:  vatRate,
			StartsOn: pgtype.Date{Time: d.StartsOn, Valid: true}, EndsOn: dateValue(d.EndsOn), Now: ts(now)})
		if err != nil {
			return fmt.Errorf("costs: add: %w", err)
		}
		change.Target("costs", id)
		change.Created("costs", id, audit.Fields{"org_id": s.OrgID, "point_id": d.PointID,
			"equipment_id": d.EquipmentID, "category_id": d.CategoryID, "name": d.Name, "kind": d.Kind, "period_months": period,
			"amount": amount.StringFixed(2), "vat_rate": economics.RateText(vat), "starts_on": d.StartsOn.Format(time.DateOnly),
			"ends_on": dateValue(d.EndsOn)})
		created = Cost{ID: id, PointID: where.PointID, PointName: where.PointName, EquipmentID: d.EquipmentID,
			EquipmentName: where.EquipmentName, CategoryID: d.CategoryID,
			CategoryName: category.Name,
			Name:         d.Name, Kind: d.Kind, PeriodMonths: d.PeriodMonths, Amount: amount, VATRate: vat, StartsOn: d.StartsOn,
			EndsOn: d.EndsOn}
		return nil
	})
	if err != nil {
		return Cost{}, err
	}
	return created, nil
}
