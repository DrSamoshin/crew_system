package equipment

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
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The operationIds of the actions on an item, recorded as their actions.
const (
	ActionMoveEquipment         = "moveEquipment"
	ActionTakeEquipmentOutOfUse = "takeEquipmentOutOfUse"
	ActionDeleteEquipment       = "deleteEquipment"
)

var (
	// ErrMoveDate is returned for a move not after the first day of the current place, or after the
	// day the item went out of use; DateError names the date it meets.
	ErrMoveDate = errors.New("equipment: a move is after the current place's first day and not after out of use")
	// ErrSamePlace is returned for a move to where the item already stands.
	ErrSamePlace = errors.New("equipment: the item already stands there")
	// ErrOutOfUse is returned for taking out of use an item that already is.
	ErrOutOfUse = errors.New("equipment: the item is already out of use")
	// ErrOutOfUseDate is returned for taking an item out of use before the first day of its current
	// place; DateError names that day.
	ErrOutOfUseDate = errors.New("equipment: an item goes out of use on or after its current place's first day")
	// ErrHasCosts is returned for deleting an item a cost names: it is taken out of use instead.
	ErrHasCosts = errors.New("equipment: a cost names the item")
)

// DateError refuses a date that breaks the order of an item's dates — bought, then the moves, then
// out of use — and names the date it meets. errors.Is sees the reason. See
// docs/operations/economics/equipment.md#an-item-moves-with-its-costs and #out-of-use.
type DateError struct {
	Reason error
	Date   time.Time
}

func (e *DateError) Error() string {
	return fmt.Sprintf("%s: %s", e.Reason, e.Date.Format(time.DateOnly))
}

func (e *DateError) Unwrap() error { return e.Reason }

// Params are the error's parameters for the answer with a code: the date the request meets.
func (e *DateError) Params() map[string]any {
	return map[string]any{"date": e.Date.Format(time.DateOnly)}
}

// locked is an item as an action reads it, with its current place. In a transaction the item is
// held until the transaction ends; outside one, as for a preview, the read holds nothing.
type locked struct {
	Listed
	placeID       pgtype.UUID
	placeStartsOn time.Time
}

func lockItem(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID, now time.Time) (locked, error) {
	r, err := q.LockEquipment(ctx, db.LockEquipmentParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return locked{}, access.ErrNotFound
	}
	if err != nil {
		return locked{}, fmt.Errorf("equipment: find the item: %w", err)
	}
	l, err := listed(r.ID, r.Name, r.BoughtOn, r.Price, r.UsefulLifeMonths, r.OutOfUseOn, r.SalePrice, r.VatRate,
		r.SaleVatRate, r.PointID, r.PointName, now)
	if err != nil {
		return locked{}, err
	}
	return locked{Listed: l, placeID: r.PlaceID, placeStartsOn: day(r.PlaceStartsOn.Time)}, nil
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

// write runs an action on an item of the subject's organisation in one recorded transaction: the
// item is locked, and the subject must hold costs.edit where it stands now. An item outside that is
// not found. The grant says in the audit record whether only a platform role allowed it.
func write(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, action string,
	req map[string]any, now time.Time,
	fn func(ctx context.Context, q *db.Queries, change *audit.Change, old locked) error) error {
	if err := anyEdit(s); err != nil {
		return err
	}
	op := audit.Operation{Action: action, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(access.Grant{}),
		Request: req}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		old, err := lockItem(ctx, q, s, id, now)
		if err != nil {
			return err
		}
		g, err := canEdit(s, old.PointID)
		if err != nil {
			return err
		}
		if g.ViaPlatformRole {
			change.ViaPlatformRole()
		}
		change.Target("equipment", id)
		return fn(ctx, q, change, old)
	})
}

