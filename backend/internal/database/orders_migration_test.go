package database

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The tables of #794: orders and order_lines for orders to stock, and stock_movements.order_id with
// the types made and used. See docs/operations/selling/orders.md and
// docs/operations/stock/stock-movements.md#types.

var orderTables = []string{"orders", "order_lines"}

func TestOrderTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"orders": {
			"comment character varying(500) NULL",
			"completed_at timestamp with time zone NULL",
			"completed_on date NULL",
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NULL",
			"customer character varying(10) NOT NULL",
			"customer_point_id uuid NULL",
			"delivery_price numeric(10,2) NULL",
			"delivery_refunded_on date NULL",
			"guest_address character varying(300) NULL",
			"guest_name character varying(100) NULL",
			"guest_phone character varying(30) NULL",
			"id uuid NOT NULL",
			"needed_on date NULL",
			"number integer NOT NULL",
			"occurred_on date NOT NULL",
			// Added by #1115 with sales.
			"paid_on date NULL",
			"payment_method character varying(20) NULL",
			"point_id uuid NOT NULL",
			"request_id uuid NULL",
			"status character varying(12) NOT NULL",
			"total numeric(10,2) NULL",
			"type character varying(10) NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"order_lines": {
			// Added by #1115 with sales, with discount_amount, discount_name, name and refund_reason below.
			"category_name character varying(100) NULL",
			"created_at timestamp with time zone NOT NULL",
			"discount_amount numeric(10,2) NULL",
			// Added by #1110 with discounts and tags.
			"discount_id uuid NULL",
			"discount_name character varying(100) NULL",
			"from_stock numeric(14,4) NULL",
			"id uuid NOT NULL",
			"is_refund boolean NOT NULL",
			"made_quantity numeric(14,4) NULL",
			"name character varying(100) NULL",
			"order_id uuid NOT NULL",
			"original_line_id uuid NULL",
			"position integer NOT NULL",
			"product_id uuid NOT NULL",
			"quantity numeric(14,4) NOT NULL",
			"refund_reason character varying(300) NULL",
			"refunded_on date NULL",
			"returned_to_stock boolean NULL",
			"total numeric(10,2) NULL",
			"unit_price numeric(10,2) NULL",
			// Added by #1321 with vat.
			"vat_rate numeric(5,2) NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

const insertOrder = `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, created_by,
	created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())`

const (
	orderID     = "00000000-0000-0000-0000-000000000b01"
	orderLineID = "00000000-0000-0000-0000-000000000b02"
)

func TestOrderChecks(t *testing.T) {
	p := cataloguePool(t)
	ok := func(want bool, what, id string, number int, day, kind, customer, status string) {
		t.Helper()
		assertAccepted(t, p, want, what, insertOrder, id, peoplePointID, number, day, kind, customer, status,
			peopleUserID)
	}
	ok(true, "an order to stock", orderID, 1, "2026-12-27", "to_stock", "point", "open")
	ok(true, "the next number", "00000000-0000-0000-0000-000000000b03", 2, "2026-12-27", "to_stock", "point",
		"completed")
	ok(false, "a number taken that day", "00000000-0000-0000-0000-000000000b04", 1, "2026-12-27", "to_stock",
		"point", "open")
	ok(true, "the number again the next day", "00000000-0000-0000-0000-000000000b05", 1, "2026-12-28",
		"to_stock", "point", "cancelled")
	ok(true, "a guest's order on site", "00000000-0000-0000-0000-000000000b06", 3, "2026-12-27", "on_site",
		"guest", "assembled")
	ok(false, "to stock for a guest", "00000000-0000-0000-0000-000000000b07", 4, "2026-12-27", "to_stock",
		"guest", "open")
	ok(false, "takeaway for a point", "00000000-0000-0000-0000-000000000b08", 5, "2026-12-27", "takeaway",
		"point", "open")
	ok(false, "an unknown type", "00000000-0000-0000-0000-000000000b09", 6, "2026-12-27", "delivery", "guest",
		"open")
	ok(false, "an unknown status", "00000000-0000-0000-0000-000000000b0a", 7, "2026-12-27", "to_stock", "point",
		"paid")
	assertAccepted(t, p, true, "by a device", insertOrder, "00000000-0000-0000-0000-000000000b0c", peoplePointID,
		8, "2026-12-27", "to_stock", "point", "open", nil)

	const line = `INSERT INTO order_lines (id, order_id, position, product_id, quantity, made_quantity, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, now())`
	assertAccepted(t, p, true, "a planned line", line, orderLineID, orderID, 1, catalogueBreadID, "40", nil)
	assertAccepted(t, p, true, "nothing made", line, "00000000-0000-0000-0000-000000000b0d", orderID, 2,
		catalogueBreadID, "10", "0")

	const movement = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
		order_id, cancels_id, occurred_on, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, '2026-12-27',
		now())`
	const made = "00000000-0000-0000-0000-000000000b10"
	assertAccepted(t, p, true, "the product in", movement, made, peoplePointID, catalogueBreadID, "made", "38",
		"20.14", peopleUserID, orderID, nil)
	assertAccepted(t, p, true, "an ingredient out", movement, "00000000-0000-0000-0000-000000000b11",
		peoplePointID, catalogueFlourID, "used", "-2400", "-20.14", peopleUserID, orderID, nil)
	assertAccepted(t, p, true, "the order cancelled", movement, "00000000-0000-0000-0000-000000000b12",
		peoplePointID, catalogueBreadID, "made", "-38", "-20.14", peopleUserID, orderID, made)
	assertAccepted(t, p, false, "an unknown order", movement, "00000000-0000-0000-0000-000000000b13",
		peoplePointID, catalogueBreadID, "made", "1", "0.5", peopleUserID, peopleOrgID, nil)
	assertAccepted(t, p, false, "an unknown movement type", movement, "00000000-0000-0000-0000-000000000b14",
		peoplePointID, catalogueBreadID, "gift", "-1", "-0.5", nil, nil, nil)
}

// Up adds the two tables and the column beside existing data, on an empty database and on a seeded
// one; Down restores the type CHECK and drops them, keeping the rest; Up again succeeds. Once a made
// movement exists Down fails and changes nothing.
func TestOrderTablesUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { orderTablesUpAndDown(t, seeded) })
	}
}

func orderTablesUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 21); err != nil {
		t.Fatalf("UpTo(21): %v", err)
	}
	exec := func(when, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %s: %v", when, sql, err)
		}
	}
	const supply = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
		occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 25000, 212.25, $3, '2026-12-27',
		now())`
	if seeded {
		exec("before the migration", accessInsertOrg, peopleOrgID)
		exec("before the migration", accessInsertUser, peopleUserID)
		exec("before the migration", `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at,
			updated_at) VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`,
			peoplePointID, peopleOrgID)
		exec("before the migration", `INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec("before the migration", `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored,
			created_at, updated_at) VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`,
			catalogueFlourID, peopleOrgID, catalogueCategoryID)
		exec("before the migration", supply, peoplePointID, catalogueFlourID, peopleUserID)
	}
	count := func(table string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		return n
	}
	tables := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = ANY($1)`, orderTables).Scan(&n); err != nil {
			t.Fatalf("tables: %v", err)
		}
		return n
	}
	hasOrderID := func() bool {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'stock_movements' AND column_name = 'order_id'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	movements := count("stock_movements")

	if _, err := provider.UpTo(ctx, 22); err != nil {
		t.Fatalf("UpTo(22): %v", err)
	}
	if n := tables(); n != len(orderTables) || !hasOrderID() {
		t.Errorf("after Up %d of the %d order tables exist, order_id %v", n, len(orderTables), hasOrderID())
	}
	if count("orders") != 0 || count("order_lines") != 0 || count("stock_movements") != movements {
		t.Errorf("Up changed data; none is migrated")
	}

	if seeded {
		exec("after Up", insertOrder, orderID, peoplePointID, 1, "2026-12-27", "to_stock", "point", "completed",
			peopleUserID)
		exec("after Up", `INSERT INTO order_lines (id, order_id, position, product_id, quantity, made_quantity,
			created_at) VALUES ($1, $2, 1, $3, 1000, 1000, now())`, orderLineID, orderID, catalogueFlourID)
		exec("after Up", supply, peoplePointID, catalogueFlourID, peopleUserID)
		movements++
	}

	if _, err := provider.DownTo(ctx, 21); err != nil {
		t.Fatalf("DownTo(21): %v", err)
	}
	if n := tables(); n != 0 || hasOrderID() {
		t.Errorf("after Down %d order tables are left, order_id %v", n, hasOrderID())
	}
	if got := count("stock_movements"); got != movements {
		t.Errorf("after Down %d movements, want %d", got, movements)
	}
	// The type CHECK is as it was.
	var check string
	if err := pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conname = 'stock_movements_type_check'`).Scan(&check); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(check, "made") || strings.Contains(check, "used") || !strings.Contains(check, "opening") {
		t.Errorf("after Down the type CHECK is %s", check)
	}

	if _, err := provider.UpTo(ctx, 22); err != nil {
		t.Fatalf("UpTo(22) again: %v", err)
	}
	if n := tables(); n != len(orderTables) || !hasOrderID() {
		t.Errorf("after Up again %d of the %d order tables exist", n, len(orderTables))
	}
	if !seeded {
		return
	}
	// A made movement of an order: Down is refused and loses nothing.
	exec("after Up again", insertOrder, orderID, peoplePointID, 1, "2026-12-27", "to_stock", "point",
		"completed", peopleUserID)
	exec("after Up again", `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount,
		user_id, order_id, occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'made', 1000, 8.49, $3,
		$4, '2026-12-27', now())`, peoplePointID, catalogueFlourID, peopleUserID, orderID)
	if _, err := provider.DownTo(ctx, 21); err == nil {
		t.Fatal("Down succeeded with a made movement in place")
	}
	if n := tables(); n != len(orderTables) || count("orders") != 1 || count("stock_movements") != movements+1 {
		t.Errorf("a refused Down changed data")
	}
}
