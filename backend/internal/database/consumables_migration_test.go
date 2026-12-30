package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// Consumables, #1103 (story #1097): products.is_consumable with its two CHECKs, product_consumables and
// the movement type consumable. See docs/operations/catalog/products.md, consumables.md and
// docs/operations/stock/stock-movements.md.

const (
	consumableCupID = "00000000-0000-0000-0000-000000000e01"
	consumableLidID = "00000000-0000-0000-0000-000000000e02"
)

func TestConsumablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := []string{
		"consumable_id uuid NOT NULL",
		"created_at timestamp with time zone NOT NULL",
		"id uuid NOT NULL",
		"order_type character varying(10) NOT NULL",
		"product_id uuid NOT NULL",
		"quantity numeric(14,4) NOT NULL",
		"updated_at timestamp with time zone NOT NULL",
	}
	if got := columns(t, pool, "product_consumables"); !slices.Equal(got, want) {
		t.Errorf("product_consumables columns =\n%v\nwant\n%v", got, want)
	}
	if !slices.Contains(columns(t, pool, "products"), "is_consumable boolean NOT NULL") {
		t.Errorf("products has no is_consumable boolean NOT NULL: %v", columns(t, pool, "products"))
	}
}

// A card carries at least one mark, and Consumable alone; a new card is not a consumable by default.
func TestConsumableMarkChecks(t *testing.T) {
	p := cataloguePool(t)
	const insert = `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold,
		is_consumable, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, 'pcs', $4, $5, $6, now(), now())`
	ok := func(want bool, what string, stored, sold, consumable bool) {
		t.Helper()
		assertAccepted(t, p, want, what, insert, peopleOrgID, catalogueCategoryID, what, stored, sold, consumable)
	}
	ok(true, "a consumable", false, false, true)
	ok(true, "an ingredient", true, false, false)
	ok(true, "a product", false, true, false)
	ok(true, "an ingredient and a product", true, true, false)
	ok(false, "no mark", false, false, false)
	ok(false, "a consumable and an ingredient", true, false, true)
	ok(false, "a consumable and a product", false, true, true)
	ok(false, "all three marks", true, true, true)

	var consumable bool
	if err := p.QueryRow(context.Background(), `SELECT is_consumable FROM products WHERE id = $1`,
		catalogueFlourID).Scan(&consumable); err != nil {
		t.Fatal(err)
	}
	if consumable {
		t.Error("a card written without the mark is a consumable")
	}
}

// Four order types, a quantity above zero, one line per product, type and consumable; references hold;
// stock_movements takes the type consumable.
func TestProductConsumablesChecks(t *testing.T) {
	p := cataloguePool(t)
	ctx := context.Background()
	for id, name := range map[string]string{consumableCupID: "Cup", consumableLidID: "Lid"} {
		if _, err := p.Exec(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_consumable,
			created_at, updated_at) VALUES ($1, $2, $3, $4, 'pcs', true, now(), now())`,
			id, peopleOrgID, catalogueCategoryID, name); err != nil {
			t.Fatal(err)
		}
	}
	const insert = `INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())`
	for _, orderType := range []string{"on_site", "takeaway", "delivery", "to_stock"} {
		assertAccepted(t, p, true, orderType, insert, catalogueBreadID, orderType, consumableCupID, "1")
	}
	assertAccepted(t, p, true, "another consumable of the same type", insert, catalogueBreadID, "takeaway",
		consumableLidID, "0.5")
	assertAccepted(t, p, false, "the same consumable twice for a type", insert, catalogueBreadID, "takeaway",
		consumableCupID, "2")
	assertAccepted(t, p, false, "an unknown order type", insert, catalogueBreadID, "shipment", consumableLidID, "1")
	assertAccepted(t, p, false, "a quantity of zero", insert, catalogueMilkID, "takeaway", consumableLidID, "0")
	assertAccepted(t, p, false, "a negative quantity", insert, catalogueMilkID, "takeaway", consumableLidID, "-1")
	assertAccepted(t, p, false, "an unknown product", insert, peopleOrgID, "takeaway", consumableLidID, "1")
	assertAccepted(t, p, false, "an unknown consumable", insert, catalogueBreadID, "on_site", peopleOrgID, "1")

	const movement = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
		occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, $3, -1, -0.1, $4, '2026-12-30', now())`
	assertAccepted(t, p, true, "a consumable movement", movement, peoplePointID, consumableCupID, "consumable",
		peopleUserID)
	assertAccepted(t, p, true, "a converted_out, an earlier type", movement, peoplePointID, catalogueFlourID,
		"converted_out", peopleUserID)
	assertAccepted(t, p, false, "an unknown type", movement, peoplePointID, consumableCupID, "packed", peopleUserID)
}

