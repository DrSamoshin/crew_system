package points

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/inway"
)

// The operationIds of changing a point, recorded as their actions.
const (
	ActionUpdatePoint      = "updatePoint"
	ActionCreatePointHours = "createPointHours"
	ActionClosePoint       = "closePoint"
)

var (
	// ErrOpened is returned for a change of the timezone or the opening date after the point has
	// opened: either would move days already past.
	ErrOpened = errors.New("points: the timezone and the opening date change only before the point opens")
	// ErrPast is returned for a day before the point's today.
	ErrPast = errors.New("points: the day is today or later")
	// ErrBeforeOpening is returned for hours from a day before the point opens.
	ErrBeforeOpening = errors.New("points: hours start on the opening date or later")
	// ErrNotAfterOpening is returned for an opening date not before the closing date.
	ErrNotAfterOpening = errors.New("points: a point closes after it opens")
	// ErrHoursExist is returned when hours from today already exist: they are in force and are not
	// replaced. Hours from a later day are replaced instead.
	ErrHoursExist = errors.New("points: hours from today already exist")
	// ErrClosed is returned for closing a point that is already closed: it does not reopen.
	ErrClosed = errors.New("points: the point is already closed; it does not reopen")
	// ErrCostsRunOn is returned for a closing date with recurring costs of the point running on it or
	// after; they are named (CostsError).
	ErrCostsRunOn = errors.New("points: recurring costs of the point run past its last day; end them first")
	// ErrEquipmentStands is returned for a closing date with items in use standing at the point on it
	// or after; they are named (EquipmentError).
	ErrEquipmentStands = errors.New("points: equipment stands at the point past its last day; move it or take it out of use first")
	// ErrStockHeld is returned for closing a point while a balance there is not zero; the products are
	// named (StockError).
	ErrStockHeld = errors.New("points: the point holds goods; ship them to another point or count them to zero first")
	// ErrOrdersOpen is returned for closing a point while it has an open order; they are named
	// (OrdersError).
	ErrOrdersOpen = errors.New("points: the point has open orders; complete or cancel them first")
	// ErrTransfersOpen is returned for closing a point with open requests or shipments; they are named
	// (TransfersError).
	ErrTransfersOpen = errors.New("points: the point has open requests or shipments; settle them first")
	// ErrScheduled is returned for a closing date with shifts on or after it; they are named.
	ErrScheduled = errors.New("points: shifts lie on or after the closing date; remove them first")
)

// Change is what a point's card changes: name, address, timezone and opening date, and with the
// orders_to_stock feature its order types; nil Types leaves them as they are. Shipments is the
// shipments feature: with it the order type shipment is read and, when Types.Shipment is given, written.
type Change struct {
	Name      string
	Address   string
	Timezone  string
	OpensOn   time.Time
	Types     *OrderTypes
	Shipments bool
}

// HoursRow is one row of a point's hours history.
type HoursRow struct {
	ID       pgtype.UUID
	StartsOn time.Time
	Hours    Hours
}

// today is the point's own today: a day belongs to a point.
func today(timezone string, now time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Time{}, fmt.Errorf("points: the timezone %q: %w", timezone, err)
	}
	return date(now, loc), nil
}

func ts(now time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: now, Valid: true} }

