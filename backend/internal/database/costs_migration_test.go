package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The tables of #575: cost_categories and costs, and the costs rights of Administrator and every
// Owner. costs.equipment_id comes with the equipment tables (#588).

const (
	costsCategoryID = "00000000-0000-0000-0000-000000000301"
	costsOwnerID    = "00000000-0000-0000-0000-000000000302"
	costsOrg2ID     = "00000000-0000-0000-0000-000000000303"
	costsOwner2ID   = "00000000-0000-0000-0000-000000000304"
	costsRoleID     = "00000000-0000-0000-0000-000000000305"
)

var costsRights = []string{"org.costs.edit", "org.costs.view", "point.costs.edit", "point.costs.view"}

func TestCostsTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"cost_categories": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"is_active boolean NOT NULL",
			"name character varying(100) NOT NULL",
			"org_id uuid NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"costs": {
			"amount numeric(12,2) NOT NULL",
			"category_id uuid NOT NULL",
			"created_at timestamp with time zone NOT NULL",
			"ends_on date NULL",
			"equipment_id uuid NULL",
			"id uuid NOT NULL",
			"kind character varying(10) NOT NULL",
			"name character varying(100) NOT NULL",
			"org_id uuid NOT NULL",
			"period_months smallint NULL",
			"point_id uuid NULL",
			"starts_on date NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
			"vat_rate numeric(5,2) NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

const insertCostCategory = `INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
	VALUES (gen_random_uuid(), $1, $2, now(), now())`

func TestCostCategoryNamesUniqueInOrganisation(t *testing.T) {
	pool := peoplePool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, accessInsertOrg, costsOrg2ID); err != nil {
		t.Fatalf("second organisation: %v", err)
	}
	assertAccepted(t, pool, true, "a category", insertCostCategory, peopleOrgID, "Rent")
	assertAccepted(t, pool, false, "the same name in another case", insertCostCategory, peopleOrgID, "RENT")
	assertAccepted(t, pool, true, "the same name in another organisation", insertCostCategory, costsOrg2ID, "Rent")
	assertAccepted(t, pool, true, "another name", insertCostCategory, peopleOrgID, "Utilities")

	var active bool
	if err := pool.QueryRow(ctx, `SELECT is_active FROM cost_categories WHERE org_id = $1 AND name = 'Rent'`,
		peopleOrgID).Scan(&active); err != nil {
		t.Fatalf("is_active: %v", err)
	}
	if !active {
		t.Error("a new category is not active by default")
	}
}

func TestCostChecks(t *testing.T) {
	pool := peoplePool(t)
	if _, err := pool.Exec(context.Background(), `INSERT INTO cost_categories (id, org_id, name, created_at,
		updated_at) VALUES ($1, $2, 'Rent', now(), now())`, costsCategoryID, peopleOrgID); err != nil {
		t.Fatalf("category: %v", err)
	}
	const insert = `INSERT INTO costs (id, org_id, point_id, category_id, name, kind, period_months, amount,
		starts_on, ends_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'Cost', $4, $5, 100, $6, $7, now(), now())`
	ok := func(want bool, what string, point any, kind string, period any, from string, to any) {
		t.Helper()
		assertAccepted(t, pool, want, what, insert, peopleOrgID, point, costsCategoryID, kind, period, from, to)
	}
	ok(true, "a one-off cost of a point", peoplePointID, "one_off", nil, "2026-01-10", nil)
	ok(true, "a shared one-off cost", nil, "one_off", nil, "2026-01-10", nil)
	for _, months := range []int{1, 3, 6, 12} {
		ok(true, "a recurring cost that continues", peoplePointID, "recurring", months, "2026-01-01", nil)
	}
	ok(true, "a recurring cost that ends", nil, "recurring", 1, "2026-01-01", "2026-06-30")
	ok(true, "a recurring cost of one day", nil, "recurring", 1, "2026-01-01", "2026-01-01")

	ok(false, "an unknown kind", nil, "monthly", nil, "2026-01-01", nil)
	ok(false, "a one-off cost with a period", nil, "one_off", 1, "2026-01-01", nil)
	ok(false, "a one-off cost with an end", nil, "one_off", nil, "2026-01-01", "2026-01-31")
	ok(false, "a recurring cost of two months", nil, "recurring", 2, "2026-01-01", nil)
	ok(false, "a recurring cost with no period", nil, "recurring", nil, "2026-01-01", nil)
	ok(false, "a recurring cost ending before it starts", nil, "recurring", 1, "2026-02-01", "2026-01-31")
}

