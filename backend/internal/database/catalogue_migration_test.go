package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The tables of #765: product_categories, products, recipe_lines, product_point_prices and
// stock_balances. See docs/operations/catalog/products.md and docs/operations/stock/stock-balances.md.

const (
	catalogueCategoryID = "00000000-0000-0000-0000-000000000701"
	catalogueFlourID    = "00000000-0000-0000-0000-000000000702"
	catalogueBreadID    = "00000000-0000-0000-0000-000000000703"
	catalogueMilkID     = "00000000-0000-0000-0000-000000000704"
	catalogueOtherOrgID = "00000000-0000-0000-0000-000000000705"
)

var catalogueTables = []string{"product_categories", "products", "recipe_lines", "product_point_prices",
	"stock_balances"}

func TestCatalogueTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"product_categories": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"is_active boolean NOT NULL",
			"name character varying(100) NOT NULL",
			"org_id uuid NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"products": {
			"base_unit character varying(8) NOT NULL",
			// Null since #1392, on a deleted card only.
			"category_id uuid NULL",
			"content_quantity numeric(14,4) NULL",
			"content_unit character varying(8) NULL",
			"created_at timestamp with time zone NOT NULL",
			// Added by #1392 with deleted cards.
			"deleted_at timestamp with time zone NULL",
			"id uuid NOT NULL",
			"is_active boolean NOT NULL",
			// Added by #1103 with consumables.
			"is_consumable boolean NOT NULL",
			"is_sold boolean NOT NULL",
			"is_stored boolean NOT NULL",
			"name character varying(100) NOT NULL",
			"org_id uuid NOT NULL",
			"recipe_minutes numeric(8,2) NULL",
			"recipe_yield numeric(14,4) NULL",
			"updated_at timestamp with time zone NOT NULL",
			// Added by #1321 with vat.
			"vat_rate numeric(5,2) NULL",
		},
		"recipe_lines": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"input_product_id uuid NOT NULL",
			"product_id uuid NOT NULL",
			"quantity numeric(14,4) NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"product_point_prices": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"kind character varying(10) NOT NULL",
			"point_id uuid NOT NULL",
			"price numeric(10,2) NULL",
			"product_id uuid NOT NULL",
			"starts_on date NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"stock_balances": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"internal_price numeric(14,6) NULL",
			// Added by #1147 with sales.
			"is_internal boolean NOT NULL",
			"last_in_at timestamp with time zone NOT NULL",
			// Added by #1313 with month_economics.
			"made_price numeric(14,6) NULL",
			// Added by #1320 with vat.
			"made_vat numeric(14,6) NOT NULL",
			"point_id uuid NOT NULL",
			"product_id uuid NOT NULL",
			"quantity numeric(14,4) NOT NULL",
			"unit_price numeric(14,6) NOT NULL",
			"unit_vat numeric(14,6) NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

// cataloguePool is peoplePool with a category and three cards: flour (an ingredient), bread (a
// product with a recipe) and milk (both).
func cataloguePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := peoplePool(t)
	ctx := context.Background()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, []any{catalogueCategoryID, peopleOrgID}},
		{`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`,
			[]any{catalogueFlourID, peopleOrgID, catalogueCategoryID}},
		{`INSERT INTO products (id, org_id, category_id, name, base_unit, is_sold, recipe_yield,
			recipe_minutes, created_at, updated_at)
			VALUES ($1, $2, $3, 'Bread', 'pcs', true, 10, 90, now(), now())`,
			[]any{catalogueBreadID, peopleOrgID, catalogueCategoryID}},
		{`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, created_at,
			updated_at) VALUES ($1, $2, $3, 'Milk', 'ml', true, true, now(), now())`,
			[]any{catalogueMilkID, peopleOrgID, catalogueCategoryID}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("%s: %v", stmt.sql, err)
		}
	}
	return pool
}