// lock finds and locks the point of the subject's organisation; another organisation's is not
// found.
func lock(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID) (row, error) {
	p, err := q.LockPoint(ctx, db.LockPointParams{OrgID: s.OrgID, ID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return row{}, access.ErrNotFound
	}
	if err != nil {
		return row{}, fmt.Errorf("points: find the point: %w", err)
	}
	return row(p), nil
}

// reread builds the point as it now stands, inside the transaction.
func reread(ctx context.Context, q *db.Queries, r row, now time.Time) (Point, error) {
	hours, err := q.PointHoursOf(ctx, []pgtype.UUID{r.ID})
	if err != nil {
		return Point{}, fmt.Errorf("points: read the hours: %w", err)
	}
	p, err := point(r, hours, now)
	p.Full = true
	return p, err
}

// Update changes a point's name and address, which change freely, and its timezone and opening
// date, which change only before the point opens, on its own today. The opening date moves only to
// today or later and before the closing date; the hours in force on the new date become the row
// from it, and rows before it go. It needs org.points.edit and is recorded.
// See docs/operations/points/points.md#rules.
func Update(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID, c Change,
	now time.Time) (Point, error) {
	g, err := s.Can(access.OrgPointsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Point{}, err
	}
	d := Draft{Name: c.Name, Address: c.Address, Timezone: c.Timezone}
	if err := check(&d); err != nil {
		return Point{}, err
	}
	opens := pgtype.Date{Time: date(c.OpensOn, time.UTC), Valid: true}
	address := pgtype.Text{String: d.Address, Valid: d.Address != ""}
	op := audit.Operation{Action: ActionUpdatePoint, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"point_id": pointID, "name": d.Name, "address": address,
			"timezone": d.Timezone, "opens_on": opens}}
	var updated Point
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		before, err := lock(ctx, q, s, pointID)
		if err != nil {
			return err
		}
		// "Today" is the point's own day in the timezone it has now, before this change: whether it
		// has opened, and a new opens_on, are judged by the day the point currently lives in.
		day, err := today(before.Timezone, now)
		if err != nil {
			return err
		}
		opened := !day.Before(before.OpensOn.Time)
		moved := !opens.Time.Equal(before.OpensOn.Time)
		if opened && (d.Timezone != before.Timezone || moved) {
			return ErrOpened
		}
		if moved {
			if opens.Time.Before(day) {
				return ErrPast
			}
			if before.ClosesOn.Valid && !opens.Time.Before(before.ClosesOn.Time) {
				return ErrNotAfterOpening
			}
		}
		taken, err := q.OtherPointNameTaken(ctx, db.OtherPointNameTakenParams{OrgID: s.OrgID, ID: pointID,
			Name: d.Name})
		if err != nil {
			return fmt.Errorf("points: check the name: %w", err)
		}
		if taken {
			return ErrNameTaken
		}
		if err := q.UpdatePoint(ctx, db.UpdatePointParams{ID: pointID, Name: d.Name, Address: address,
			Timezone: d.Timezone, OpensOn: opens, Now: ts(now)}); err != nil {
			return fmt.Errorf("points: change: %w", err)
		}
		change.Target("points", pointID)
		was := audit.Fields{"name": before.Name, "address": before.Address, "timezone": before.Timezone,
			"opens_on": before.OpensOn}
		became := audit.Fields{"name": d.Name, "address": address, "timezone": d.Timezone, "opens_on": opens}
		var types *OrderTypes
		if c.Types != nil {
			current, err := orderTypesOf(ctx, q, pointID, c.Shipments)
			if err != nil {
				return err
			}
			want := *c.Types
			if !c.Shipments {
				want.Shipment = nil
			} else if want.Shipment == nil {
				// Shipment not given: it stays as it is.
				want.Shipment = current.Shipment
			}
			b, a, err := setOrderTypes(ctx, q, pointID, &current, want, now)
			if err != nil {
				return err
			}
			merge(was, b)
			merge(became, a)
			types = &want
		}
		if err := change.Updated("points", pointID, was, became); err != nil {
			return err
		}
		if moved {
			if err := moveHours(ctx, q, change, pointID, opens, now); err != nil {
				return err
			}
		}
		after := before
		after.Name, after.Address, after.Timezone, after.OpensOn = d.Name, address, d.Timezone, opens
		updated, err = reread(ctx, q, after, now)
		if err != nil {
			return err
		}
		updated.Types = types
		return nil
	})
	if err != nil {
		return Point{}, err
	}
	return updated, nil
}

