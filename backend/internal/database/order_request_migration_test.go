package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// An order for a request (#922): orders.request_id with one order that is not cancelled per request,
// and order_lines.from_stock within the line's quantity. See docs/operations/selling/orders.md and
// docs/operations/selling/order.md#an-order-for-a-request.

const insertOrderForRequest = `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
	request_id, created_by, created_at, updated_at) VALUES ($1, $2, $3, '2026-12-27', 'to_stock', 'point', $4, $5,
	$6, now(), now())`

const insertOrderLineFromStock = `INSERT INTO order_lines (id, order_id, position, product_id, quantity, from_stock,
	created_at) VALUES ($1, $2, $3, $4, $5, $6, now())`

func TestOrderForRequestChecks(t *testing.T) {
	p := cataloguePool(t)
	ctx := context.Background()
	if _, err := p.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Kitchen', 'Europe/Vilnius', '2026-01-01', now(), now())`, shipmentOtherPointID,
		peopleOrgID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, insertRequest, requestID, peoplePointID, "point", shipmentOtherPointID, nil, nil,
		"accepted", peopleUserID); err != nil {
		t.Fatal(err)
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000000e" + n }
	order := func(want bool, what, oid string, number int, status string, rid any) {
		t.Helper()
		assertAccepted(t, p, want, what, insertOrderForRequest, oid, peoplePointID, number, status, rid,
			peopleUserID)
	}
	order(true, "an order for a request", id("10"), 1, "open", requestID)
	order(false, "a second open order for the request", id("11"), 2, "open", requestID)
	order(true, "orders without a request", id("12"), 3, "open", nil)
	order(true, "another order without a request", id("13"), 4, "completed", nil)
	order(false, "an unknown request", id("14"), 5, "open", peopleOrgID)
	if _, err := p.Exec(ctx, `UPDATE orders SET status = 'cancelled' WHERE id = $1`, id("10")); err != nil {
		t.Fatal(err)
	}
	order(true, "the request ordered again once cancelled", id("15"), 6, "open", requestID)
	order(true, "a second cancelled order for the request", id("16"), 7, "cancelled", requestID)

	line := func(want bool, what, lid string, position int, quantity string, fromStock any) {
		t.Helper()
		assertAccepted(t, p, want, what, insertOrderLineFromStock, lid, id("15"), position, catalogueBreadID,
			quantity, fromStock)
	}
	line(true, "a part from stock", id("20"), 1, "40", "15")
	line(true, "all from stock", id("21"), 2, "40", "40")
	line(true, "nothing from stock", id("22"), 3, "40", "0")
	line(true, "a line without from_stock", id("23"), 4, "40", nil)
	line(false, "more from stock than ordered", id("24"), 5, "40", "40.0001")
	line(false, "a negative part from stock", id("25"), 6, "40", "-1")
}

// Up then Down then Up runs on an empty database and on one with orders to stock, keeping every order and
// line; existing ones keep the new columns null. Down with an order for a request loses only the tie and
// the part from stock.
func TestOrderForRequestUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { orderForRequestUpAndDown(t, seeded) })
	}
}

func orderForRequestUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 24); err != nil {
		t.Fatalf("UpTo(24): %v", err)
	}
	exec := func(when, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %s: %v", when, sql, err)
		}
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000000e" + n }
	const line = `INSERT INTO order_lines (id, order_id, position, product_id, quantity, made_quantity,
		created_at) VALUES ($1, $2, $3, $4, $5, $6, now())`
	if seeded {
		exec("before the migration", accessInsertOrg, peopleOrgID)
		exec("before the migration", accessInsertUser, peopleUserID)
		exec("before the migration", `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at,
			updated_at) VALUES ($1, $3, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now()),
			($2, $3, 'Kitchen', 'Europe/Vilnius', '2026-01-01', now(), now())`,
			peoplePointID, shipmentOtherPointID, peopleOrgID)
		exec("before the migration", `INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec("before the migration", `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored,
			created_at, updated_at) VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`,
			catalogueFlourID, peopleOrgID, catalogueCategoryID)
		exec("before the migration", insertOrder, orderID, peoplePointID, 1, "2026-12-27", "to_stock", "point",
			"completed", peopleUserID)
		exec("before the migration", line, orderLineID, orderID, 1, catalogueFlourID, "1000", "1000")
		exec("before the migration", insertOrder, id("01"), peoplePointID, 2, "2026-12-27", "to_stock", "point",
			"open", peopleUserID)
		exec("before the migration", line, id("02"), id("01"), 1, catalogueFlourID, "500", nil)
		exec("before the migration", insertRequest, requestID, peoplePointID, "point", shipmentOtherPointID, nil,
			nil, "accepted", peopleUserID)
	}
	var orders, lines int
	snapshot := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(o.id::text || o.status || l.id::text ||
			l.quantity::text || coalesce(l.made_quantity::text, '-'), ',' ORDER BY l.id), '')
			FROM orders o JOIN order_lines l ON l.order_id = o.id`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM orders), (SELECT count(*) FROM order_lines)`).
			Scan(&orders, &lines); err != nil {
			t.Fatal(err)
		}
		return s
	}
	columnCount := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE (table_name = 'orders' AND column_name = 'request_id')
			   OR (table_name = 'order_lines' AND column_name = 'from_stock')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := snapshot()
	wantOrders, wantLines := orders, lines

	up := func(when string) {
		t.Helper()
		if _, err := provider.UpTo(ctx, 25); err != nil {
			t.Fatalf("%s: UpTo(25): %v", when, err)
		}
		if n := columnCount(); n != 2 {
			t.Errorf("%s: %d of the 2 columns exist", when, n)
		}
		var set int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM orders WHERE request_id IS NOT NULL) +
			(SELECT count(*) FROM order_lines WHERE from_stock IS NOT NULL)`).Scan(&set); err != nil {
			t.Fatal(err)
		}
		if set != 0 {
			t.Errorf("%s: %d existing rows have the new columns set", when, set)
		}
	}
	down := func(when string) {
		t.Helper()
		if _, err := provider.DownTo(ctx, 24); err != nil {
			t.Fatalf("%s: DownTo(24): %v", when, err)
		}
		if n := columnCount(); n != 0 {
			t.Errorf("%s: %d of the columns are left", when, n)
		}
	}
	kept := func(when string) {
		t.Helper()
		if got := snapshot(); got != before || orders != wantOrders || lines != wantLines {
			t.Errorf("%s: orders or lines changed", when)
		}
	}

	up("Up")
	kept("after Up")
	if seeded {
		// An order without a request reads and writes as before.
		exec("after Up", insertOrder, id("06"), peoplePointID, 9, "2026-12-27", "to_stock", "point", "open",
			peopleUserID)
		exec("after Up", line, id("03"), id("06"), 1, catalogueFlourID, "250", nil)
		exec("after Up", `UPDATE orders SET status = 'cancelled' WHERE id = $1`, id("06"))
		exec("after Up", `DELETE FROM order_lines WHERE id = $1`, id("03"))
		exec("after Up", `DELETE FROM orders WHERE id = $1`, id("06"))
	}
	down("Down")
	kept("after Down")
	up("Up again")
	kept("after Up again")
	if !seeded {
		return
	}
	// An order for a request: Down loses only the tie and the part from stock.
	exec("after Up again", insertOrderForRequest, id("04"), peoplePointID, 3, "open", requestID, peopleUserID)
	exec("after Up again", insertOrderLineFromStock, id("05"), id("04"), 1, catalogueFlourID, "300", "100")
	before = snapshot()
	wantOrders, wantLines = orders, lines
	down("Down with an order for a request")
	kept("after Down with an order for a request")
}
