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

// Orders for other points in Sales (#1367): sales.view reads them, sales.edit does everything with them, stock alone
// neither; orders to stock stay with stock. See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue and
// docs/web/sales.md.

func TestAnOrderForAPointIsSales(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithOrderReserve(plain))
	q := db.New(pool)
	toStock(t, pool)
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ola", "point.stock.edit", "point.stock.view")
	point, other := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(plain, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("5000"), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	draft := func(kg string, complete bool) ShipOrderDraft {
		return ShipOrderDraft{CustomerPointID: other, NeededOn: day("2026-12-29"), Complete: complete,
			Lines: []ShipLineDraft{{ProductID: flour, Quantity: kg, Unit: "kg"}}}
	}

	// What it is written from: the other points, and what is kept in stock with how much is available.
	from, err := ReadForPoint(ctx, pool, seller, point, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range from.Points {
		if p.ID == point {
			t.Errorf("the point itself is offered: %+v", from.Points)
		}
	}
	have := func(f ForPoint, id pgtype.UUID) string {
		for _, p := range f.Products {
			if p.ID == id {
				return p.Available
			}
		}
		return "absent"
	}
	if len(from.Points) == 0 || have(from, flour) != "5000.0000" || have(from, croissant) != "0.0000" {
		t.Errorf("what an order for a point is written from = %+v", from)
	}
	for name, who := range map[string]*access.Subject{"sales.view": reader, "stock.edit": keeper} {
		if _, err := ReadForPoint(ctx, pool, who, point, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("read with %s: %v", name, err)
		}
		if _, err := OpenShipmentOrder(ctx, pool, who, point, draft("1", false), now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("opened with %s: %v", name, err)
		}
	}

	o, err := OpenShipmentOrder(ctx, pool, seller, point, draft("2", false), now)
	if err != nil {
		t.Fatal(err)
	}
	if o.CreatedAt == nil || !o.CreatedAt.Equal(now) {
		t.Errorf("opened at = %v", o.CreatedAt)
	}
	// What it reserves is no longer available.
	if from, err = ReadForPoint(ctx, pool, seller, point, now); err != nil || have(from, flour) != "3000.0000" {
		t.Errorf("available once it is open = %+v %v", from, err)
	}
	if got, err := ReadOrder(ctx, pool, reader, point, o.ID, nil, true, now); err != nil || got.ID != o.ID {
		t.Errorf("read with sales.view = %+v %v", got, err)
	}
	if list, err := PointOrdersInProgress(ctx, pool, reader, point, now); err != nil || len(list) != 1 || list[0].ID != o.ID ||
		list[0].CustomerPointName != "Soho" {
		t.Errorf("in progress = %+v %v", list, err)
	}
	if got, err := ReadToMake(ctx, pool, reader, point, ptr(day("2026-12-29")), now); err != nil || len(got.Products) != 1 {
		t.Errorf("ordered = %+v %v", got, err)
	}

	// Stock alone neither sees nor touches it.
	change := OrderChangeDraft{Type: OrderTypeShipment, Ship: draft("1", false)}
	for name, try := range map[string]func(s *access.Subject) error{
		"read": func(s *access.Subject) error {
			_, err := ReadOrder(ctx, pool, s, point, o.ID, nil, true, now)
			return err
		},
		"list": func(s *access.Subject) error {
			_, err := Orders(ctx, pool, s, point, "", OrderTypeShipment, true, now)
			return err
		},
		"cards":   func(s *access.Subject) error { _, err := PointOrdersInProgress(ctx, pool, s, point, now); return err },
		"ordered": func(s *access.Subject) error { _, err := ReadToMake(ctx, pool, s, point, nil, now); return err },
		"change": func(s *access.Subject) error {
			_, err := ChangeOrder(ctx, pool, s, point, o.ID, change, now)
			return err
		},
		"change as to stock": func(s *access.Subject) error {
			_, err := ChangeOrder(ctx, pool, s, point, o.ID, OrderChangeDraft{Type: OrderTypeToStock, Ship: change.Ship}, now)
			return err
		},
		"complete": func(s *access.Subject) error {
			_, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now)
			return err
		},
		"cancel": func(s *access.Subject) error { _, err := CancelOrder(ctx, pool, s, point, o.ID, true, now); return err },
	} {
		if err := try(keeper); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s with stock.edit: %v", name, err)
		}
	}
	if list, err := Orders(ctx, pool, keeper, point, "", "", true, now); err != nil || len(list) != 0 {
		t.Errorf("the orders of Stock = %+v %v", list, err)
	}
	// Nor does sales reach an order to stock.
	made, err := OpenOrder(ctx, pool, keeper, point, []OrderLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}},
		nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadOrder(ctx, pool, seller, point, made.ID, nil, true, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an order to stock read with sales.edit: %v", err)
	}
	if _, err := Orders(ctx, pool, seller, point, "", "", true, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("orders to stock listed with sales.edit: %v", err)
	}
	if _, err := CancelOrder(ctx, pool, seller, point, made.ID, true, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an order to stock cancelled with sales.edit: %v", err)
	}
	if list, err := Orders(ctx, pool, keeper, point, "", "", true, now); err != nil || len(list) != 1 || list[0].ID != made.ID {
		t.Errorf("the orders of Stock = %+v %v", list, err)
	}

	// Sales.edit changes and completes it; the day it was completed shows it, in none of its figures.
	if got, err := ChangeOrder(ctx, pool, seller, point, o.ID, change, now); err != nil || got.Lines[0].Planned != "1000.0000" {
		t.Errorf("changed = %+v %v", got, err)
	}
	done, err := CompleteOrder(ctx, pool, seller, point, o.ID, nil, "", true, now)
	if err != nil || len(done.Shipped) != 1 || done.Shipped[0].Sent != "1000.0000" || done.Shipped[0].Came != "" {
		t.Fatalf("completed = %+v %v", done, err)
	}
	// Another cancelled while it was open stands on the day it was cancelled.
	dropped, err := OpenShipmentOrder(ctx, pool, seller, point, draft("1", false), now)
	if err != nil {
		t.Fatal(err)
	}
	later := now.Add(time.Minute)
	if got, err := CancelOrder(ctx, pool, seller, point, dropped.ID, true, later); err != nil ||
		got.CancelledAt == nil || !got.CancelledAt.Equal(later) {
		t.Errorf("cancelled = %+v %v", got, err)
	}
	read := func(f SaleDayFilter) SaleDay {
		t.Helper()
		got, err := ReadSaleDay(ctx, pool, reader, point, f, later)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// Its shipment has not ended: it stands in Shipments and not here yet (#1368).
	if got := read(SaleDayFilter{}); len(got.PointOrders) != 1 || got.PointOrders[0].ID != dropped.ID {
		t.Errorf("the day while the shipment is ready = %+v", got.PointOrders)
	}
	if _, err := ReceiveShipment(ctx, pool, keeper, other, done.ShipmentID,
		[]ShipmentLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}, later); err != nil {
		t.Fatal(err)
	}
	if got := read(SaleDayFilter{}); len(got.PointOrders) != 2 || got.PointOrders[0].ID != dropped.ID ||
		got.PointOrders[0].Status != OrderCancelled || got.PointOrders[1].ID != o.ID || got.Count != 0 || got.Sum != "0.00" ||
		got.PointOrders[1].Brings != "" || got.PointOrders[1].Cost != "" {
		t.Errorf("the day = %+v", got)
	}
	if got := read(SaleDayFilter{Type: SaleTypePoint, Number: &o.Number}); len(got.PointOrders) != 1 || len(got.Orders) != 0 {
		t.Errorf("the day of one for a point = %+v", got)
	}
	for name, f := range map[string]SaleDayFilter{"by card": {Payment: PaymentCard}, "takeaway": {Type: OrderTypeTakeaway},
		"another day": {Day: ptr(day("2026-12-26"))}} {
		if got := read(f); len(got.PointOrders) != 0 {
			t.Errorf("%s = %+v", name, got.PointOrders)
		}
	}
}