// moveHours keeps a point that has not opened with hours from its new opening date: the row in
// force on that date — or the earliest, when the date moves earlier — starts on it, and the rows
// before it go. None of them is in force yet.
func moveHours(ctx context.Context, q *db.Queries, change *audit.Change, pointID pgtype.UUID,
	opens pgtype.Date, now time.Time) error {
	rows, err := q.PointHoursHistory(ctx, pointID)
	if err != nil {
		return fmt.Errorf("points: read the hours: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	// The rows are the latest first: keep the first one not after the new date, else the earliest.
	keep := len(rows) - 1
	for i, h := range rows {
		if !h.StartsOn.Time.After(opens.Time) {
			keep = i
			break
		}
	}
	for _, h := range rows[keep+1:] {
		if err := q.DeletePointHours(ctx, h.ID); err != nil {
			return fmt.Errorf("points: remove hours before the opening: %w", err)
		}
		change.Deleted("point_hours", h.ID, audit.Fields{"point_id": pointID, "starts_on": h.StartsOn})
	}
	k := rows[keep]
	if k.StartsOn.Time.Equal(opens.Time) {
		return nil
	}
	if err := q.MovePointHours(ctx, db.MovePointHoursParams{ID: k.ID, StartsOn: opens, Now: ts(now)}); err != nil {
		return fmt.Errorf("points: move the hours to the opening: %w", err)
	}
	return change.Updated("point_hours", k.ID, audit.Fields{"starts_on": k.StartsOn},
		audit.Fields{"starts_on": opens})
}

// History reads a point's hours, the latest first, future rows included. It needs
// org.points.view.
func History(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID) ([]HoursRow, error) {
	if _, err := s.Can(access.OrgPointsView, access.OrgResource{ID: s.OrgID}); err != nil {
		return nil, err
	}
	q := db.New(conn)
	if _, err := q.GetPoint(ctx, db.GetPointParams{OrgID: s.OrgID, ID: pointID}); errors.Is(err, pgx.ErrNoRows) {
		return nil, access.ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("points: find the point: %w", err)
	}
	rows, err := q.PointHoursHistory(ctx, pointID)
	if err != nil {
		return nil, fmt.Errorf("points: read the hours: %w", err)
	}
	out := make([]HoursRow, 0, len(rows))
	for _, h := range rows {
		r := HoursRow{ID: h.ID, StartsOn: h.StartsOn.Time}
		if err := json.Unmarshal(h.Hours, &r.Hours); err != nil {
			return nil, fmt.Errorf("points: the hours %v: %w", h.ID, err)
		}
		out = append(out, r)
	}
	return out, nil
}

// ChangeHours changes a point's hours from a day: today (the point's own) or later, and not before
// it opens. Rows in force are not edited and none is added in the past, so a change never reaches
// back into months already shown. A row already from a later day is not yet in force and is
// replaced; a row already from today is refused with ErrHoursExist — the rule of vacation norms.
// It needs org.points.edit and is recorded.
// See docs/operations/points/points.md#point_hours.
func ChangeHours(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID,
	hours Hours, from time.Time, now time.Time) (HoursRow, error) {
	g, err := s.Can(access.OrgPointsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return HoursRow{}, err
	}
	if hours == nil {
		hours = Hours{}
	}
	if err := checkHours(hours); err != nil {
		return HoursRow{}, err
	}
	raw, err := json.Marshal(hours)
	if err != nil {
		return HoursRow{}, fmt.Errorf("points: the hours: %w", err)
	}
	starts := pgtype.Date{Time: date(from, time.UTC), Valid: true}
	op := audit.Operation{Action: ActionCreatePointHours, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"point_id": pointID, "hours": hours, "starts_on": starts}}
	var created HoursRow
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		p, err := lock(ctx, q, s, pointID)
		if err != nil {
			return err
		}
		day, err := today(p.Timezone, now)
		if err != nil {
			return err
		}
		if starts.Time.Before(day) {
			return ErrPast
		}
		if starts.Time.Before(p.OpensOn.Time) {
			return ErrBeforeOpening
		}
		rows, err := q.PointHoursHistory(ctx, pointID)
		if err != nil {
			return fmt.Errorf("points: read the hours: %w", err)
		}
		for _, h := range rows {
			if !h.StartsOn.Time.Equal(starts.Time) {
				continue
			}
			if starts.Time.Equal(day) {
				return ErrHoursExist
			}
			// Hours from a later day are not yet in force: they are replaced.
			if err := q.ReplacePointHours(ctx, db.ReplacePointHoursParams{ID: h.ID, Hours: raw, Now: ts(now)}); err != nil {
				return fmt.Errorf("points: replace the hours: %w", err)
			}
			change.Target("point_hours", h.ID)
			var old Hours
			if err := json.Unmarshal(h.Hours, &old); err != nil {
				return fmt.Errorf("points: the hours %v: %w", h.ID, err)
			}
			created = HoursRow{ID: h.ID, StartsOn: starts.Time, Hours: hours}
			return change.Updated("point_hours", h.ID, audit.Fields{"hours": old}, audit.Fields{"hours": hours})
		}
		id, err := q.InsertPointHours(ctx, db.InsertPointHoursParams{PointID: pointID, Hours: raw,
			StartsOn: starts, CreatedBy: s.UserID, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("points: add the hours: %w", err)
		}
		change.Target("point_hours", id)
		change.Created("point_hours", id, audit.Fields{"point_id": pointID, "hours": hours,
			"starts_on": starts, "created_by": s.UserID})
		created = HoursRow{ID: id, StartsOn: starts.Time, Hours: hours}
		return nil
	})
	if err != nil {
		return HoursRow{}, err
	}
	return created, nil
}

