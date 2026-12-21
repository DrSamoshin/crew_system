package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The contract step of story #504 (#520): employee_role_schedules is dropped with its rows; Down
// recreates it empty, as 00003_org_people.sql created it, and Up applies again.
// See docs/operations/access/memberships.md#employee_roles.
func TestEmployeeRoleSchedulesDroppedAndRolledBack(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 11); err != nil {
		t.Fatalf("UpTo(11): %v", err)
	}
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{accessInsertOrg, []any{peopleOrgID}},
		{accessInsertUser, []any{peopleUserID}},
		{`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ($1, $2, $3, 'Ann', now(), now())`, []any{peopleEmpID, peopleOrgID, peopleUserID}},
		{`INSERT INTO roles (id, level, org_id, name, default_salary, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Manager', 1000, now(), now())`, []any{peopleRoleID, peopleOrgID}},
		{`INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, created_at, updated_at)
			VALUES ($1, $2, $3, 1000, '2026-01-01', now(), now())`, []any{peopleERID, peopleEmpID, peopleRoleID}},
		{`INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at, ends_at, created_at)
			VALUES (gen_random_uuid(), $1, 1, '09:00', '17:00', now())`, []any{peopleERID}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("before the migration: %s: %v", stmt.sql, err)
		}
	}
	exists := func() bool {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'employee_role_schedules'`).Scan(&n); err != nil {
			t.Fatalf("tables: %v", err)
		}
		return n == 1
	}
	salary := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT salary::text FROM employee_roles WHERE id = $1`, peopleERID).
			Scan(&s); err != nil {
			t.Fatalf("the employee's role: %v", err)
		}
		return s
	}

	if _, err := provider.UpTo(ctx, 12); err != nil {
		t.Fatalf("UpTo(12) with a schedule row: %v", err)
	}
	if exists() {
		t.Error("employee_role_schedules exists after Up")
	}
	if got := salary(); got != "1000.00" {
		t.Errorf("the salaried role after Up: salary %s, want 1000.00 kept", got)
	}

	if _, err := provider.Down(ctx); err != nil {
		t.Fatalf("Down: %v", err)
	}
	if !exists() {
		t.Fatal("employee_role_schedules is not recreated by Down")
	}
	want := []string{
		"created_at timestamp with time zone NOT NULL",
		"employee_role_id uuid NOT NULL",
		"ends_at time without time zone NOT NULL",
		"id uuid NOT NULL",
		"starts_at time without time zone NOT NULL",
		"weekday smallint NOT NULL",
	}
	if got := columns(t, pool, "employee_role_schedules"); !slices.Equal(got, want) {
		t.Errorf("employee_role_schedules columns after Down =\n%v\nwant\n%v", got, want)
	}
	var rows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM employee_role_schedules`).Scan(&rows); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if rows != 0 {
		t.Errorf("employee_role_schedules after Down holds %d rows, want it empty", rows)
	}
	const day = `INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at, ends_at,
		created_at) VALUES (gen_random_uuid(), $1, $2, '22:00', '06:00', now())`
	assertAccepted(t, pool, true, "Monday, past midnight", day, peopleERID, 1)
	assertAccepted(t, pool, true, "Sunday", day, peopleERID, 7)
	assertAccepted(t, pool, false, "Monday twice", day, peopleERID, 1)
	assertAccepted(t, pool, false, "weekday 0", day, peopleERID, 0)
	assertAccepted(t, pool, false, "weekday 8", day, peopleERID, 8)
	assertAccepted(t, pool, false, "a role that does not exist", day,
		"00000000-0000-0000-0000-0000000002ff", 2)

	if _, err := provider.UpTo(ctx, 12); err != nil {
		t.Fatalf("Up again: %v", err)
	}
	if exists() {
		t.Error("employee_role_schedules exists after Up again")
	}
}