// Owner roles written before the migration get the costs rights, as does Administrator; no other
// role does, and a right a role already holds is not written twice. Down removes those rights and both tables, and Up again succeeds.
func TestCostsUpGivesRightsAndRollsBack(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 12); err != nil {
		t.Fatalf("UpTo(12): %v", err)
	}
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{accessInsertOrg, []any{peopleOrgID}},
		{accessInsertOrg, []any{costsOrg2ID}},
		{`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Owner', true, now(), now())`, []any{costsOwnerID, peopleOrgID}},
		{`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Owner', true, now(), now())`, []any{costsOwner2ID, costsOrg2ID}},
		{`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Accountant', now(), now())`, []any{costsRoleID, peopleOrgID}},
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.staff.view')`,
			[]any{costsOwnerID}},
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.payroll.view')`,
			[]any{costsRoleID}},
		// An Owner registered after the costs rights joined the catalogue (#576) already
		// holds one.
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.costs.view')`,
			[]any{costsOwner2ID}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("before the migration: %s: %v", stmt.sql, err)
		}
	}
	rightsOf := func(where string, args ...any) []string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT rr."right" FROM role_rights rr JOIN roles r ON r.id = rr.role_id
			WHERE `+where+` ORDER BY 1`, args...)
		if err != nil {
			t.Fatalf("rights: %v", err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var r string
			if err := rows.Scan(&r); err != nil {
				t.Fatalf("scan: %v", err)
			}
			got = append(got, r)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("rights: %v", err)
		}
		return got
	}
	const admin = `r.level = 'platform' AND r.name = 'Administrator'`
	hasTable := func(table string) bool {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = $1`, table).Scan(&n); err != nil {
			t.Fatalf("tables: %v", err)
		}
		return n == 1
	}
	adminBefore := rightsOf(admin)

	if _, err := provider.UpTo(ctx, 13); err != nil {
		t.Fatalf("UpTo(13): %v", err)
	}
	wantOwner := slices.Sorted(slices.Values(append([]string{"org.staff.view"}, costsRights...)))
	if got := rightsOf("r.id = $1", costsOwnerID); !slices.Equal(got, wantOwner) {
		t.Errorf("Owner rights after Up = %v, want %v", got, wantOwner)
	}
	if got := rightsOf("r.id = $1", costsOwner2ID); !slices.Equal(got, costsRights) {
		t.Errorf("second Owner rights after Up = %v, want %v", got, costsRights)
	}
	if got := rightsOf("r.id = $1", costsRoleID); !slices.Equal(got, []string{"org.payroll.view"}) {
		t.Errorf("Accountant rights after Up = %v, want [org.payroll.view]", got)
	}
	if got := rightsOf(`r.level = 'platform' AND r.name = 'Base'`); len(got) != 0 {
		t.Errorf("Base rights after Up = %v, want none", got)
	}
	wantAdmin := slices.Sorted(slices.Values(append(slices.Clone(adminBefore), costsRights...)))
	if got := rightsOf(admin); !slices.Equal(got, wantAdmin) {
		t.Errorf("Administrator rights after Up =\n%v\nwant\n%v", got, wantAdmin)
	}
	if !hasTable("cost_categories") || !hasTable("costs") {
		t.Error("after Up a costs table is missing")
	}

	if _, err := provider.DownTo(ctx, 12); err != nil {
		t.Fatalf("DownTo(12): %v", err)
	}
	if got := rightsOf("r.id = $1", costsOwnerID); !slices.Equal(got, []string{"org.staff.view"}) {
		t.Errorf("Owner rights after Down = %v, want [org.staff.view]", got)
	}
	if got := rightsOf("r.id = $1", costsOwner2ID); len(got) != 0 {
		t.Errorf("second Owner rights after Down = %v, want none", got)
	}
	if got := rightsOf(admin); !slices.Equal(got, adminBefore) {
		t.Errorf("Administrator rights after Down =\n%v\nwant\n%v", got, adminBefore)
	}
	if hasTable("cost_categories") || hasTable("costs") {
		t.Error("after Down a costs table is left")
	}

	if _, err := provider.UpTo(ctx, 13); err != nil {
		t.Fatalf("UpTo(13) again: %v", err)
	}
	if got := rightsOf("r.id = $1", costsOwner2ID); !slices.Equal(got, costsRights) {
		t.Errorf("second Owner rights after Up again = %v, want %v", got, costsRights)
	}
	if !hasTable("cost_categories") || !hasTable("costs") {
		t.Error("after Up again a costs table is missing")
	}
}