// Close closes a point from a day: today (the point's own) or later, and after it opens. A closed
// point does not reopen; a coffee shop working again is a new point. It needs org.points.edit and
// is recorded. Shifts on or after the closing date refuse it, named; with namesEmployee (the
// point_close_names_employee feature) each also by its employee's name. With costs (the costs
// feature) recurring costs of the point running on the closing date or after refuse it too, each
// named; nothing is ended by itself. With equipment (the equipment feature) the recurring costs naming
// an item whose last place is the point count among them, and items in use standing at the point on
// the closing date or after refuse it too, each named; nothing is moved by itself. With stock (the stock
// feature) a balance at the point that is not zero refuses it, each product named; with orders (the
// orders_to_stock feature) or shipments an open order of it does, each named; with shipments (the
// shipments feature) a new request asked of it or by it, or an accepted one whose live order has not got
// as far as a shipment that ended, and a ready or on-the-way shipment out of it or into it, do, each named
// (#812, #940). See
// docs/operations/points/points.md#rules and docs/operations/economics/costs.md#closing-a-point.
func Close(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID, from time.Time,
	now time.Time, namesEmployee, costs, equipment, stock, orders, shipments bool) (Point, error) {
	g, err := s.Can(access.OrgPointsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Point{}, err
	}
	closes := pgtype.Date{Time: date(from, time.UTC), Valid: true}
	op := audit.Operation{Action: ActionClosePoint, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"point_id": pointID, "closes_on": closes}}
	var closed Point
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		p, err := lock(ctx, q, s, pointID)
		if err != nil {
			return err
		}
		if p.ClosesOn.Valid {
			return ErrClosed
		}
		day, err := today(p.Timezone, now)
		if err != nil {
			return err
		}
		if closes.Time.Before(day) {
			return ErrPast
		}
		if !closes.Time.After(p.OpensOn.Time) {
			return ErrNotAfterOpening
		}
		// No shift on or after the closing date: the ones in the way are named.
		inTheWay, err := q.AssignmentsInTheWay(ctx, db.AssignmentsInTheWayParams{OrgID: s.OrgID, PointID: pointID,
			First: closes})
		if err != nil {
			return fmt.Errorf("points: read the assignments from the closing date: %w", err)
		}
		refuse := inway.Refuse
		if namesEmployee {
			refuse = inway.RefuseNamingEmployees
		}
		if err := refuse(ErrScheduled, inTheWay); err != nil {
			return err
		}
		if costs {
			// No recurring cost of the point runs past its last day: the ones that do are named.
			rows, err := q.RecurringCostsFrom(ctx, db.RecurringCostsFromParams{OrgID: s.OrgID, PointID: pointID,
				Day: closes})
			if err != nil {
				return fmt.Errorf("points: read the costs from the closing date: %w", err)
			}
			e := &CostsError{}
			for _, r := range rows {
				e.Costs = append(e.Costs, NamedCost{ID: uuidString(r.ID), Name: r.Name})
			}
			// Equipment is released after costs, so equipment comes with costs on.
			if equipment {
				// The costs naming an item out of use whose last place is the point stay charged there.
				named, err := q.EquipmentCostsFrom(ctx, db.EquipmentCostsFromParams{OrgID: s.OrgID, PointID: pointID,
					Day: closes})
				if err != nil {
					return fmt.Errorf("points: read the equipment's costs from the closing date: %w", err)
				}
				for _, r := range named {
					e.Costs = append(e.Costs, NamedCost{ID: uuidString(r.ID), Name: r.Name})
				}
			}
			if len(e.Costs) > 0 {
				return e
			}
		}
		if equipment {
			// No item in use stands at the point on the closing date or after: the ones that do are named.
			items, err := q.EquipmentAtPointFrom(ctx, db.EquipmentAtPointFromParams{OrgID: s.OrgID, PointID: pointID,
				Day: closes})
			if err != nil {
				return fmt.Errorf("points: read the equipment from the closing date: %w", err)
			}
			if len(items) > 0 {
				e := &EquipmentError{}
				for _, r := range items {
					e.Equipment = append(e.Equipment, NamedItem{ID: uuidString(r.ID), Name: r.Name})
				}
				return e
			}
		}
		if orders || shipments {
			// No order is left open, to stock or to ship (#940): each is named.
			open, err := q.OpenOrdersOfPoint(ctx, pointID)
			if err != nil {
				return fmt.Errorf("points: read the open orders: %w", err)
			}
			if len(open) > 0 {
				e := &OrdersError{}
				for _, r := range open {
					e.Orders = append(e.Orders, NamedOrder{ID: uuidString(r.ID), Type: r.Type, Number: r.Number,
						Date: r.OccurredOn.Time.Format(time.DateOnly)})
				}
				return e
			}
		}
		if shipments {
			// No request or shipment is left open: each is named.
			open, err := q.OpenTransfersOfPoint(ctx, pointID)
			if err != nil {
				return fmt.Errorf("points: read the open requests and shipments: %w", err)
			}
			if len(open) > 0 {
				e := &TransfersError{Requests: []NamedTransfer{}, Shipments: []NamedTransfer{}}
				for _, r := range open {
					t := NamedTransfer{ID: uuidString(r.ID), Status: r.Status, Other: r.Other}
					if r.Kind == "request" {
						t.NeededOn = r.NeededOn.Time.Format(time.DateOnly)
						e.Requests = append(e.Requests, t)
					} else {
						e.Shipments = append(e.Shipments, t)
					}
				}
				return e
			}
		}
		if stock {
			// No goods are left unsettled: a balance that is not zero is named.
			held, err := q.BalancesAtPoint(ctx, pointID)
			if err != nil {
				return fmt.Errorf("points: read the balances: %w", err)
			}
			if len(held) > 0 {
				e := &StockError{}
				for _, r := range held {
					e.Products = append(e.Products, NamedItem{ID: uuidString(r.ID), Name: r.Name})
				}
				return e
			}
		}
		if err := q.ClosePoint(ctx, db.ClosePointParams{ID: pointID, ClosesOn: closes, Now: ts(now)}); err != nil {
			return fmt.Errorf("points: close: %w", err)
		}
		change.Target("points", pointID)
		if err := change.Updated("points", pointID, audit.Fields{"closes_on": nil},
			audit.Fields{"closes_on": closes}); err != nil {
			return err
		}
		p.ClosesOn = closes
		closed, err = reread(ctx, q, p, now)
		return err
	})
	if err != nil {
		return Point{}, err
	}
	return closed, nil
}

