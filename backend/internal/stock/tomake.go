package stock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What a point has to make (#811, the shipments feature; from the open orders since #928). The plan of a point
// with the order type Shipment or To stock is calculated, never entered: for a day, the sum of what is to make
// in its open orders — to ship by the day they are needed, to stock by their own day — for every product, with
// the part from stock and the orders it comes from. What is missing of a product without a recipe is shown as
// missing, to buy, not as to make. It opens no order and starts none. See
// docs/operations/transfers/requests.md#what-a-point-has-to-make.

// ErrToMakePoint is returned for the plan of a point that neither ships nor works to stock.
var ErrToMakePoint = errors.New("stock: only a point with the order type Shipment or To stock has a plan")

// ToMakeOrder is what one open order holds of a product: its number and type, for whom — a point or a guest,
// nobody for one to stock — and how much, from stock, to make and missing, in the base unit.
type ToMakeOrder struct {
	OrderID           pgtype.UUID
	Number            int32
	Type              string
	Customer          string
	CustomerPointID   pgtype.UUID
	CustomerPointName string
	GuestName         string
	Quantity          string
	FromStock         string
	ToMake            string
	Missing           string
}

// ToMakeProduct is a product of a point's plan for a day, in its base unit: what its open orders hold in all,
// the part from stock, what is to make, and what is missing of it when it has no recipe, with the orders.
type ToMakeProduct struct {
	ProductID pgtype.UUID
	Name      string
	BaseUnit  string
	Quantity  string
	FromStock string
	ToMake    string
	Missing   string
	Orders    []ToMakeOrder
}

// ToMake is a point's plan for a day.
type ToMake struct {
	Day      time.Time
	Products []ToMakeProduct
}

// ReadToMake answers what a point with the order type Shipment or To stock has to make for a day — its today
// when nil — from its open orders, by product name. It needs point.stock.view at the point; the names of the
// points the orders are for come with it.
func ReadToMake(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, day *time.Time,
	now time.Time) (ToMake, error) {
	if _, err := s.Can(access.PointStockView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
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
	ids := make([]pgtype.UUID, 0, len(rows))
	for i, r := range rows {
		if i == 0 || rows[i-1].ProductID != r.ProductID {
			ids = append(ids, r.ProductID)
		}
	}
	making, err := catalogue.MakingAt(ctx, q, ids, pointID, date)
	if err != nil {
		return ToMake{}, err
	}
	type sums struct{ quantity, fromStock, toMake, missing decimal.Decimal }
	out := ToMake{Day: on, Products: []ToMakeProduct{}}
	var totals []sums
	for _, r := range rows {
		quantity, err := parseDec(r.Quantity)
		if err != nil {
			return ToMake{}, err
		}
		// An order to stock takes nothing from stock: it makes all of it.
		fromStock := decimal.Zero
		if r.Type == OrderTypeShipment && r.FromStock != "" {
			if fromStock, err = parseDec(r.FromStock); err != nil {
				return ToMake{}, err
			}
		}
		toMake, missing := quantity.Sub(fromStock), decimal.Zero
		if _, ok := making.Recipe(r.ProductID); !ok {
			// Never made: what is not from stock has to be bought (#954).
			toMake, missing = decimal.Zero, quantity.Sub(fromStock)
		}
		if n := len(out.Products); n == 0 || out.Products[n-1].ProductID != r.ProductID {
			out.Products = append(out.Products, ToMakeProduct{ProductID: r.ProductID, Name: r.Name,
				BaseUnit: r.BaseUnit, Orders: []ToMakeOrder{}})
			totals = append(totals, sums{})
		}
		i := len(out.Products) - 1
		t := &totals[i]
		t.quantity, t.fromStock = t.quantity.Add(quantity), t.fromStock.Add(fromStock)
		t.toMake, t.missing = t.toMake.Add(toMake), t.missing.Add(missing)
		o := ToMakeOrder{OrderID: r.OrderID, Number: r.Number, Type: r.Type, Quantity: quantity.StringFixed(4),
			FromStock: fromStock.StringFixed(4), ToMake: toMake.StringFixed(4), Missing: missing.StringFixed(4)}
		if r.Type == OrderTypeShipment {
			o.Customer, o.CustomerPointID = r.Customer, r.CustomerPointID
			o.CustomerPointName, o.GuestName = r.CustomerPointName, r.GuestName
		}
		out.Products[i].Orders = append(out.Products[i].Orders, o)
	}
	for i, t := range totals {
		p := &out.Products[i]
		p.Quantity, p.FromStock = t.quantity.StringFixed(4), t.fromStock.StringFixed(4)
		p.ToMake, p.Missing = t.toMake.StringFixed(4), t.missing.StringFixed(4)
	}
	return out, nil
}
