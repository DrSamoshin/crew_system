package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The rate of a product's sales and of an order's line, expand (#1321, story #1318). See
// docs/operations/economics/point-economics.md#vat.

// Up then Down then Up succeeds with a product and an order's line there: neither gets a rate, the running version writes
// both without naming the column, a rate outside 0 to 100 is refused, and Down drops the columns and keeps the rows.
func TestSalesVATUpAndDown(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 45); err != nil {
		t.Fatalf("UpTo(45): %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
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
	const order = "00000000-0000-0000-0000-00000000e145"
	exec(accessInsertOrg, peopleOrgID)
	exec(accessInsertUser, peopleUserID)
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
	exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
		VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
	exec(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, created_by, created_at, updated_at)
		VALUES ($1, $2, 1, '2026-12-27', 'to_stock', 'point', 'open', $3, now(), now())`, order, peoplePointID, peopleUserID)
	// What the running version writes, named after the step it is written at.
	write := func(name string) {
		t.Helper()
		exec(`WITH p AS (INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
				VALUES (gen_random_uuid(), $1, $2, $3, 'pcs', true, now(), now()) RETURNING id)
			INSERT INTO order_lines (id, order_id, position, product_id, quantity, created_at)
			SELECT gen_random_uuid(), $4, 1, id, 1, now() FROM p`, peopleOrgID, catalogueCategoryID, name, order)
	}
	const (
		rows    = `SELECT (SELECT count(*) FROM products)::text || ' ' || (SELECT count(*) FROM order_lines)::text`
		columns = `SELECT count(*)::text FROM information_schema.columns WHERE table_schema = 'public'
			AND table_name IN ('products', 'order_lines') AND column_name = 'vat_rate'`
	)
	write("Bun")
	for _, step := range []struct{ name, rows string }{{"Up", "2 2"}, {"Up again", "3 3"}} {
		if _, err := provider.UpTo(ctx, 46); err != nil {
			t.Fatalf("%s: UpTo(46): %v", step.name, err)
		}
		write(step.name)
		if got := text(rows); got != step.rows {
			t.Errorf("%s: rows = %s, want %s", step.name, got, step.rows)
		}
		if got := text(columns); got != "2" {
			t.Errorf("%s: %s columns, want 2", step.name, got)
		}
		if got := text(`SELECT ((SELECT count(*) FROM products WHERE vat_rate IS NOT NULL)
			+ (SELECT count(*) FROM order_lines WHERE vat_rate IS NOT NULL))::text`); got != "0" {
			t.Errorf("%s: %s rows have a rate, want none", step.name, got)
		}
		for _, table := range []string{"products", "order_lines"} {
			for _, rate := range []string{"-1", "100.01"} {
				if _, err := pool.Exec(ctx, `UPDATE `+table+` SET vat_rate = `+rate); err == nil {
					t.Errorf("%s: a rate of %s was accepted in %s", step.name, rate, table)
				}
			}
		}
		if step.name == "Up again" {
			break
		}
		if _, err := provider.DownTo(ctx, 45); err != nil {
			t.Fatalf("DownTo(45): %v", err)
		}
		if got := text(columns); got != "0" {
			t.Errorf("after Down %s columns are left", got)
		}
		if got := text(rows); got != step.rows {
			t.Errorf("after Down rows = %s, want %s", got, step.rows)
		}
	}
}
