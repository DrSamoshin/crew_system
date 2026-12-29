package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// Conversion movements, #993 (story #986): the types converted_out and converted_in, and converts_id on
// stock_movements. See docs/operations/stock/stock-movements.md and conversion.md.

const insertConversionMovement = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount,
	user_id, converts_id, cancels_id, occurred_on, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, '2026-12-29', now())`

// The new types are taken and the earlier ones kept; converts_id is unique and refers to a movement.
func TestConversionMovementChecks(t *testing.T) {
	p := cataloguePool(t)
	id := func(n string) string { return "00000000-0000-0000-0000-000000000c" + n }
	ok := func(want bool, what, movement, product, kind, quantity, amount string, converts, cancels any) {
		t.Helper()
		assertAccepted(t, p, want, what, insertConversionMovement, movement, peoplePointID, product, kind, quantity,
			amount, peopleUserID, converts, cancels)
	}
	ok(true, "a supply, an earlier type", id("01"), catalogueBreadID, "supply", "2", "6", nil, nil)
	ok(true, "a pack opened", id("02"), catalogueBreadID, "converted_out", "-1", "-3", nil, nil)
	ok(true, "what it became", id("03"), catalogueMilkID, "converted_in", "1000", "3", id("02"), nil)
	ok(false, "a second movement from the same converted_out", id("04"), catalogueMilkID, "converted_in", "1", "0.01",
		id("02"), nil)
	ok(false, "from no movement", id("05"), catalogueMilkID, "converted_in", "1", "0.01", peopleOrgID, nil)
	ok(true, "the conversion cancelled", id("06"), catalogueBreadID, "converted_out", "1", "3", nil, id("02"))
	ok(true, "and what it became", id("07"), catalogueMilkID, "converted_in", "-1000", "-3", nil, id("03"))
	ok(true, "a refund, an earlier type", id("08"), catalogueBreadID, "refund", "1", "3", nil, nil)
	ok(false, "an unknown type", id("09"), catalogueBreadID, "converted", "1", "3", nil, nil)
}

// Up then Down then Up succeeds on an empty database and on one with movements, keeping them; once a
// conversion movement exists Down fails and changes nothing.
func TestConversionMovementsUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { conversionMovementsUpAndDown(t, seeded) })
	}
}

func conversionMovementsUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 28); err != nil {
		t.Fatalf("UpTo(28): %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000000c" + n }
	const movement = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
		cancels_id, occurred_on, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, '2026-12-29', now())`
	if seeded {
		exec(accessInsertOrg, peopleOrgID)
		exec(accessInsertUser, peopleUserID)
		exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
		exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
		exec(movement, id("11"), peoplePointID, catalogueFlourID, "supply", "1000", "2", peopleUserID, nil)
		exec(movement, id("12"), peoplePointID, catalogueFlourID, "supply_cancelled", "-1000", "-2", peopleUserID,
			id("11"))
		exec(movement, id("13"), peoplePointID, catalogueFlourID, "refund", "10", "0.02", peopleUserID, nil)
	}
	movements := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(id || ':' || type || ':' || quantity::text || ':' ||
			coalesce(cancels_id::text, ''), ',' ORDER BY id), '') FROM stock_movements`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := movements()
	kept := func(when string) {
		t.Helper()
		if got := movements(); got != before {
			t.Errorf("%s: movements = %q, want %q", when, got, before)
		}
	}
	noConverts := func(when string) {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM stock_movements WHERE converts_id IS NOT NULL`).
			Scan(&n); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if n != 0 {
			t.Errorf("%s: %d movements have converts_id, want none", when, n)
		}
	}

	if _, err := provider.UpTo(ctx, 29); err != nil {
		t.Fatalf("UpTo(29): %v", err)
	}
	kept("after Up")
	noConverts("after Up")
	if _, err := provider.DownTo(ctx, 28); err != nil {
		t.Fatalf("DownTo(28): %v", err)
	}
	kept("after Down")
	if _, err := provider.UpTo(ctx, 29); err != nil {
		t.Fatalf("UpTo(29) again: %v", err)
	}
	kept("after Up again")
	noConverts("after Up again")
	if !seeded {
		return
	}
	// A conversion: Down is refused and loses nothing.
	exec(movement, id("14"), peoplePointID, catalogueFlourID, "converted_out", "-10", "-0.02", peopleUserID, nil)
	exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id, converts_id,
		occurred_on, created_at) VALUES ($1, $2, $3, 'converted_in', 10, 0.02, $4, $5, '2026-12-29', now())`,
		id("15"), peoplePointID, catalogueFlourID, peopleUserID, id("14"))
	after := movements()
	if _, err := provider.DownTo(ctx, 28); err == nil {
		t.Fatal("Down succeeded with conversion movements")
	}
	if got := movements(); got != after {
		t.Errorf("a refused Down changed the movements: %q, want %q", got, after)
	}
	if v, err := provider.GetDBVersion(ctx); err != nil || v != 29 {
		t.Errorf("after a refused Down the version is %d (%v), want 29", v, err)
	}
}
