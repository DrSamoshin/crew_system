package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The tables of #777: stock_movements, inventories and inventory_lines. See
// docs/operations/stock/stock-movements.md and docs/operations/stock/inventories.md.

var stockTables = []string{"stock_movements", "inventories", "inventory_lines"}

func TestStockTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"stock_movements": {
			"amount numeric(14,4) NOT NULL",
			"cancels_id uuid NULL",
			// Added by #993 with conversions.
			"converts_id uuid NULL",
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			// Added by #1147 with sales.
			"internal_amount numeric(14,4) NOT NULL",
			"inventory_id uuid NULL",
			// Added by #1313 with month_economics.
			"made_amount numeric(14,4) NULL",
			// Added by #1320 with vat.
			"made_vat_amount numeric(14,4) NOT NULL",
			"occurred_on date NOT NULL",
			// Added by #794 with orders.
			"order_id uuid NULL",
			"point_id uuid NOT NULL",
			"product_id uuid NOT NULL",
			"quantity numeric(14,4) NOT NULL",
			// Added by #1022 with restocking.
			"restock_line_id uuid NULL",
			// Added by #805 with shipments.
			"shipment_id uuid NULL",
			"type character varying(20) NOT NULL",
			"user_id uuid NULL",
			// Added by #1320 with vat.
			"vat_amount numeric(14,4) NOT NULL",
			"vat_rate numeric(5,2) NULL",
		},
		"inventories": {
			"applied_at timestamp with time zone NULL",
			"applied_by uuid NULL",
			"category_id uuid NULL",
			// Added by #1392 with deleted categories.
			"category_name character varying(100) NULL",
			"counted_on date NOT NULL",
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NOT NULL",
			"id uuid NOT NULL",
			"point_id uuid NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"inventory_lines": {
			"counted numeric(14,4) NOT NULL",
			"counted_at timestamp with time zone NOT NULL",
			"created_at timestamp with time zone NOT NULL",
			"expected numeric(14,4) NULL",
			"id uuid NOT NULL",
			"inventory_id uuid NOT NULL",
			"product_id uuid NOT NULL",
			"unit_price numeric(14,6) NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

const insertInventory = `INSERT INTO inventories (id, point_id, counted_on, created_by, applied_at, created_at,
	updated_at) VALUES ($1, $2, '2026-12-27', $3, $4, now(), now())`

const (
	stockInventoryID = "00000000-0000-0000-0000-000000000a01"
	stockMovementID  = "00000000-0000-0000-0000-000000000a02"
)

func TestInventoryChecks(t *testing.T) {
	p := cataloguePool(t)
	assertAccepted(t, p, true, "an applied count", insertInventory, "00000000-0000-0000-0000-000000000a03",
		peoplePointID, peopleUserID, "2026-12-01 10:00Z")
	assertAccepted(t, p, true, "an open count", insertInventory, stockInventoryID, peoplePointID, peopleUserID, nil)
	assertAccepted(t, p, false, "a second open count of the point", insertInventory,
		"00000000-0000-0000-0000-000000000a04", peoplePointID, peopleUserID, nil)
	assertAccepted(t, p, true, "another applied count", insertInventory, "00000000-0000-0000-0000-000000000a05",
		peoplePointID, peopleUserID, "2026-12-02 10:00Z")
	assertAccepted(t, p, false, "a count of no point", insertInventory, "00000000-0000-0000-0000-000000000a06",
		peopleOrgID, peopleUserID, nil)

	const line = `INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, $3, now(), now(), now())`
	assertAccepted(t, p, true, "a line", line, stockInventoryID, catalogueFlourID, "1250.5")
	assertAccepted(t, p, true, "nothing found", line, stockInventoryID, catalogueMilkID, "0")
	assertAccepted(t, p, false, "the product twice", line, stockInventoryID, catalogueFlourID, "1")
	assertAccepted(t, p, false, "a negative count", line, stockInventoryID, catalogueBreadID, "-1")
}

func TestStockMovementChecks(t *testing.T) {
	p := cataloguePool(t)
	if _, err := p.Exec(context.Background(), insertInventory, stockInventoryID, peoplePointID, peopleUserID,
		nil); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
		inventory_id, cancels_id, occurred_on, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, '2026-12-27', now())`
	ok := func(want bool, what, id, kind, quantity, amount string, user, inventory, cancels any) {
		t.Helper()
		assertAccepted(t, p, want, what, insert, id, peoplePointID, catalogueFlourID, kind, quantity, amount,
			user, inventory, cancels)
	}
	ok(true, "a supply", stockMovementID, "supply", "25000", "212.25", peopleUserID, nil, nil)
	ok(true, "its cancellation", "00000000-0000-0000-0000-000000000a07", "supply_cancelled", "-25000", "-212.25",
		peopleUserID, nil, stockMovementID)
	ok(false, "a second cancellation of it", "00000000-0000-0000-0000-000000000a08", "supply_cancelled", "-1",
		"-0.01", peopleUserID, nil, stockMovementID)
	ok(true, "a shortage found by a count", "00000000-0000-0000-0000-000000000a09", "inventory", "-0.5",
		"-0.0042", peopleUserID, stockInventoryID, nil)
	ok(true, "the first arrival by a count", "00000000-0000-0000-0000-000000000a0a", "opening", "100", "0.849",
		peopleUserID, stockInventoryID, nil)
	ok(true, "by a device", "00000000-0000-0000-0000-000000000a0b", "supply", "1", "0.01", nil, nil, nil)
	ok(false, "an unknown type", "00000000-0000-0000-0000-000000000a0c", "gift", "-1", "-0.01", nil, nil, nil)
	ok(false, "an unknown count", "00000000-0000-0000-0000-000000000a0d", "inventory", "1", "0.01", nil,
		peopleOrgID, nil)

	var amount string
	if err := p.QueryRow(context.Background(), `SELECT amount::text FROM stock_movements WHERE id = $1`,
		"00000000-0000-0000-0000-000000000a09").Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if amount != "-0.0042" {
		t.Errorf("amount = %s, want four decimals with its sign -0.0042", amount)
	}
}

// Up adds the three tables beside existing data, which it leaves as it was, on an empty database and
// on a seeded one; Down drops them, with any count or movement entered since, and keeps the rest; Up
// again succeeds.
func TestStockTablesUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { stockTablesUpAndDown(t, seeded) })
	}
}

func stockTablesUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 20); err != nil {
		t.Fatalf("UpTo(20): %v", err)
	}
	exec := func(when, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %s: %v", when, sql, err)
		}
	}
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
		exec("before the migration", `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity,
			last_in_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.00849, 25000, now(), now(),
			now())`, peoplePointID, catalogueFlourID)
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
			WHERE table_schema = 'public' AND table_name = ANY($1)`, stockTables).Scan(&n); err != nil {
			t.Fatalf("tables: %v", err)
		}
		return n
	}
	before := map[string]int{"points": count("points"), "products": count("products"),
		"stock_balances": count("stock_balances")}
	kept := func(when string) {
		t.Helper()
		for table, n := range before {
			if got := count(table); got != n {
				t.Errorf("%s: %s has %d rows, want %d", when, table, got, n)
			}
		}
	}

	if _, err := provider.UpTo(ctx, 21); err != nil {
		t.Fatalf("UpTo(21): %v", err)
	}
	if n := tables(); n != len(stockTables) {
		t.Errorf("after Up %d of the %d stock tables exist", n, len(stockTables))
	}
	for _, table := range stockTables {
		if count(table) != 0 {
			t.Errorf("Up wrote into %s; no data is migrated", table)
		}
	}
	kept("after Up")

	if seeded {
		exec("after Up", insertInventory, stockInventoryID, peoplePointID, peopleUserID, nil)
		exec("after Up", `INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 24000, now(), now(), now())`,
			stockInventoryID, catalogueFlourID)
		exec("after Up", `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
			occurred_on, created_at) VALUES ($1, $2, $3, 'supply', 25000, 212.25, $4, '2026-12-27', now())`,
			stockMovementID, peoplePointID, catalogueFlourID, peopleUserID)
		exec("after Up", `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount,
			inventory_id, cancels_id, occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'supply_cancelled',
			-25000, -212.25, NULL, $3, '2026-12-27', now())`, peoplePointID, catalogueFlourID, stockMovementID)
	}

	if _, err := provider.DownTo(ctx, 20); err != nil {
		t.Fatalf("DownTo(20): %v", err)
	}
	if n := tables(); n != 0 {
		t.Errorf("after Down %d stock tables are left", n)
	}
	kept("after Down")

	if _, err := provider.UpTo(ctx, 21); err != nil {
		t.Fatalf("UpTo(21) again: %v", err)
	}
	if n := tables(); n != len(stockTables) {
		t.Errorf("after Up again %d of the %d stock tables exist", n, len(stockTables))
	}
	kept("after Up again")
}
