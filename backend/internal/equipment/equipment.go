package equipment

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// ActionCreateEquipment is the operationId of adding an item, recorded as its action.
const ActionCreateEquipment = "createEquipment"

const maxName = 100

var (
	// ErrName is returned for an empty or too long name of an item.
	ErrName = errors.New("equipment: an item needs a name of 1 to 100 characters")
	// ErrPrice is returned for a malformed price: up to 10 digits and 2 decimals.
	ErrPrice = errors.New("equipment: a price has up to 10 digits and 2 decimals")
	// ErrUsefulLife is returned for a useful life of no months, or more than the column holds.
	ErrUsefulLife = errors.New("equipment: a useful life is a whole number of months above zero")
	// ErrPointClosing is returned for an item added or moved to a point that has a closing date, past
	// or still ahead, and for a correction that leaves an item standing at a point after its last
	// day; ClosingError names the closing date.
	ErrPointClosing = errors.New("equipment: the point has a closing date")
)

// ClosingError refuses equipment at a point that has a closing date and names that date: an item is
// not added or moved there, whatever the date, and a correction does not leave it standing there
// after the point's last day. errors.Is sees ErrPointClosing. See
// docs/operations/economics/costs.md#closing-a-point.
type ClosingError struct {
	ClosesOn time.Time
}

func (e *ClosingError) Error() string {
	return fmt.Sprintf("%s: %s", ErrPointClosing, e.ClosesOn.Format(time.DateOnly))
}

func (e *ClosingError) Unwrap() error { return ErrPointClosing }

// Params are the error's parameters for the answer with a code: the point's closing date.
func (e *ClosingError) Params() map[string]any {
	return map[string]any{"closes_on": e.ClosesOn.Format(time.DateOnly)}
}

var priceFormat = regexp.MustCompile(`^[0-9]{1,10}(\.[0-9]{1,2})?$`)

// Listed is an item as the list and the card answer it: where it stands now, its price, its useful
// life, a month's write-off and what is left at the end of the last full month. PointID is not valid
// and PointName empty for a shared item.
type Listed struct {
	ID               pgtype.UUID
	Name             string
	PointID          pgtype.UUID
	PointName        string
	BoughtOn         time.Time
	Price            decimal.Decimal
	UsefulLifeMonths int
	OutOfUseOn       *time.Time
	SalePrice        *decimal.Decimal
	// VATRate and SaleVATRate are the percentages of VAT within the price and the sale price, nil for one entered
	// without a rate.
	VATRate     *decimal.Decimal
	SaleVATRate *decimal.Decimal
	// Monthly is a month's part: the price divided by the useful life, rounded to cents.
	Monthly decimal.Decimal
	// WrittenOff is what is written off up to the end of the last full month; Left the rest of the
	// price then.
	WrittenOff decimal.Decimal
	Left       decimal.Decimal
	// Until is the last day of the month the write-off ends in.
	Until time.Time
}

// Location is where an item stood or stands: a point, or shared when PointID is not valid; EndsOn is
// nil for the current place.
type Location struct {
	PointID   pgtype.UUID
	PointName string
	StartsOn  time.Time
	EndsOn    *time.Time
}

