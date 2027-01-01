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

// The reserve from open orders (#923, the shipments feature; counted since #1365): what the open orders of a
// point will take when they are completed, the order opened earlier first. Of an order for another point the
// ready goods that are still free, and by recipe the ingredients of the rest; of a guest's order the product
// itself when it is kept in stock, all of it, else its ingredients; of an order to stock the ingredients of all
// it makes. What an earlier line of the same order makes is not reserved for a later one. A shipment reserves
// nothing. No table holds it. Without the feature the reserve is what open shipments hold, as before, and an
// order reserves nothing. See docs/operations/stock/balances.md#on-hand-reserved-available.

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

// shareKey is a line of an open order for another point, by its order and product.
type shareKey struct{ order, product pgtype.UUID }

// orderReservations counts what each open order of the point reserves, oldest order first, one order left out
// when given, and how much of each line of an order for another point is ready goods: the rest is made by
// recipe or, of a product without one, missing.
func orderReservations(ctx context.Context, q *db.Queries, pointID, except pgtype.UUID) ([]reservation,
	map[shareKey]decimal.Decimal, error) {
	all, err := q.OpenOrderLinesAt(ctx, pointID)
	if err != nil {
		return nil, nil, fmt.Errorf("stock: read the open orders: %w", err)
	}
	rows := make([]db.OpenOrderLinesAtRow, 0, len(all))
	for _, r := range all {
		if !except.Valid || r.OrderID != except {
			rows = append(rows, r)
		}
	}
	if len(rows) == 0 {
		return nil, nil, nil
	}
	// The recipes; they do not depend on the day, only prices do, which the reserve does not read.
	products := make([]pgtype.UUID, 0, len(rows))
	for _, r := range rows {
		products = append(products, r.ProductID)
	}
	making, err := catalogue.MakingAt(ctx, q, products, pointID, rows[0].OccurredOn)
	if err != nil {
		return nil, nil, err
	}
	onHand, err := q.OnHandOf(ctx, db.OnHandOfParams{PointID: pointID, Ids: products})
	if err != nil {
		return nil, nil, fmt.Errorf("stock: read what is on hand: %w", err)
	}
	free := make(map[pgtype.UUID]decimal.Decimal, len(onHand))
	for _, h := range onHand {
		if free[h.ProductID], err = parseDec(h.OnHand); err != nil {
			return nil, nil, err
		}
	}
	return shareOut(rows, making.Recipe, free)
}

// shareOut shares what is free among the lines of open orders, as orderReservations describes: the rows by
// order, the order opened earlier first. Within an order its ready goods are set aside before the ingredients
// of the rest, as completing takes them. free is used up on the way.
func shareOut(rows []db.OpenOrderLinesAtRow, recipeOf func(pgtype.UUID) ([]catalogue.MakingLine, bool),
	free map[pgtype.UUID]decimal.Decimal) ([]reservation, map[shareKey]decimal.Decimal, error) {
	var out []reservation
	shares := map[shareKey]decimal.Decimal{}
	reserve := func(r db.OpenOrderLinesAtRow, product pgtype.UUID, use string, quantity decimal.Decimal) {
		if quantity.IsPositive() {
			out = append(out, reservation{row: r, product: product, use: use, quantity: quantity})
			free[product] = free[product].Sub(quantity)
		}
	}
	for start := 0; start < len(rows); {
		end := start
		for end < len(rows) && rows[end].OrderID == rows[start].OrderID {
			end++
		}
		lines := rows[start:end]
		start = end
		rest := make([]decimal.Decimal, len(lines))
		for i, r := range lines {
			quantity, err := parseDec(r.Quantity)
			if err != nil {
				return nil, nil, err
			}
			ready := decimal.Zero
			switch {
			case r.Customer == CustomerGuest:
				if r.IsStored {
					ready = quantity
				}
			case r.Type == OrderTypeShipment:
				ready = decimal.Max(decimal.Zero, decimal.Min(quantity, free[r.ProductID].Truncate(4)))
				shares[shareKey{r.OrderID, r.ProductID}] = ready
			}
			reserve(r, r.ProductID, ReserveTakes, ready)
			rest[i] = quantity.Sub(ready)
		}
		made := map[pgtype.UUID]decimal.Decimal{}
		for i, r := range lines {
			// Without a recipe nothing is made: the rest is missing and reserves nothing (#954).
			recipe, ok := recipeOf(r.ProductID)
			if !ok || !rest[i].IsPositive() {
				continue
			}
			for _, l := range recipe {
				need := l.PerUnit.Mul(rest[i])
				// What an earlier line of the order makes goes into this one first.
				use := decimal.Min(made[l.Input], need)
				made[l.Input] = made[l.Input].Sub(use)
				reserve(r, l.Input, ReserveMakes, need.Sub(use))
			}
			made[r.ProductID] = made[r.ProductID].Add(rest[i])
		}
	}
	return out, shares, nil
}

// readyOf answers how much of each product of an open order for another point is ready goods.
func readyOf(ctx context.Context, q *db.Queries, pointID, orderID pgtype.UUID) (map[pgtype.UUID]decimal.Decimal, error) {
	_, shares, err := orderReservations(ctx, q, pointID, pgtype.UUID{})
	if err != nil {
		return nil, err
	}
	return readyIn(shares, orderID), nil
}

// readyIn picks an order's lines out of the shares.
func readyIn(shares map[shareKey]decimal.Decimal, orderID pgtype.UUID) map[pgtype.UUID]decimal.Decimal {
	out := map[pgtype.UUID]decimal.Decimal{}
	for k, ready := range shares {
		if k.order == orderID {
			out[k.product] = ready
		}
	}
	return out
}

// reservedAt answers the reserve of each product at the point: with the shipments feature (ordersReserve)
// what its open orders reserve, one order left out when given; else what its open shipments hold, one
// shipment left out when given.
func reservedAt(ctx context.Context, q *db.Queries, pointID, except pgtype.UUID) (map[pgtype.UUID]decimal.Decimal, error) {
	if ordersReserve(ctx) {
		list, _, err := orderReservations(ctx, q, pointID, except)
		if err != nil {
			return nil, err
		}
		out := map[pgtype.UUID]decimal.Decimal{}
		for _, r := range list {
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
	list, _, err := orderReservations(ctx, q, pointID, pgtype.UUID{})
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
