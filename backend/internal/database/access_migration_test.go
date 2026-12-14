package database

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The tables of #73: organisations, users, oauth_accounts, sessions, audit_records.

func migratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := newPool(t)
	if err := Migrate(context.Background(), pool, migrations.FS); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return pool
}

const (
	accessInsertUser = `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'Ann', now(), now())`
	accessInsertOrg = `INSERT INTO organisations (id, name, created_at, updated_at)
		VALUES ($1, 'Coffee', now(), now())`
	accessInsertAudit = `INSERT INTO audit_records (id, occurred_at, org_id, user_id, action, payload)
		VALUES (gen_random_uuid(), now(), $1, $2, 'signIn', '{}')`
	accessUserID = "00000000-0000-0000-0000-000000000001"
	accessOrgID  = "00000000-0000-0000-0000-000000000002"
)

// columns returns "name type nullability" for every column of a table in public, by name.
func columns(t *testing.T, pool *pgxpool.Pool, table string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT column_name, format_type(a.atttypid, a.atttypmod), is_nullable
		FROM information_schema.columns c
		JOIN pg_attribute a ON a.attrelid = ('public.' || c.table_name)::regclass
			AND a.attname = c.column_name
		WHERE c.table_schema = 'public' AND c.table_name = $1
		ORDER BY column_name`, table)
	if err != nil {
		t.Fatalf("columns of %s: %v", table, err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name, typ, nullable string
		if err := rows.Scan(&name, &typ, &nullable); err != nil {
			t.Fatalf("scan: %v", err)
		}
		null := "NOT NULL"
		if nullable == "YES" {
			null = "NULL"
		}
		got = append(got, fmt.Sprintf("%s %s %s", name, typ, null))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("columns of %s: %v", table, err)
	}
	return got
}

func TestAccessTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"organisations": {
			"created_at timestamp with time zone NOT NULL",
			"description text NULL",
			"id uuid NOT NULL",
			"is_active boolean NOT NULL",
			"name character varying(100) NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"users": {
			"created_at timestamp with time zone NOT NULL",
			"display_name character varying(100) NOT NULL",
			"email character varying(255) NULL",
			"id uuid NOT NULL",
			"is_active boolean NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"oauth_accounts": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"provider character varying(20) NOT NULL",
			"subject character varying(255) NOT NULL",
			"user_id uuid NOT NULL",
		},
		// Only the hash of the refresh token, never a token.
		"sessions": {
			"created_at timestamp with time zone NOT NULL",
			"expires_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"refresh_hash character varying(64) NOT NULL",
			"revoked_at timestamp with time zone NULL",
			"user_id uuid NOT NULL",
		},
		// No updated_at: a record is never changed.
		"audit_records": {
			"action character varying(100) NOT NULL",
			"id uuid NOT NULL",
			"occurred_at timestamp with time zone NOT NULL",
			"org_id uuid NULL",
			"payload jsonb NOT NULL",
			"target_id uuid NULL",
			"target_type character varying(50) NULL",
			"user_id uuid NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

func TestAccessActiveFlagsDefaultToTrue(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, accessInsertUser, accessUserID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := pool.Exec(ctx, accessInsertOrg, accessOrgID); err != nil {
		t.Fatalf("insert organisation: %v", err)
	}
	var userActive, orgActive bool
	if err := pool.QueryRow(ctx, "SELECT is_active FROM users").Scan(&userActive); err != nil {
		t.Fatalf("user: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT is_active FROM organisations").Scan(&orgActive); err != nil {
		t.Fatalf("organisation: %v", err)
	}
	if !userActive || !orgActive {
		t.Errorf("is_active: user %v, organisation %v, want true", userActive, orgActive)
	}
}

func TestOAuthAccountsProviderSubjectIsUnique(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, accessInsertUser, accessUserID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	const insertAccount = `INSERT INTO oauth_accounts (id, user_id, provider, subject, created_at)
		VALUES (gen_random_uuid(), $1, $2, 'sub-1', now())`
	if _, err := pool.Exec(ctx, insertAccount, accessUserID, "google"); err != nil {
		t.Fatalf("first account: %v", err)
	}
	if _, err := pool.Exec(ctx, insertAccount, accessUserID, "apple"); err != nil {
		t.Fatalf("same subject with another provider: %v", err)
	}
	if _, err := pool.Exec(ctx, insertAccount, accessUserID, "google"); err == nil {
		t.Fatal("a second account with the same provider and subject was accepted")
	}
}

// audit_records references organisations and users only, never cascaded.
func TestAuditRecordsReferenceOnlyOrganisationsAndUsers(t *testing.T) {
	pool := migratedPool(t)
	rows, err := pool.Query(context.Background(), `
		SELECT confrelid::regclass::text, confdeltype::text
		FROM pg_constraint
		WHERE conrelid = 'public.audit_records'::regclass AND contype = 'f'
		ORDER BY 1`)
	if err != nil {
		t.Fatalf("foreign keys: %v", err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var target, onDelete string
		if err := rows.Scan(&target, &onDelete); err != nil {
			t.Fatalf("scan: %v", err)
		}
		// 'a' is NO ACTION: deleting a referenced row is refused, never cascaded.
		got = append(got, target+" "+onDelete)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("foreign keys: %v", err)
	}
	if want := []string{"organisations a", "users a"}; !slices.Equal(got, want) {
		t.Errorf("audit_records foreign keys = %v, want %v", got, want)
	}
}

func TestAuditRecordsAreAppendOnly(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, accessInsertUser, accessUserID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := pool.Exec(ctx, accessInsertOrg, accessOrgID); err != nil {
		t.Fatalf("insert organisation: %v", err)
	}
	if _, err := pool.Exec(ctx, accessInsertAudit, accessOrgID, accessUserID); err != nil {
		t.Fatalf("insert audit record: %v", err)
	}
	if _, err := pool.Exec(ctx, accessInsertAudit, nil, nil); err != nil {
		t.Fatalf("insert a platform record with no organisation or user: %v", err)
	}
	for _, stmt := range []string{
		"UPDATE audit_records SET action = 'changed'",
		"DELETE FROM audit_records",
		"DELETE FROM audit_records WHERE false",
		"TRUNCATE audit_records",
	} {
		if _, err := pool.Exec(ctx, stmt); err == nil {
			t.Errorf("%s was accepted", stmt)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM audit_records").Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 2 {
		t.Errorf("audit records = %d, want 2", n)
	}
}

// The migrations roll back: their tables and the audit trigger function are gone.
func TestMigrationsRollBack(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("DownTo(0): %v", err)
	}
	var tables, functions int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name IN
		('organisations', 'users', 'oauth_accounts', 'sessions', 'audit_records',
		'roles', 'role_rights', 'platform_assignments',
		'vacation_norms', 'employees', 'employee_roles', 'employee_role_points',
		'employee_role_schedules', 'registration_invitations', 'points', 'point_hours', 'invitations', 'absences', 'events', 'event_participants', 'shifts', 'shift_assignments')`).Scan(&tables)
	if err != nil {
		t.Fatalf("tables: %v", err)
	}
	err = pool.QueryRow(ctx, `SELECT count(*) FROM pg_proc
		WHERE proname = 'audit_records_append_only'`).Scan(&functions)
	if err != nil {
		t.Fatalf("functions: %v", err)
	}
	if tables != 0 || functions != 0 {
		t.Errorf("left after the rollback: %d tables, %d functions", tables, functions)
	}
}
