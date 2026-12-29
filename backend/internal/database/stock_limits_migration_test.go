package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// stock_limits, #1014 (story #1011). See docs/operations/supply/restocks.md#stock_limits.

func TestStockLimitsAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := []string{
		"created_at timestamp with time zone NOT NULL",
		"id uuid NOT NULL",
		"minimum numeric(14,4) NOT NULL",
		"point_id uuid NOT NULL",
		"product_id uuid NOT NULL",
		"up_to numeric(14,4) NOT NULL",
		"updated_at timestamp with time zone NOT NULL",
	}
	if got := columns(t, pool, "stock_limits"); !slices.Equal(got, want) {
		t.Errorf("stock_limits columns =\n%v\nwant\n%v", got, want)
	}
}

// The pair is unique; the minimum is above zero and what a restock brings it up to above the minimum.
func TestStockLimitChecks(t *testing.T) {
	p := cataloguePool(t)
	const insert = `INSERT INTO stock_limits (id, point_id, product_id, minimum, up_to, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())`
	assertAccepted(t, p, true, "5 kg up to 15 kg", insert, peoplePointID, catalogueFlourID, "5000", "15000")
	assertAccepted(t, p, false, "the same product at the point again", insert, peoplePointID, catalogueFlourID, "1", "2")
	assertAccepted(t, p, true, "another product", insert, peoplePointID, catalogueMilkID, "0.0001", "0.0002")
	assertAccepted(t, p, false, "a minimum of zero", insert, peoplePointID, catalogueBreadID, "0", "2")
	assertAccepted(t, p, false, "up to the minimum", insert, peoplePointID, catalogueBreadID, "2", "2")
	assertAccepted(t, p, false, "up to below the minimum", insert, peoplePointID, catalogueBreadID, "3", "2")
	assertAccepted(t, p, false, "an unknown point", insert, peopleOrgID, catalogueBreadID, "1", "2")
	assertAccepted(t, p, false, "an unknown product", insert, peoplePointID, peopleOrgID, "1", "2")
}

// Up then Down then Up of the table succeeds on an empty database and on one with limits.
func TestStockLimitsUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) {
			pool := newPool(t)
			ctx := context.Background()
			db := stdlib.OpenDBFromPool(pool)
			defer db.Close()
			provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
			if err != nil {
				t.Fatalf("provider: %v", err)
			}
			if _, err := provider.UpTo(ctx, 30); err != nil {
				t.Fatalf("UpTo(30): %v", err)
			}
			exec := func(sql string, args ...any) {
				t.Helper()
				if _, err := pool.Exec(ctx, sql, args...); err != nil {
					t.Fatalf("%s: %v", sql, err)
				}
			}
			if seeded {
				exec(accessInsertOrg, peopleOrgID)
				exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
					VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
				exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
					VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
				exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
					VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
				exec(`INSERT INTO stock_limits (id, point_id, product_id, minimum, up_to, created_at, updated_at)
					VALUES (gen_random_uuid(), $1, $2, 5000, 15000, now(), now())`, peoplePointID, catalogueFlourID)
			}
			if _, err := provider.DownTo(ctx, 29); err != nil {
				t.Fatalf("DownTo(29): %v", err)
			}
			var n int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
				WHERE table_name = 'stock_limits'`).Scan(&n); err != nil || n != 0 {
				t.Errorf("after Down stock_limits is there: %d %v", n, err)
			}
			if seeded {
				if err := pool.QueryRow(ctx, `SELECT count(*) FROM products`).Scan(&n); err != nil || n != 1 {
					t.Errorf("after Down the cards changed: %d %v", n, err)
				}
			}
			if _, err := provider.UpTo(ctx, 30); err != nil {
				t.Fatalf("UpTo(30) again: %v", err)
			}
		})
	}
}
