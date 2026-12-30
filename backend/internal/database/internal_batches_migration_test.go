package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// Goods from own points, expand (#1147, story #1101): stock_balances.is_internal with the five-column
// unique index, and stock_movements.internal_amount. See docs/operations/stock/stock-balances.md and
// docs/operations/stock/stock-movements.md.

// Up then Down then Up succeeds on an empty database and on one with batches and movements: Up gives every
// existing batch is_internal false and every movement internal_amount 0, and adds the five-column index
// beside the four-column key; the batch upsert on the five columns tops up the same row; Down drops both
// columns and the index and keeps every row.
func TestInternalBatchesUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { internalBatchesUpAndDown(t, seeded) })
	}
}

func internalBatchesUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 36); err != nil {
		t.Fatalf("UpTo(36): %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	text := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	if seeded {
		exec(accessInsertOrg, peopleOrgID)
		exec(accessInsertUser, peopleUserID)
		exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
		exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
		// Two batches of one product: one bought, one made at the point with an internal price.
		exec(`INSERT INTO stock_balances (id, point_id, product_id, unit_price, internal_price, quantity, last_in_at,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.00849, NULL, 25000, now(), now(), now())`,
			peoplePointID, catalogueFlourID)
		exec(`INSERT INTO stock_balances (id, point_id, product_id, unit_price, internal_price, quantity, last_in_at,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.00849, 0.01, 1000, now(), now(), now())`,
			peoplePointID, catalogueFlourID)
		exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id, occurred_on,
			created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 25000, 212.25, $3, '2026-12-27', now())`,
			peoplePointID, catalogueFlourID, peopleUserID)
	}
	state := func() string {
		t.Helper()
		return text(`SELECT
			coalesce((SELECT string_agg(id || ':' || quantity::text, ',' ORDER BY id) FROM stock_balances), '') || '|' ||
			coalesce((SELECT string_agg(id || ':' || amount::text, ',' ORDER BY id) FROM stock_movements), '')`)
	}
	column := func(table, name string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2`, table, name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	index := func() string {
		t.Helper()
		return text(`SELECT coalesce((SELECT indexdef FROM pg_indexes WHERE indexname = 'stock_balances_identity_key'), '')`)
	}
	// The four-column key of 00017 stays through Up and Down: the running version upserts on it.
	oldKey := func() string {
		t.Helper()
		return text(`SELECT count(*)::text FROM pg_indexes WHERE tablename = 'stock_balances'
			AND indexdef LIKE '%(point_id, product_id, unit_price, internal_price) NULLS NOT DISTINCT'`)
	}
	before := state()

	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 37); err != nil {
			t.Fatalf("%s: UpTo(37): %v", step, err)
		}
		if got := state(); got != before {
			t.Errorf("%s: rows = %q, want %q", step, got, before)
		}
		if n := text(`SELECT count(*)::text FROM stock_balances WHERE is_internal`); n != "0" {
			t.Errorf("%s: %s batches are internal, want none", step, n)
		}
		if n := text(`SELECT count(*)::text FROM stock_movements WHERE internal_amount <> 0`); n != "0" {
			t.Errorf("%s: %s movements have an internal amount, want none", step, n)
		}
		const want = "CREATE UNIQUE INDEX stock_balances_identity_key ON public.stock_balances USING btree " +
			"(point_id, product_id, unit_price, internal_price, is_internal) NULLS NOT DISTINCT"
		if got := index(); got != want {
			t.Errorf("%s: index =\n%s\nwant\n%s", step, got, want)
		}
		if n := oldKey(); n != "1" {
			t.Errorf("%s: %s four-column keys, want 1", step, n)
		}
		if seeded && step == "Up" {
			// The batch upsert, on the five columns and writing false, tops up the bought batch.
			exec(`INSERT INTO stock_balances (id, point_id, product_id, unit_price, internal_price, is_internal,
				quantity, last_in_at, created_at, updated_at)
				VALUES (gen_random_uuid(), $1, $2, 0.00849, NULL, false, 5000, now(), now(), now())
				ON CONFLICT (point_id, product_id, unit_price, internal_price, is_internal)
				DO UPDATE SET quantity = stock_balances.quantity + EXCLUDED.quantity`, peoplePointID, catalogueFlourID)
			if got := text(`SELECT string_agg(quantity::text, ',' ORDER BY quantity) FROM stock_balances`); got != "1000.0000,30000.0000" {
				t.Errorf("after the upsert batches = %s, want 1000.0000,30000.0000", got)
			}
			// A batch written without it is the point's own.
			exec(`INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at,
				updated_at) VALUES (gen_random_uuid(), $1, $2, 0.009, 10, now(), now(), now())`,
				peoplePointID, catalogueFlourID)
			if n := text(`SELECT count(*)::text FROM stock_balances WHERE is_internal`); n != "0" {
				t.Errorf("a new batch is internal")
			}
			// A movement written without it takes 0.
			exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
				occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 10, 1, $3, '2026-12-28', now())`,
				peoplePointID, catalogueFlourID, peopleUserID)
			if n := text(`SELECT count(*)::text FROM stock_movements WHERE internal_amount <> 0`); n != "0" {
				t.Errorf("a new movement took an internal amount")
			}
			before = state()
		}
		if step == "Up again" {
			break
		}
		if _, err := provider.DownTo(ctx, 36); err != nil {
			t.Fatalf("DownTo(36): %v", err)
		}
		if column("stock_balances", "is_internal") != 0 || column("stock_movements", "internal_amount") != 0 {
			t.Error("after Down a column is left")
		}
		if index() != "" {
			t.Error("after Down the five-column index is left")
		}
		if n := oldKey(); n != "1" {
			t.Errorf("after Down %s four-column keys, want 1", n)
		}
		if got := state(); got != before {
			t.Errorf("after Down rows = %q, want %q", got, before)
		}
	}
}
