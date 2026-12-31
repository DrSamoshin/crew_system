package costs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The operationIds of the actions on a cost, recorded as their actions.
const (
	ActionChangeCost  = "changeCost"
	ActionEndCost     = "endCost"
	ActionCorrectCost = "correctCost"
	ActionDeleteCost  = "deleteCost"
)

var (
	// ErrNotRecurring is returned for changing or ending a one-off cost.
	ErrNotRecurring = errors.New("costs: only a recurring cost is changed from a date or ended")
	// ErrChangeDate is returned for a change from a date not after the cost's first day, or after its
	// last day.
	ErrChangeDate = errors.New("costs: a change is from a day after the first day and not after the last")
	// ErrEndDate is returned for an end before the cost's first day.
	ErrEndDate = errors.New("costs: a cost ends on or after its first day")
)

// stored is a cost as read with its row: the cost and whether its category is offered.
type stored struct {
	Cost
	categoryActive bool
}

func storedCost(id, pointID pgtype.UUID, pointName pgtype.Text, equipmentID pgtype.UUID, equipmentName pgtype.Text,
	categoryID pgtype.UUID, categoryName string, categoryActive bool, name, kind string, period pgtype.Int2,
	amount string, vatRate pgtype.Numeric, startsOn, endsOn pgtype.Date) (stored, error) {
	a, err := decimal.NewFromString(amount)
	if err != nil {
		return stored{}, fmt.Errorf("costs: read the amount %q: %w", amount, err)
	}
	vat, err := economics.ReadRate(vatRate)
	if err != nil {
		return stored{}, err
	}
	return stored{Cost: Cost{ID: id, PointID: pointID, PointName: pointName.String, EquipmentID: equipmentID,
		EquipmentName: equipmentName.String, CategoryID: categoryID,
		CategoryName: categoryName,
		Name:         name, Kind: kind, PeriodMonths: int(period.Int16), Amount: a, VATRate: vat,
		StartsOn: day(startsOn.Time), EndsOn: date(endsOn)}, categoryActive: categoryActive}, nil
}