// Card is an item with the costs that name it and where it stands and stood, the latest first.
type Card struct {
	Listed
	Costs  []costs.Cost
	Places []Location
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func date(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := day(d.Time)
	return &t
}

func number(n pgtype.Numeric) (decimal.Decimal, error) {
	v, err := n.Value()
	if err != nil {
		return decimal.Zero, err
	}
	s, ok := v.(string)
	if !ok {
		return decimal.Zero, fmt.Errorf("equipment: a numeric %v", v)
	}
	return decimal.NewFromString(s)
}

// lastFull is the first day of the last full month before now: the month before now's.
func lastFull(now time.Time) time.Time {
	first := firstOf(now.UTC().Year(), now.UTC().Month())
	return first.AddDate(0, -1, 0)
}

// figures fills in a month's part, what is written off up to the end of the last full month, the
// rest, and the month the write-off ends in. See
// docs/operations/economics/equipment.md#the-price-is-written-off-evenly.
func figures(l *Listed, now time.Time) {
	item := Item{BoughtOn: l.BoughtOn, Price: l.Price, UsefulLifeMonths: l.UsefulLifeMonths,
		OutOfUseOn: l.OutOfUseOn, SalePrice: l.SalePrice}
	l.Monthly = payroll.HalfUp(l.Price.Div(decimal.NewFromInt(int64(l.UsefulLifeMonths))))
	bought := firstOf(l.BoughtOn.Year(), l.BoughtOn.Month())
	// The write-off ends in the month that takes what is left, or the month out of use if earlier.
	last := l.UsefulLifeMonths
	if day(l.BoughtOn).Day() == 1 {
		last = l.UsefulLifeMonths - 1
	}
	end := bought.AddDate(0, last, 0)
	var out time.Time
	if l.OutOfUseOn != nil {
		if out = firstOf(l.OutOfUseOn.Year(), l.OutOfUseOn.Month()); out.Before(end) {
			end = out
		}
	}
	// The last month with anything written off: rounding can use up a tiny price earlier.
	until := bought
	for m := bought; !m.After(end); m = m.AddDate(0, 1, 0) {
		if !Month(item, m.Year(), m.Month()).IsZero() {
			until = m
		}
	}
	l.Until = until.AddDate(0, 1, -1)
	price := payroll.HalfUp(l.Price)
	through := lastFull(now)
	// Once the month out of use is past, the whole price is written off: a sale lowers that month's
	// cost, not what is written off (docs/operations/economics/equipment.md#out-of-use).
	if l.OutOfUseOn != nil && !out.After(through) {
		l.WrittenOff, l.Left = price, decimal.Zero
		return
	}
	if end.Before(through) {
		through = end
	}
	written := decimal.Zero
	for m := bought; !m.After(through); m = m.AddDate(0, 1, 0) {
		written = written.Add(Month(item, m.Year(), m.Month()))
	}
	l.WrittenOff = written
	l.Left = price.Sub(written)
}

func listed(id pgtype.UUID, name string, bought pgtype.Date, price pgtype.Numeric, life int16,
	out pgtype.Date, sale, vatRate, saleVATRate pgtype.Numeric, pointID pgtype.UUID, pointName pgtype.Text,
	now time.Time) (Listed, error) {
	p, err := number(price)
	if err != nil {
		return Listed{}, fmt.Errorf("equipment: read the price: %w", err)
	}
	l := Listed{ID: id, Name: name, PointID: pointID, PointName: pointName.String, BoughtOn: day(bought.Time),
		Price: p, UsefulLifeMonths: int(life), OutOfUseOn: date(out)}
	if sale.Valid {
		s, err := number(sale)
		if err != nil {
			return Listed{}, fmt.Errorf("equipment: read the sale price: %w", err)
		}
		l.SalePrice = &s
	}
	if l.VATRate, err = economics.ReadRate(vatRate); err != nil {
		return Listed{}, err
	}
	if l.SaleVATRate, err = economics.ReadRate(saleVATRate); err != nil {
		return Listed{}, err
	}
	figures(&l, now)
	return l, nil
}

// reach is where the subject reads equipment: everything, shared items included, with
// org.costs.view; with point.costs.view only, the items standing at the points the role reaches.
type reach struct {
	all    bool
	shared bool
	points map[pgtype.UUID]bool
}

// has reports whether the reach holds an item standing at the point, or a shared item when pointID
// is not valid.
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

// List reads the organisation's equipment within the reader's reach: org.costs.view every item,
// point.costs.view the items standing at the role's points. It lists the items
// in use, or with outOfUse those out of use alone.
// See docs/web/costs.md#equipment and docs/operations/economics/costs.md#rights.
func List(ctx context.Context, conn db.DBTX, s *access.Subject, outOfUse bool, now time.Time) ([]Listed, error) {
	r, err := readReach(s)
	if err != nil {
		return nil, err
	}
	rows, err := db.New(conn).EquipmentList(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("equipment: read the list: %w", err)
	}
	out := []Listed{}
	for _, row := range rows {
		if !r.has(row.PointID) || row.OutOfUseOn.Valid != outOfUse {
			continue
		}
		l, err := listed(row.ID, row.Name, row.BoughtOn, row.Price, row.UsefulLifeMonths, row.OutOfUseOn,
			row.SalePrice, row.VatRate, row.SaleVatRate, row.PointID, row.PointName, now)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// Get reads an item's card within the reader's reach: its write-off, the costs that name it and
// where it stands and stood. An item outside the reach is not found.
func Get(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID, now time.Time) (Card, error) {
	r, err := readReach(s)
	if err != nil {
		return Card{}, err
	}
	q := db.New(conn)
	row, err := q.GetEquipment(ctx, db.GetEquipmentParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Card{}, access.ErrNotFound
	}
	if err != nil {
		return Card{}, fmt.Errorf("equipment: find the item: %w", err)
	}
	if !r.has(row.PointID) {
		return Card{}, access.ErrNotFound
	}
	l, err := listed(row.ID, row.Name, row.BoughtOn, row.Price, row.UsefulLifeMonths, row.OutOfUseOn,
		row.SalePrice, row.VatRate, row.SaleVatRate, row.PointID, row.PointName, now)
	if err != nil {
		return Card{}, err
	}
	card := Card{Listed: l, Costs: []costs.Cost{}, Places: []Location{}}
	named, err := q.EquipmentCosts(ctx, db.EquipmentCostsParams{OrgID: s.OrgID, EquipmentID: id})
	if err != nil {
		return Card{}, fmt.Errorf("equipment: read the costs: %w", err)
	}
	for _, c := range named {
		amount, err := decimal.NewFromString(c.Amount)
		if err != nil {
			return Card{}, fmt.Errorf("equipment: read the amount %q: %w", c.Amount, err)
		}
		vat, err := economics.ReadRate(c.VatRate)
		if err != nil {
			return Card{}, err
		}
		card.Costs = append(card.Costs, costs.Cost{ID: c.ID, CategoryID: c.CategoryID, CategoryName: c.CategoryName,
			Name: c.Name, Kind: c.Kind, PeriodMonths: int(c.PeriodMonths.Int16), Amount: amount, VATRate: vat,
			StartsOn: day(c.StartsOn.Time), EndsOn: date(c.EndsOn)})
	}
	places, err := q.EquipmentPlaces(ctx, db.EquipmentPlacesParams{OrgID: s.OrgID, EquipmentID: id})
	if err != nil {
		return Card{}, fmt.Errorf("equipment: read the places: %w", err)
	}
	for _, p := range places {
		card.Places = append(card.Places, Location{PointID: p.PointID, PointName: p.PointName.String,
			StartsOn: day(p.StartsOn.Time), EndsOn: date(p.EndsOn)})
	}
	return card, nil
}

// Draft is what an item is added from. PointID is not valid for a shared item.
type Draft struct {
	Name             string
	PointID          pgtype.UUID
	BoughtOn         time.Time
	Price            string
	VAT              economics.Entry
	UsefulLifeMonths int
}

// canEdit answers whether the subject holds costs.edit at the place: at the point, which
// org.costs.edit gives at every point; for a shared item, org.costs.edit.
func canEdit(s *access.Subject, pointID pgtype.UUID) (access.Grant, error) {
	g, err := s.Can(access.OrgCostsEdit, access.OrgResource{ID: s.OrgID})
	if err == nil || !pointID.Valid || !errors.Is(err, access.ErrNotFound) {
		return g, err
	}
	return s.Can(access.PointCostsEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
}

// Create adds an item and its first place, from the date bought. A point's item may be bought
// before the point opens; a point that has a closing date, past or still ahead, is refused whatever
// the date bought, the date named. It needs costs.edit at the place and is recorded. See
// docs/operations/economics/equipment.md#an-item and docs/operations/economics/costs.md#closing-a-point.
func Create(ctx context.Context, conn audit.Beginner, s *access.Subject, d Draft, now time.Time) (Listed, error) {
	g, err := canEdit(s, d.PointID)
	if err != nil {
		return Listed{}, err
	}
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" || utf8.RuneCountInString(d.Name) > maxName {
		return Listed{}, ErrName
	}
	if !priceFormat.MatchString(d.Price) {
		return Listed{}, ErrPrice
	}
	price, err := decimal.NewFromString(d.Price)
	if err != nil {
		return Listed{}, ErrPrice
	}
	if d.UsefulLifeMonths <= 0 || d.UsefulLifeMonths > math.MaxInt16 {
		return Listed{}, ErrUsefulLife
	}
	d.BoughtOn = day(d.BoughtOn)
	req := map[string]any{"name": d.Name, "point_id": d.PointID, "bought_on": d.BoughtOn.Format(time.DateOnly),
		"price": d.Price, "useful_life_months": d.UsefulLifeMonths}
	if d.VAT.On && d.VAT.Rate != nil {
		req["vat_rate"] = *d.VAT.Rate
	}
	op := audit.Operation{Action: ActionCreateEquipment, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: d.PointID, Request: req}
	var created Listed
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		var pointName string
		if d.PointID.Valid {
			// The point is held until the transaction ends, so it is not closed meanwhile.
			p, err := q.PointForCost(ctx, db.PointForCostParams{OrgID: s.OrgID, ID: d.PointID})
			if errors.Is(err, pgx.ErrNoRows) {
				return access.ErrNotFound
			}
			if err != nil {
				return fmt.Errorf("equipment: find the point: %w", err)
			}
			if p.ClosesOn.Valid {
				return &ClosingError{ClosesOn: day(p.ClosesOn.Time)}
			}
			pointName = p.Name
		}
		vat, err := economics.RateFor(ctx, q, s.OrgID, d.BoughtOn, d.VAT, nil)
		if err != nil {
			return err
		}
		vatRate, err := economics.StoredRate(vat)
		if err != nil {
			return err
		}
		var n pgtype.Numeric
		if err := n.Scan(price.StringFixed(2)); err != nil {
			return fmt.Errorf("equipment: the price: %w", err)
		}
		bought := pgtype.Date{Time: d.BoughtOn, Valid: true}
		id, err := q.InsertEquipment(ctx, db.InsertEquipmentParams{OrgID: s.OrgID, Name: d.Name, BoughtOn: bought,
			Price: n, VatRate: vatRate, UsefulLifeMonths: int16(d.UsefulLifeMonths), Now: ts(now)}) //nolint:gosec // checked to fit above
		if err != nil {
			return fmt.Errorf("equipment: add: %w", err)
		}
		placeID, err := q.InsertEquipmentPoint(ctx, db.InsertEquipmentPointParams{EquipmentID: id,
			PointID: d.PointID, StartsOn: bought, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("equipment: add the place: %w", err)
		}
		change.Target("equipment", id)
		change.Created("equipment", id, audit.Fields{"org_id": s.OrgID, "name": d.Name,
			"bought_on": d.BoughtOn.Format(time.DateOnly), "price": price.StringFixed(2),
			"vat_rate": economics.RateText(vat), "useful_life_months": d.UsefulLifeMonths})
		change.Created("equipment_points", placeID, audit.Fields{"equipment_id": id, "point_id": d.PointID,
			"starts_on": d.BoughtOn.Format(time.DateOnly)})
		created = Listed{ID: id, Name: d.Name, PointID: d.PointID, PointName: pointName, BoughtOn: d.BoughtOn,
			Price: payroll.HalfUp(price), VATRate: vat, UsefulLifeMonths: d.UsefulLifeMonths}
		figures(&created, now)
		return nil
	})
	if err != nil {
		return Listed{}, err
	}
	return created, nil
}
