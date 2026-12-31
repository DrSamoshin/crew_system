package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The VAT in what is in stock, expand (#1320, story #1318): the VAT in both prices of a batch and in both amounts of a
// movement, the rate of a supply, and the unique index with the VAT. See
// docs/operations/economics/point-economics.md#vat.

// Up then Down then Up succeeds on an empty database and on one with a batch and its supply: what is there has no VAT,
// the new index stands beside the key in force, the upsert of the running version on the six columns and the new one on
// the eight top up the same row, and Down drops what Up added and keeps every row.
func TestSupplyVATUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { supplyVATUpAndDown(t, seeded) })
	}
}

func supplyVATUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 43); err != nil {
		t.Fatalf("UpTo(43): %v", err)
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
	const supply = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id, occurred_on,
		created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 1000, 5, $3, '2026-12-27', now())`
	if seeded {
		exec(accessInsertOrg, peopleOrgID)
		exec(accessInsertUser, peopleUserID)
		exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
		exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
		exec(`INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 0.005, 1000, now(), now(), now())`, peoplePointID, catalogueFlourID)
		exec(supply, peoplePointID, catalogueFlourID, peopleUserID)
	}
	state := func() string {
		t.Helper()
		return text(`SELECT
			coalesce((SELECT string_agg(id || ':' || quantity::text, ',' ORDER BY id) FROM stock_balances), '') || '|' ||
			coalesce((SELECT string_agg(id || ':' || amount::text, ',' ORDER BY id) FROM stock_movements), '')`)
	}
	added := func() string {
		t.Helper()
		return text(`SELECT coalesce(string_agg(table_name || '.' || column_name, ',' ORDER BY table_name, column_name), '')
			FROM information_schema.columns WHERE table_schema = 'public' AND table_name IN ('stock_balances', 'stock_movements')
			AND column_name LIKE '%vat%'`)
	}
	index := func(name string) string {
		t.Helper()
		return text(`SELECT coalesce((SELECT indexdef FROM pg_indexes WHERE indexname = $1), '')`, name)
	}
	before := state()

	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 44); err != nil {
			t.Fatalf("%s: UpTo(44): %v", step, err)
		}
		if got := state(); got != before {
			t.Errorf("%s: rows = %q, want %q", step, got, before)
		}
		if got, want := added(), "stock_balances.made_vat,stock_balances.unit_vat,stock_movements.made_vat_amount,"+
			"stock_movements.vat_amount,stock_movements.vat_rate"; got != want {
			t.Errorf("%s: columns = %q, want %q", step, got, want)
		}
		if n := text(`SELECT ((SELECT count(*) FROM stock_balances WHERE unit_vat <> 0 OR made_vat <> 0)
			+ (SELECT count(*) FROM stock_movements WHERE vat_amount <> 0 OR made_vat_amount <> 0
				OR vat_rate IS NOT NULL))::text`); n != "0" {
			t.Errorf("%s: %s existing rows have a VAT, want none", step, n)
		}
		const want = "CREATE UNIQUE INDEX stock_balances_vat_identity_key ON public.stock_balances USING btree " +
			"(point_id, product_id, unit_price, internal_price, is_internal, made_price, unit_vat, made_vat) NULLS NOT DISTINCT"
		if got := index("stock_balances_vat_identity_key"); got != want {
			t.Errorf("%s: index =\n%s\nwant\n%s", step, got, want)
		}
		if index("stock_balances_made_identity_key") == "" {
			t.Errorf("%s: the six-column key is gone; the running version upserts on it", step)
		}
		if seeded && step == "Up" {
			for _, target := range []string{"", ", unit_vat, made_vat"} {
				exec(`INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at,
					created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.005, 500, now(), now(), now())
					ON CONFLICT (point_id, product_id, unit_price, internal_price, is_internal, made_price`+target+`)
					DO UPDATE SET quantity = stock_balances.quantity + EXCLUDED.quantity`, peoplePointID, catalogueFlourID)
			}
			if got := text(`SELECT string_agg(quantity::text, ',') FROM stock_balances`); got != "2000.0000" {
				t.Errorf("after both upserts batches = %s, want one of 2000.0000", got)
			}
			// The running version writes a supply without naming the new columns.
			exec(supply, peoplePointID, catalogueFlourID, peopleUserID)
			for _, rate := range []string{"-1", "100.01"} {
				if _, err := pool.Exec(ctx, `UPDATE stock_movements SET vat_rate = $1::text::numeric`, rate); err == nil {
					t.Errorf("a rate of %s was accepted", rate)
				}
			}
			before = state()
		}
		if step == "Up again" {
			break
		}
		if _, err := provider.DownTo(ctx, 43); err != nil {
			t.Fatalf("DownTo(43): %v", err)
		}
		if got := added(); got != "" {
			t.Errorf("after Down columns are left: %s", got)
		}
		if index("stock_balances_vat_identity_key") != "" || index("stock_balances_made_identity_key") == "" {
			t.Error("after Down the indexes are not as before")
		}
		if got := state(); got != before {
			t.Errorf("after Down rows = %q, want %q", got, before)
		}
	}
}