// NamedCost is a recurring cost in the way of closing a point: its id and name.
type NamedCost struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CostsError refuses closing a point while recurring costs of it run past its last day, naming every
// one. errors.Is sees ErrCostsRunOn.
type CostsError struct {
	Costs []NamedCost
}

func (e *CostsError) Error() string {
	names := make([]string, 0, len(e.Costs))
	for _, c := range e.Costs {
		names = append(names, c.Name)
	}
	return fmt.Sprintf("%s: %s", ErrCostsRunOn, strings.Join(names, "; "))
}

func (e *CostsError) Unwrap() error { return ErrCostsRunOn }

// Params are the error's parameters for the answer with a code: the costs in the way.
func (e *CostsError) Params() map[string]any { return map[string]any{"costs": e.Costs} }

// NamedItem is an item of equipment in the way of closing a point: its id and name.
type NamedItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// EquipmentError refuses closing a point while items in use stand there past its last day, naming
// every one: they are moved to another point or to shared, or taken out of use, first. errors.Is sees
// ErrEquipmentStands. See docs/operations/economics/costs.md#closing-a-point.
type EquipmentError struct {
	Equipment []NamedItem
}

func (e *EquipmentError) Error() string {
	names := make([]string, 0, len(e.Equipment))
	for _, i := range e.Equipment {
		names = append(names, i.Name)
	}
	return fmt.Sprintf("%s: %s", ErrEquipmentStands, strings.Join(names, "; "))
}