// Open and complete is one act (#1367): refused, nothing is written; done, it is recorded once, created as it stands.
func TestAnOrderForAPointOpenedAndCompleted(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithOrderReserve(plain))
	toStock(t, pool)
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	point := uuid(t, mira)
	flour := productID(t, pool, "flour")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	d := ShipOrderDraft{CustomerPointID: uuid(t, soho), NeededOn: day("2026-12-27"), Complete: true,
		Lines: []ShipLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}}
	// A count later than the point's today refuses completing, and no order is left behind.
	if _, err := pool.Exec(plain, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-28', $3, $3, now(), now(), now())
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 0, now(), now(), now() FROM i`, point, flour, keeper); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenShipmentOrder(ctx, pool, seller, point, d, now); !errors.Is(err, ErrBeforeCount) {
		t.Errorf("completed before the count: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM orders`); n != 0 {
		t.Errorf("%d orders left behind", n)
	}
	if _, err := pool.Exec(plain, `UPDATE inventories SET counted_on = '2026-12-26'`); err != nil {
		t.Fatal(err)
	}
	// Flour has no recipe and there is none: it is missing, and the order is completed all the same (#1387).
	o, err := OpenShipmentOrder(ctx, pool, seller, point, d, now)
	if err != nil || o.Status != OrderCompleted || o.ShipmentStatus != ShipmentReady {
		t.Fatalf("opened and completed = %+v %v", o, err)
	}
	if got := stockOf(t, pool, point, flour); got != "0.000000×-1000.0000" {
		t.Errorf("flour = %s", got)
	}
	var after string
	if err := pool.QueryRow(plain, `SELECT (payload->'after'->('orders/' || $1::uuid::text)->>'status') || ':' ||
		(payload->'after'->('orders/' || $1::uuid::text)->>'type') || ':' ||
		(NOT COALESCE(payload->'before' ? ('orders/' || $1::uuid::text), false))::text
		FROM audit_records WHERE target_id = $1::uuid`, o.ID).Scan(&after); err != nil || after != "completed:shipment:true" {
		t.Errorf("recorded = %q %v", after, err)
	}
}

