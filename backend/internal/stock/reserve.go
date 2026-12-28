package stock

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The reserve from open orders (#923, the shipments feature): what the open orders of a point — to ship
// and to stock — will take. Each line reserves what it takes from stock, and by recipe the ingredients of
// what it has to make: quantity less from stock, all of it for an order to stock; what an earlier line of
// the same order makes is not reserved for a later one. A shipment reserves nothing. No table holds it.
// Without the feature the reserve is what open shipments hold, as before, and an order reserves nothing.
// See docs/operations/stock/balances.md#on-hand-reserved-available.

type orderReserveKey struct{}

// WithOrderReserve marks a request made while the shipments feature is on: the reserve is read from open
// orders. The server sets it on every request once the feature is on, so every place that checks what is
// available reads the same reserve.
func WithOrderReserve(ctx context.Context) context.Context {
	return context.WithValue(ctx, orderReserveKey{}, true)
}

// ordersReserve reports whether the reserve is read from open orders.
func ordersReserve(ctx context.Context) bool {
	on, _ := ctx.Value(orderReserveKey{}).(bool)
	return on
}

// How an order reserves a product: it takes it from stock, or it makes something of it.
const (
	ReserveTakes = "takes"
	ReserveMakes = "makes"
)

// Reserving is what one open order reserves of a product: the order, for whom, whether it takes the
// product or makes something of it (Making names what), since when it was opened, and the quantity.
// Without the shipments feature it is an open shipment that holds the product, as before: ShipmentID and
// Status, to whom and how much.
type Reserving struct {
	ShipmentID        pgtype.UUID
	Status            string
	OrderID           pgtype.UUID
	Number            int32
	Type              string
	Customer          string
	CustomerPointName string
	GuestName         string
	Use               string
	Making            string
	Since             time.Time
	Quantity          string
}

// reservation is one share of the reserve before it is summed.
type reservation struct {
	row      db.OpenOrderLinesAtRow
	product  pgtype.UUID
	use      string
	quantity decimal.Decimal
}

// orderReservations reads what each open order of the point reserves, oldest order first, line by line.
func orderReservations(ctx context.Context, q *db.Queries, pointID pgtype.UUID) ([]reservation, error) {
	rows, err := q.OpenOrderLinesAt(ctx, pointID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the open orders: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	// The recipes; they do not depend on the day, only prices do, which the reserve does not read.
	products := make([]pgtype.UUID, 0, len(rows))
	for _, r := range rows {
		products = append(products, r.ProductID)
	}
	making, err := catalogue.MakingAt(ctx, q, products, pointID, rows[0].OccurredOn)
	if err != nil {
		return nil, err
	}
	var out []reservation
	var order pgtype.UUID
	made := map[pgtype.UUID]decimal.Decimal{}
	for _, r := range rows {
		if r.OrderID != order {
			order, made = r.OrderID, map[pgtype.UUID]decimal.Decimal{}
		}
		quantity, err := parseDec(r.Quantity)
		if err != nil {
			return nil, err
		}
		fromStock := decimal.Zero
		if r.FromStock != "" && r.Type != OrderTypeToStock {
			if fromStock, err = parseDec(r.FromStock); err != nil {
				return nil, err
			}
		}
		if fromStock.IsPositive() {
			out = append(out, reservation{row: r, product: r.ProductID, use: ReserveTakes, quantity: fromStock})
		}
		toMake := quantity.Sub(fromStock)
		if !toMake.IsPositive() {
			continue
		}
		recipe, ok := making.Recipe(r.ProductID)
		if !ok {
			// Without a recipe nothing is made: the rest is missing and reserves nothing (#954).
			continue
		}
		for _, l := range recipe {
			need := l.PerUnit.Mul(toMake)
			// What an earlier line of the order makes goes into this one first.
			use := decimal.Min(made[l.Input], need)
			made[l.Input] = made[l.Input].Sub(use)
			if rest := need.Sub(use); rest.IsPositive() {
				out = append(out, reservation{row: r, product: l.Input, use: ReserveMakes, quantity: rest})
			}
		}
		made[r.ProductID] = made[r.ProductID].Add(toMake)
	}
	return out, nil
}

// reservedAt answers the reserve of each product at the point: with the shipments feature (ordersReserve)
// what its open orders reserve, one order left out when given; else what its open shipments hold, one
// shipment left out when given.
func reservedAt(ctx context.Context, q *db.Queries, pointID, except pgtype.UUID) (map[pgtype.UUID]decimal.Decimal, error) {
	if ordersReserve(ctx) {
		list, err := orderReservations(ctx, q, pointID)
		if err != nil {
			return nil, err
		}
		out := map[pgtype.UUID]decimal.Decimal{}
		for _, r := range list {
			if except.Valid && r.row.OrderID == except {
				continue
			}
			out[r.product] = out[r.product].Add(r.quantity)
		}
		return out, nil
	}
	rows, err := q.ReservedAt(ctx, db.ReservedAtParams{PointID: pointID, ExceptID: except})
	if err != nil {
		return nil, fmt.Errorf("stock: read the reserve: %w", err)
	}
	out := make(map[pgtype.UUID]decimal.Decimal, len(rows))
	for _, r := range rows {
		d, err := parseDec(r.Reserved)
		if err != nil {
			return nil, err
		}
		out[r.ProductID] = d
	}
	return out, nil
}

// reservingAt answers who reserves a product at the point, oldest order first: one row per order and
// use, its quantities summed. Without the shipments feature the open shipments that hold it, as before.
func reservingAt(ctx context.Context, q *db.Queries, pointID, productID pgtype.UUID) ([]Reserving, error) {
	out := []Reserving{}
	if !ordersReserve(ctx) {
		rows, err := q.ReservingShipments(ctx, db.ReservingShipmentsParams{PointID: pointID, ProductID: productID})
		if err != nil {
			return nil, fmt.Errorf("stock: read the reserving shipments: %w", err)
		}
		for _, r := range rows {
			quantity, err := parseDec(r.Quantity)
			if err != nil {
				return nil, err
			}
			out = append(out, Reserving{ShipmentID: r.ID, Status: r.Status, Customer: r.Customer,
				CustomerPointName: r.CustomerPointName, GuestName: r.GuestName, Quantity: quantity.StringFixed(4),
				Since: r.CreatedAt.Time})
		}
		return out, nil
	}
	list, err := orderReservations(ctx, q, pointID)
	if err != nil {
		return nil, err
	}
	type key struct {
		order  pgtype.UUID
		use    string
		making string
	}
	index := map[key]int{}
	sums := []decimal.Decimal{}
	for _, r := range list {
		if r.product != productID {
			continue
		}
		k := key{order: r.row.OrderID, use: r.use}
		if r.use == ReserveMakes {
			k.making = r.row.ProductName
		}
		i, ok := index[k]
		if !ok {
			i = len(out)
			index[k] = i
			out = append(out, Reserving{OrderID: r.row.OrderID, Number: r.row.Number, Type: r.row.Type,
				Customer: r.row.Customer, CustomerPointName: r.row.CustomerPointName, GuestName: r.row.GuestName,
				Use: r.use, Making: k.making, Since: r.row.CreatedAt.Time})
			sums = append(sums, decimal.Zero)
		}
		sums[i] = sums[i].Add(r.quantity)
	}
	for i := range out {
		out[i].Quantity = sums[i].Round(4).StringFixed(4)
	}
	return out, nil
}
