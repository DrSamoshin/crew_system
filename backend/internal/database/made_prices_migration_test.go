package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// What goods from an own point really cost, expand (#1313, story #1311): stock_balances.made_price with the
// six-column unique index, and stock_movements.made_amount. See
// docs/operations/economics/point-economics.md#two-blocks-with-the-same-lines.

// Up then Down then Up succeeds on an empty database and on one with batches and movements: both columns are
// null on every existing row, the new index stands beside the five-column key, the upsert of the running version
// on the five columns and the new one on the six top up the same row, and Down drops what Up added and keeps
// every row.
func TestMadePricesUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { madePricesUpAndDown(t, seeded) })
	}
}

func madePricesUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 38); err != nil {
		t.Fatalf("UpTo(38): %v", err)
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
		// A batch of goods from an own point, received with one price, and its receipt.
		exec(`INSERT INTO stock_balances (id, point_id, product_id, unit_price, is_internal, quantity, last_in_at,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.005, true, 1000, now(), now(), now())`,
			peoplePointID, catalogueFlourID)
		exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, internal_amount, user_id,
			occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'transfer_in', 1000, 5, 5, $3, '2026-12-27', now())`,
			peoplePointID, catalogueFlourID, peopleUserID)
	}
	state := func() string {
		t.Helper()
		return text(`SELECT
			coalesce((SELECT string_agg(id || ':' || quantity::text, ',' ORDER BY id) FROM stock_balances), '') || '|' ||
			coalesce((SELECT string_agg(id || ':' || amount::text, ',' ORDER BY id) FROM stock_movements), '')`)
	}
	columns := func() string {
		t.Helper()
		return text(`SELECT coalesce(string_agg(table_name || '.' || column_name, ',' ORDER BY table_name), '')
			FROM information_schema.columns WHERE table_schema = 'public' AND column_name IN ('made_price', 'made_amount')`)
	}
	index := func(name string) string {
		t.Helper()
		return text(`SELECT coalesce((SELECT indexdef FROM pg_indexes WHERE indexname = $1), '')`, name)
	}
	before := state()

	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 39); err != nil {
			t.Fatalf("%s: UpTo(39): %v", step, err)
		}
		if got := state(); got != before {
			t.Errorf("%s: rows = %q, want %q", step, got, before)
		}
		if got := columns(); got != "stock_balances.made_price,stock_movements.made_amount" {
			t.Errorf("%s: columns = %q", step, got)
		}
		if n := text(`SELECT ((SELECT count(*) FROM stock_balances WHERE made_price IS NOT NULL)
			+ (SELECT count(*) FROM stock_movements WHERE made_amount IS NOT NULL))::text`); n != "0" {
			t.Errorf("%s: %s existing rows know what they really cost, want none", step, n)
		}
		const want = "CREATE UNIQUE INDEX stock_balances_made_identity_key ON public.stock_balances USING btree " +
			"(point_id, product_id, unit_price, internal_price, is_internal, made_price) NULLS NOT DISTINCT"
		if got := index("stock_balances_made_identity_key"); got != want {
			t.Errorf("%s: index =\n%s\nwant\n%s", step, got, want)
		}
		if index("stock_balances_identity_key") == "" {
			t.Errorf("%s: the five-column key is gone; the running version upserts on it", step)
		}
		if seeded && step == "Up" {
			for _, target := range []string{"", ", made_price"} {
				exec(`INSERT INTO stock_balances (id, point_id, product_id, unit_price, is_internal, quantity, last_in_at,
					created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.005, true, 500, now(), now(), now())
					ON CONFLICT (point_id, product_id, unit_price, internal_price, is_internal`+target+`)
					DO UPDATE SET quantity = stock_balances.quantity + EXCLUDED.quantity`, peoplePointID, catalogueFlourID)
			}
			if got := text(`SELECT string_agg(quantity::text, ',') FROM stock_balances`); got != "2000.0000" {
				t.Errorf("after both upserts batches = %s, want one of 2000.0000", got)
			}
			before = state()
		}
		if step == "Up again" {
			break
		}
		if _, err := provider.DownTo(ctx, 38); err != nil {
			t.Fatalf("DownTo(38): %v", err)
		}
		if got := columns(); got != "" {
			t.Errorf("after Down columns are left: %s", got)
		}
		if index("stock_balances_made_identity_key") != "" || index("stock_balances_identity_key") == "" {
			t.Error("after Down the indexes are not as before")
		}
		if got := state(); got != before {
			t.Errorf("after Down rows = %q, want %q", got, before)
		}
	}
}
