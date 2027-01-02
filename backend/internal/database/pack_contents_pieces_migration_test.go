package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// Pieces as what is inside one piece of a card, #1402: the check of products.content_unit is loosened.
// Up keeps what the cards say; Down restores the former check, and once a card says pieces it fails and
// loses nothing. See docs/operations/catalog/products.md.
func TestPackContentsPiecesUpAndDown(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 49); err != nil {
		t.Fatalf("UpTo(49): %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(accessInsertOrg, peopleOrgID)
	exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
		VALUES ($1, $2, 'Drinks', now(), now())`, catalogueCategoryID, peopleOrgID)
	exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, content_quantity, content_unit,
		created_at, updated_at) VALUES ($1, $2, $3, 'Box of tea', 'pcs', true, NULL, NULL, now(), now()),
		($4, $2, $3, 'Milk pack', 'pcs', true, 1000, 'ml', now(), now())`,
		catalogueFlourID, peopleOrgID, catalogueCategoryID, catalogueMilkID)
	says := func(when, id, want string) {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(content_quantity::text, '') || '|' || COALESCE(content_unit, '')
			FROM products WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if got != want {
			t.Errorf("%s: the card says %q, want %q", when, got, want)
		}
	}
	const pieces = `UPDATE products SET content_quantity = 20, content_unit = 'pcs' WHERE id = $1`
	refused := func(when string) {
		t.Helper()
		if _, err := pool.Exec(ctx, pieces, catalogueFlourID); err == nil {
			t.Errorf("%s: pieces were accepted", when)
		}
	}

	refused("before Up")
	if _, err := provider.UpTo(ctx, 50); err != nil {
		t.Fatalf("UpTo(50): %v", err)
	}
	says("after Up", catalogueMilkID, "1000.0000|ml")
	// No card says pieces yet: Down restores the former check.
	if _, err := provider.DownTo(ctx, 49); err != nil {
		t.Fatalf("DownTo(49): %v", err)
	}
	says("after Down", catalogueMilkID, "1000.0000|ml")
	refused("after Down")
	if _, err := provider.UpTo(ctx, 50); err != nil {
		t.Fatalf("UpTo(50) again: %v", err)
	}
	exec(pieces, catalogueFlourID)
	// A card says pieces: Down fails, and everything stays.
	if _, err := provider.DownTo(ctx, 49); err == nil {
		t.Error("Down succeeded with a card that says pieces")
	}
	says("after the refused Down", catalogueFlourID, "20.0000|pcs")
	says("after the refused Down", catalogueMilkID, "1000.0000|ml")
	exec(pieces, catalogueFlourID)
}
