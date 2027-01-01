package database

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The order type Shipment of #936: orders to ship with their guest, payment, income and refunds,
// requests without payment and shipments that belong to a completed order. See
// docs/operations/selling/orders.md, docs/operations/transfers/shipments.md,
// docs/operations/points/points.md and docs/operations/stock/stock-movements.md#types.

// insertWish writes a request as the new code will: no payment.
const insertWish = `INSERT INTO requests (id, point_id, customer, customer_point_id, guest_name, needed_on, status,
	created_by, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, '2026-12-28', $6, $7, now(), now())`

// insertOrderToShip writes an order of any type with the columns #936 added.
const insertOrderToShip = `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
	customer_point_id, guest_name, guest_phone, guest_address, delivery_price, needed_on, payment_method, total,
	created_by, created_at, updated_at)
	VALUES ($1, $2, $3, '2026-12-28', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, now(), now())`

// insertOrderShipment writes a shipment as the new code will: the road of an order, no customer.
const insertOrderShipment = `INSERT INTO shipments (id, point_id, order_id, status, created_by, created_at,
	updated_at) VALUES ($1, $2, $3, $4, $5, now(), now())`

func TestOrderShipmentChecks(t *testing.T) {
	p := cataloguePool(t)
	ctx := context.Background()
	if _, err := p.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_shipment, created_at,
		updated_at) VALUES ($1, $2, 'Kitchen', 'Europe/Vilnius', '2026-01-01', true, now(), now())`,
		shipmentOtherPointID, peopleOrgID); err != nil {
		t.Fatal(err)
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000000f" + n }

	// Requests: a wish, never paid; done and not accepted are gone with the contract of #945.
	req := func(want bool, what, rid, customer string, cpoint, name any, status string) {
		t.Helper()
		assertAccepted(t, p, want, what, insertWish, rid, peoplePointID, customer, cpoint, name, status,
			peopleUserID)
	}
	req(true, "a point's request", requestID, "point", shipmentOtherPointID, nil, "new")
	req(true, "a guest's request accepted", id("01"), "guest", nil, "Ana", "accepted")
	req(true, "a request declined", id("02"), "point", shipmentOtherPointID, nil, "declined")
	req(true, "a request cancelled", id("03"), "guest", nil, "Ana", "cancelled")
	req(false, "a request done", id("04"), "point", shipmentOtherPointID, nil, "done")
	req(false, "a request not accepted", id("05"), "guest", nil, "Ana", "not_accepted")
	req(false, "a point asking itself", id("06"), "point", peoplePointID, nil, "new")
	req(false, "a point's request with a guest's name", id("07"), "point", shipmentOtherPointID, "Ana", "new")
	req(false, "a guest's request naming a point", id("08"), "guest", shipmentOtherPointID, "Ana", "new")

	const rline = `INSERT INTO request_lines (id, request_id, product_id, quantity, created_at, updated_at)
		VALUES ($1, $2, $3, $4, now(), now())`
	assertAccepted(t, p, true, "a request line", rline, id("0a"), requestID, catalogueFlourID, "1000")
	assertAccepted(t, p, false, "the product asked twice", rline, id("0b"), requestID, catalogueFlourID, "5")
	assertAccepted(t, p, false, "nothing asked", rline, id("0c"), requestID, catalogueBreadID, "0")

	// Orders: to whom, the guest, the day needed, the payment and the total. A completed guest's order needs no
	// method of its own since #1367: how it was paid is in order_transactions.
	type o struct {
		kind, customer, status                 string
		cpoint, name, phone, address, delivery any
		needed, pay, total                     any
	}
	n := 0
	order := func(want bool, what, oid string, v o) {
		t.Helper()
		n++
		assertAccepted(t, p, want, what, insertOrderToShip, oid, peoplePointID, n, v.kind, v.customer, v.status,
			v.cpoint, v.name, v.phone, v.address, v.delivery, v.needed, v.pay, v.total, peopleUserID)
	}
	const shipToPoint, shipToGuest = "00000000-0000-0000-0000-000000000f10", "00000000-0000-0000-0000-000000000f11"
	order(true, "a shipment to a point", shipToPoint, o{kind: "shipment", customer: "point", status: "completed",
		cpoint: shipmentOtherPointID, needed: "2026-12-29", total: "12.50"})
	order(true, "a shipment to a guest, paid", shipToGuest, o{kind: "shipment", customer: "guest",
		status: "completed", name: "Ana", phone: "+37060000000", address: "Vilnius", delivery: "0", pay: "card",
		total: "20.00"})
	order(true, "an open shipment to a guest, unpaid", id("12"), o{kind: "shipment", customer: "guest",
		status: "open", name: "Ana", phone: "+37060000000", address: "Vilnius", delivery: "3.00"})
	order(true, "a completed guest's shipment without a method", id("13"), o{kind: "shipment", customer: "guest",
		status: "completed", name: "Ana", phone: "+37060000000", address: "Vilnius"})
	order(false, "a guest's shipment without an address", id("14"), o{kind: "shipment", customer: "guest",
		status: "open", name: "Ana", phone: "+37060000000"})
	order(false, "a shipment to a point without the point", id("15"), o{kind: "shipment", customer: "point",
		status: "open"})
	order(false, "a shipment to the point itself", id("16"), o{kind: "shipment", customer: "point",
		status: "open", cpoint: peoplePointID})
	order(false, "a shipment to a point with a guest's name", id("17"), o{kind: "shipment", customer: "point",
		status: "open", cpoint: shipmentOtherPointID, name: "Ana"})
	order(false, "a shipment to a point paid", id("18"), o{kind: "shipment", customer: "point",
		status: "completed", cpoint: shipmentOtherPointID, pay: "cash"})
	order(false, "a guest's shipment naming a point", id("19"), o{kind: "shipment", customer: "guest",
		status: "open", cpoint: shipmentOtherPointID, name: "Ana", phone: "+37060000000", address: "Vilnius"})
	order(true, "an order to stock", id("1a"), o{kind: "to_stock", customer: "point", status: "open"})
	order(false, "an order to stock with a total", id("1b"), o{kind: "to_stock", customer: "point",
		status: "open", total: "1.00"})
	order(false, "an order to stock for another point", id("1c"), o{kind: "to_stock", customer: "point",
		status: "open", cpoint: shipmentOtherPointID})
	order(false, "an order to stock with a day needed", id("1d"), o{kind: "to_stock", customer: "point",
		status: "open", needed: "2026-12-29"})
	order(false, "to stock for a guest", id("1e"), o{kind: "to_stock", customer: "guest", status: "open"})
	order(false, "takeaway for a point", id("1f"), o{kind: "takeaway", customer: "point", status: "open"})
	order(true, "takeaway for a guest", id("20"), o{kind: "takeaway", customer: "guest", status: "open"})
	order(false, "on site for a point", id("23"), o{kind: "on_site", customer: "point", status: "open"})
	order(true, "on site for a guest", id("24"), o{kind: "on_site", customer: "guest", status: "open"})
	order(true, "a guest's takeaway completed without a method", id("21"), o{kind: "takeaway", customer: "guest",
		status: "completed"})
	order(false, "an unknown payment", id("22"), o{kind: "shipment", customer: "guest", status: "completed",
		name: "Ana", phone: "+37060000000", address: "Vilnius", pay: "cheque"})

	// Order lines: a refund is a row pointing back at the original.
	const line = `INSERT INTO order_lines (id, order_id, position, product_id, quantity, unit_price, total, is_refund,
		original_line_id, returned_to_stock, refunded_on, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now())`
	const original = "00000000-0000-0000-0000-000000000f30"
	ln := func(want bool, what, lid string, pos int, refund bool, orig, returned, on any) {
		t.Helper()
		assertAccepted(t, p, want, what, line, lid, shipToGuest, pos, catalogueMilkID, "2", "1.50", "3.00", refund,
			orig, returned, on)
	}
	ln(true, "a line", original, 1, false, nil, nil, nil)
	ln(true, "a refund of it", id("31"), 2, true, original, true, "2026-12-29")
	ln(false, "a refund without its original", id("32"), 3, true, nil, true, "2026-12-29")
	ln(false, "a refund without its day", id("33"), 4, true, original, nil, nil)
	ln(false, "a line pointing back without being a refund", id("34"), 5, false, original, nil, nil)
	ln(false, "returned to stock on a line that is no refund", id("35"), 6, false, nil, true, nil)
	ln(false, "a refund of an unknown line", id("36"), 7, true, peopleOrgID, nil, "2026-12-29")

	// Shipments: one live shipment of an order, and always of an order since the contract of #945.
	ship := func(want bool, what, sid string, oid any, status string) {
		t.Helper()
		assertAccepted(t, p, want, what, insertOrderShipment, sid, peoplePointID, oid, status, peopleUserID)
	}
	ship(true, "the shipment of an order", shipmentID, shipToPoint, "ready")
	ship(false, "a second shipment of the order", id("40"), shipToPoint, "ready")
	ship(false, "a shipment of no order, since the contract of #945", id("41"), nil, "ready")
	ship(false, "a shipment of an unknown order", id("42"), peopleOrgID, "ready")
	ship(true, "a guest's delivery not accepted", id("43"), shipToGuest, "not_accepted")
	ship(true, "the guest's order shipped again", id("44"), shipToGuest, "on_the_way")
	if _, err := p.Exec(ctx, `UPDATE shipments SET status = 'cancelled' WHERE id = $1`, shipmentID); err != nil {
		t.Fatal(err)
	}
	ship(true, "the order shipped again once cancelled", id("45"), shipToPoint, "ready")
	ship(false, "an unknown status", id("46"), shipToPoint, "lost")

	const sline = `INSERT INTO shipment_lines (id, shipment_id, product_id, quantity, accepted_quantity, created_at,
		updated_at) VALUES ($1, $2, $3, $4, $5, now(), now())`
	assertAccepted(t, p, true, "a line sent", sline, id("50"), id("45"), catalogueMilkID, "2", nil)
	assertAccepted(t, p, false, "more accepted than sent", sline, id("51"), id("45"), catalogueFlourID, "2", "3")
	assertAccepted(t, p, false, "the product sent twice", sline, id("52"), id("45"), catalogueMilkID, "1", nil)
	assertAccepted(t, p, false, "nothing sent", sline, id("53"), id("45"), catalogueBreadID, "0", nil)

	// Movements of a shipment keep their types.
	const smovement = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, shipment_id,
		occurred_on, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, '2026-12-29', now())`
	for _, m := range []struct{ id, point, kind, quantity, amount string }{
		{id("54"), peoplePointID, "transfer_out", "-2", "-0.80"},
		{id("55"), shipmentOtherPointID, "transfer_in", "2", "0.80"},
		{id("56"), peoplePointID, "sale", "-2", "-0.80"},
	} {
		assertAccepted(t, p, true, m.kind, smovement, m.id, m.point, catalogueMilkID, m.kind, m.quantity, m.amount,
			id("45"))
	}
	assertAccepted(t, p, false, "an unknown shipment", smovement, id("57"), peoplePointID, catalogueMilkID,
		"transfer_out", "-1", "-0.40", peopleOrgID)

	// Movements: a refund returns goods with its order.
	const movement = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, order_id,
		occurred_on, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, '2026-12-29', now())`
	assertAccepted(t, p, true, "a refund", movement, id("60"), peoplePointID, catalogueMilkID, "refund", "2", "0.80",
		shipToGuest)
	assertAccepted(t, p, false, "an unknown type", movement, id("61"), peoplePointID, catalogueMilkID, "return",
		"2", "0.80", shipToGuest)
}

// Up then Down then Up runs on an empty database and on one with completed and open orders to stock,
// keeping every value, requests and shipments of the old schema included; a completed order to stock gets
// completed_on = occurred_on. Down fails, losing nothing, once an order to ship or a refund movement
// exists.
func TestOrderShipmentUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { orderShipmentUpAndDown(t, seeded) })
	}
}

func orderShipmentUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 25); err != nil {
		t.Fatalf("UpTo(25): %v", err)
	}
	exec := func(when, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %s: %v", when, sql, err)
		}
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000000f" + n }
	version := func() int64 {
		t.Helper()
		v, err := provider.GetDBVersion(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	const line = `INSERT INTO order_lines (id, order_id, position, product_id, quantity, made_quantity, from_stock,
		created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, now())`
	if seeded {
		exec("before the migration", accessInsertOrg, peopleOrgID)
		exec("before the migration", accessInsertUser, peopleUserID)
		exec("before the migration", `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_to_stock,
			created_at, updated_at) VALUES ($1, $3, 'Mira', 'Europe/Vilnius', '2026-01-01', true, now(), now()),
			($2, $3, 'Kitchen', 'Europe/Vilnius', '2026-01-01', false, now(), now())`,
			peoplePointID, shipmentOtherPointID, peopleOrgID)
		exec("before the migration", `INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec("before the migration", `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored,
			created_at, updated_at) VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`,
			catalogueFlourID, peopleOrgID, catalogueCategoryID)
		// A completed order to stock, one completed and cancelled later, and an open one.
		exec("before the migration", insertOrder, orderID, peoplePointID, 1, "2026-12-26", "to_stock", "point",
			"completed", peopleUserID)
		exec("before the migration", insertOrder, id("01"), peoplePointID, 2, "2026-12-27", "to_stock", "point",
			"cancelled", peopleUserID)
		exec("before the migration", `UPDATE orders SET completed_at = now() WHERE id IN ($1, $2)`, orderID,
			id("01"))
		exec("before the migration", insertOrder, id("02"), peoplePointID, 3, "2026-12-27", "to_stock", "point",
			"open", peopleUserID)
		exec("before the migration", line, orderLineID, orderID, 1, catalogueFlourID, "1000", "990", nil)
		exec("before the migration", line, id("03"), id("02"), 1, catalogueFlourID, "500", nil, "100")
		// A guest's paid request and its shipment, as 00023 made them.
		exec("before the migration", insertRequest, id("08"), peoplePointID, "guest", nil, "Ana", "card",
			"accepted", peopleUserID)
		exec("before the migration", insertShipment, id("09"), peoplePointID, id("08"), "guest", nil, "Ana", "card",
			"on_the_way", peopleUserID)
	}
	snapshot := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(concat_ws('|', o.id, o.point_id, o.number,
			o.occurred_on, o.type, o.customer, o.status, o.request_id, o.created_by, o.completed_at, o.created_at,
			o.updated_at, l.id, l.position, l.product_id, l.quantity, l.made_quantity, l.from_stock, l.created_at),
			',' ORDER BY o.id, l.id), '') FROM orders o LEFT JOIN order_lines l ON l.order_id = o.id`).
			Scan(&s); err != nil {
			t.Fatal(err)
		}
		var points string
		if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(concat_ws('|', id, name, orders_on_site,
			orders_takeaway, orders_to_stock), ',' ORDER BY id), '') FROM points`).Scan(&points); err != nil {
			t.Fatal(err)
		}
		var movements string
		if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(concat_ws('|', id, type, quantity, amount, order_id),
			',' ORDER BY id), '') FROM stock_movements`).Scan(&movements); err != nil {
			t.Fatal(err)
		}
		var transfers string
		if err := pool.QueryRow(ctx, `SELECT coalesce((SELECT string_agg(concat_ws('|', id, point_id, customer,
			customer_point_id, guest_name, payment_method, needed_on, status, created_by), ',' ORDER BY id)
			FROM requests), '') || '/' || coalesce((SELECT string_agg(concat_ws('|', id, point_id, request_id,
			customer, customer_point_id, guest_name, payment_method, status, created_by), ',' ORDER BY id)
			FROM shipments), '')`).Scan(&transfers); err != nil {
			t.Fatal(err)
		}
		return s + "/" + points + "/" + movements + "/" + transfers
	}
	before := snapshot()
	kept := func(when string) {
		t.Helper()
		if got := snapshot(); got != before {
			t.Errorf("%s: orders, lines, points, requests or shipments changed\n got %s\nwant %s", when, got,
				before)
		}
	}
	up := func(when string) {
		t.Helper()
		if _, err := provider.UpTo(ctx, 26); err != nil {
			t.Fatalf("%s: UpTo(26): %v", when, err)
		}
		var wrong int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM orders WHERE completed_on IS DISTINCT FROM
			CASE WHEN completed_at IS NOT NULL THEN occurred_on END`).Scan(&wrong); err != nil {
			t.Fatal(err)
		}
		if wrong != 0 {
			t.Errorf("%s: %d orders have a wrong completed_on", when, wrong)
		}
		var set int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM points WHERE orders_shipment) +
			(SELECT count(*) FROM order_lines WHERE is_refund OR unit_price IS NOT NULL OR total IS NOT NULL)`).
			Scan(&set); err != nil {
			t.Fatal(err)
		}
		if set != 0 {
			t.Errorf("%s: %d existing rows have new columns set", when, set)
		}
	}
	down := func(when string) {
		t.Helper()
		if _, err := provider.DownTo(ctx, 25); err != nil {
			t.Fatalf("%s: DownTo(25): %v", when, err)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE (table_name = 'orders' AND column_name IN ('completed_on', 'payment_method', 'needed_on'))
			   OR (table_name = 'points' AND column_name = 'orders_shipment')
			   OR (table_name = 'order_lines' AND column_name = 'is_refund')
			   OR (table_name = 'shipments' AND column_name = 'order_id')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%s: %d of the new columns are left", when, n)
		}
		var check string
		if err := pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conname = 'stock_movements_type_check'`).Scan(&check); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(check, "refund") || !strings.Contains(check, "sale") {
			t.Errorf("%s: the type CHECK is %s", when, check)
		}
		// The checks as 00023-00025 made them.
		var restored string
		if err := pool.QueryRow(ctx, `SELECT concat_ws('|',
			(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'orders_type_check'),
			(SELECT count(*) FROM pg_constraint WHERE conname = 'orders_check'),
			(SELECT count(*) FROM pg_constraint WHERE conname = 'orders_customer_type_check'),
			(SELECT count(*) FROM pg_constraint WHERE conname = 'requests_check3'),
			(SELECT count(*) FROM pg_indexes WHERE indexname = 'shipments_order_key'),
			(SELECT is_nullable FROM information_schema.columns
				WHERE table_name = 'shipments' AND column_name = 'customer'))`).Scan(&restored); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(restored, "shipment") || !strings.HasSuffix(restored, "|1|0|1|0|NO") {
			t.Errorf("%s: the restored checks are %s", when, restored)
		}
	}

	up("Up")
	kept("after Up")
	if seeded {
		// An order to stock reads and writes as before.
		exec("after Up", insertOrder, id("04"), peoplePointID, 9, "2026-12-27", "to_stock", "point", "open",
			peopleUserID)
		exec("after Up", line, id("05"), id("04"), 1, catalogueFlourID, "250", nil, nil)
		exec("after Up", `DELETE FROM order_lines WHERE id = $1`, id("05"))
		exec("after Up", `DELETE FROM orders WHERE id = $1`, id("04"))
	}
	down("Down")
	kept("after Down")
	up("Up again")
	kept("after Up again")
	if !seeded {
		return
	}

	// An order to ship: Down is refused and loses nothing.
	refused := func(what string) {
		t.Helper()
		after := snapshot()
		if _, err := provider.DownTo(ctx, 25); err == nil {
			t.Fatalf("Down succeeded with %s", what)
		}
		if got := snapshot(); got != after {
			t.Errorf("a refused Down with %s changed data", what)
		}
		if v := version(); v != 26 {
			t.Errorf("after a refused Down with %s the version is %d, want 26", what, v)
		}
	}
	exec("after Up again", insertOrderToShip, id("06"), peoplePointID, 10, "shipment", "point", "completed",
		shipmentOtherPointID, nil, nil, nil, nil, "2026-12-29", nil, "4.95", peopleUserID)
	exec("after Up again", insertOrderShipment, shipmentID, peoplePointID, id("06"), "ready", peopleUserID)
	refused("an order to ship and its shipment")
	exec("after the refused Down", `DELETE FROM shipments WHERE id = $1`, shipmentID)
	exec("after the refused Down", `DELETE FROM orders WHERE id = $1`, id("06"))

	// A refund movement alone: Down is refused too.
	exec("after Up again", `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, order_id,
		occurred_on, created_at) VALUES ($1, $2, $3, 'refund', 10, 0.08, $4, '2026-12-28', now())`, id("07"),
		peoplePointID, catalogueFlourID, orderID)
	refused("a refund movement")
}
