package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// What goods from an own point really cost, contract (#1316, story #1311): a batch is told apart by made_price
// too. See docs/operations/economics/point-economics.md#two-blocks-with-the-same-lines.

// Up drops the five-column key and keeps the one with made_price, so goods at one internal price and made at
// different costs are two batches; Down recreates the five-column key while no two batches differ only by
// made_price, and fails, losing nothing, once they do; Up again succeeds. On an empty database and on one with
// batches.
func TestMadePriceKeyContractUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { madePriceKeyContractUpAndDown(t, seeded) })
	}
}

func madePriceKeyContractUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 39); err != nil {
		t.Fatalf("UpTo(39): %v", err)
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
	const five = "point_id,product_id,unit_price,internal_price,is_internal"
	const six = five + ",made_price"
	// Goods from an own point accepted at 0.005, at what they really cost: null for goods received before.
	const batch = `INSERT INTO stock_balances (id, point_id, product_id, unit_price, internal_price, is_internal,
		made_price, quantity, last_in_at, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 0.005, NULL, true, $3::text::numeric, $4, now(), now(), now())`
	if seeded {
		must(accessInsertOrg, peopleOrgID)
		must(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
		must(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		must(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
		must(batch, peoplePointID, catalogueFlourID, nil, 1000)
		// Before the contract the five-column key refuses the same goods made at a known cost.
		if err := exec(batch, peoplePointID, catalogueFlourID, "0.002", 10); err == nil {
			t.Error("before Up: a batch differing only by made_price was accepted")
		}
	}
	balances := func() string {
		t.Helper()
		return text(`SELECT coalesce(string_agg(quantity::text || '@' || coalesce(made_price::text, '-'), ','
			ORDER BY quantity), '') FROM stock_balances`)
	}
	if got := keys(); got != five+" | "+six {
		t.Errorf("before Up: keys = %q", got)
	}
	before := balances()

	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 40); err != nil {
			t.Fatalf("%s: UpTo(40): %v", step, err)
		}
		if got := keys(); got != six {
			t.Errorf("%s: keys = %q, want only %q", step, got, six)
		}
		if got := balances(); got != before {
			t.Errorf("%s: balances = %q, want %q", step, got, before)
		}
		if step == "Up again" {
			break
		}
		if _, err := provider.DownTo(ctx, 39); err != nil {
			t.Fatalf("DownTo(39): %v", err)
		}
		if got := keys(); got != five+" | "+six {
			t.Errorf("after Down: keys = %q, want both", got)
		}
		if got := balances(); got != before {
			t.Errorf("after Down: balances = %q, want %q", got, before)
		}
	}
	if !seeded {
		return
	}
	// After the contract each cost of making is a batch of its own, and the key still holds one batch for each.
	must(batch, peoplePointID, catalogueFlourID, "0.002", 10)
	must(batch, peoplePointID, catalogueFlourID, "0.003", 20)
	for _, made := range []any{nil, "0.002"} {
		if err := exec(batch, peoplePointID, catalogueFlourID, made, 1); err == nil {
			t.Errorf("a second batch with the same six columns was accepted, made_price %v", made)
		}
	}
	// Down then fails and loses nothing.
	if _, err := provider.DownTo(ctx, 39); err == nil {
		t.Error("Down with batches differing only by made_price succeeded")
	}
	if got := balances(); got != "10.0000@0.002000,20.0000@0.003000,1000.0000@-" {
		t.Errorf("after a failed Down balances = %q", got)
	}
	if got := keys(); got != six {
		t.Errorf("after a failed Down keys = %q, want only %q", got, six)
	}
}
