package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// What is inside one piece of a card, #988 (story #985): products.content_quantity and
// content_unit. See docs/operations/catalog/products.md and units.md#what-is-inside-a-pack.

// The database refuses a quantity of zero or below, one column without the other, and a unit other
// than g, ml or pcs (#1402).
func TestPackContentsChecks(t *testing.T) {
	p := cataloguePool(t)
	const set = `UPDATE products SET content_quantity = $2, content_unit = $3 WHERE id = $1`
	assertAccepted(t, p, true, "1000 g", set, catalogueBreadID, "1000", "g")
	assertAccepted(t, p, true, "330 ml", set, catalogueBreadID, "330", "ml")
	assertAccepted(t, p, true, "20 pieces", set, catalogueBreadID, "20", "pcs")
	assertAccepted(t, p, true, "not said", set, catalogueBreadID, nil, nil)
	assertAccepted(t, p, false, "a quantity of zero", set, catalogueBreadID, "0", "g")
	assertAccepted(t, p, false, "a quantity below zero", set, catalogueBreadID, "-1", "g")
	assertAccepted(t, p, false, "a quantity without a unit", set, catalogueBreadID, "1000", nil)
	assertAccepted(t, p, false, "a unit without a quantity", set, catalogueBreadID, nil, "g")
	assertAccepted(t, p, false, "kilograms as the unit", set, catalogueBreadID, "1", "kg")
}

// Up then Down then Up succeeds on an empty database and on one with cards, keeping them; every
// existing card has no contents.
func TestPackContentsUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { packContentsUpAndDown(t, seeded) })
	}
}

func packContentsUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 27); err != nil {
		t.Fatalf("UpTo(27): %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if seeded {
		exec(accessInsertOrg, peopleOrgID)
		exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now()),
			($4, $2, $3, 'Milk pack', 'pcs', true, now(), now())`,
			catalogueFlourID, peopleOrgID, catalogueCategoryID, catalogueMilkID)
	}
	cards := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(id || ':' || name || ':' || base_unit, ','
			ORDER BY id), '') FROM products`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := cards()
	kept := func(when string) {
		t.Helper()
		if got := cards(); got != before {
			t.Errorf("%s: cards = %q, want %q", when, got, before)
		}
	}
	noContents := func(when string) {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM products
			WHERE content_quantity IS NOT NULL OR content_unit IS NOT NULL`).Scan(&n); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if n != 0 {
			t.Errorf("%s: %d cards have contents, want none", when, n)
		}
	}

	if _, err := provider.UpTo(ctx, 28); err != nil {
		t.Fatalf("UpTo(28): %v", err)
	}
	kept("after Up")
	noContents("after Up")
	if seeded {
		exec(`UPDATE products SET content_quantity = 1000, content_unit = 'ml' WHERE id = $1`, catalogueMilkID)
	}
	if _, err := provider.DownTo(ctx, 27); err != nil {
		t.Fatalf("DownTo(27): %v", err)
	}
	kept("after Down")
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'products' AND column_name IN ('content_quantity', 'content_unit')`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("after Down products has %d content columns, want none", n)
	}
	if _, err := provider.UpTo(ctx, 28); err != nil {
		t.Fatalf("UpTo(28) again: %v", err)
	}
	kept("after Up again")
	noContents("after Up again")
}