// lockCost finds and locks the cost of the subject's organisation; another organisation's is not
// found.
func lockCost(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (stored, error) {
	r, err := q.LockCost(ctx, db.LockCostParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return stored{}, access.ErrNotFound
	}
	if err != nil {
		return stored{}, fmt.Errorf("costs: find the cost: %w", err)
	}
	return storedCost(r.ID, r.PointID, r.PointName, r.EquipmentID, r.EquipmentName, r.CategoryID, r.CategoryName,
		r.CategoryActive, r.Name, r.Kind, r.PeriodMonths, r.Amount, r.VatRate, r.StartsOn, r.EndsOn)
}

// canEdit answers whether the subject holds costs.edit in a cost's reach: at its point, which
// org.costs.edit gives at every point; for a shared cost, org.costs.edit.
func canEdit(s *access.Subject, pointID pgtype.UUID) (access.Grant, error) {
	g, err := s.Can(access.OrgCostsEdit, access.OrgResource{ID: s.OrgID})
	if err == nil || !pointID.Valid || !errors.Is(err, access.ErrNotFound) {
		return g, err
	}
	return s.Can(access.PointCostsEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
}

// closingDate finds the point of the organisation a cost is entered on and answers its closing date,
// nil while it is not closed, and its name. The point is held until the transaction ends, so it is
// not closed meanwhile.
func closingDate(ctx context.Context, q *db.Queries, orgID, pointID pgtype.UUID) (*time.Time, string, error) {
	p, err := q.PointForCost(ctx, db.PointForCostParams{OrgID: orgID, ID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", access.ErrNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("costs: find the point: %w", err)
	}
	return date(p.ClosesOn), p.Name, nil
}

// endsBy refuses a recurring cost of a closed point that has no end, or ends on or after the
// closing date, naming the point's last day: nothing sets the end by itself. See
// docs/operations/economics/costs.md#closing-a-point.
func endsBy(closesOn *time.Time, kind string, endsOn *time.Time) error {
	if closesOn == nil || kind != Recurring {
		return nil
	}
	if endsOn == nil || !day(*endsOn).Before(*closesOn) {
		return &EndByError{LastDay: closesOn.AddDate(0, 0, -1)}
	}
	return nil
}

// fitsPoint refuses a cost of a point dated on or after its closing date, and a recurring one that
// runs past the point's last day, and answers the point's name; a shared cost has no point.
func fitsPoint(ctx context.Context, q *db.Queries, orgID, pointID pgtype.UUID, kind string, startsOn time.Time,
	endsOn *time.Time) (string, error) {
	if !pointID.Valid {
		return "", nil
	}
	closesOn, name, err := closingDate(ctx, q, orgID, pointID)
	if err != nil {
		return "", err
	}
	if closesOn != nil && !day(startsOn).Before(*closesOn) {
		return "", ErrPointClosed
	}
	return name, endsBy(closesOn, kind, endsOn)
}

// fields are a cost's columns as the audit log records them. A cost that names an item has no point
// of its own: where the item stands is not its column.
func fields(c Cost) audit.Fields {
	months, ok := periods[c.PeriodMonths]
	point := c.PointID
	if c.EquipmentID.Valid {
		point = pgtype.UUID{}
	}
	return audit.Fields{"point_id": point, "equipment_id": c.EquipmentID, "category_id": c.CategoryID, "name": c.Name,
		"kind":          c.Kind,
		"period_months": pgtype.Int2{Int16: months, Valid: ok}, "amount": c.Amount.StringFixed(2),
		"vat_rate": economics.RateText(c.VATRate), "starts_on": c.StartsOn.Format(time.DateOnly), "ends_on": dateValue(c.EndsOn)}
}

func numeric(a decimal.Decimal) (pgtype.Numeric, error) {
	var n pgtype.Numeric
	if err := n.Scan(a.StringFixed(2)); err != nil {
		return n, fmt.Errorf("costs: the amount: %w", err)
	}
	return n, nil
}

// ChangeCost changes a recurring cost from a date: the row is closed the day before and a new row
// takes the new amount from the date to the old row's end, so the months before the date are left
// alone. The new row has a rate of VAT when the old one has and the organisation pays VAT on the
// date. For a closed point's cost the new row ends by the point's last day. It needs costs.edit in
// the cost's reach and is recorded. Returns the new row. See
// docs/operations/economics/costs.md#one-concept-two-kinds.
func ChangeCost(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, from time.Time,
	amount string, vat economics.Entry, now time.Time) (Cost, error) {
	if !amountFormat.MatchString(amount) {
		return Cost{}, ErrAmount
	}
	a, err := decimal.NewFromString(amount)
	if err != nil {
		return Cost{}, ErrAmount
	}
	from = day(from)
	var changed Cost
	req := map[string]any{"cost_id": id, "from": from.Format(time.DateOnly), "amount": amount}
	if vat.On && vat.Rate != nil {
		req["vat_rate"] = *vat.Rate
	}
	err = write(ctx, conn, s, id, ActionChangeCost, req,
		func(ctx context.Context, q *db.Queries, change *audit.Change, old stored) error {
			if old.Kind != Recurring {
				return ErrNotRecurring
			}
			if !from.After(old.StartsOn) || (old.EndsOn != nil && from.After(*old.EndsOn)) {
				return ErrChangeDate
			}
			// The new row runs from the date to the old row's end.
			where, err := fits(ctx, q, s.OrgID, old.PointID, old.EquipmentID, Recurring, from, old.EndsOn)
			if err != nil {
				return err
			}
			rate, err := economics.RateOfRecurring(ctx, q, s.OrgID, from, vat, old.VATRate)
			if err != nil {
				return err
			}
			vatRate, err := economics.StoredRate(rate)
			if err != nil {
				return err
			}
			dayBefore := from.AddDate(0, 0, -1)
			if err := q.EndCost(ctx, db.EndCostParams{ID: id, EndsOn: dateValue(&dayBefore), Now: ts(now)}); err != nil {
				return fmt.Errorf("costs: close the row: %w", err)
			}
			if err := change.Updated("costs", id, audit.Fields{"ends_on": dateValue(old.EndsOn)},
				audit.Fields{"ends_on": dateValue(&dayBefore)}); err != nil {
				return err
			}
			changed = old.Cost
			changed.Amount, changed.VATRate, changed.StartsOn = a, rate, from
			n, err := numeric(a)
			if err != nil {
				return err
			}
			months := periods[changed.PeriodMonths]
			newID, err := q.InsertCost(ctx, db.InsertCostParams{OrgID: s.OrgID, PointID: changed.PointID,
				EquipmentID: changed.EquipmentID, CategoryID: changed.CategoryID, Name: changed.Name, Kind: changed.Kind,
				PeriodMonths: pgtype.Int2{Int16: months, Valid: true}, Amount: n, VatRate: vatRate,
				StartsOn: pgtype.Date{Time: from, Valid: true}, EndsOn: dateValue(changed.EndsOn), Now: ts(now)})
			if err != nil {
				return fmt.Errorf("costs: add the new row: %w", err)
			}
			changed.ID = newID
			// Read alone, a cost that names an item stands where the item does on its first day.
			changed.PointID, changed.PointName = where.PointID, where.PointName
			after := fields(changed)
			after["org_id"] = s.OrgID
			change.Created("costs", newID, after)
			return nil
		})
	if err != nil {
		return Cost{}, err
	}
	return changed, nil
}

// EndCost ends a recurring cost on a date, its last day; the date is not before its first day, and
// for a closed point's cost not after the point's last day. It needs costs.edit in the cost's reach
// and is recorded.
func EndCost(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, on time.Time,
	now time.Time) (Cost, error) {
	on = day(on)
	var ended Cost
	err := write(ctx, conn, s, id, ActionEndCost, map[string]any{"cost_id": id, "on": on.Format(time.DateOnly)},
		func(ctx context.Context, q *db.Queries, change *audit.Change, old stored) error {
			if old.Kind != Recurring {
				return ErrNotRecurring
			}
			if on.Before(old.StartsOn) {
				return ErrEndDate
			}
			// A closed point's cost ends by its last day: a later date names that day. Not fitsPoint: the
			// cost's first day was checked when it was entered, and the end alone is new here.
			if old.PointID.Valid {
				closesOn, _, err := closingDate(ctx, q, s.OrgID, old.PointID)
				if err != nil {
					return err
				}
				if err := endsBy(closesOn, Recurring, &on); err != nil {
					return err
				}
			}
			// A cost that names an item ends by the last day of every closed point it falls on.
			ended = old.Cost
			if old.EquipmentID.Valid {
				it, err := readItem(ctx, q, s.OrgID, old.EquipmentID)
				if err != nil {
					return err
				}
				for i, sg := range segments(it.places, old.StartsOn, &on) {
					if i == 0 {
						ended.PointID, ended.PointName = sg.PointID, sg.PointName
					}
					if err := endsBy(sg.ClosesOn, Recurring, sg.To); err != nil {
						return err
					}
				}
			}
			if err := q.EndCost(ctx, db.EndCostParams{ID: id, EndsOn: dateValue(&on), Now: ts(now)}); err != nil {
				return fmt.Errorf("costs: end: %w", err)
			}
			if err := change.Updated("costs", id, audit.Fields{"ends_on": dateValue(old.EndsOn)},
				audit.Fields{"ends_on": dateValue(&on)}); err != nil {
				return err
			}
			ended.EndsOn = &on
			return nil
		})
	if err != nil {
		return Cost{}, err
	}
	return ended, nil
}

// CorrectCost corrects a mistake in a cost: the row itself takes the draft, and every month it
// reached before and after is recalculated. It needs costs.edit in the cost's reach before and
// after. The category is one of the organisation's; a hidden one is kept only when it is the cost's
// own. A point's date on or after its closing date is refused, and a recurring cost of a closed point
// ends by its last day. It is recorded.
func CorrectCost(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, d Draft,
	now time.Time) (Cost, error) {
	amount, err := check(&d)
	if err != nil {
		return Cost{}, err
	}
	var corrected Cost
	req := request(d)
	req["cost_id"] = id
	err = write(ctx, conn, s, id, ActionCorrectCost, req,
		func(ctx context.Context, q *db.Queries, change *audit.Change, old stored) error {
			where, err := fits(ctx, q, s.OrgID, d.PointID, d.EquipmentID, d.Kind, d.StartsOn, d.EndsOn)
			if err != nil {
				return err
			}
			// The reach it moves to: an item's places on its new days, or another point.
			if d.EquipmentID.Valid || old.EquipmentID.Valid || old.PointID != d.PointID {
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
			if !category.IsActive && d.CategoryID != old.CategoryID {
				return ErrCategoryHidden
			}
			var rate *decimal.Decimal
			if old.Kind == Recurring {
				rate, err = economics.RateOfRecurring(ctx, q, s.OrgID, d.StartsOn, d.VAT, old.VATRate)
			} else {
				rate, err = economics.RateFor(ctx, q, s.OrgID, d.StartsOn, d.VAT,
					&economics.Entered{Rate: old.VATRate, On: old.StartsOn})
			}
			if err != nil {
				return err
			}
			vatRate, err := economics.StoredRate(rate)
			if err != nil {
				return err
			}
			n, err := numeric(amount)
			if err != nil {
				return err
			}
			months, ok := periods[d.PeriodMonths]
			if err := q.CorrectCost(ctx, db.CorrectCostParams{ID: id, PointID: d.PointID, EquipmentID: d.EquipmentID,
				CategoryID: d.CategoryID,
				Name:       d.Name, Kind: d.Kind, PeriodMonths: pgtype.Int2{Int16: months, Valid: ok}, Amount: n,
				VatRate:  vatRate,
				StartsOn: pgtype.Date{Time: d.StartsOn, Valid: true}, EndsOn: dateValue(d.EndsOn),
				Now: ts(now)}); err != nil {
				return fmt.Errorf("costs: correct: %w", err)
			}
			corrected = Cost{ID: id, PointID: where.PointID, PointName: where.PointName, EquipmentID: d.EquipmentID,
				EquipmentName: where.EquipmentName, CategoryID: d.CategoryID,
				CategoryName: category.Name,
				Name:         d.Name, Kind: d.Kind, PeriodMonths: d.PeriodMonths, Amount: amount, VATRate: rate,
				StartsOn: d.StartsOn, EndsOn: d.EndsOn}
			return change.Updated("costs", id, fields(old.Cost), fields(corrected))
		})
	if err != nil {
		return Cost{}, err
	}
	return corrected, nil
}

// DeleteCost deletes a cost entered by mistake; every month it reached is recalculated. It needs
// costs.edit in the cost's reach and is recorded.
func DeleteCost(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID) error {
	return write(ctx, conn, s, id, ActionDeleteCost, map[string]any{"cost_id": id},
		func(ctx context.Context, q *db.Queries, change *audit.Change, old stored) error {
			if err := q.DeleteCost(ctx, id); err != nil {
				return fmt.Errorf("costs: delete: %w", err)
			}
			before := fields(old.Cost)
			before["org_id"] = s.OrgID
			change.Deleted("costs", id, before)
			return nil
		})
}

// write runs an action on a cost of the subject's organisation in one recorded transaction: the
// cost is locked, and the subject must hold costs.edit in its reach. A cost outside it is not found.
// The grant of the cost's reach says in the audit record whether only a platform role allowed it.
func write(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, action string,
	req map[string]any, fn func(ctx context.Context, q *db.Queries, change *audit.Change, old stored) error) error {
	// Whoever holds no costs.edit anywhere is refused before anything is read.
	if err := anyEdit(s); err != nil {
		return err
	}
	// Whether only a platform role gives the right is known once the cost's reach is.
	op := audit.Operation{Action: action, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(access.Grant{}),
		Request: req}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		old, err := lockCost(ctx, q, s, id)
		if err != nil {
			return err
		}
		points, err := reachOf(ctx, q, s.OrgID, old.Cost)
		if err != nil {
			return err
		}
		via, err := canEditAll(s, points)
		if err != nil {
			return err
		}
		if via {
			change.ViaPlatformRole()
		}
		change.Target("costs", id)
		return fn(ctx, q, change, old)
	})
}

// Range is a run of months, From to To inclusive, the first day of each; To is nil for a recurring
// cost that continues.
type Range struct {
	From time.Time
	To   *time.Time
}

// reached is the months a cost reaches: the month of a one-off cost's date; from the month a
// recurring cost starts to the month it ends, or on while it continues.
func reached(c Cost) Range {
	from := firstOf(c.StartsOn.Year(), c.StartsOn.Month())
	if c.Kind == OneOff {
		return Range{From: from, To: &from}
	}
	if c.EndsOn == nil {
		return Range{From: from}
	}
	to := firstOf(c.EndsOn.Year(), c.EndsOn.Month())
	return Range{From: from, To: &to}
}

// merge joins ranges that overlap or follow one another, in order of their first month.
func merge(a, b Range) []Range {
	if b.From.Before(a.From) {
		a, b = b, a
	}
	if a.To != nil && a.To.AddDate(0, 1, 0).Before(b.From) {
		return []Range{a, b}
	}
	out := a
	switch {
	case a.To == nil || b.To == nil:
		out.To = nil
	case b.To.After(*a.To):
		out.To = b.To
	}
	return []Range{out}
}

// DeleteMonths answers which months deleting a cost recalculates: every month it reaches. It needs
// costs.edit in the cost's reach.
func DeleteMonths(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID) ([]Range, error) {
	old, err := readForEdit(ctx, conn, s, id)
	if err != nil {
		return nil, err
	}
	return []Range{reached(old.Cost)}, nil
}

// CorrectMonths answers which months correcting a cost to the draft recalculates: every month it
// reaches before and after. It needs costs.edit in the cost's reach; the draft is checked as a
// correction checks it, without the database.
func CorrectMonths(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID, d Draft) ([]Range, error) {
	old, err := readForEdit(ctx, conn, s, id)
	if err != nil {
		return nil, err
	}
	amount, err := check(&d)
	if err != nil {
		return nil, err
	}
	after := Cost{Kind: d.Kind, PeriodMonths: d.PeriodMonths, Amount: amount, StartsOn: d.StartsOn, EndsOn: d.EndsOn}
	return merge(reached(old.Cost), reached(after)), nil
}

func readForEdit(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID) (stored, error) {
	r, err := db.New(conn).GetCost(ctx, db.GetCostParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return stored{}, access.ErrNotFound
	}
	if err != nil {
		return stored{}, fmt.Errorf("costs: find the cost: %w", err)
	}
	old, err := storedCost(r.ID, r.PointID, r.PointName, r.EquipmentID, r.EquipmentName, r.CategoryID, r.CategoryName,
		r.CategoryActive, r.Name, r.Kind, r.PeriodMonths, r.Amount, r.VatRate, r.StartsOn, r.EndsOn)
	if err != nil {
		return stored{}, err
	}
	points, err := reachOf(ctx, db.New(conn), s.OrgID, old.Cost)
	if err != nil {
		return stored{}, err
	}
	if _, err := canEditAll(s, points); err != nil {
		return stored{}, err
	}
	return old, nil
}

// anyEdit refuses, before anything is read, whoever holds costs.edit nowhere in the organisation.
func anyEdit(s *access.Subject) error {
	if _, err := s.Can(access.OrgCostsEdit, access.OrgResource{ID: s.OrgID}); errors.Is(err, access.ErrNotFound) {
		if all, points, _ := s.PointsWith(access.PointCostsEdit); !all && len(points) == 0 {
			return access.ErrNotFound
		}
	} else if err != nil {
		return err
	}
	return nil
}
