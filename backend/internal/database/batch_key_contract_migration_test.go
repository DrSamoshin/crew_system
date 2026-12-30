package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// Goods from own points, contract (#1148, story #1101): a batch is keyed by five columns only. See
// docs/operations/stock/stock-balances.md.

// Up drops the four-column key and keeps the five-column one, so goods from an own point at the point's
// own prices are a batch of their own; Down recreates the four-column key while no two batches differ only
// by is_internal, and fails, losing nothing, once they do; Up again succeeds. On an empty database and on
// one with batches.
func TestBatchKeyContractUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { batchKeyContractUpAndDown(t, seeded) })
	}
}

func batchKeyContractUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 37); err != nil {
		t.Fatalf("UpTo(37): %v", err)
	}
	exec := func(sql string, args ...any) error {
		t.Helper()
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	must := func(sql string, args ...any) {
		t.Helper()
		if err := exec(sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	text := func(sql string) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	// The unique keys of stock_balances by their columns, sorted.
	keys := func() string {
		t.Helper()
		return text(`SELECT coalesce(string_agg(cols, ' | ' ORDER BY cols), '') FROM (
			SELECT (SELECT string_agg(a.attname, ',' ORDER BY k.ord)
			        FROM unnest(i.indkey::int2[]) WITH ORDINALITY AS k (attnum, ord)
			        JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum) AS cols
			FROM pg_index i WHERE i.indrelid = 'stock_balances'::regclass AND i.indisunique AND NOT i.indisprimary) u`)
	}
	const four = "point_id,product_id,unit_price,internal_price"
	const five = four + ",is_internal"
	const batch = `INSERT INTO stock_balances (id, point_id, product_id, unit_price, internal_price, is_internal,
		quantity, last_in_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.00849, NULL, $3, $4,
		now(), now(), now())`
	if seeded {
		must(accessInsertOrg, peopleOrgID)
		must(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
		must(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		must(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
		must(batch, peoplePointID, catalogueFlourID, false, 25000)
		// Before the contract the four-column key refuses goods from an own point at the same prices.
		if err := exec(batch, peoplePointID, catalogueFlourID, true, 10); err == nil {
			t.Error("before Up: a batch differing only by is_internal was accepted")
		}
	}
	balances := func() string {
		return text(`SELECT coalesce(string_agg(quantity::text, ',' ORDER BY quantity), '') FROM stock_balances`)
	}
	if got := keys(); got != four+" | "+five {
		t.Errorf("before Up: keys = %q", got)
	}
	before := balances()

	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 38); err != nil {
			t.Fatalf("%s: UpTo(38): %v", step, err)
		}
		if got := keys(); got != five {
			t.Errorf("%s: keys = %q, want only %q", step, got, five)
		}
		if got := balances(); got != before {
			t.Errorf("%s: balances = %q, want %q", step, got, before)
		}
		if step == "Up again" {
			break
		}
		if _, err := provider.DownTo(ctx, 37); err != nil {
			t.Fatalf("DownTo(37): %v", err)
		}
		if got := keys(); got != four+" | "+five {
			t.Errorf("after Down: keys = %q, want both", got)
		}
		if got := balances(); got != before {
			t.Errorf("after Down: balances = %q, want %q", got, before)
		}
	}
	if !seeded {
		return
	}
	// After the contract goods from an own point at the same prices are a batch of their own, and the
	// five-column key still tops the same batch up.
	must(batch, peoplePointID, catalogueFlourID, true, 10)
	if err := exec(batch, peoplePointID, catalogueFlourID, true, 1); err == nil {
		t.Error("a second batch with the same five columns was accepted")
	}
	// Down then fails and loses nothing.
	if _, err := provider.DownTo(ctx, 37); err == nil {
		t.Error("Down with two batches differing only by is_internal succeeded")
	}
	if got := balances(); got != "10.0000,25000.0000" {
		t.Errorf("after a failed Down balances = %q", got)
	}
	if got := keys(); got != five {
		t.Errorf("after a failed Down keys = %q, want only %q", got, five)
	}
}