// On the point's clock, not UTC and not the day it was opened: one cancelled and one completed days later. What came is
// said beside what was sent, and a shipment cancelled leaves the order to be refunded with sales.edit.
func TestTheDayAndTheShipmentOfAnOrderForAPoint(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithOrderReserve(plain))
	toStock(t, pool)
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Ona", "point.stock.edit")
	point, other := uuid(t, mira), uuid(t, soho)
	flour := productID(t, pool, "flour")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true, timezone = 'Pacific/Kiritimati' WHERE id = $1`,
		point); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(plain, db.New(pool), Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("5000"), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	open := func() Order {
		t.Helper()
		o, err := OpenShipmentOrder(ctx, pool, seller, point, ShipOrderDraft{CustomerPointID: other,
			NeededOn: day("2026-12-30"), Lines: []ShipLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	dropped, sent, returned := open(), open(), open()
	// 11:00 UTC on the 29th is 01:00 on the 30th at UTC+14.
	later := time.Date(2026, 12, 29, 11, 0, 0, 0, time.UTC)
	if _, err := CancelOrder(ctx, pool, seller, point, dropped.ID, true, later); err != nil {
		t.Fatal(err)
	}
	done, err := CompleteOrder(ctx, pool, seller, point, sent.ID, nil, "", true, later)
	if err != nil {
		t.Fatal(err)
	}
	back, err := CompleteOrder(ctx, pool, seller, point, returned.ID, nil, "", true, later)
	if err != nil {
		t.Fatal(err)
	}
	days := func(when string, want map[string]int) {
		t.Helper()
		for on, n := range want {
			if got, err := ReadSaleDay(ctx, pool, seller, point, SaleDayFilter{Day: ptr(day(on))}, later); err != nil ||
				len(got.PointOrders) != n {
				t.Errorf("%s, on %s = %+v %v, want %d", when, on, got.PointOrders, err, n)
			}
		}
	}
	// Those completed wait in Shipments until their shipments end (#1368).
	days("while ready", map[string]int{"2026-12-28": 0, "2026-12-29": 0, "2026-12-30": 1})

	// Their shipments end a day later, which does not move the orders.
	ended := later.Add(24 * time.Hour)
	if _, err := ReceiveShipment(ctx, pool, keeper, other, done.ShipmentID,
		[]ShipmentLineDraft{{ProductID: flour, Quantity: "0.8", Unit: "kg"}}, ended); err != nil {
		t.Fatal(err)
	}
	got, err := ReadOrder(ctx, pool, seller, point, done.ID, nil, true, later)
	if err != nil || len(got.Shipped) != 1 || got.Shipped[0].Sent != "1000.0000" || got.Shipped[0].Came != "800.0000" ||
		got.Refunded != RefundedPartly || len(got.Refunds) != 1 {
		t.Errorf("received = %+v %v", got, err)
	}

	if _, err := CancelShipment(ctx, pool, seller, point, back.ShipmentID, ended); err != nil {
		t.Fatal(err)
	}
	if got, err := RefundOrder(ctx, pool, seller, point, back.ID, RefundDraft{Reason: "Spoiled",
		Lines: []RefundLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}}, later); err != nil ||
		got.Refunded != RefundedWhole || len(got.Refunds) != 1 || got.Refunds[0].Reason != "Spoiled" {
		t.Errorf("refunded with sales.edit = %+v %v", got, err)
	}
	// Ended, both stand on the day they were completed, beside the one cancelled while it was open.
	days("once ended", map[string]int{"2026-12-28": 0, "2026-12-29": 0, "2026-12-30": 3, "2026-12-31": 0})
	// Who made it is in the audit log, written with the refund.
	if got, err := ReadOrder(ctx, pool, seller, point, back.ID, nil, true, later); err != nil ||
		got.Refunds[0].RefundedByName != "Tomas" {
		t.Errorf("who refunded = %+v %v", got.Refunds, err)
	}
}

// Sales shows no balances (#1367): an ingredient short is named, and what is on hand of it is not said without Stock.
func TestAnOrderForAPointShowsNoBalances(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithOrderReserve(plain))
	toStock(t, pool)
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	both := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view", "point.stock.view")
	point := uuid(t, mira)
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	o, err := OpenShipmentOrder(ctx, pool, seller, point, ShipOrderDraft{CustomerPointID: uuid(t, soho),
		NeededOn: day("2026-12-29"), Lines: []ShipLineDraft{{ProductID: productID(t, pool, "Croissant"), Quantity: "30",
			Unit: "pcs"}}}, now)
	if err != nil || len(o.Ingredients) != 1 || !o.Ingredients[0].Short || o.Ingredients[0].OnHand != "" ||
		o.Ingredients[0].Stays != "" {
		t.Errorf("the ingredients with sales.edit = %+v %v", o.Ingredients, err)
	}
	if got, err := ReadOrder(ctx, pool, both, point, o.ID, nil, true, now); err != nil || len(got.Ingredients) != 1 ||
		got.Ingredients[0].OnHand == "" {
		t.Errorf("the ingredients with stock.view too = %+v %v", got.Ingredients, err)
	}
}

func ptr[T any](v T) *T { return &v }