func TestProductCategoryChecks(t *testing.T) {
	p := cataloguePool(t)
	if _, err := p.Exec(context.Background(), accessInsertOrg, catalogueOtherOrgID); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, now(), now())`
	assertAccepted(t, p, true, "another name", insert, peopleOrgID, "Dairy")
	assertAccepted(t, p, false, "the same name in other letters", insert, peopleOrgID, "BAKERY")
	assertAccepted(t, p, true, "the same name in another organisation", insert, catalogueOtherOrgID, "Bakery")
	assertAccepted(t, p, false, "a category of an unknown organisation", insert, peopleUserID, "Cups")
}

func TestProductChecks(t *testing.T) {
	p := cataloguePool(t)
	if _, err := p.Exec(context.Background(), accessInsertOrg, catalogueOtherOrgID); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold,
		recipe_yield, recipe_minutes, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'g', $4, $5, $6, $7, now(), now())`
	ok := func(want bool, what string, org, name string, stored, sold bool, yield, minutes any) {
		t.Helper()
		assertAccepted(t, p, want, what, insert, org, catalogueCategoryID, name, stored, sold, yield, minutes)
	}
	ok(true, "an ingredient", peopleOrgID, "Sugar", true, false, nil, nil)
	ok(true, "a product", peopleOrgID, "Cake", false, true, "1", "45.5")
	ok(true, "both marks", peopleOrgID, "Cream", true, true, "500", nil)
	ok(true, "no minutes to make", peopleOrgID, "Dough", true, false, "1000", "0")
	ok(true, "the same name in another organisation", catalogueOtherOrgID, "Flour", true, false, nil, nil)
	ok(false, "neither mark", peopleOrgID, "Nothing", false, false, nil, nil)
	ok(false, "the same name in other letters", peopleOrgID, "FLOUR", true, false, nil, nil)
	ok(false, "a yield of zero", peopleOrgID, "Zero", false, true, "0", nil)
	ok(false, "a negative yield", peopleOrgID, "Negative", false, true, "-1", nil)
	ok(false, "negative minutes", peopleOrgID, "Backwards", false, true, "1", "-1")
	assertAccepted(t, p, false, "an unknown category", insert, peopleOrgID, peopleOrgID, "Lost", true,
		false, nil, nil)
}

func TestRecipeLineChecks(t *testing.T) {
	p := cataloguePool(t)
	const insert = `INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, now(), now())`
	assertAccepted(t, p, true, "an input", insert, catalogueBreadID, catalogueFlourID, "5000")
	assertAccepted(t, p, true, "a fractional quantity", insert, catalogueBreadID, catalogueMilkID, "0.0001")
	assertAccepted(t, p, false, "the same input twice", insert, catalogueBreadID, catalogueFlourID, "10")
	assertAccepted(t, p, false, "the card itself", insert, catalogueFlourID, catalogueFlourID, "10")
	assertAccepted(t, p, false, "a quantity of zero", insert, catalogueMilkID, catalogueFlourID, "0")
	assertAccepted(t, p, false, "a negative quantity", insert, catalogueMilkID, catalogueFlourID, "-1")
	assertAccepted(t, p, false, "an unknown input", insert, catalogueMilkID, peopleOrgID, "1")
}

func TestProductPointPriceChecks(t *testing.T) {
	p := cataloguePool(t)
	const insert = `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, now(), now())`
	ok := func(want bool, what string, product, point, kind string, price any, day string) {
		t.Helper()
		assertAccepted(t, p, want, what, insert, product, point, kind, price, day)
	}
	ok(true, "an external price", catalogueBreadID, peoplePointID, "external", "3.50", "2026-01-01")
	ok(true, "an internal price of the same card", catalogueBreadID, peoplePointID, "internal", "1.20", "2026-01-01")
	ok(true, "a change from another day", catalogueBreadID, peoplePointID, "external", "3.90", "2026-02-01")
	ok(true, "no price from a day", catalogueBreadID, peoplePointID, "external", nil, "2026-03-01")
	ok(true, "a price of zero", catalogueMilkID, peoplePointID, "external", "0", "2026-01-01")
	ok(false, "a second row of a kind on the same day", catalogueBreadID, peoplePointID, "external", "4", "2026-01-01")
	ok(false, "a negative price", catalogueMilkID, peoplePointID, "internal", "-0.01", "2026-01-01")
	ok(false, "an unknown kind", catalogueMilkID, peoplePointID, "business", "1", "2026-01-01")
	ok(false, "an unknown point", catalogueMilkID, peopleOrgID, "external", "1", "2026-04-01")
}

