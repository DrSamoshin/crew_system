package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The marks of a deleted card and of a count whose category is deleted (#1392). See
// docs/operations/catalog/products.md#rules and docs/operations/stock/inventories.md#inventories.

func TestDeletedCardsChecks(t *testing.T) {
	pool := cataloguePool(t)
	const insert = `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, deleted_at, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, $3, 'g', true, $4, now(), now())`
	const gone = "2027-01-02T10:00:00Z"
	assertAccepted(t, pool, false, "a card without a category", insert, peopleOrgID, nil, "Rye", nil)
	assertAccepted(t, pool, true, "a deleted card with its category", insert, peopleOrgID, catalogueCategoryID, "Rye", gone)
	assertAccepted(t, pool, true, "a deleted card without a category", insert, peopleOrgID, nil, "Rye", gone)
	assertAccepted(t, pool, true, "a new card with the name of deleted ones", insert, peopleOrgID, catalogueCategoryID, "Rye", nil)
	assertAccepted(t, pool, false, "a second card with the name", insert, peopleOrgID, catalogueCategoryID, "RYE", nil)

	const count = `INSERT INTO inventories (id, point_id, category_id, category_name, counted_on, created_by, applied_at,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, '2027-01-02', $4, $5, now(), now())`
	assertAccepted(t, pool, true, "an applied count of a deleted category", count, peoplePointID, nil, "Milk", peopleUserID, gone)
	assertAccepted(t, pool, false, "a count with both", count, peoplePointID, catalogueCategoryID, "Milk", peopleUserID, gone)
	assertAccepted(t, pool, false, "an open count of a deleted category", count, peoplePointID, nil, "Milk", peopleUserID, nil)
}

// Up changes no data. Down gives the former schema back while nothing was deleted, and once a card or a counted
// category was it fails and loses nothing.
func TestDeletedCardsUpAndDown(t *testing.T) {
	for name, c := range map[string]struct {
		change string
		fails  bool
	}{
		"nothing deleted":    {"", false},
		"a card deleted":     {`UPDATE products SET deleted_at = now()`, true},
		"a counted category": {`UPDATE inventories SET category_id = NULL, category_name = 'Bakery'`, true},
	} {
		t.Run(name, func(t *testing.T) { deletedCardsUpAndDown(t, c.change, c.fails) })
	}
}

func deletedCardsUpAndDown(t *testing.T, change string, fails bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 50); err != nil {
		t.Fatalf("UpTo(50): %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(accessInsertOrg, peopleOrgID)
	exec(accessInsertUser, peopleUserID)
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
	exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
		VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
	exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
	exec(`INSERT INTO inventories (id, point_id, category_id, counted_on, created_by, applied_at, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, '2026-12-27', $3, now(), now(), now())`, peoplePointID, catalogueCategoryID,
		peopleUserID)
	if _, err := provider.UpTo(ctx, 51); err != nil {
		t.Fatalf("UpTo(51): %v", err)
	}
	if n := rows(t, pool, `SELECT count(*) FROM products p, inventories i WHERE p.deleted_at IS NULL
		AND p.category_id = i.category_id AND i.category_name IS NULL`); n != 1 {
		t.Errorf("Up changed the card or the count")
	}
	if change != "" {
		exec(change)
	}
	_, err = provider.DownTo(ctx, 50)
	if (err != nil) != fails {
		t.Fatalf("DownTo(50): error %v, want one %v", err, fails)
	}
	if fails {
		if n := rows(t, pool, `SELECT (SELECT count(*) FROM products WHERE deleted_at IS NOT NULL)
			+ (SELECT count(*) FROM inventories WHERE category_name = 'Bakery')`); n != 1 {
			t.Errorf("the refused Down lost what was deleted")
		}
		return
	}
	if n := rows(t, pool, `SELECT count(*) FROM products p JOIN inventories i ON i.category_id = p.category_id`); n != 1 {
		t.Errorf("Down changed the card or the count")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 'FLOUR', 'g', true, now(), now())`, peopleOrgID,
		catalogueCategoryID); err == nil {
		t.Error("after Down a name is taken twice")
	}
	if _, err := provider.UpTo(ctx, 51); err != nil {
		t.Fatalf("UpTo(51) again: %v", err)
	}
}

func rows(t *testing.T, pool *pgxpool.Pool, sql string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}
