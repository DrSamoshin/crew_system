package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The catalog and prices rights of Administrator and every Owner (#766). See
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

const (
	catalogOwnerID  = "00000000-0000-0000-0000-000000000801"
	catalogOrg2ID   = "00000000-0000-0000-0000-000000000802"
	catalogOwner2ID = "00000000-0000-0000-0000-000000000803"
	catalogRoleID   = "00000000-0000-0000-0000-000000000804"
)

var catalogRights = []string{"org.catalog.edit", "org.catalog.view", "point.prices.edit", "point.prices.view"}

// Up gives the four rights to Administrator and to every Owner, keeping a row an Owner already
// holds, and to no other role; Down removes them from Administrator and the Owners only and keeps
// the rest; Up again succeeds.
func TestCatalogRightsUpAndDown(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 17); err != nil {
		t.Fatalf("UpTo(17): %v", err)
	}
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{accessInsertOrg, []any{peopleOrgID}},
		{accessInsertOrg, []any{catalogOrg2ID}},
		{`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Owner', true, now(), now())`, []any{catalogOwnerID, peopleOrgID}},
		{`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Owner', true, now(), now())`, []any{catalogOwner2ID, catalogOrg2ID}},
		{`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Chef', now(), now())`, []any{catalogRoleID, peopleOrgID}},
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.staff.view')`,
			[]any{catalogOwnerID}},
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.payroll.view')`,
			[]any{catalogRoleID}},
		// A role the organisation gave a prices right itself keeps it through Down.
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'point.prices.view')`,
			[]any{catalogRoleID}},
		// An Owner registered after the rights join the catalogue already holds them.
		{`INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), $1, r
			FROM unnest($2::text[]) AS r`, []any{catalogOwner2ID, catalogRights}},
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
	chef := []string{"org.payroll.view", "point.prices.view"}
	adminBefore := rightsOf(admin)
	with := func(base []string) []string {
		return slices.Sorted(slices.Values(append(slices.Clone(base), catalogRights...)))
	}

	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 18); err != nil {
			t.Fatalf("%s: UpTo(18): %v", step, err)
		}
		if got, want := rightsOf("r.id = $1", catalogOwnerID), with([]string{"org.staff.view"}); !slices.Equal(got, want) {
			t.Errorf("%s: Owner rights = %v, want %v", step, got, want)
		}
		if got := rightsOf("r.id = $1", catalogOwner2ID); !slices.Equal(got, catalogRights) {
			t.Errorf("%s: second Owner rights = %v, want %v once each", step, got, catalogRights)
		}
		if got := rightsOf("r.id = $1", catalogRoleID); !slices.Equal(got, chef) {
			t.Errorf("%s: Chef rights = %v, want its own only %v", step, got, chef)
		}
		if got := rightsOf(`r.level = 'platform' AND r.name = 'Base'`); len(got) != 0 {
			t.Errorf("%s: Base rights = %v, want none", step, got)
		}
		if got, want := rightsOf(admin), with(adminBefore); !slices.Equal(got, want) {
			t.Errorf("%s: Administrator rights =\n%v\nwant\n%v", step, got, want)
		}
		if step == "Up again" {
			break
		}
		if _, err := provider.DownTo(ctx, 17); err != nil {
			t.Fatalf("DownTo(17): %v", err)
		}
		if got := rightsOf(`rr."right" = ANY($1) AND (r.is_owner OR r.level = 'platform')`, catalogRights); len(got) != 0 {
			t.Errorf("after Down Administrator or an Owner keeps catalog and prices rights: %v", got)
		}
		if got := rightsOf("r.id = $1", catalogRoleID); !slices.Equal(got, chef) {
			t.Errorf("after Down Chef rights = %v, want %v", got, chef)
		}
		if got := rightsOf("r.id = $1", catalogOwnerID); !slices.Equal(got, []string{"org.staff.view"}) {
			t.Errorf("after Down Owner rights = %v, want its earlier ones", got)
		}
		if got := rightsOf(admin); !slices.Equal(got, adminBefore) {
			t.Errorf("after Down Administrator rights =\n%v\nwant\n%v", got, adminBefore)
		}
	}
}
