package points

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A point's order types (#795, the orders_to_stock feature): which orders it works with — on site,
// takeaway, to stock. They are set when a point is created and on its card with org.points.edit; a
// type is turned off only while no open order of it is at the point. See
// docs/operations/points/capabilities.md.

// The order types, as orders.type stores them.
const (
	OrderOnSite   = "on_site"
	OrderTakeaway = "takeaway"
	OrderToStock  = "to_stock"
)

// ErrOrderOpen is returned for turning an order type off while an open order of it is at the point;
// the order is named (OpenOrderError).
var ErrOrderOpen = errors.New("points: an open order of the type is at the point; finish or cancel it first")

// OrderTypes are the orders a point works with. All are off for a point made before them.
type OrderTypes struct {
	OnSite   bool
	Takeaway bool
	ToStock  bool
}

// kinds are the order types in a fixed order, so a refusal always names the same order first.
var kinds = []string{OrderOnSite, OrderTakeaway, OrderToStock}

// on are the types switched on, as orders.type stores them.
func (t OrderTypes) on() map[string]bool {
	return map[string]bool{OrderOnSite: t.OnSite, OrderTakeaway: t.Takeaway, OrderToStock: t.ToStock}
}

func (t OrderTypes) fields() audit.Fields {
	return audit.Fields{"orders_on_site": t.OnSite, "orders_takeaway": t.Takeaway, "orders_to_stock": t.ToStock}
}

// OpenOrderError refuses turning an order type off while an order of it is open at the point, naming
// that order by its number and day. errors.Is sees ErrOrderOpen.
type OpenOrderError struct {
	Type       string
	Number     int32
	OccurredOn time.Time
}

func (e *OpenOrderError) Error() string {
	return fmt.Sprintf("%s: %s order %d of %s", ErrOrderOpen, e.Type, e.Number, e.OccurredOn.Format(time.DateOnly))
}

func (e *OpenOrderError) Unwrap() error { return ErrOrderOpen }

// Params are the error's parameters for the answer with a code: the order in the way.
func (e *OpenOrderError) Params() map[string]any {
	return map[string]any{"order": map[string]any{"type": e.Type, "number": e.Number,
		"date": e.OccurredOn.Format(time.DateOnly)}}
}

// WithOrderTypes adds to each point read with org.points.view the order types it works with.
func WithOrderTypes(ctx context.Context, conn db.DBTX, list []Point) error {
	ids := make([]pgtype.UUID, 0, len(list))
	for _, p := range list {
		if p.Full {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := db.New(conn).PointOrderTypes(ctx, ids)
	if err != nil {
		return fmt.Errorf("points: read the order types: %w", err)
	}
	byID := make(map[pgtype.UUID]OrderTypes, len(rows))
	for _, r := range rows {
		byID[r.ID] = OrderTypes{OnSite: r.OrdersOnSite, Takeaway: r.OrdersTakeaway, ToStock: r.OrdersToStock}
	}
	for i := range list {
		if t, ok := byID[list[i].ID]; ok && list[i].Full {
			list[i].Types = &t
		}
	}
	return nil
}

// setOrderTypes sets a point's order types inside the change of it, refusing to turn off a type
// with an open order at the point. before is nil for a point being created. It answers the fields
// for the point's row in the audit record, before and after, which the caller merges into its own:
// one row is recorded once.
func setOrderTypes(ctx context.Context, q *db.Queries, pointID pgtype.UUID, before *OrderTypes, t OrderTypes,
	now time.Time) (audit.Fields, audit.Fields, error) {
	if before != nil {
		was, will := before.on(), t.on()
		for _, kind := range kinds {
			if !was[kind] || will[kind] {
				continue
			}
			o, err := q.OpenOrderOfType(ctx, db.OpenOrderOfTypeParams{PointID: pointID, Type: kind})
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, nil, fmt.Errorf("points: look for an open order: %w", err)
			}
			return nil, nil, &OpenOrderError{Type: kind, Number: o.Number, OccurredOn: o.OccurredOn.Time}
		}
		if *before == t {
			return audit.Fields{}, audit.Fields{}, nil
		}
	}
	if err := q.SetPointOrderTypes(ctx, db.SetPointOrderTypesParams{ID: pointID, OrdersOnSite: t.OnSite,
		OrdersTakeaway: t.Takeaway, OrdersToStock: t.ToStock, Now: ts(now)}); err != nil {
		return nil, nil, fmt.Errorf("points: set the order types: %w", err)
	}
	if before == nil {
		return audit.Fields{}, t.fields(), nil
	}
	return before.fields(), t.fields(), nil
}

// merge adds the fields of b into a.
func merge(a, b audit.Fields) {
	for k, v := range b {
		a[k] = v
	}
}

// orderTypesOf reads one point's order types.
func orderTypesOf(ctx context.Context, q *db.Queries, pointID pgtype.UUID) (OrderTypes, error) {
	rows, err := q.PointOrderTypes(ctx, []pgtype.UUID{pointID})
	if err != nil {
		return OrderTypes{}, fmt.Errorf("points: read the order types: %w", err)
	}
	if len(rows) == 0 {
		return OrderTypes{}, nil
	}
	r := rows[0]
	return OrderTypes{OnSite: r.OrdersOnSite, Takeaway: r.OrdersTakeaway, ToStock: r.OrdersToStock}, nil
}
