package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The contract of shipments (#945): requests, shipments and shipment_lines lose the columns 00026 kept for the
// old code; shipments.order_id becomes NOT NULL. See docs/operations/transfers/shipments.md.

// dropped are the columns the contract drops, by table.
var dropped = map[string][]string{
	"requests": {"payment_method"},
	"shipments": {"request_id", "customer", "customer_point_id", "guest_name", "guest_phone", "guest_address",
		"delivery_price", "payment_method", "comment"},
	"shipment_lines": {"unit_price"},
}

// Up drops the old columns beside existing data and makes order_id required; Down adds them back, nullable, and
// Up again succeeds. With a shipment of no order Up fails and changes nothing.
func TestShipmentsContractUpAndDown(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 26); err != nil {
		t.Fatalf("UpTo(26): %v", err)
	}
	exec := func(when, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %s: %v", when, sql, err)
		}
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000000e" + n }
	version := func() int64 {
		t.Helper()
		v, err := provider.GetDBVersion(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	left := func() int {
		t.Helper()
		n := 0
		for table, cols := range dropped {
			var c int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
				WHERE table_name = $1 AND column_name = ANY($2)`, table, cols).Scan(&c); err != nil {
				t.Fatal(err)
			}
			n += c
		}
		return n
	}
	nullable := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns
			WHERE table_name = 'shipments' AND column_name = 'order_id'`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// A wish, an order to ship and its shipment, as the new code writes them.
	exec("before", accessInsertOrg, peopleOrgID)
	exec("before", accessInsertUser, peopleUserID)
	exec("before", `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_shipment, created_at, updated_at)
		VALUES ($1, $3, 'Mira', 'Europe/Vilnius', '2026-01-01', true, now(), now()),
		($2, $3, 'Kitchen', 'Europe/Vilnius', '2026-01-01', false, now(), now())`,
		peoplePointID, shipmentOtherPointID, peopleOrgID)
	exec("before", `INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
		VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
	exec("before", `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
	exec("before", `INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, status, created_by,
		created_at, updated_at) VALUES ($1, $2, 'point', $3, '2026-12-29', 'accepted', $4, now(), now())`,
		id("01"), peoplePointID, shipmentOtherPointID, peopleUserID)
	exec("before", `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, customer_point_id,
		needed_on, request_id, total, completed_on, completed_at, created_by, created_at, updated_at)
		VALUES ($1, $2, 1, '2026-12-28', 'shipment', 'point', 'completed', $3, '2026-12-29', $4, 2.00, '2026-12-28',
		now(), $5, now(), now())`, id("02"), peoplePointID, shipmentOtherPointID, id("01"), peopleUserID)
	exec("before", `INSERT INTO shipments (id, point_id, order_id, status, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, 'ready', $4, now(), now())`, id("03"), peoplePointID, id("02"), peopleUserID)
	exec("before", `INSERT INTO shipment_lines (id, shipment_id, product_id, quantity, created_at, updated_at)
		VALUES ($1, $2, $3, 1000, now(), now())`, id("04"), id("03"), catalogueFlourID)
	snapshot := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT
			coalesce((SELECT string_agg(concat_ws('|', id, point_id, customer, customer_point_id, needed_on, status),
				',' ORDER BY id) FROM requests), '') || '/' ||
			coalesce((SELECT string_agg(concat_ws('|', id, point_id, order_id, status, created_by), ',' ORDER BY id)
				FROM shipments), '') || '/' ||
			coalesce((SELECT string_agg(concat_ws('|', id, shipment_id, product_id, quantity), ',' ORDER BY id)
				FROM shipment_lines), '')`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := snapshot()
	kept := func(when string) {
		t.Helper()
		if got := snapshot(); got != before {
			t.Errorf("%s: requests or shipments changed\n got %s\nwant %s", when, got, before)
		}
	}

	if _, err := provider.UpTo(ctx, 27); err != nil {
		t.Fatalf("UpTo(27): %v", err)
	}
	if n, null := left(), nullable(); n != 0 || null != "NO" {
		t.Errorf("after Up %d old columns are left and order_id nullable is %s", n, null)
	}
	kept("after Up")
	// A request is never done or not accepted any more; a shipment has an order.
	for _, status := range []string{"done", "not_accepted"} {
		if _, err := pool.Exec(ctx, `UPDATE requests SET status = $1 WHERE id = $2`, status, id("01")); err == nil {
			t.Errorf("a request took the status %s", status)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO shipments (id, point_id, status, created_by, created_at, updated_at)
		VALUES ($1, $2, 'ready', $3, now(), now())`, id("05"), peoplePointID, peopleUserID); err == nil {
		t.Error("a shipment of no order was written")
	}

	if _, err := provider.DownTo(ctx, 26); err != nil {
		t.Fatalf("DownTo(26): %v", err)
	}
	if n, null := left(), nullable(); n != 11 || null != "YES" {
		t.Errorf("after Down %d old columns are back and order_id nullable is %s", n, null)
	}
	kept("after Down")
	// The old checks are back: a point's shipment takes no guest, a point's request no payment, and a request
	// may be done again.
	if _, err := pool.Exec(ctx, `UPDATE shipments SET customer = 'point', guest_name = 'Ana' WHERE id = $1`,
		id("03")); err == nil {
		t.Error("after Down a point's shipment took a guest's name")
	}
	if _, err := pool.Exec(ctx, `UPDATE requests SET payment_method = 'card' WHERE id = $1`, id("01")); err == nil {
		t.Error("after Down a point's request took a payment")
	}
	exec("after Down", `UPDATE requests SET status = 'done' WHERE id = $1`, id("01"))
	exec("after Down", `UPDATE requests SET status = 'accepted' WHERE id = $1`, id("01"))
	if _, err := provider.UpTo(ctx, 27); err != nil {
		t.Fatalf("UpTo(27) again: %v", err)
	}
	kept("after Up again")

	// A shipment of no order, as the old code wrote one: Up is refused and changes nothing.
	if _, err := provider.DownTo(ctx, 26); err != nil {
		t.Fatalf("DownTo(26) again: %v", err)
	}
	exec("a shipment of no order", `INSERT INTO shipments (id, point_id, customer, customer_point_id, status,
		created_by, created_at, updated_at) VALUES ($1, $2, 'point', $3, 'ready', $4, now(), now())`,
		id("06"), peoplePointID, shipmentOtherPointID, peopleUserID)
	if _, err := provider.UpTo(ctx, 27); err == nil {
		t.Fatal("Up succeeded with a shipment of no order")
	}
	if v := version(); v != 26 || left() != 11 {
		t.Errorf("after a refused Up the version is %d with %d old columns, want 26 and 11", v, left())
	}
	var customer string
	if err := pool.QueryRow(ctx, `SELECT customer FROM shipments WHERE id = $1`, id("06")).Scan(&customer); err != nil ||
		customer != "point" {
		t.Errorf("after a refused Up the shipment of no order = %q %v", customer, err)
	}
}