func (e *EquipmentError) Unwrap() error { return ErrEquipmentStands }

// Params are the error's parameters for the answer with a code: the items in the way.
func (e *EquipmentError) Params() map[string]any { return map[string]any{"equipment": e.Equipment} }

// StockError refuses closing a point while it holds a balance that is not zero, naming every product:
// the goods are shipped to another point or counted to zero first. errors.Is sees ErrStockHeld. See
// docs/operations/points/points.md#rules.
type StockError struct {
	Products []NamedItem
}

func (e *StockError) Error() string {
	names := make([]string, 0, len(e.Products))
	for _, p := range e.Products {
		names = append(names, p.Name)
	}
	return fmt.Sprintf("%s: %s", ErrStockHeld, strings.Join(names, "; "))
}

func (e *StockError) Unwrap() error { return ErrStockHeld }

// Params are the error's parameters for the answer with a code: the products held.
func (e *StockError) Params() map[string]any { return map[string]any{"products": e.Products} }

// NamedOrder is an order in the way of closing a point: its id, type, number and day.
type NamedOrder struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Number int32  `json:"number"`
	Date   string `json:"date"`
}

// OrdersError refuses closing a point while it has open orders, naming every one. errors.Is sees
// ErrOrdersOpen. See docs/operations/points/points.md#rules.
type OrdersError struct {
	Orders []NamedOrder
}

func (e *OrdersError) Error() string {
	names := make([]string, 0, len(e.Orders))
	for _, o := range e.Orders {
		names = append(names, fmt.Sprintf("%s %d of %s", o.Type, o.Number, o.Date))
	}
	return fmt.Sprintf("%s: %s", ErrOrdersOpen, strings.Join(names, "; "))
}

func (e *OrdersError) Unwrap() error { return ErrOrdersOpen }

// Params are the error's parameters for the answer with a code: the orders in the way.
func (e *OrdersError) Params() map[string]any { return map[string]any{"orders": e.Orders} }

// NamedTransfer is a request or a shipment in the way of closing a point: its id, status, the other side
// — a point's name or a guest's — and for a request the day it is needed.
type NamedTransfer struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Other    string `json:"other"`
	NeededOn string `json:"needed_on,omitempty"`
}

// TransfersError refuses closing a point while it has open requests or shipments, naming every one.
// errors.Is sees ErrTransfersOpen. See docs/operations/points/points.md#rules.
type TransfersError struct {
	Requests  []NamedTransfer
	Shipments []NamedTransfer
}

func (e *TransfersError) Error() string {
	names := make([]string, 0, len(e.Requests)+len(e.Shipments))
	for _, r := range e.Requests {
		names = append(names, fmt.Sprintf("request %s of %s %s", r.Other, r.NeededOn, r.Status))
	}
	for _, sh := range e.Shipments {
		names = append(names, fmt.Sprintf("shipment %s %s", sh.Other, sh.Status))
	}
	return fmt.Sprintf("%s: %s", ErrTransfersOpen, strings.Join(names, "; "))
}

func (e *TransfersError) Unwrap() error { return ErrTransfersOpen }

// Params are the error's parameters for the answer with a code: the requests and shipments in the way.
func (e *TransfersError) Params() map[string]any {
	return map[string]any{"requests": e.Requests, "shipments": e.Shipments}
}

func uuidString(id pgtype.UUID) string {
	b := id.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
