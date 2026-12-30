package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// #178: role_rights and platform_assignments get an id primary key; their natural keys stay
// unique.

// keyColumns returns the columns of a table's primary key ('p') or unique constraints ('u'),
// one comma-joined entry per constraint.
func keyColumns(t *testing.T, pool *pgxpool.Pool, table, kind string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT string_agg(a.attname, ',' ORDER BY k.ord)
		FROM pg_constraint c
		CROSS JOIN LATERAL unnest(c.conkey) WITH ORDINALITY AS k (attnum, ord)
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum
		WHERE c.conrelid = ('public.' || $1)::regclass AND c.contype::text = $2
		GROUP BY c.oid ORDER BY 1`, table, kind)
	if err != nil {
		t.Fatalf("keys of %s: %v", table, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var cols string
		if err := rows.Scan(&cols); err != nil {
			t.Fatalf("scan: %v", err)
		}
		out = append(out, cols)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("keys of %s: %v", table, err)
	}
	return out
}

func TestAssignmentTablesKeyedByID(t *testing.T) {
	pool := migratedPool(t)
	for _, c := range []struct {
		table  string
		unique string
	}{
		{"role_rights", "role_id,right"},
		{"platform_assignments", "user_id,role_id"},
	} {
		if got := keyColumns(t, pool, c.table, "p"); !slices.Equal(got, []string{"id"}) {
			t.Errorf("%s primary key = %v, want [id]", c.table, got)
		}
		if got := keyColumns(t, pool, c.table, "u"); !slices.Equal(got, []string{c.unique}) {
			t.Errorf("%s unique = %v, want [%s]", c.table, got, c.unique)
		}
		var hasDefault bool
		if err := pool.QueryRow(context.Background(), `SELECT column_default IS NOT NULL
			FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1
			AND column_name = 'id'`, c.table).Scan(&hasDefault); err != nil {
			t.Fatalf("id default: %v", err)
		}
		if hasDefault {
			t.Errorf("%s.id has a default; ids are given by the code", c.table)
		}
	}
}

// The seeded Administrator rights existed before the migration: they keep their data and each
// got its own id. 25 seeded by 00002_roles.sql, 4 costs rights added by 00013_costs.sql,
// 2 claude rights by 00015_claude.sql, 4 catalog and prices rights by 00018_catalog_rights.sql, 4 stock
// and inventory rights by 00019_stock_rights.sql, 2 purchasing rights by 00031_purchasing_rights.sql,
// 2 sales rights by 00036_sales_rights.sql.
func TestAssignmentIDsGivenToExistingRows(t *testing.T) {
	pool := migratedPool(t)
	var rights, ids int
	if err := pool.QueryRow(context.Background(), `SELECT count(*), count(DISTINCT rr.id)
		FROM role_rights rr JOIN roles r ON r.id = rr.role_id
		WHERE r.level = 'platform' AND r.name = 'Administrator'`).Scan(&rights, &ids); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rights != 43 || ids != 43 {
		t.Errorf("Administrator rights = %d with %d distinct ids, want 43 and 43", rights, ids)
	}
}

func TestAssignmentNaturalKeysStillUnique(t *testing.T) {
	pool := rolesPool(t)
	ctx := context.Background()
	const right = `INSERT INTO role_rights (id, role_id, "right")
		SELECT gen_random_uuid(), id, 'platform.orgs.view' FROM roles WHERE level = 'platform' AND name = 'Administrator'`
	if _, err := pool.Exec(ctx, right); err == nil {
		t.Error("a right the role already holds was accepted under a new id")
	}
	const assign = `INSERT INTO platform_assignments (id, user_id, role_id, created_at)
		SELECT gen_random_uuid(), $1, id, now() FROM roles WHERE level = 'platform' AND name = 'Base'`
	if _, err := pool.Exec(ctx, assign, rolesUserID); err != nil {
		t.Fatalf("Base: %v", err)
	}
	if _, err := pool.Exec(ctx, assign, rolesUserID); err == nil {
		t.Error("Base given twice to one user was accepted under a new id")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO platform_assignments (user_id, role_id, created_at)
		SELECT $1, id, now() FROM roles WHERE level = 'platform' AND name = 'Administrator'`, rolesUserID); err == nil {
		t.Error("an assignment without an id was accepted")
	}
}

func TestAssignmentIDsRollBackWithoutLosingRows(t *testing.T) {
	pool := rolesPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO platform_assignments (id, user_id, role_id, created_at)
		SELECT gen_random_uuid(), $1, id, now() FROM roles WHERE level = 'platform' AND name = 'Base'`,
		rolesUserID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.DownTo(ctx, 3); err != nil {
		t.Fatalf("DownTo(3): %v", err)
	}
	if got := keyColumns(t, pool, "role_rights", "p"); !slices.Equal(got, []string{"role_id,right"}) {
		t.Errorf("role_rights primary key = %v, want [role_id,right]", got)
	}
	if got := keyColumns(t, pool, "platform_assignments", "p"); !slices.Equal(got, []string{"user_id,role_id"}) {
		t.Errorf("platform_assignments primary key = %v, want [user_id,role_id]", got)
	}
	var rights, assignments int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM role_rights),
		(SELECT count(*) FROM platform_assignments)`).Scan(&rights, &assignments); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rights != 25 || assignments != 1 {
		t.Errorf("after the rollback: %d rights, %d assignments, want 25 and 1", rights, assignments)
	}
}

// An assignment written before the migration keeps its data and gets an id.
func TestAssignmentIDsGivenToExistingAssignments(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 3); err != nil {
		t.Fatalf("UpTo(3): %v", err)
	}
	if _, err := pool.Exec(ctx, accessInsertUser, rolesUserID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO platform_assignments (user_id, role_id, created_at)
		SELECT $1, id, '2026-12-01' FROM roles WHERE level = 'platform' AND name = 'Base'`,
		rolesUserID); err != nil {
		t.Fatalf("assign before the migration: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform_assignments pa
		JOIN roles r ON r.id = pa.role_id
		WHERE pa.id IS NOT NULL AND pa.user_id = $1 AND r.name = 'Base'
		AND pa.created_at = '2026-12-01'`, rolesUserID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Errorf("assignments kept with an id = %d, want 1", n)
	}
}