func dateValue(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

func priceValue(d *decimal.Decimal) (pgtype.Numeric, error) {
	var n pgtype.Numeric
	if d == nil {
		return n, nil
	}
	if err := n.Scan(d.StringFixed(2)); err != nil {
		return n, fmt.Errorf("equipment: the price: %w", err)
	}
	return n, nil
}

func priceText(d *decimal.Decimal) any {
	if d == nil {
		return nil
	}
	return d.StringFixed(2)
}

// Move moves an item to another point, or to shared when to is not valid, from a date: the current
// place is closed the day before and the new one opens on it, so past months stay where they were
// charged. The date is after the current place's first day and not after the day the item went out
// of use; a point that has a closing date, past or still ahead, is refused whatever the date, the
// date named (docs/operations/economics/costs.md#closing-a-point). It needs costs.edit where the item stands
// and at the new place, and is recorded. See
// docs/operations/economics/equipment.md#an-item-moves-with-its-costs.
func Move(ctx context.Context, conn audit.Beginner, s *access.Subject, id, to pgtype.UUID, from time.Time,
	now time.Time) (Listed, error) {
	from = day(from)
	var moved Listed
	req := map[string]any{"equipment_id": id, "point_id": to, "from": from.Format(time.DateOnly)}
	err := write(ctx, conn, s, id, ActionMoveEquipment, req, now,
		func(ctx context.Context, q *db.Queries, change *audit.Change, old locked) error {
			if old.PointID == to {
				return ErrSamePlace
			}
			g, err := canEdit(s, to)
			if err != nil {
				return err
			}
			if g.ViaPlatformRole {
				change.ViaPlatformRole()
			}
			if !from.After(old.placeStartsOn) {
				return &DateError{Reason: ErrMoveDate, Date: old.placeStartsOn}
			}
			if old.OutOfUseOn != nil && from.After(*old.OutOfUseOn) {
				return &DateError{Reason: ErrMoveDate, Date: *old.OutOfUseOn}
			}
			var pointName string
			if to.Valid {
				// The point is held until the transaction ends, so it is not closed meanwhile.
				p, err := q.PointForCost(ctx, db.PointForCostParams{OrgID: s.OrgID, ID: to})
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
			dayBefore := from.AddDate(0, 0, -1)
			if err := q.EndEquipmentPoint(ctx, db.EndEquipmentPointParams{ID: old.placeID,
				EndsOn: dateValue(&dayBefore)}); err != nil {
				return fmt.Errorf("equipment: close the place: %w", err)
			}
			if err := change.Updated("equipment_points", old.placeID, audit.Fields{"ends_on": pgtype.Date{}},
				audit.Fields{"ends_on": dateValue(&dayBefore)}); err != nil {
				return err
			}
			placeID, err := q.InsertEquipmentPoint(ctx, db.InsertEquipmentPointParams{EquipmentID: id, PointID: to,
				StartsOn: dateValue(&from), Now: ts(now)})
			if err != nil {
				return fmt.Errorf("equipment: open the place: %w", err)
			}
			change.Created("equipment_points", placeID, audit.Fields{"equipment_id": id, "point_id": to,
				"starts_on": from.Format(time.DateOnly)})
			moved = old.Listed
			moved.PointID, moved.PointName = to, pointName
			return nil
		})
	if err != nil {
		return Listed{}, err
	}
	return moved, nil
}

// OutOfUse is how an item is taken out of use: the date, the sale price when it was sold, and the
// item's recurring costs to end on the same date.
type OutOfUse struct {
	On time.Time
	// SalePrice is "" unless the item was sold.
	SalePrice string
	// SaleVAT is the VAT within the sale price, read only when the item was sold.
	SaleVAT  economics.Entry
	EndCosts []pgtype.UUID
}

// check reads the sale price and refuses an item already out of use or a date before its current
// place's first day: the last place stays open, so the item goes out of use where it stands now.
func (o *OutOfUse) check(old locked) (*decimal.Decimal, error) {
	o.On = day(o.On)
	var sale *decimal.Decimal
	if o.SalePrice != "" {
		if !priceFormat.MatchString(o.SalePrice) {
			return nil, ErrPrice
		}
		d, err := decimal.NewFromString(o.SalePrice)
		if err != nil {
			return nil, ErrPrice
		}
		sale = &d
	}
	if old.OutOfUseOn != nil {
		return nil, ErrOutOfUse
	}
	if o.On.Before(old.placeStartsOn) {
		return nil, &DateError{Reason: ErrOutOfUseDate, Date: old.placeStartsOn}
	}
	return sale, nil
}

// Preview is what taking an item out of use writes off in the month of the date: the rest of the
// price less the sale price; negative when the sale is above the rest.
type Preview struct {
	Month    time.Time
	WriteOff decimal.Decimal
}

// PreviewOutOfUse answers what taking an item out of use writes off in that month, checked as
// taking it out of use is, without the costs it names. Nothing is changed. It needs costs.edit where
// the item stands. See docs/operations/economics/equipment.md#out-of-use.
func PreviewOutOfUse(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID, o OutOfUse,
	now time.Time) (Preview, error) {
	if err := anyEdit(s); err != nil {
		return Preview{}, err
	}
	old, err := lockItem(ctx, db.New(conn), s, id, now)
	if err != nil {
		return Preview{}, err
	}
	if _, err := canEdit(s, old.PointID); err != nil {
		return Preview{}, err
	}
	sale, err := o.check(old)
	if err != nil {
		return Preview{}, err
	}
	item := Item{BoughtOn: old.BoughtOn, Price: old.Price, UsefulLifeMonths: old.UsefulLifeMonths, OutOfUseOn: &o.On,
		SalePrice: sale}
	return Preview{Month: firstOf(o.On.Year(), o.On.Month()),
		WriteOff: Month(item, o.On.Year(), o.On.Month())}, nil
}

// TakeOutOfUse takes an item out of use on a date, with the sale price when it was sold: the rest of
// the price less the sale price is written off at once in that month, where it stands, and nothing
// after. The last place stays open. The item's recurring costs the request names end on the same
// date — one that already ends by then is left as it is — and the others keep running. It needs
// costs.edit where the item stands and is recorded. See
// docs/operations/economics/equipment.md#out-of-use.
func TakeOutOfUse(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, o OutOfUse,
	now time.Time) (Listed, error) {
	var taken Listed
	named := make([]any, 0, len(o.EndCosts))
	for _, c := range o.EndCosts {
		named = append(named, c)
	}
	req := map[string]any{"equipment_id": id, "on": day(o.On).Format(time.DateOnly), "end_costs": named}
	if o.SalePrice != "" {
		req["sale_price"] = o.SalePrice
		if o.SaleVAT.On && o.SaleVAT.Rate != nil {
			req["sale_vat_rate"] = *o.SaleVAT.Rate
		}
	}
	err := write(ctx, conn, s, id, ActionTakeEquipmentOutOfUse, req, now,
		func(ctx context.Context, q *db.Queries, change *audit.Change, old locked) error {
			sale, err := o.check(old)
			if err != nil {
				return err
			}
			n, err := priceValue(sale)
			if err != nil {
				return err
			}
			var vat *decimal.Decimal
			if sale != nil {
				if vat, err = economics.RateFor(ctx, q, s.OrgID, o.On, o.SaleVAT, nil); err != nil {
					return err
				}
			}
			vatRate, err := economics.StoredRate(vat)
			if err != nil {
				return err
			}
			if err := q.TakeEquipmentOutOfUse(ctx, db.TakeEquipmentOutOfUseParams{ID: id,
				OutOfUseOn: dateValue(&o.On), SalePrice: n, SaleVatRate: vatRate, Now: ts(now)}); err != nil {
				return fmt.Errorf("equipment: take out of use: %w", err)
			}
			if err := change.Updated("equipment", id, audit.Fields{"out_of_use_on": pgtype.Date{}, "sale_price": nil,
				"sale_vat_rate": economics.RateText(nil)}, audit.Fields{"out_of_use_on": dateValue(&o.On),
				"sale_price": priceText(sale), "sale_vat_rate": economics.RateText(vat)}); err != nil {
				return err
			}
			seen := map[pgtype.UUID]bool{}
			for _, costID := range o.EndCosts {
				if seen[costID] {
					continue
				}
				seen[costID] = true
				if err := endCost(ctx, q, change, s.OrgID, id, costID, o.On, now); err != nil {
					return err
				}
			}
			taken = old.Listed
			taken.OutOfUseOn, taken.SalePrice, taken.SaleVATRate = &o.On, sale, vat
			figures(&taken, now)
			return nil
		})
	if err != nil {
		return Listed{}, err
	}
	return taken, nil
}

// endCost ends a recurring cost that names the item on the day it goes out of use; one that already
// ends by then is left as it is. A cost that does not name the item is not found.
func endCost(ctx context.Context, q *db.Queries, change *audit.Change, orgID, itemID, costID pgtype.UUID,
	on, now time.Time) error {
	c, err := q.LockEquipmentCost(ctx, db.LockEquipmentCostParams{OrgID: orgID, EquipmentID: itemID, ID: costID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("equipment: find the cost: %w", err)
	}
	if c.Kind != costs.Recurring {
		return costs.ErrNotRecurring
	}
	if on.Before(day(c.StartsOn.Time)) {
		return costs.ErrEndDate
	}
	if c.EndsOn.Valid && !day(c.EndsOn.Time).After(on) {
		return nil
	}
	if err := q.EndCost(ctx, db.EndCostParams{ID: costID, EndsOn: dateValue(&on), Now: ts(now)}); err != nil {
		return fmt.Errorf("equipment: end the cost: %w", err)
	}
	return change.Updated("costs", costID, audit.Fields{"ends_on": c.EndsOn}, audit.Fields{"ends_on": dateValue(&on)})
}

// Delete deletes an item entered by mistake, with its places, while no cost names it; one with costs
// is taken out of use instead. It needs costs.edit where the item stands and is recorded. See
// docs/operations/economics/equipment.md#out-of-use.
func Delete(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, now time.Time) error {
	return write(ctx, conn, s, id, ActionDeleteEquipment, map[string]any{"equipment_id": id}, now,
		func(ctx context.Context, q *db.Queries, change *audit.Change, old locked) error {
			n, err := q.EquipmentCostCount(ctx, id)
			if err != nil {
				return fmt.Errorf("equipment: count the costs: %w", err)
			}
			if n > 0 {
				return ErrHasCosts
			}
			places, err := q.EquipmentPlaceIDs(ctx, id)
			if err != nil {
				return fmt.Errorf("equipment: read the places: %w", err)
			}
			if err := q.DeleteEquipmentPoints(ctx, id); err != nil {
				return fmt.Errorf("equipment: delete the places: %w", err)
			}
			if err := q.DeleteEquipment(ctx, id); err != nil {
				return fmt.Errorf("equipment: delete: %w", err)
			}
			for _, p := range places {
				change.Deleted("equipment_points", p.ID, audit.Fields{"equipment_id": id, "point_id": p.PointID,
					"starts_on": p.StartsOn, "ends_on": p.EndsOn})
			}
			change.Deleted("equipment", id, audit.Fields{"org_id": s.OrgID, "name": old.Name,
				"bought_on": old.BoughtOn.Format(time.DateOnly), "price": old.Price.StringFixed(2),
				"useful_life_months": old.UsefulLifeMonths, "out_of_use_on": dateValue(old.OutOfUseOn),
				"sale_price": priceText(old.SalePrice), "vat_rate": economics.RateText(old.VATRate),
				"sale_vat_rate": economics.RateText(old.SaleVATRate)})
			return nil
		})
}
