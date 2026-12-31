package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The tables of #588: equipment, equipment_points and costs.equipment_id.

const (
	equipmentID         = "00000000-0000-0000-0000-000000000401"
	equipmentCategoryID = "00000000-0000-0000-0000-000000000402"
)

func TestEquipmentTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"equipment": {
			"bought_on date NOT NULL",
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"name character varying(100) NOT NULL",
			"org_id uuid NOT NULL",
			"out_of_use_on date NULL",
			"price numeric(12,2) NOT NULL",
			"sale_price numeric(12,2) NULL",
			"sale_vat_rate numeric(5,2) NULL",
			"updated_at timestamp with time zone NOT NULL",
			"useful_life_months smallint NOT NULL",
			"vat_rate numeric(5,2) NULL",
		},
		"equipment_points": {
			"created_at timestamp with time zone NOT NULL",
			"ends_on date NULL",
			"equipment_id uuid NOT NULL",
			"id uuid NOT NULL",
			"point_id uuid NULL",
			"starts_on date NOT NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

func TestEquipmentChecks(t *testing.T) {
	pool := peoplePool(t)
	const insert = `INSERT INTO equipment (id, org_id, name, bought_on, price, useful_life_months,
		out_of_use_on, sale_price, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Grinder', '2026-01-10', 1200, $2, $3, $4, now(), now())`
	ok := func(want bool, what string, life int, outOfUse, sale any) {
		t.Helper()
		assertAccepted(t, pool, want, what, insert, peopleOrgID, life, outOfUse, sale)
	}
	ok(true, "an item in use", 36, nil, nil)
	ok(true, "an item taken out of use", 36, "2027-01-10", nil)
	ok(true, "an item out of use on the day it was bought", 36, "2026-01-10", nil)
	ok(true, "an item sold", 36, "2027-01-10", 300)
	ok(false, "a useful life of no months", 0, nil, nil)
	ok(false, "a negative useful life", -1, nil, nil)
	ok(false, "out of use before it was bought", 36, "2026-01-09", nil)
	ok(false, "a sale price while in use", 36, nil, 300)
}

func TestEquipmentPlacesAndCostsNamingAnItem(t *testing.T) {
	pool := peoplePool(t)
	ctx := context.Background()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO equipment (id, org_id, name, bought_on, price, useful_life_months, created_at, updated_at)
			VALUES ($1, $2, 'Coffee machine', '2026-01-10', 6000, 60, now(), now())`,
			[]any{equipmentID, peopleOrgID}},
		{`INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Service', now(), now())`, []any{equipmentCategoryID, peopleOrgID}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("%s: %v", stmt.sql, err)
		}
	}
	const place = `INSERT INTO equipment_points (id, equipment_id, point_id, starts_on, ends_on, created_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, now())`
	assertAccepted(t, pool, true, "the first place at a point", place, equipmentID, peoplePointID, "2026-01-10",
		"2026-05-31")
	assertAccepted(t, pool, true, "then shared, the current place", place, equipmentID, nil, "2026-06-01", nil)
	assertAccepted(t, pool, false, "a place of no item", place, nil, peoplePointID, "2026-01-10", nil)
	assertAccepted(t, pool, false, "a place of an unknown item", place, accessOrgID, nil, "2026-01-10", nil)
	assertAccepted(t, pool, false, "a place at an unknown point", place, equipmentID, accessOrgID, "2026-01-10", nil)

	const cost = `INSERT INTO costs (id, org_id, point_id, equipment_id, category_id, name, kind, amount,
		starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, 'Repair', 'one_off', 100, '2026-02-01', now(), now())`
	assertAccepted(t, pool, true, "a cost naming an item", cost, peopleOrgID, nil, equipmentID, equipmentCategoryID)
	assertAccepted(t, pool, true, "a cost of a point", cost, peopleOrgID, peoplePointID, nil, equipmentCategoryID)
	assertAccepted(t, pool, true, "a shared cost", cost, peopleOrgID, nil, nil, equipmentCategoryID)
	assertAccepted(t, pool, false, "a cost naming both a point and an item", cost, peopleOrgID, peoplePointID,
		equipmentID, equipmentCategoryID)
	assertAccepted(t, pool, false, "a cost naming an unknown item", cost, peopleOrgID, nil, accessOrgID,
		equipmentCategoryID)
}

// Up adds the tables and the column beside existing costs, which keep equipment_id null; Down drops
// them and keeps the costs; Up again succeeds.
func TestEquipmentUpAndDown(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 13); err != nil {
		t.Fatalf("UpTo(13): %v", err)
	}
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{accessInsertOrg, []any{peopleOrgID}},
		{`INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Rent', now(), now())`, []any{equipmentCategoryID, peopleOrgID}},
		{`INSERT INTO costs (id, org_id, category_id, name, kind, period_months, amount, starts_on, created_at,
			updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'Bookkeeper', 'recurring', 1, 400, '2026-01-01', now(), now())`,
			[]any{peopleOrgID, equipmentCategoryID}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("before the migration: %s: %v", stmt.sql, err)
		}
	}
	hasTable := func(table string) bool {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = $1`, table).Scan(&n); err != nil {
			t.Fatalf("tables: %v", err)
		}
		return n == 1
	}
	hasColumn := func() bool {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = 'costs' AND column_name = 'equipment_id'`).Scan(&n); err != nil {
			t.Fatalf("columns: %v", err)
		}
		return n == 1
	}
	costs := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM costs`).Scan(&n); err != nil {
			t.Fatalf("costs: %v", err)
		}
		return n
	}

	if _, err := provider.UpTo(ctx, 14); err != nil {
		t.Fatalf("UpTo(14): %v", err)
	}
	if !hasTable("equipment") || !hasTable("equipment_points") || !hasColumn() {
		t.Error("after Up the equipment tables or costs.equipment_id are missing")
	}
	var named int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM costs WHERE equipment_id IS NOT NULL`).Scan(&named); err != nil {
		t.Fatalf("costs naming an item: %v", err)
	}
	if named != 0 || costs() != 1 {
		t.Errorf("after Up: %d costs naming an item of %d, want 0 of 1", named, costs())
	}

	if _, err := provider.DownTo(ctx, 13); err != nil {
		t.Fatalf("DownTo(13): %v", err)
	}
	if hasTable("equipment") || hasTable("equipment_points") || hasColumn() {
		t.Error("after Down an equipment table or costs.equipment_id is left")
	}
	if costs() != 1 {
		t.Error("Down lost a cost")
	}

	if _, err := provider.UpTo(ctx, 14); err != nil {
		t.Fatalf("UpTo(14) again: %v", err)
	}
	if !hasTable("equipment") || !hasTable("equipment_points") || !hasColumn() {
		t.Error("after Up again the equipment tables or costs.equipment_id are missing")
	}
}
