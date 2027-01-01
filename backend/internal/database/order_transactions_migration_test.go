package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The money of orders in rows of its own, #1364. See docs/operations/selling/order-transactions.md.

// Up then Down then Up succeeds on an empty database and on one with orders: Up gives each guest's order its payment
// and a refund for each day something was given back, and changes no sum of a day; Down drops the table alone.
func TestOrderTransactionsUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { orderTransactionsUpAndDown(t, seeded) })
	}
}

func orderTransactionsUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 46); err != nil {
		t.Fatalf("UpTo(46): %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	text := func(sql string) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000001f" + n }
	if seeded {
		exec(accessInsertOrg, peopleOrgID)
		exec(accessInsertUser, peopleUserID)
		exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now()),
				($3, $2, 'Soho', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID, id("99"))
		exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, created_at,
			updated_at) VALUES ($1, $2, $3, 'Bread', 'pcs', true, true, now(), now())`, catalogueBreadID, peopleOrgID,
			catalogueCategoryID)
		guest := func(n string, number int, kind, method, paid, total string, delivery, back any) {
			t.Helper()
			var name, phone, address any
			if kind == "shipment" {
				name, phone, address = "Ann", "+370 600", "Gedimino 1"
			}
			exec(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, created_by, guest_name,
				guest_phone, guest_address, delivery_price, delivery_refunded_on, payment_method, paid_on, total,
				completed_at, completed_on, created_at, updated_at) VALUES ($1, $2, $3, '2026-12-20', $4, 'guest',
				'completed', $5, $6, $7, $8, $9::numeric, $10::date, $11, $12::date, $13::numeric, now(), '2026-12-22',
				now(), now())`, id(n), peoplePointID, number, kind, peopleUserID, name, phone, address, delivery, back,
				method, paid, total)
		}
		line := func(n, order, total string) {
			t.Helper()
			exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, created_at)
				VALUES ($1, $2, 1, $3, 10, $4::numeric, now())`, id(n), id(order), catalogueBreadID, total)
		}
		refund := func(of, order, total, on string) {
			t.Helper()
			exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, is_refund,
				original_line_id, returned_to_stock, refunded_on, created_at)
				VALUES (gen_random_uuid(), $1, 1, $2, 1, $3::numeric, true, $4, false, $5::date, now())`, id(order),
				catalogueBreadID, total, id(of), on)
		}
		// Given back on two days, twice on the second.
		guest("01", 1, "on_site", "card", "2026-12-21", "33.00", nil, nil)
		line("11", "01", "33.00")
		refund("11", "01", "8.20", "2026-12-23")
		refund("11", "01", "1.00", "2026-12-24")
		refund("11", "01", "2.00", "2026-12-24")
		// A delivery given back with its price the same day, and one of which the price alone was.
		guest("02", 2, "shipment", "cash", "2026-12-20", "15.00", "5.00", "2026-12-23")
		line("12", "02", "10.00")
		refund("12", "02", "10.00", "2026-12-23")
		guest("03", 3, "shipment", "transfer", "2026-12-20", "15.00", "5.00", "2026-12-24")
		// One of zero, given back: nothing was.
		guest("04", 4, "takeaway", "cash", "2026-12-21", "0.00", nil, nil)
		line("14", "04", "0.00")
		refund("14", "04", "0.00", "2026-12-23")
		// For a point, with the refund of a shortage, and to stock: nobody paid.
		exec(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, customer_point_id, status, created_by,
			total, completed_at, completed_on, created_at, updated_at) VALUES ($1, $2, 5, '2026-12-20', 'shipment', 'point',
			$3, 'completed', $4, 20.00, now(), '2026-12-20', now(), now())`, id("05"), peoplePointID, id("99"), peopleUserID)
		line("15", "05", "20.00")
		refund("15", "05", "2.00", "2026-12-23")
		exec(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, created_by, completed_at,
			completed_on, created_at, updated_at) VALUES ($1, $2, 6, '2026-12-20', 'to_stock', 'point', 'completed', $3,
			now(), '2026-12-20', now(), now())`, id("06"), peoplePointID, peopleUserID)
	}
	// What each day brought by method, as it was read from the orders and as it is read from the rows.
	const fromOrders = `SELECT COALESCE(string_agg(day || ' ' || method || ' ' || amount, ', ' ORDER BY day, method), '')
		FROM (SELECT day::text, method, sum(amount)::text AS amount FROM (
			SELECT paid_on AS day, payment_method AS method, total AS amount FROM orders WHERE paid_on IS NOT NULL
			UNION ALL SELECT l.refunded_on, o.payment_method, -l.total FROM order_lines l JOIN orders o ON o.id = l.order_id
				WHERE l.is_refund AND o.customer = 'guest' AND l.total <> 0
			UNION ALL SELECT delivery_refunded_on, payment_method, -delivery_price FROM orders
				WHERE delivery_refunded_on IS NOT NULL) a GROUP BY day, method) b`
	const fromRows = `SELECT COALESCE(string_agg(day || ' ' || method || ' ' || amount, ', ' ORDER BY day, method), '')
		FROM (SELECT occurred_on::text AS day, method, sum(amount)::text AS amount FROM order_transactions
			GROUP BY occurred_on, method) b`
	const rows = `SELECT COALESCE(string_agg(right(order_id::text, 2) || ' ' || type || ' ' || amount || ' ' || method || ' ' ||
		occurred_on, ', ' ORDER BY order_id, type, occurred_on), '') FROM order_transactions`
	const orders = `SELECT COALESCE(string_agg(o::text, ',' ORDER BY id), '') FROM orders o`
	before, kept := text(fromOrders), text(orders)
	want := ""
	if seeded {
		want = "01 payment 33.00 card 2026-12-21, 01 refund -8.20 card 2026-12-23, 01 refund -3.00 card 2026-12-24, " +
			"02 payment 15.00 cash 2026-12-20, 02 refund -15.00 cash 2026-12-23, " +
			"03 payment 15.00 transfer 2026-12-20, 03 refund -5.00 transfer 2026-12-24, 04 payment 0.00 cash 2026-12-21"
	}
	up := func(step string) {
		t.Helper()
		if _, err := provider.UpTo(ctx, 47); err != nil {
			t.Fatalf("%s: UpTo(47): %v", step, err)
		}
		if got := text(rows); got != want {
			t.Errorf("%s: the rows =\n%s, want\n%s", step, got, want)
		}
		if got := text(fromRows); got != before {
			t.Errorf("%s: the days =\n%s, want\n%s", step, got, before)
		}
		if got := text(orders); got != kept {
			t.Errorf("%s: the orders changed", step)
		}
	}
	up("Up")
	if seeded {
		// What a row has to be, and one payment of an order.
		const insert = `INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4::numeric, $5, '2026-12-25', now())`
		for _, c := range []struct {
			ok                         bool
			what, kind, amount, method string
		}{
			{true, "a refund", "refund", "-1", "cash"},
			{false, "a second payment", "payment", "1", "cash"},
			{false, "a refund of nothing", "refund", "0", "cash"},
			{false, "a refund above zero", "refund", "1", "cash"},
			{false, "an unknown method", "refund", "-1", "cheque"},
			{false, "an unknown type", "tip", "-1", "cash"},
		} {
			assertAccepted(t, pool, c.ok, c.what, insert, id("01"), peoplePointID, c.kind, c.amount, c.method)
		}
		assertAccepted(t, pool, false, "a payment below zero", insert, id("05"), peoplePointID, "payment", "-1", "cash")
	}
	if _, err := provider.DownTo(ctx, 46); err != nil {
		t.Fatalf("DownTo(46): %v", err)
	}
	if got := text(`SELECT (to_regclass('order_transactions') IS NULL)::text`); got != "true" {
		t.Errorf("after Down the table is still there")
	}
	if got := text(orders); got != kept {
		t.Errorf("after Down the orders changed")
	}
	up("Up again")
}
