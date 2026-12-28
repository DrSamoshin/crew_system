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

// Completing an order to ship (#926). See docs/operations/selling/order.md#completing-an-order.

func TestAnOrderToShipIsCompletedAndGetsItsShipment(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view")
	point, soho := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_shipment = true WHERE id = $1`, mira)
	price := func(product, kind, amount string) {
		t.Helper()
		exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
			updated_at) SELECT gen_random_uuid(), p.id, $2, $3, $4::numeric, '2026-01-01', now(), now()
			FROM products p WHERE p.name = $1`, product, mira, kind, amount)
	}
	price("Croissant", "internal", "0.50")
	price("Croissant", "external", "2.60")
	supply := func(product pgtype.UUID, qty string) {
		t.Helper()
		if _, err := Put(plain, q, Move{PointID: point, ProductID: product, Type: MoveSupply, Day: day("2026-12-26")},
			dec(qty), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	supply(flour, "2300")
	supply(croissant, "10")
	needed := day("2026-12-29")
	movements := func(orderID pgtype.UUID, kind string) int {
		t.Helper()
		return countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE order_id = '`+uuidText(orderID)+
			`' AND type = '`+kind+`'`)
	}

	// For a point: 10 croissants from stock and 20 to make, 300 g of flour from stock.
	o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "30", Unit: "pcs"},
			{ProductID: flour, Quantity: "300", Unit: "g"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "cash", true, now); !errors.Is(err,
		ErrRequestPaymentMethod) {
		t.Errorf("a point's order with a payment method: %v", err)
	}
	if _, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("completed without the feature: %v", err)
	}
	later := now.Add(time.Hour)
	done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, later)
	if err != nil {
		t.Fatalf("completed: %v", err)
	}
	if done.Status != OrderCompleted || done.PaymentMethod != "" || !done.ShipmentID.Valid ||
		done.ShipmentStatus != ShipmentReady {
		t.Errorf("the completed order = %+v", done)
	}
	// Between points: what the croissants took at their batches' internal price or cost — 10 at 0.002 and the
	// 20 made at 0.50 — and the flour at its cost, 300 × 0.002.
	if done.Lines[0].Total != "10.02" || done.Lines[1].Total != "0.60" || done.Brings != "10.62" || done.Cost == "" {
		t.Errorf("the totals = %+v brings %s cost %s", done.Lines, done.Brings, done.Cost)
	}
	// 2000 g of flour went into 20 croissants and 300 g leave: none is left, nothing went short.
	if len(done.Short) != 0 {
		t.Errorf("short = %+v", done.Short)
	}
	// Read again without prices.view: no line total, no sum and no cost between points.
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	if got, err := ReadOrder(ctx, pool, reader, point, o.ID, nil, true, now); err != nil || got.Brings != "" ||
		got.Cost != "" || got.Lines[0].Total != "" || got.ShipmentStatus != ShipmentReady {
		t.Errorf("read without prices.view = %+v %v", got, err)
	}
	// With it, the cost is what the goods cost as they left: 10 croissants at 0.002, 20 at what their flour
	// cost, 2000 × 0.002, and 300 g of flour at 0.002.
	if got, err := ReadOrder(ctx, pool, s, point, o.ID, nil, true, now); err != nil || got.Cost != "4.62" ||
		got.Brings != "10.62" {
		t.Errorf("read with prices.view = %+v %v", got, err)
	}
	if list, err := Orders(ctx, pool, s, point, OrderCompleted, OrderTypeShipment, true, now); err != nil ||
		len(list) != 1 || list[0].MaterialCost != "4.62" || list[0].Brings != "10.62" {
		t.Errorf("the completed ones = %+v %v", list, err)
	}
	if movements(o.ID, MoveMade) != 1 || movements(o.ID, MoveUsed) != 1 || movements(o.ID, MoveTransferOut) != 2 ||
		movements(o.ID, MoveSale) != 0 {
		t.Errorf("the order's movements are not made, used and two transfer_out")
	}
	var left string
	if err := pool.QueryRow(plain, `SELECT COALESCE(sum(quantity), 0)::numeric(14,4)::text FROM stock_balances
		WHERE point_id = $1 AND product_id = $2`, point, croissant).Scan(&left); err != nil || left != "0.0000" {
		t.Errorf("croissants left = %s %v", left, err)
	}
	var completedOn, total string
	if err := pool.QueryRow(plain, `SELECT completed_on::text, total::text FROM orders WHERE id = $1`, o.ID).Scan(
		&completedOn, &total); err != nil || completedOn != "2026-12-27" || total != "10.62" {
		t.Errorf("the order keeps %s %s %v", completedOn, total, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM shipment_lines l JOIN shipments s ON s.id = l.shipment_id
		WHERE s.order_id = '`+uuidText(o.ID)+`' AND s.status = 'ready'`); n != 2 {
		t.Errorf("the shipment's lines = %d, want 2", n)
	}
	// The reserve is gone with it; a completed order is not completed again.
	if page, err := ProductAtPoint(ctx, pool, s, point, flour, now); err != nil || page.Reserved != "0.0000" {
		t.Errorf("flour reserved after the completion = %+v %v", page.Balance, err)
	}
	if _, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now); !errors.Is(err, ErrOrderNotOpen) {
		t.Errorf("completed twice: %v", err)
	}

	// For a guest: how it was paid is asked, the total is the lines and the delivery, the goods leave as a sale.
	g, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{Guest: &Guest{Name: "Ana", Phone: "+370600",
		Address: "Mira 1", DeliveryPrice: "1"}, NeededOn: needed, Lines: []ShipLineDraft{
		{ProductID: croissant, Quantity: "2", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, pay := range []string{"", "cheque"} {
		if _, err := CompleteOrder(ctx, pool, s, point, g.ID, nil, pay, true, now); !errors.Is(err,
			ErrRequestPaymentMethod) {
			t.Errorf("a guest's order paid %q: %v", pay, err)
		}
	}
	paid, err := CompleteOrder(ctx, pool, s, point, g.ID, nil, "card", true, now)
	if err != nil || paid.PaymentMethod != "card" || paid.Brings != "6.20" || movements(g.ID, MoveSale) != 1 ||
		movements(g.ID, MoveTransferOut) != 0 {
		t.Errorf("the guest's order = %+v %v", paid, err)
	}
	// Its two croissants took 200 g of flour that was not there: a warning, not a refusal.
	if len(paid.Short) != 1 || paid.Short[0].Name != "flour" {
		t.Errorf("short = %+v", paid.Short)
	}

	// What a line takes from stock has to be there.
	supply(croissant, "5")
	c, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "5", Unit: "pcs"}}}, now)
	if err != nil || c.Lines[0].FromStock != "5.0000" {
		t.Fatalf("an order from stock = %+v %v", c, err)
	}
	exec(`UPDATE stock_balances SET quantity = 0 WHERE product_id = $1`, croissant)
	_, err = CompleteOrder(ctx, pool, s, point, c.ID, nil, "", true, now)
	var missing *NotOnHandError
	if !errors.As(err, &missing) || len(missing.Products) != 1 || missing.Products[0].Name != "Croissant" ||
		missing.Products[0].FromStock != "5.0000" || missing.Products[0].OnHand != "0.0000" {
		t.Errorf("not on hand: %v", err)
	}
	// What an earlier line's recipe takes is not there for a later one: 600 g of flour arrive, 400 g on hand,
	// 5 croissants to make take 500 g, so the 300 g the next line takes from stock are not there.
	supply(flour, "600")
	f, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "5", Unit: "pcs", FromStock: "0"},
			{ProductID: flour, Quantity: "300", Unit: "g"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = CompleteOrder(ctx, pool, s, point, f.ID, nil, "", true, now); !errors.As(err, &missing) ||
		len(missing.Products) != 1 || missing.Products[0].Name != "flour" || missing.Products[0].OnHand != "-100.0000" {
		t.Errorf("flour eaten by an earlier line: %v", err)
	}

	// Every write of a completion is in its record: the order's payment and day, its sale and the shipment.
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'completeOrder'`); n != 2 {
		t.Errorf("audit records of completions = %d, want 2", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'completeOrder'
		AND payload::text LIKE '%"payment_method": "card"%' AND payload::text LIKE '%"completed_on": "2026-12-27"%' AND payload::text LIKE '%"shipments/%'
		AND payload::text LIKE '%"shipment_lines/%' AND payload::text LIKE '%"type": "sale"%'`); n != 1 {
		t.Errorf("the guest's completion record = %d, want 1", n)
	}
}
