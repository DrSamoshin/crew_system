package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The sales rights of Administrator and every Owner, #1116 (story #1101). See
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

var salesRights = []string{"point.sales.edit", "point.sales.view"}

// Up gives the two rights to Administrator and to every Owner, keeping a row an Owner already holds, and
// to no other role; Down removes them from Administrator and the Owners only; Up again succeeds. On an
// empty database (Administrator only) and on one with organisations.
func TestSalesRightsUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { salesRightsUpAndDown(t, seeded) })
	}
}

func salesRightsUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 35); err != nil {
		t.Fatalf("UpTo(35): %v", err)
	}
	seeds := []struct {
		sql  string
		args []any
	}{
		{accessInsertOrg, []any{peopleOrgID}},
		{accessInsertOrg, []any{stockOrg2ID}},
		{`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Owner', true, now(), now())`, []any{stockOwnerID, peopleOrgID}},
		{`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Owner', true, now(), now())`, []any{stockOwner2ID, stockOrg2ID}},
		{`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Cashier', now(), now())`, []any{stockRoleID, peopleOrgID}},
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.staff.view')`,
			[]any{stockOwnerID}},
		// A role the organisation gave a sales right itself keeps it through Down.
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'point.sales.view')`,
			[]any{stockRoleID}},
		// An Owner that already holds them keeps one row of each through Up. No role can hold them before
		// 00036, the rights being new; Down removes them from every Owner, as 00031 does.
		{`INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), $1, r
			FROM unnest($2::text[]) AS r`, []any{stockOwner2ID, salesRights}},
	}
	if !seeded {
		seeds = nil
	}
	for _, stmt := range seeds {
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
	cashier := []string{"point.sales.view"}
	adminBefore := rightsOf(admin)
	with := func(base []string) []string {
		return slices.Sorted(slices.Values(append(slices.Clone(base), salesRights...)))
	}
	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 36); err != nil {
			t.Fatalf("%s: UpTo(36): %v", step, err)
		}
		if got, want := rightsOf(admin), with(adminBefore); !slices.Equal(got, want) {
			t.Errorf("%s: Administrator rights =\n%v\nwant\n%v", step, got, want)
		}
		if got := rightsOf(`r.level = 'platform' AND r.name = 'Base'`); len(got) != 0 {
			t.Errorf("%s: Base rights = %v, want none", step, got)
		}
		if !seeded {
			if step == "Up again" {
				break
			}
			if _, err := provider.DownTo(ctx, 35); err != nil {
				t.Fatalf("DownTo(35): %v", err)
			}
			if got := rightsOf(admin); !slices.Equal(got, adminBefore) {
				t.Errorf("after Down Administrator rights =\n%v\nwant\n%v", got, adminBefore)
			}
			continue
		}
		if got, want := rightsOf("r.id = $1", stockOwnerID), with([]string{"org.staff.view"}); !slices.Equal(got, want) {
			t.Errorf("%s: Owner rights = %v, want %v", step, got, want)
		}
		if got := rightsOf("r.id = $1", stockOwner2ID); !slices.Equal(got, salesRights) {
			t.Errorf("%s: second Owner rights = %v, want %v once each", step, got, salesRights)
		}
		if got := rightsOf("r.id = $1", stockRoleID); !slices.Equal(got, cashier) {
			t.Errorf("%s: Cashier rights = %v, want its own only %v", step, got, cashier)
		}
		if got, want := rightsOf(admin), with(adminBefore); !slices.Equal(got, want) {
			t.Errorf("%s: Administrator rights =\n%v\nwant\n%v", step, got, want)
		}
		if step == "Up again" {
			break
		}
		if _, err := provider.DownTo(ctx, 35); err != nil {
			t.Fatalf("DownTo(35): %v", err)
		}
		if got := rightsOf(`rr."right" = ANY($1) AND (r.is_owner OR r.level = 'platform')`, salesRights); len(got) != 0 {
			t.Errorf("after Down Administrator or an Owner keeps sales rights: %v", got)
		}
		if got := rightsOf("r.id = $1", stockRoleID); !slices.Equal(got, cashier) {
			t.Errorf("after Down Cashier rights = %v, want %v", got, cashier)
		}
		if got := rightsOf("r.id = $1", stockOwnerID); !slices.Equal(got, []string{"org.staff.view"}) {
			t.Errorf("after Down Owner rights = %v, want its earlier ones", got)
		}
		if got := rightsOf(admin); !slices.Equal(got, adminBefore) {
			t.Errorf("after Down Administrator rights =\n%v\nwant\n%v", got, adminBefore)
		}
	}
}
