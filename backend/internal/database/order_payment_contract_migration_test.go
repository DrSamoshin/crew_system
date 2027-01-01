package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The payment of an order and its part from stock leave their old columns, #1370. See
// docs/operations/selling/orders.md and docs/operations/selling/order-transactions.md.

// Up then Down then Up succeeds on an empty database and on one with orders. Up gives the guests' orders that have no
// row yet their payment and refunds, leaves the rows there are and the sums of every day, and drops the three columns;
// those of a request stay. Down adds them again with their checks, and fills the method and the day from the payments.
func TestOrderPaymentContractUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { orderPaymentContractUpAndDown(t, seeded) })
	}
}

func orderPaymentContractUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 48); err != nil {
		t.Fatalf("UpTo(48): %v", err)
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
	id := func(n string) string { return "00000000-0000-0000-0000-000000003f" + n }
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
		guest := func(n string, number int, kind string, method, paid any, total string, delivery, back any) {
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
		line := func(n, order, total string, fromStock any) {
			t.Helper()
			exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, from_stock, total, created_at)
				VALUES ($1, $2, 1, $3, 10, $4::numeric, $5::numeric, now())`, id(n), id(order), catalogueBreadID, fromStock,
				total)
		}
		refund := func(of, order, total, on string) {
			t.Helper()
			exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, is_refund,
				original_line_id, returned_to_stock, refunded_on, created_at)
				VALUES (gen_random_uuid(), $1, 1, $2, 1, $3::numeric, true, $4, false, $5::date, now())`, id(order),
				catalogueBreadID, total, id(of), on)
		}
		transaction := func(order, kind, amount, method, on string) {
			t.Helper()
			exec(`INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_at)
				VALUES (gen_random_uuid(), $1, $2, $3, $4::numeric, $5, $6::date, now())`, id(order), peoplePointID, kind,
				amount, method, on)
		}
		// It has its rows, and was given back in another way than it was paid.
		guest("01", 1, "on_site", "card", "2026-12-21", "33.00", nil, nil)
		line("11", "01", "33.00", "4")
		refund("11", "01", "8.20", "2026-12-23")
		transaction("01", "payment", "33.00", "card", "2026-12-21")
		transaction("01", "refund", "-8.20", "cash", "2026-12-23")
		// Written by the version before the table after it was filled: a delivery given back on two days, its price on
		// the second, and one of zero.
		guest("02", 2, "shipment", "cash", "2026-12-20", "15.00", "5.00", "2026-12-24")
		line("12", "02", "10.00", "10")
		refund("12", "02", "1.00", "2026-12-23")
		refund("12", "02", "2.00", "2026-12-24")
		guest("03", 3, "takeaway", "cash", "2026-12-21", "0.00", nil, nil)
		line("13", "03", "0.00", nil)
		refund("13", "03", "0.00", "2026-12-23")
		// Written by the version that no longer writes the columns.
		guest("04", 4, "on_site", nil, nil, "7.00", nil, nil)
		line("14", "04", "7.00", nil)
		transaction("04", "payment", "7.00", "transfer", "2026-12-25")
		// Completed before sales were released: no day it was paid, and in no sum.
		guest("05", 5, "shipment", "card", nil, "9.00", "9.00", nil)
		// For a point, with the refund of a shortage, and to stock: nobody paid.
		exec(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, customer_point_id, status, created_by,
			total, completed_at, completed_on, created_at, updated_at) VALUES ($1, $2, 6, '2026-12-20', 'shipment', 'point',
			$3, 'completed', $4, 20.00, now(), '2026-12-20', now(), now())`, id("06"), peoplePointID, id("99"), peopleUserID)
		line("16", "06", "20.00", "10")
		refund("16", "06", "2.00", "2026-12-23")
		exec(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, created_by, created_at,
			updated_at) VALUES ($1, $2, 7, '2026-12-20', 'to_stock', 'point', 'open', $3, now(), now())`, id("07"),
			peoplePointID, peopleUserID)
	}
	// What each day brought by method: from the rows, and before Up from the columns of the orders that have none.
	const days = `SELECT COALESCE(string_agg(day || ' ' || method || ' ' || amount, ', ' ORDER BY day, method), '')
		FROM (SELECT day::text, method, sum(amount)::text AS amount FROM (`
	const inRows = `SELECT occurred_on AS day, method, amount FROM order_transactions`
	const inOrders = ` UNION ALL SELECT a.day, o.payment_method, a.amount FROM orders o JOIN (
			SELECT id, paid_on AS day, total AS amount FROM orders
			UNION ALL SELECT order_id, refunded_on, -total FROM order_lines WHERE is_refund AND total <> 0
			UNION ALL SELECT id, delivery_refunded_on, -delivery_price FROM orders WHERE delivery_refunded_on IS NOT NULL
		) a ON a.id = o.id
		WHERE o.customer = 'guest' AND o.paid_on IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM order_transactions t WHERE t.order_id = o.id)`
	const grouped = `) m GROUP BY day, method) d`
	const rows = `SELECT COALESCE(string_agg(right(order_id::text, 2) || ' ' || type || ' ' || amount || ' ' || method || ' ' ||
		occurred_on, ', ' ORDER BY order_id, type, occurred_on), '') FROM order_transactions`
	const old = `SELECT COALESCE(string_agg(table_name || '.' || column_name, ', ' ORDER BY table_name, column_name), '')
		FROM information_schema.columns WHERE table_schema = 'public' AND (
			table_name IN ('orders', 'requests') AND column_name IN ('payment_method', 'paid_on')
			OR table_name = 'order_lines' AND column_name = 'from_stock')`
	const lines = `SELECT COALESCE(string_agg(concat_ws(' ', id, order_id, quantity, total, refunded_on), ',' ORDER BY id), '')
		FROM order_lines`
	before, linesBefore := text(days+inRows+inOrders+grouped), text(lines)
	want, wantMethods := "", ""
	if seeded {
		want = "01 payment 33.00 card 2026-12-21, 01 refund -8.20 cash 2026-12-23, " +
			"02 payment 15.00 cash 2026-12-20, 02 refund -1.00 cash 2026-12-23, 02 refund -7.00 cash 2026-12-24, " +
			"03 payment 0.00 cash 2026-12-21, 04 payment 7.00 transfer 2026-12-25"
		wantMethods = "1 card 21, 2 cash 20, 3 cash 21, 4 transfer 25, 5 -, 6 -, 7 -"
	}
	up := func(step string) {
		t.Helper()
		if _, err := provider.UpTo(ctx, 49); err != nil {
			t.Fatalf("%s: UpTo(49): %v", step, err)
		}
		if got := text(rows); got != want {
			t.Errorf("%s: the rows =\n%s, want\n%s", step, got, want)
		}
		if got := text(days + inRows + grouped); got != before {
			t.Errorf("%s: the days =\n%s, want\n%s", step, got, before)
		}
		if got := text(old); got != "requests.paid_on, requests.payment_method" {
			t.Errorf("%s: the columns of a payment and a part from stock = %s", step, got)
		}
		if got := text(lines); got != linesBefore {
			t.Errorf("%s: the lines changed", step)
		}
	}
	up("Up")
	if _, err := provider.DownTo(ctx, 48); err != nil {
		t.Fatalf("DownTo(48): %v", err)
	}
	if got := text(old); got != "order_lines.from_stock, orders.paid_on, orders.payment_method, requests.paid_on, "+
		"requests.payment_method" {
		t.Errorf("after Down the columns = %s", got)
	}
	if got := text(rows); got != want {
		t.Errorf("after Down the rows =\n%s, want\n%s", got, want)
	}
	if got := text(`SELECT COALESCE(string_agg(number || ' ' || COALESCE(payment_method, '-') ||
		COALESCE(' ' || to_char(paid_on, 'DD'), ''), ', ' ORDER BY number), '') FROM orders`); got != wantMethods {
		t.Errorf("after Down the orders = %s, want %s", got, wantMethods)
	}
	if got := text(`SELECT count(from_stock)::text FROM order_lines`); got != "0" {
		t.Errorf("after Down %s lines have a part from stock", got)
	}
	if seeded {
		const setMethod = `UPDATE orders SET payment_method = $2 WHERE id = $1`
		assertAccepted(t, pool, false, "an unknown method after Down", setMethod, id("01"), "cheque")
		assertAccepted(t, pool, false, "a method of an order for a point after Down", setMethod, id("06"), "cash")
		const setFromStock = `UPDATE order_lines SET from_stock = $2::numeric WHERE id = $1`
		assertAccepted(t, pool, false, "more from stock than ordered after Down", setFromStock, id("11"), "10.0001")
		assertAccepted(t, pool, false, "a negative part from stock after Down", setFromStock, id("11"), "-1")
	}
	up("Up again")
}
