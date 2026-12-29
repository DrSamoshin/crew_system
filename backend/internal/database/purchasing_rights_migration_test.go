package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The purchasing rights of Administrator and every Owner, #1015 (story #1011). See
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

var purchasingRights = []string{"point.purchasing.edit", "point.purchasing.view"}

// Up gives the two rights to Administrator and to every Owner, keeping a row an Owner already holds, and
// to no other role; Down removes them from Administrator and the Owners only; Up again succeeds. On an
// empty database (Administrator only) and on one with organisations.
func TestPurchasingRightsUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { purchasingRightsUpAndDown(t, seeded) })
	}
}

func purchasingRightsUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 30); err != nil {
		t.Fatalf("UpTo(30): %v", err)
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
			VALUES ($1, 'org', $2, 'Buyer', now(), now())`, []any{stockRoleID, peopleOrgID}},
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.staff.view')`,
			[]any{stockOwnerID}},
		// A role the organisation gave a purchasing right itself keeps it through Down.
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'point.purchasing.view')`,
			[]any{stockRoleID}},
		// An Owner that already holds them keeps one row of each.
		{`INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), $1, r
			FROM unnest($2::text[]) AS r`, []any{stockOwner2ID, purchasingRights}},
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
	buyer := []string{"point.purchasing.view"}
	adminBefore := rightsOf(admin)
	with := func(base []string) []string {
		return slices.Sorted(slices.Values(append(slices.Clone(base), purchasingRights...)))
	}
	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 31); err != nil {
			t.Fatalf("%s: UpTo(31): %v", step, err)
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
			if _, err := provider.DownTo(ctx, 30); err != nil {
				t.Fatalf("DownTo(30): %v", err)
			}
			if got := rightsOf(admin); !slices.Equal(got, adminBefore) {
				t.Errorf("after Down Administrator rights =\n%v\nwant\n%v", got, adminBefore)
			}
			continue
		}
		if got, want := rightsOf("r.id = $1", stockOwnerID), with([]string{"org.staff.view"}); !slices.Equal(got, want) {
			t.Errorf("%s: Owner rights = %v, want %v", step, got, want)
		}
		if got := rightsOf("r.id = $1", stockOwner2ID); !slices.Equal(got, purchasingRights) {
			t.Errorf("%s: second Owner rights = %v, want %v once each", step, got, purchasingRights)
		}
		if got := rightsOf("r.id = $1", stockRoleID); !slices.Equal(got, buyer) {
			t.Errorf("%s: Buyer rights = %v, want its own only %v", step, got, buyer)
		}
		if got, want := rightsOf(admin), with(adminBefore); !slices.Equal(got, want) {
			t.Errorf("%s: Administrator rights =\n%v\nwant\n%v", step, got, want)
		}
		if step == "Up again" {
			break
		}
		if _, err := provider.DownTo(ctx, 30); err != nil {
			t.Fatalf("DownTo(30): %v", err)
		}
		if got := rightsOf(`rr."right" = ANY($1) AND (r.is_owner OR r.level = 'platform')`, purchasingRights); len(got) != 0 {
			t.Errorf("after Down Administrator or an Owner keeps purchasing rights: %v", got)
		}
		if got := rightsOf("r.id = $1", stockRoleID); !slices.Equal(got, buyer) {
			t.Errorf("after Down Buyer rights = %v, want %v", got, buyer)
		}
		if got := rightsOf("r.id = $1", stockOwnerID); !slices.Equal(got, []string{"org.staff.view"}) {
			t.Errorf("after Down Owner rights = %v, want its earlier ones", got)
		}
		if got := rightsOf(admin); !slices.Equal(got, adminBefore) {
			t.Errorf("after Down Administrator rights =\n%v\nwant\n%v", got, adminBefore)
		}
	}
}
