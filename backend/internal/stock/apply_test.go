package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Applying a count (#784). See docs/operations/stock/inventory.md#what-the-difference-costs.

// card adds an active ingredient to the fixture's Bakery.
func card(t *testing.T, pool *pgxpool.Pool, name, unit string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO products (id, org_id, category_id, name, base_unit,
			is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, category_id, $2, $3, true, now(), now() FROM products WHERE name = 'flour'
		RETURNING id`, orgID, name, unit).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestApplyingACountWritesItsDifferences(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.inventory.edit")
	manager := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.inventory.view",
		"point.prices.view")
	point := uuid(t, mira)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	sugar, salt, yeast := card(t, pool, "sugar", "g"), card(t, pool, "salt", "g"), card(t, pool, "yeast", "g")
	supply := func(product pgtype.UUID, quantity, price string, at time.Duration) {
		t.Helper()
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: product, Type: MoveSupply, Day: day("2026-12-26")},
			dec(quantity), dec(price), nil, now.Add(-at)); err != nil {
			t.Fatal(err)
		}
	}
	supply(flour, "1000", "0.001", 3*time.Hour)
	supply(flour, "1000", "0.002", 2*time.Hour)
	supply(sugar, "1000", "0.003", 2*time.Hour)
	supply(salt, "100", "0.0005", 2*time.Hour)

	c, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	save := func(product pgtype.UUID, d LineDraft) {
		t.Helper()
		if _, err := SaveCountLine(ctx, pool, s, point, c.ID, product, d, now); err != nil {
			t.Fatal(err)
		}
	}
	save(flour, LineDraft{Counted: "1.5", Unit: "kg"})                        // 500 short
	save(sugar, LineDraft{Counted: "1200", Unit: "g"})                        // 200 over
	save(salt, LineDraft{Counted: "100", Unit: "g"})                          // agrees
	save(croissant, LineDraft{Counted: "10", Unit: "pcs", UnitPrice: "2.50"}) // opening

	// Before applying: the sums, openings apart, and how many were left empty.
	open, err := ReadCount(ctx, pool, manager, point, c.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if open.NotCounted != 1 || open.Shortage != "0.50" || open.Surplus != "0.60" || open.Difference != "0.10" ||
		open.Opening != "25.00" {
		t.Errorf("before applying = %+v", open)
	}
	if l := lineOf(open, flour); l.Cost != "-0.50" || l.Opening {
		t.Errorf("flour before applying = %+v", l)
	}
	if l := lineOf(open, croissant); l.Cost != "25.00" || !l.Opening {
		t.Errorf("croissant before applying = %+v", l)
	}
	if l := lineOf(open, yeast); l.Counted != "" || l.Cost != "" {
		t.Errorf("yeast left empty = %+v", l)
	}
	// Without prices.view no cost and no sum, but how many were left empty.
	if got, err := ReadCount(ctx, pool, s, point, c.ID, now); err != nil || got.Shortage != "" || got.Opening != "" ||
		lineOf(got, flour).Cost != "" || got.NotCounted != 1 {
		t.Errorf("without prices.view = %+v %v", got, err)
	}

	// Whoever holds inventory.edit applies it, without a right to prices.
	applied, err := ApplyCount(ctx, pool, s, point, c.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if applied.AppliedAt == nil || lineOf(applied, flour).Expected != "2000.0000" {
		t.Errorf("applied = %+v", applied)
	}
	// A shortage goes out oldest first; a surplus comes in at the last price; the opening at its price.
	if got := stockOf(t, pool, point, flour); got != "0.001000×500.0000,0.002000×1000.0000" {
		t.Errorf("flour = %s", got)
	}
	if got := stockOf(t, pool, point, sugar); got != "0.003000×1200.0000" {
		t.Errorf("sugar = %s", got)
	}
	if got := stockOf(t, pool, point, croissant); got != "2.500000×10.0000" {
		t.Errorf("croissant = %s", got)
	}
	if got := stockOf(t, pool, point, salt); got != "0.000500×100.0000" {
		t.Errorf("salt = %s", got)
	}
	if got := stockOf(t, pool, point, yeast); got != "" {
		t.Errorf("yeast = %s", got)
	}
	// Each difference is a movement of the count on its day; the line that agrees writes none.
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE inventory_id IS NOT NULL
		AND occurred_on = '2026-12-27'`); n != 3 {
		t.Errorf("movements of the count = %d, want 3", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'inventory' AND quantity = -500
		AND amount = -0.5 OR type = 'inventory' AND quantity = 200 AND amount = 0.6
		OR type = 'opening' AND quantity = 10 AND amount = 25`); n != 3 {
		t.Errorf("movements with their amounts = %d, want 3", n)
	}
	// What should have been there is kept on every line with a quantity.
	if n := countRows(t, pool, `SELECT count(*) FROM inventory_lines WHERE expected IS NOT NULL`); n != 4 {
		t.Errorf("lines with expected = %d, want 4", n)
	}
	// An applied count answers what it wrote.
	got, err := ReadCount(ctx, pool, manager, point, c.ID, now.Add(time.Hour))
	if err != nil || got.Shortage != "0.50" || got.Surplus != "0.60" || got.Difference != "0.10" ||
		got.Opening != "25.00" || lineOf(got, croissant).Cost != "25.00" || !lineOf(got, croissant).Opening ||
		lineOf(got, salt).Cost != "0.00" || lineOf(got, flour).Expected != "2000.0000" {
		t.Errorf("the applied count = %+v %v", got, err)
	}
	// It is not applied twice nor edited.
	if _, err := ApplyCount(ctx, pool, s, point, c.ID, now); !errors.Is(err, ErrCountApplied) {
		t.Errorf("applied twice: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'applyCount'
		AND payload::text LIKE '%stock_movements/%' AND payload::text LIKE '%stock_balances/%'`); n != 1 {
		t.Errorf("audit records = %d, want 1", n)
	}
	// Without inventory.edit it is not applied.
	c2, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyCount(ctx, pool, manager, point, c2.ID, now); err == nil {
		t.Error("applied with inventory.view")
	}
}

func TestAProductWithNoPriceNeedsOneToBeApplied(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.inventory.edit")
	point := uuid(t, mira)
	croissant := productID(t, pool, "Croissant")
	c, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, croissant, LineDraft{Counted: "5", Unit: "pcs"}, now); err != nil {
		t.Fatal(err)
	}
	_, err = ApplyCount(ctx, pool, s, point, c.ID, now)
	var named *CountPriceError
	if !errors.Is(err, ErrCountPriceMissing) || !errors.As(err, &named) || len(named.Products) != 1 ||
		named.Products[0].Name != "Croissant" {
		t.Fatalf("an opening with no price: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM inventories WHERE applied_at IS NULL`); n != 1 {
		t.Error("the count was applied")
	}
	// A card hidden since its line was saved is not touched.
	sugar := card(t, pool, "sugar", "g")
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, sugar, LineDraft{Counted: "5", Unit: "g"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE products SET is_active = false WHERE id = $1`, sugar); err != nil {
		t.Fatal(err)
	}
	// Zero found of a product never had agrees and needs no price.
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, croissant, LineDraft{Counted: "0", Unit: "pcs"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyCount(ctx, pool, s, point, c.ID, now); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements`); n != 0 {
		t.Errorf("movements = %d, want none", n)
	}
}

func TestAnOpeningPaysWhatWasTakenBeforeIt(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.inventory.edit")
	point := uuid(t, mira)
	croissant := productID(t, pool, "Croissant")
	if _, _, err := Take(ctx, q, Move{PointID: point, ProductID: croissant, Type: MoveInventory,
		Day: day("2026-12-26")}, dec("3"), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	c, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, croissant, LineDraft{Counted: "2", Unit: "pcs",
		UnitPrice: "1.50"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyCount(ctx, pool, s, point, c.ID, now); err != nil {
		t.Fatal(err)
	}
	if got := stockOf(t, pool, point, croissant); got != "1.500000×2.0000" {
		t.Errorf("croissant = %s", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'opening' AND quantity = 5
		AND amount = 7.5`); n != 1 {
		t.Errorf("the opening = %d, want 1", n)
	}
}

func TestACountOfAPastDayLeavesWhatCameAfterOnTop(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.inventory.edit")
	point := uuid(t, mira)
	flour := productID(t, pool, "flour")
	for _, d := range []string{"2026-12-26", "2026-12-27"} {
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day(d)},
			dec("1000"), dec("0.001"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	on := day("2026-12-26")
	c, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, &on, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, flour, LineDraft{Counted: "900", Unit: "g"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyCount(ctx, pool, s, point, c.ID, now); err != nil {
		t.Fatal(err)
	}
	if got := stockOf(t, pool, point, flour); got != "0.001000×1900.0000" {
		t.Errorf("flour = %s", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'inventory' AND quantity = -100
		AND occurred_on = '2026-12-26'`); n != 1 {
		t.Errorf("the shortage on the count's day = %d, want 1", n)
	}
}
