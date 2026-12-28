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

// What a point has to make and the shipments offered after an order (#811). See
// docs/operations/transfers/requests.md#what-a-point-has-to-make.

func TestWhatAPointHasToMakeAndTheShipmentsOffered(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	workshop, shop := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	for _, c := range []struct {
		product  pgtype.UUID
		quantity string
	}{{flour, "10000"}, {croissant, "10"}} {
		if _, err := Put(ctx, q, Move{PointID: workshop, ProductID: c.product, Type: MoveSupply, Day: day("2026-12-26")},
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
			if r, err = AcceptRequest(ctx, pool, s, workshop, r.ID, now.Add(at)); err != nil {
				t.Fatal(err)
			}
		}
		return r
	}
	first := ask(today, true, time.Minute, RequestLineDraft{ProductID: croissant, Quantity: "30", Unit: "pcs"})
	second := ask(today, true, 2*time.Minute, RequestLineDraft{ProductID: croissant, Quantity: "40", Unit: "pcs"},
		RequestLineDraft{ProductID: flour, Quantity: "0.5", Unit: "kg"})
	later := ask(tomorrow, true, 3*time.Minute, RequestLineDraft{ProductID: croissant, Quantity: "5", Unit: "pcs"})
	ask(today, false, 0, RequestLineDraft{ProductID: croissant, Quantity: "100", Unit: "pcs"}) // new: not in the plan
	// A guest's paid request, accepted, needed yesterday.
	var guest pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO requests (id, point_id, customer, guest_name, guest_phone, guest_address,
			delivery_price, payment_method, needed_on, status, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'guest', 'Anna', '+100', 'Main st 1', 5.00, 'card', '2026-12-26', 'accepted',
			'00000000-0000-0000-0000-0000000000fa', now(), $2) RETURNING id`, workshop, now.Add(4*time.Minute)).Scan(&guest); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO request_lines (id, request_id, product_id, quantity, unit_price, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 2, 3.50, now(), now())`, guest, croissant); err != nil {
		t.Fatal(err)
	}
	// Four croissants already reserved by a shipment nobody asked for.
	if _, err := CreateShipment(ctx, pool, s, workshop, ShipmentDraft{ToPointID: shop,
		Lines: []ShipmentLineDraft{{ProductID: croissant, Quantity: "4", Unit: "pcs"}}}, now); err != nil {
		t.Fatal(err)
	}

	// Today: seventy croissants asked and six available — make sixty-four; flour is asked but has no recipe.
	plan, err := ReadToMake(ctx, pool, reader, workshop, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Day.Format(time.DateOnly) != "2026-12-27" || len(plan.Products) != 2 {
		t.Fatalf("the plan = %+v", plan)
	}
	c, f := plan.Products[0], plan.Products[1]
	if c.ProductID != croissant || c.Asked != "70.0000" || c.Available != "6.0000" || c.ToMake != "64.0000" ||
		c.Missing || len(c.Requests) != 2 || c.Requests[0].RequestID != first.ID || c.Requests[0].Quantity != "30.0000" ||
		c.Requests[0].CustomerPointName != "Soho" || c.Requests[1].RequestID != second.ID {
		t.Errorf("croissants = %+v", c)
	}
	if f.ProductID != flour || f.Asked != "500.0000" || f.Available != "10000.0000" || f.ToMake != "0.0000" || !f.Missing {
		t.Errorf("flour = %+v", f)
	}
	// Another day has its own plan.
	next, err := ReadToMake(ctx, pool, reader, workshop, &tomorrow, now)
	if err != nil || len(next.Products) != 1 || next.Products[0].Asked != "5.0000" ||
		next.Products[0].Requests[0].RequestID != later.ID {
		t.Errorf("tomorrow's plan = %+v %v", next, err)
	}
	if _, err := ReadToMake(ctx, pool, subject(t, pool, nobody), workshop, nil, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("read without a stock right: %v", err)
	}
	if _, err := ReadToMake(ctx, pool, reader, shop, nil, now); !errors.Is(err, ErrOrderNotToStock) {
		t.Errorf("read at a point that does not work to stock: %v", err)
	}

	// Sixty made: seventy on hand, four reserved. The guest's request was needed earliest, then the two of today
	// in the order they were accepted; tomorrow's is not offered.
	o, err := OpenCompletedOrder(ctx, pool, s, workshop, []OrderLineDraft{{ProductID: croissant, Quantity: "64", Unit: "pcs"}},
		[]OrderLineDraft{{ProductID: croissant, Quantity: "60", Unit: "pcs"}}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	offered, err := OfferShipments(ctx, pool, s, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(offered) != 3 {
		t.Fatalf("offered = %+v", offered)
	}
	g, one, two := offered[0], offered[1], offered[2]
	if g.RequestID != guest || g.Customer != "guest" || g.GuestName != "Anna" || g.GuestPhone != "+100" ||
		g.GuestAddress != "Main st 1" || g.DeliveryPrice != "5.00" || g.PaymentMethod != "card" ||
		len(g.Lines) != 1 || g.Lines[0].Quantity != "2.0000" || g.Lines[0].UnitPrice != "3.50" {
		t.Errorf("the guest's delivery = %+v", g)
	}
	if one.RequestID != first.ID || one.Customer != "point" || one.CustomerPointName != "Soho" || one.GuestName != "" ||
		len(one.Lines) != 1 || one.Lines[0].Quantity != "30.0000" || one.Lines[0].UnitPrice != "" {
		t.Errorf("the first request's shipment = %+v", one)
	}
	// Short: thirty-four croissants are left of forty; the flour the order did not make is filled too.
	if two.RequestID != second.ID || len(two.Lines) != 2 || two.Lines[0].ProductID != croissant ||
		two.Lines[0].Asked != "40.0000" || two.Lines[0].Quantity != "34.0000" || two.Lines[1].ProductID != flour ||
		two.Lines[1].Quantity != "500.0000" {
		t.Errorf("the second request's shipment = %+v", two)
	}
	if _, err := OfferShipments(ctx, pool, reader, o); err == nil {
		t.Error("offered with stock.view")
	}

	// Making one reserves the goods: it is no longer in the plan nor offered again.
	if _, err := CreateShipment(ctx, pool, s, workshop, ShipmentDraft{RequestID: first.ID}, now); err != nil {
		t.Fatal(err)
	}
	plan, err = ReadToMake(ctx, pool, reader, workshop, nil, now)
	if err != nil || len(plan.Products[0].Requests) != 1 || plan.Products[0].Available != "36.0000" ||
		plan.Products[0].ToMake != "4.0000" {
		t.Errorf("the plan after a shipment = %+v %v", plan, err)
	}
	offered, err = OfferShipments(ctx, pool, s, o)
	if err != nil || len(offered) != 2 || offered[1].RequestID != second.ID || offered[1].Lines[0].Quantity != "34.0000" {
		t.Errorf("offered after a shipment = %+v %v", offered, err)
	}
}