func TestStockBalanceChecks(t *testing.T) {
	p := cataloguePool(t)
	const insert = `INSERT INTO stock_balances (id, point_id, product_id, unit_price, internal_price, quantity,
		last_in_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, now(), now(), now())`
	ok := func(want bool, what string, product string, unit string, internal any, quantity string) {
		t.Helper()
		assertAccepted(t, p, want, what, insert, peoplePointID, product, unit, internal, quantity)
	}
	ok(true, "a batch", catalogueFlourID, "0.008490", nil, "25000")
	ok(true, "the same product at another price", catalogueFlourID, "0.009000", nil, "1000")
	ok(true, "the same price with an internal price", catalogueFlourID, "0.008490", "0.010000", "500")
	ok(true, "a negative balance", catalogueMilkID, "0.001200", nil, "-250.5")
	ok(false, "the same price again", catalogueFlourID, "0.008490", nil, "1")
	ok(false, "the same prices again", catalogueFlourID, "0.008490", "0.010000", "1")
	ok(false, "an unknown product", peopleOrgID, "0.001", nil, "1")
	// The same prices from an own point are a batch of their own: is_internal is a part of the key (#1148).
	assertAccepted(t, p, true, "the same prices from an own point", `INSERT INTO stock_balances (id, point_id,
		product_id, unit_price, internal_price, is_internal, quantity, last_in_at, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 0.008490, 0.010000, true, 5, now(), now(), now())`,
		peoplePointID, catalogueFlourID)

	var price string
	if err := p.QueryRow(context.Background(), `SELECT unit_price::text FROM stock_balances
		WHERE product_id = $1 AND quantity = 25000`, catalogueFlourID).Scan(&price); err != nil {
		t.Fatal(err)
	}
	if price != "0.008490" {
		t.Errorf("unit_price = %s, want the price of a gram in six decimals 0.008490", price)
	}
}

// Up adds the five tables beside existing data, which it leaves as it was, on an empty database and
// on a seeded one; Down drops them, with any card entered since, and keeps the rest; Up again
// succeeds.
func TestCatalogueUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { catalogueUpAndDown(t, seeded) })
	}
}

func catalogueUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 16); err != nil {
		t.Fatalf("UpTo(16): %v", err)
	}
	exec := func(when, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %s: %v", when, sql, err)
		}
	}
	if seeded {
		exec("before the migration", accessInsertOrg, peopleOrgID)
		exec("before the migration", `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at,
			updated_at) VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`,
			peoplePointID, peopleOrgID)
		exec("before the migration", `INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Rent', now(), now())`, peopleOrgID)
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
			WHERE table_schema = 'public' AND table_name = ANY($1)`, catalogueTables).Scan(&n); err != nil {
			t.Fatalf("tables: %v", err)
		}
		return n
	}
	before := map[string]int{"organisations": count("organisations"), "points": count("points"),
		"cost_categories": count("cost_categories")}
	kept := func(when string) {
		t.Helper()
		for table, n := range before {
			if got := count(table); got != n {
				t.Errorf("%s: %s has %d rows, want %d", when, table, got, n)
			}
		}
	}

	if _, err := provider.UpTo(ctx, 17); err != nil {
		t.Fatalf("UpTo(17): %v", err)
	}
	if n := tables(); n != len(catalogueTables) {
		t.Errorf("after Up %d of the %d catalogue tables exist", n, len(catalogueTables))
	}
	for _, table := range catalogueTables {
		if count(table) != 0 {
			t.Errorf("Up wrote into %s; no data is migrated", table)
		}
	}
	kept("after Up")

	if seeded {
		exec("after Up", `INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec("after Up", `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at,
			updated_at) VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`,
			catalogueFlourID, peopleOrgID, catalogueCategoryID)
		exec("after Up", `INSERT INTO products (id, org_id, category_id, name, base_unit, is_sold, recipe_yield,
			created_at, updated_at) VALUES ($1, $2, $3, 'Bread', 'pcs', true, 10, now(), now())`,
			catalogueBreadID, peopleOrgID, catalogueCategoryID)
		exec("after Up", `INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 5000, now(), now())`, catalogueBreadID, catalogueFlourID)
		exec("after Up", `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'external', 3.5, '2026-01-01', now(), now())`,
			catalogueBreadID, peoplePointID)
		exec("after Up", `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.00849, 25000, now(), now(), now())`,
			peoplePointID, catalogueFlourID)
	}

	if _, err := provider.DownTo(ctx, 16); err != nil {
		t.Fatalf("DownTo(16): %v", err)
	}
	if n := tables(); n != 0 {
		t.Errorf("after Down %d catalogue tables are left", n)
	}
	kept("after Down")

	if _, err := provider.UpTo(ctx, 17); err != nil {
		t.Fatalf("UpTo(17) again: %v", err)
	}
	if n := tables(); n != len(catalogueTables) {
		t.Errorf("after Up again %d of the %d catalogue tables exist", n, len(catalogueTables))
	}
	kept("after Up again")
}
