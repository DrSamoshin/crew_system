package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The VAT in what is in stock, contract (#1322, story #1318): a batch is told apart by the VAT in its prices too. See
// docs/operations/economics/point-economics.md#vat.

// Up drops the six-column key and keeps the one with the VAT, so two supplies at one price with different rates are two
// batches; Down recreates the six-column key while no two batches differ only by their VAT, and fails, losing nothing,
// once they do; Up again succeeds. On an empty database and on one with batches.
func TestVATKeyContractUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { vatKeyContractUpAndDown(t, seeded) })
	}
}

func vatKeyContractUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 44); err != nil {
		t.Fatalf("UpTo(44): %v", err)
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
	const six = "point_id,product_id,unit_price,internal_price,is_internal,made_price"
	const eight = six + ",unit_vat,made_vat"
	// Goods bought at 0.0121 with the VAT in it, and what they really cost: null for bought goods.
	const batch = `INSERT INTO stock_balances (id, point_id, product_id, unit_price, unit_vat, made_price, made_vat,
		quantity, last_in_at, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 0.0121, $3::text::numeric, $4::text::numeric, $5::text::numeric, $6, now(),
			now(), now())`
	if seeded {
		must(accessInsertOrg, peopleOrgID)
		must(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
		must(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		must(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
		must(batch, peoplePointID, catalogueFlourID, "0", nil, "0", 1000)
		must(batch, peoplePointID, catalogueFlourID, "0", "0.01", "0", 2000)
		// Before the contract the six-column key refuses the same price with VAT in it.
		if err := exec(batch, peoplePointID, catalogueFlourID, "0.0021", nil, "0", 10); err == nil {
			t.Error("before Up: a batch differing only by its VAT was accepted")
		}
	}
	balances := func() string {
		t.Helper()
		return text(`SELECT coalesce(string_agg(trim_scale(quantity)::text || '@' || trim_scale(unit_vat)::text || '/' ||
			trim_scale(made_vat)::text, ',' ORDER BY quantity), '') FROM stock_balances`)
	}
	if got := keys(); got != six+" | "+eight {
		t.Errorf("before Up: keys = %q", got)
	}
	before := balances()

	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 45); err != nil {
			t.Fatalf("%s: UpTo(45): %v", step, err)
		}
		if got := keys(); got != eight {
			t.Errorf("%s: keys = %q, want only %q", step, got, eight)
		}
		if got := balances(); got != before {
			t.Errorf("%s: balances = %q, want %q", step, got, before)
		}
		if step == "Up again" {
			break
		}
		if _, err := provider.DownTo(ctx, 44); err != nil {
			t.Fatalf("DownTo(44): %v", err)
		}
		if got := keys(); got != six+" | "+eight {
			t.Errorf("after Down: keys = %q, want both", got)
		}
		if got := balances(); got != before {
			t.Errorf("after Down: balances = %q, want %q", got, before)
		}
	}
	if !seeded {
		return
	}
	// After the contract each VAT is a batch of its own, and the key still holds one batch for each.
	must(batch, peoplePointID, catalogueFlourID, "0.0021", nil, "0", 10)
	must(batch, peoplePointID, catalogueFlourID, "0", "0.01", "0.001", 20)
	if err := exec(batch, peoplePointID, catalogueFlourID, "0.0021", nil, "0", 1); err == nil {
		t.Error("a second batch with the same VAT in its price was accepted")
	}
	if err := exec(batch, peoplePointID, catalogueFlourID, "0", "0.01", "0.001", 1); err == nil {
		t.Error("a second batch with the same VAT in its real cost was accepted")
	}
	// Down then fails and loses nothing.
	if _, err := provider.DownTo(ctx, 44); err == nil {
		t.Error("Down with batches differing only by their VAT succeeded")
	}
	if got := balances(); got != "10@0.0021/0,20@0/0.001,1000@0/0,2000@0/0" {
		t.Errorf("after a failed Down balances = %q", got)
	}
	if got := keys(); got != eight {
		t.Errorf("after a failed Down keys = %q, want only %q", got, eight)
	}
}
