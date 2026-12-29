package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// stock_limits and the purchasing rights of Administrator and every Owner, #1014 (story #1011). See
// docs/operations/supply/restocks.md#stock_limits and docs/operations/access/rights-and-roles.md.

func TestStockLimitsAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := []string{
		"created_at timestamp with time zone NOT NULL",
		"id uuid NOT NULL",
		"minimum numeric(14,4) NOT NULL",
		"point_id uuid NOT NULL",
		"product_id uuid NOT NULL",
		"up_to numeric(14,4) NOT NULL",
		"updated_at timestamp with time zone NOT NULL",
	}
	if got := columns(t, pool, "stock_limits"); !slices.Equal(got, want) {
		t.Errorf("stock_limits columns =\n%v\nwant\n%v", got, want)
	}
}

// The pair is unique; the minimum is above zero and what a restock brings it up to above the minimum.
func TestStockLimitChecks(t *testing.T) {
	p := cataloguePool(t)
	const insert = `INSERT INTO stock_limits (id, point_id, product_id, minimum, up_to, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())`
	assertAccepted(t, p, true, "5 kg up to 15 kg", insert, peoplePointID, catalogueFlourID, "5000", "15000")
	assertAccepted(t, p, false, "the same product at the point again", insert, peoplePointID, catalogueFlourID, "1", "2")
	assertAccepted(t, p, true, "another product", insert, peoplePointID, catalogueMilkID, "0.0001", "0.0002")
	assertAccepted(t, p, false, "a minimum of zero", insert, peoplePointID, catalogueBreadID, "0", "2")
	assertAccepted(t, p, false, "up to the minimum", insert, peoplePointID, catalogueBreadID, "2", "2")
	assertAccepted(t, p, false, "up to below the minimum", insert, peoplePointID, catalogueBreadID, "3", "2")
	assertAccepted(t, p, false, "an unknown point", insert, peopleOrgID, catalogueBreadID, "1", "2")
}

// Up then Down then Up of the table succeeds on an empty database and on one with limits.
func TestStockLimitsUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) {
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
			exec := func(sql string, args ...any) {
				t.Helper()
				if _, err := pool.Exec(ctx, sql, args...); err != nil {
					t.Fatalf("%s: %v", sql, err)
				}
			}
			if seeded {
				exec(accessInsertOrg, peopleOrgID)
				exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
					VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
				exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
					VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
				exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
					VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
				exec(`INSERT INTO stock_limits (id, point_id, product_id, minimum, up_to, created_at, updated_at)
					VALUES (gen_random_uuid(), $1, $2, 5000, 15000, now(), now())`, peoplePointID, catalogueFlourID)
			}
			if _, err := provider.DownTo(ctx, 29); err != nil {
				t.Fatalf("DownTo(29): %v", err)
			}
			var n int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
				WHERE table_name = 'stock_limits'`).Scan(&n); err != nil || n != 0 {
				t.Errorf("after Down stock_limits is there: %d %v", n, err)
			}
			if seeded {
				if err := pool.QueryRow(ctx, `SELECT count(*) FROM products`).Scan(&n); err != nil || n != 1 {
					t.Errorf("after Down the cards changed: %d %v", n, err)
				}
			}
			if _, err := provider.UpTo(ctx, 30); err != nil {
				t.Fatalf("UpTo(30) again: %v", err)
			}
		})
	}
}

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
