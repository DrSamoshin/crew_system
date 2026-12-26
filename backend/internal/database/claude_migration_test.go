package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The tables of #691: connections, connection_organisations and authorisation_codes, and the claude
// rights of Administrator and every Owner. See docs/operations/access/claude.md#tables.

const (
	claudeConnectionID = "00000000-0000-0000-0000-000000000501"
	claudeOwnerID      = "00000000-0000-0000-0000-000000000502"
	claudeOrg2ID       = "00000000-0000-0000-0000-000000000503"
	claudeOwner2ID     = "00000000-0000-0000-0000-000000000504"
	claudeRoleID       = "00000000-0000-0000-0000-000000000505"
)

var claudeRights = []string{"org.claude.view", "point.claude.view"}

func TestClaudeTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"connections": {
			"client_id character varying(255) NOT NULL",
			"client_name character varying(100) NOT NULL",
			"created_at timestamp with time zone NOT NULL",
			"expires_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"last_used_at timestamp with time zone NULL",
			"previous_refresh_hash character varying(64) NULL",
			"refresh_hash character varying(64) NULL",
			"revoked_at timestamp with time zone NULL",
			"user_id uuid NOT NULL",
		},
		"connection_organisations": {
			"connection_id uuid NOT NULL",
			"created_at timestamp with time zone NOT NULL",
			"org_id uuid NOT NULL",
		},
		"authorisation_codes": {
			"code_challenge character varying(128) NOT NULL",
			"code_hash character varying(64) NOT NULL",
			"connection_id uuid NOT NULL",
			"expires_at timestamp with time zone NOT NULL",
			"redirect_uri character varying(500) NOT NULL",
			"used_at timestamp with time zone NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}

	var indexed int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_indexes
		WHERE schemaname = 'public' AND tablename = 'connections' AND indexdef LIKE '%(user_id)'`).
		Scan(&indexed); err != nil {
		t.Fatalf("indexes: %v", err)
	}
	if indexed != 1 {
		t.Errorf("indexes on connections(user_id) = %d, want 1", indexed)
	}
}

func TestClaudeKeysAndReferences(t *testing.T) {
	pool := peoplePool(t)
	const connection = `INSERT INTO connections (id, user_id, client_id, client_name, expires_at, created_at)
		VALUES ($1, $2, 'https://claude.ai/oauth/claude-code-client-metadata', 'Claude Code', now(), now())`
	assertAccepted(t, pool, false, "a connection of an unknown user", connection, claudeConnectionID, peopleOrgID)
	assertAccepted(t, pool, true, "a connection", connection, claudeConnectionID, peopleUserID)

	const org = `INSERT INTO connection_organisations (connection_id, org_id, created_at) VALUES ($1, $2, now())`
	assertAccepted(t, pool, true, "an organisation of the connection", org, claudeConnectionID, peopleOrgID)
	assertAccepted(t, pool, false, "the same organisation twice", org, claudeConnectionID, peopleOrgID)
	assertAccepted(t, pool, false, "an unknown organisation", org, claudeConnectionID, peopleUserID)
	assertAccepted(t, pool, false, "an organisation of an unknown connection", org, peopleUserID, peopleOrgID)

	const code = `INSERT INTO authorisation_codes (code_hash, connection_id, redirect_uri, code_challenge, expires_at)
		VALUES ($1, $2, 'http://localhost:53682/callback', 'challenge', now() + interval '1 minute')`
	assertAccepted(t, pool, true, "a code", code, "hash-1", claudeConnectionID)
	assertAccepted(t, pool, false, "the same code twice", code, "hash-1", claudeConnectionID)
	assertAccepted(t, pool, false, "a code of an unknown connection", code, "hash-2", peopleUserID)
}

// Owner roles written before the migration get the claude rights, as does Administrator; no other
// role does, no edit right is written, and a right a role already holds is not written twice. Down
// removes those rights from every role and drops the three tables, and Up again succeeds.
func TestClaudeUpGivesRightsAndRollsBack(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 14); err != nil {
		t.Fatalf("UpTo(14): %v", err)
	}
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{accessInsertOrg, []any{peopleOrgID}},
		{accessInsertOrg, []any{claudeOrg2ID}},
		{`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Owner', true, now(), now())`, []any{claudeOwnerID, peopleOrgID}},
		{`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Owner', true, now(), now())`, []any{claudeOwner2ID, claudeOrg2ID}},
		{`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Accountant', now(), now())`, []any{claudeRoleID, peopleOrgID}},
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.staff.view')`,
			[]any{claudeOwnerID}},
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.payroll.view')`,
			[]any{claudeRoleID}},
		// An Owner registered after the claude rights join the catalogue (#692) already holds one.
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.claude.view')`,
			[]any{claudeOwner2ID}},
		// A role given the right in the role editor loses it with the feature on Down.
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'point.claude.view')`,
			[]any{claudeRoleID}},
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
	tables := []string{"connections", "connection_organisations", "authorisation_codes"}
	hasTables := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = ANY($1)`, tables).Scan(&n); err != nil {
			t.Fatalf("tables: %v", err)
		}
		return n
	}
	adminBefore := rightsOf(admin)

	if _, err := provider.UpTo(ctx, 15); err != nil {
		t.Fatalf("UpTo(15): %v", err)
	}
	wantOwner := []string{"org.claude.view", "org.staff.view", "point.claude.view"}
	if got := rightsOf("r.id = $1", claudeOwnerID); !slices.Equal(got, wantOwner) {
		t.Errorf("Owner rights after Up = %v, want %v", got, wantOwner)
	}
	if got := rightsOf("r.id = $1", claudeOwner2ID); !slices.Equal(got, claudeRights) {
		t.Errorf("second Owner rights after Up = %v, want %v", got, claudeRights)
	}
	wantAccountant := []string{"org.payroll.view", "point.claude.view"}
	if got := rightsOf("r.id = $1", claudeRoleID); !slices.Equal(got, wantAccountant) {
		t.Errorf("Accountant rights after Up = %v, want %v", got, wantAccountant)
	}
	if got := rightsOf(`r.level = 'platform' AND r.name = 'Base'`); len(got) != 0 {
		t.Errorf("Base rights after Up = %v, want none", got)
	}
	wantAdmin := slices.Sorted(slices.Values(append(slices.Clone(adminBefore), claudeRights...)))
	if got := rightsOf(admin); !slices.Equal(got, wantAdmin) {
		t.Errorf("Administrator rights after Up =\n%v\nwant\n%v", got, wantAdmin)
	}
	if got := rightsOf(`rr."right" LIKE '%.claude.edit'`); len(got) != 0 {
		t.Errorf("claude edit rights after Up = %v, want none", got)
	}
	if n := hasTables(); n != 3 {
		t.Errorf("after Up %d of the 3 claude tables exist", n)
	}

	if _, err := provider.DownTo(ctx, 14); err != nil {
		t.Fatalf("DownTo(14): %v", err)
	}
	if got := rightsOf("r.id = $1", claudeOwnerID); !slices.Equal(got, []string{"org.staff.view"}) {
		t.Errorf("Owner rights after Down = %v, want [org.staff.view]", got)
	}
	if got := rightsOf("r.id = $1", claudeOwner2ID); len(got) != 0 {
		t.Errorf("second Owner rights after Down = %v, want none", got)
	}
	if got := rightsOf("r.id = $1", claudeRoleID); !slices.Equal(got, []string{"org.payroll.view"}) {
		t.Errorf("Accountant rights after Down = %v, want [org.payroll.view]", got)
	}
	if got := rightsOf(admin); !slices.Equal(got, adminBefore) {
		t.Errorf("Administrator rights after Down =\n%v\nwant\n%v", got, adminBefore)
	}
	if n := hasTables(); n != 0 {
		t.Errorf("after Down %d claude tables are left", n)
	}

	if _, err := provider.UpTo(ctx, 15); err != nil {
		t.Fatalf("UpTo(15) again: %v", err)
	}
	if got := rightsOf("r.id = $1", claudeOwner2ID); !slices.Equal(got, claudeRights) {
		t.Errorf("second Owner rights after Up again = %v, want %v", got, claudeRights)
	}
	if n := hasTables(); n != 3 {
		t.Errorf("after Up again %d of the 3 claude tables exist", n)
	}
}
