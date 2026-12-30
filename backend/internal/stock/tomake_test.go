package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What a point has to make, from its open orders (#928). See
// docs/operations/transfers/requests.md#what-a-point-has-to-make.

func TestWhatAPointHasToMake(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	workshop, shop := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, workshop); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		product  pgtype.UUID
		quantity string
	}{{flour, "10000"}, {croissant, "10"}} {
		if _, err := Put(plain, q, Move{PointID: workshop, ProductID: c.product, Type: MoveSupply, Day: day("2026-12-26")},
			dec(c.quantity), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	today, tomorrow := day("2026-12-27"), day("2026-12-28")
	ask := func(on time.Time, accept bool, at time.Duration, lines ...RequestLineDraft) Request {
		t.Helper()
		r, err := CreateRequest(ctx, pool, s, shop, workshop, RequestDraft{NeededOn: on, Lines: lines}, now)
		if err != nil {
			t.Fatal(err)
		}
		if accept {
			if r, err = AcceptRequest(ctx, pool, s, workshop, r.ID, "", now.Add(at)); err != nil {
				t.Fatal(err)
			}
		}
		return r
	}
	// Accepted, each request opens its order: 10 croissants from stock and 20 to make, then 40 to make and
	// 500 g of flour from stock.
	first := ask(today, true, time.Minute, RequestLineDraft{ProductID: croissant, Quantity: "30", Unit: "pcs"})
	second := ask(today, true, 2*time.Minute, RequestLineDraft{ProductID: croissant, Quantity: "40", Unit: "pcs"},
		RequestLineDraft{ProductID: flour, Quantity: "0.5", Unit: "kg"})
	later := ask(tomorrow, true, 3*time.Minute, RequestLineDraft{ProductID: croissant, Quantity: "5", Unit: "pcs"})
	ask(today, false, 0, RequestLineDraft{ProductID: croissant, Quantity: "100", Unit: "pcs"}) // new: no order
	// 15 croissants to stock today; 12 kg of flour for Soho. What is made reserves its flour by recipe, 100 g a
	// croissant, tomorrow's five included: of 10 kg, 8.5 kg are reserved by now, 1.5 kg are from stock and 10.5 kg
	// missing.
	stocked, err := OpenOrder(ctx, pool, s, workshop, []OrderLineDraft{{ProductID: croissant, Quantity: "15", Unit: "pcs"}},
		nil, now.Add(4*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	short, err := OpenShipmentOrder(ctx, pool, s, workshop, ShipOrderDraft{CustomerPointID: shop, NeededOn: today,
		Lines: []ShipLineDraft{{ProductID: flour, Quantity: "12", Unit: "kg"}}}, now.Add(5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	orders := countRows(t, pool, `SELECT count(*) FROM orders`)

	plan, err := ReadToMake(ctx, pool, reader, workshop, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Day.Format(time.DateOnly) != "2026-12-27" || len(plan.Products) != 2 {
		t.Fatalf("the plan = %+v", plan)
	}
	c, f := plan.Products[0], plan.Products[1]
	if c.ProductID != croissant || c.Quantity != "85.0000" || c.FromStock != "10.0000" || c.ToMake != "75.0000" ||
		c.Missing != "0.0000" || len(c.Orders) != 3 || c.Orders[0].OrderID != first.OrderID ||
		c.Orders[0].Quantity != "30.0000" || c.Orders[0].ToMake != "20.0000" || c.Orders[0].CustomerPointName != "Soho" ||
		c.Orders[0].Type != OrderTypeShipment || c.Orders[1].OrderID != second.OrderID ||
		c.Orders[1].ToMake != "40.0000" || c.Orders[2].OrderID != stocked.ID || c.Orders[2].Type != OrderTypeToStock ||
		c.Orders[2].Customer != "" || c.Orders[2].FromStock != "0.0000" || c.Orders[2].ToMake != "15.0000" {
		t.Errorf("croissants = %+v", c)
	}
	// Flour has no recipe: what is not from stock is missing, to buy, never to make.
	if f.ProductID != flour || f.Quantity != "12500.0000" || f.FromStock != "2000.0000" || f.ToMake != "0.0000" ||
		f.Missing != "10500.0000" || len(f.Orders) != 2 || f.Orders[1].OrderID != short.ID || f.Orders[1].Missing != "10500.0000" {
		t.Errorf("flour = %+v", f)
	}
	// It opens no order.
	if n := countRows(t, pool, `SELECT count(*) FROM orders`); n != orders {
		t.Errorf("%d orders after reading the plan, %d before", n, orders)
	}
	// Another day has its own plan.
	next, err := ReadToMake(ctx, pool, reader, workshop, &tomorrow, now)
	if err != nil || len(next.Products) != 1 || next.Products[0].ToMake != "5.0000" ||
		next.Products[0].Orders[0].OrderID != later.OrderID {
		t.Errorf("tomorrow's plan = %+v %v", next, err)
	}
	if _, err := ReadToMake(ctx, pool, subject(t, pool, nobody), workshop, nil, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("read without a stock right: %v", err)
	}
	if _, err := ReadToMake(ctx, pool, reader, shop, nil, now); !errors.Is(err, ErrToMakePoint) {
		t.Errorf("read at a point that neither ships nor works to stock: %v", err)
	}
	// A point that only ships has a plan too, and so does one that only works to stock.
	for _, sql := range []string{
		`UPDATE points SET orders_shipment = true WHERE id = $1`,
		`UPDATE points SET orders_shipment = false, orders_to_stock = true WHERE id = $1`,
	} {
		if _, err := pool.Exec(plain, sql, shop); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadToMake(ctx, pool, reader, shop, nil, now); err != nil || len(got.Products) != 0 {
			t.Errorf("the plan of Soho after %s = %+v %v", sql, got, err)
		}
	}

	// Completed, an order is no longer in the plan.
	if _, err := CompleteOrder(ctx, pool, s, workshop, stocked.ID,
		[]OrderLineDraft{{ProductID: croissant, Quantity: "15", Unit: "pcs"}}, "", true, now); err != nil {
		t.Fatal(err)
	}
	plan, err = ReadToMake(ctx, pool, reader, workshop, nil, now)
	if err != nil || len(plan.Products[0].Orders) != 2 || plan.Products[0].ToMake != "60.0000" {
		t.Errorf("the plan after a completion = %+v %v", plan, err)
	}
}