// Up then Down then Up succeeds on an empty database and on one with cards and movements, keeping them; once a
// consumable card exists, or a consumable movement, Down fails and changes nothing.
func TestConsumablesUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { consumablesUpAndDown(t, seeded) })
	}
}

func consumablesUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 32); err != nil {
		t.Fatalf("UpTo(32): %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	const card = `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, created_at,
		updated_at) VALUES ($1, $2, $3, $4, 'g', $5, $6, now(), now())`
	const movement = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
		occurred_on, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, '2026-12-30', now())`
	if seeded {
		exec(accessInsertOrg, peopleOrgID)
		exec(accessInsertUser, peopleUserID)
		exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
		exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec(card, catalogueFlourID, peopleOrgID, catalogueCategoryID, "Flour", true, false)
		exec(card, catalogueBreadID, peopleOrgID, catalogueCategoryID, "Bread", false, true)
		exec(card, catalogueMilkID, peopleOrgID, catalogueCategoryID, "Milk", true, true)
		exec(movement, "00000000-0000-0000-0000-000000000e11", peoplePointID, catalogueFlourID, "supply", "1000",
			"2", peopleUserID)
		exec(movement, "00000000-0000-0000-0000-000000000e12", peoplePointID, catalogueFlourID, "converted_out",
			"-10", "-0.02", peopleUserID)
	}
	state := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT
			coalesce((SELECT string_agg(id || ':' || name || ':' || is_stored || ':' || is_sold, ',' ORDER BY id)
				FROM products), '') || '|' ||
			coalesce((SELECT string_agg(id || ':' || type || ':' || quantity::text, ',' ORDER BY id)
				FROM stock_movements), '')`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := state()
	kept := func(when string) {
		t.Helper()
		if got := state(); got != before {
			t.Errorf("%s: state = %q, want %q", when, got, before)
		}
	}
	noConsumables := func(when string) {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM products WHERE is_consumable`).Scan(&n); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if n != 0 {
			t.Errorf("%s: %d cards are consumables, want none", when, n)
		}
	}

	if _, err := provider.UpTo(ctx, 33); err != nil {
		t.Fatalf("UpTo(33): %v", err)
	}
	kept("after Up")
	noConsumables("after Up")
	if _, err := provider.DownTo(ctx, 32); err != nil {
		t.Fatalf("DownTo(32): %v", err)
	}
	kept("after Down")
	if _, err := provider.UpTo(ctx, 33); err != nil {
		t.Fatalf("UpTo(33) again: %v", err)
	}
	kept("after Up again")
	noConsumables("after Up again")
	if !seeded {
		return
	}

	refused := func(what string) {
		t.Helper()
		after := state()
		var lines int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM product_consumables`).Scan(&lines); err != nil {
			t.Fatal(err)
		}
		if _, err := provider.DownTo(ctx, 32); err == nil {
			t.Fatalf("Down succeeded with %s", what)
		}
		if got := state(); got != after {
			t.Errorf("%s: a refused Down changed the state: %q, want %q", what, got, after)
		}
		var linesAfter int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM product_consumables`).Scan(&linesAfter); err != nil {
			t.Fatalf("%s: product_consumables after a refused Down: %v", what, err)
		}
		if linesAfter != lines {
			t.Errorf("%s: a refused Down left %d lines of product_consumables, want %d", what, linesAfter, lines)
		}
		if v, err := provider.GetDBVersion(ctx); err != nil || v != 33 {
			t.Errorf("%s: after a refused Down the version is %d (%v), want 33", what, v, err)
		}
	}

	// A consumable movement on an ingredient: Down is refused by the type CHECK.
	exec(movement, "00000000-0000-0000-0000-000000000e13", peoplePointID, catalogueFlourID, "consumable", "-1",
		"-0.01", peopleUserID)
	refused("a consumable movement")
	exec(`DELETE FROM stock_movements WHERE type = 'consumable'`)

	// A consumable card with what goes with a product: Down is refused by the marks CHECK.
	exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_consumable, created_at, updated_at)
		VALUES ($1, $2, $3, 'Cup', 'pcs', true, now(), now())`, consumableCupID, peopleOrgID, catalogueCategoryID)
	exec(`INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, 'takeaway', $2, 1, now(), now())`, catalogueBreadID,
		consumableCupID)
	refused("a consumable card")
}
