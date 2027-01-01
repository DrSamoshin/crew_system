package stock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What is ordered from a point (#1365; what it has to make before, #811 and #928): for a day, the sum of what
// the open orders of a point with the order type Shipment or To stock hold for guests and for other points, for
// every product, with the orders it comes from. Calculated, never entered. It does not say how many to make, and
// orders to stock are not in it. See docs/operations/transfers/requests.md#what-is-ordered-from-a-point.

// ErrToMakePoint is returned for what is ordered from a point that neither ships nor works to stock.
var ErrToMakePoint = errors.New("stock: only a point with the order type Shipment or To stock says what is ordered from it")

// ToMakeOrder is what one open order holds of a product: its number and type, for whom — a point or a guest,
// whose name is known only of a delivery — and how much, in the base unit.
type ToMakeOrder struct {
	OrderID           pgtype.UUID
	Number            int32
	Type              string
	Customer          string
	CustomerPointID   pgtype.UUID
	CustomerPointName string
	GuestName         string
	Quantity          string
}

// ToMakeProduct is a product ordered for a day, in its base unit: how much in all, with the orders.
type ToMakeProduct struct {
	ProductID pgtype.UUID
	Name      string
	BaseUnit  string
	Quantity  string
	Orders    []ToMakeOrder
}

// ToMake is what is ordered from a point for a day.
type ToMake struct {
	Day      time.Time
	Products []ToMakeProduct
}

// ReadToMake answers what is ordered for a day — its today when nil — from a point with the order type Shipment
// or To stock, from its open orders, by product name. It needs point.sales.view at the point
// (shipView, #1367); the names of the points the orders are for come with it.
func ReadToMake(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, day *time.Time,
	now time.Time) (ToMake, error) {
	if _, err := s.Can(shipView(ctx), access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return ToMake{}, err
	}
	q := db.New(conn)
	on, err := pointToday(ctx, q, s, pointID, now)
	if err != nil {
		return ToMake{}, err
	}
	types, err := q.PointOrderTypes(ctx, []pgtype.UUID{pointID})
	if err != nil {
		return ToMake{}, fmt.Errorf("stock: read the order types: %w", err)
	}
	if len(types) == 0 || !types[0].OrdersShipment && !types[0].OrdersToStock {
		return ToMake{}, ErrToMakePoint
	}
	if day != nil {
		on = dateOf(*day)
	}
	date := pgtype.Date{Time: on, Valid: true}
	rows, err := q.ToMakeOrderLines(ctx, db.ToMakeOrderLinesParams{PointID: pointID, Day: date})
	if err != nil {
		return ToMake{}, fmt.Errorf("stock: read the open orders: %w", err)
	}
	out := ToMake{Day: on, Products: []ToMakeProduct{}}
	var totals []decimal.Decimal
	for _, r := range rows {
		quantity, err := parseDec(r.Quantity)
		if err != nil {
			return ToMake{}, err
		}
		if n := len(out.Products); n == 0 || out.Products[n-1].ProductID != r.ProductID {
			out.Products = append(out.Products, ToMakeProduct{ProductID: r.ProductID, Name: r.Name,
				BaseUnit: r.BaseUnit, Orders: []ToMakeOrder{}})
			totals = append(totals, decimal.Zero)
		}
		i := len(out.Products) - 1
		p := &out.Products[i]
		totals[i] = totals[i].Add(quantity)
		p.Quantity = totals[i].StringFixed(4)
		// A guest's order may hold a product on several lines: it is named once, with their sum.
		if n := len(p.Orders); n > 0 && p.Orders[n-1].OrderID == r.OrderID {
			before, err := parseDec(p.Orders[n-1].Quantity)
			if err != nil {
				return ToMake{}, err
			}
			p.Orders[n-1].Quantity = before.Add(quantity).StringFixed(4)
			continue
		}
		p.Orders = append(p.Orders, ToMakeOrder{OrderID: r.OrderID, Number: r.Number, Type: r.Type,
			Customer: r.Customer, CustomerPointID: r.CustomerPointID, CustomerPointName: r.CustomerPointName,
			GuestName: r.GuestName, Quantity: quantity.StringFixed(4)})
	}
	return out, nil
}
