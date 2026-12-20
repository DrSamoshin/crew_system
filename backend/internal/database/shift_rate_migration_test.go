package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The rate per shift of #506: roles.default_shift_rate, employee_roles.shift_rate, and one form of
// pay at most among a salary, an hourly rate and a rate per shift.

func TestShiftRateRolesOneFormOfPay(t *testing.T) {
	pool := rolesPool(t)
	const insert = `INSERT INTO roles (id, level, org_id, name, default_salary, default_hourly_rate,
		default_shift_rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, now(), now())`
	for _, c := range []struct {
		what                string
		level               string
		org                 any
		salary, rate, shift any
		ok                  bool
	}{
		{"a point role with a rate per shift", "point", rolesOrgID, nil, nil, "60.00", true},
		{"an org role with a rate per shift", "org", rolesOrgID, nil, nil, "60.00", true},
		{"a rate per shift and a salary", "point", rolesOrgID, "1000.00", nil, "60.00", false},
		{"a rate per shift and an hourly rate", "point", rolesOrgID, nil, "9.50", "60.00", false},
		{"a salary and an hourly rate", "point", rolesOrgID, "1000.00", "9.50", nil, false},
		{"all three", "point", rolesOrgID, "1000.00", "9.50", "60.00", false},
		{"no pay", "point", rolesOrgID, nil, nil, nil, true},
		{"a device role with a rate per shift", "device", rolesOrgID, nil, nil, "60.00", false},
		{"a platform role with a rate per shift", "platform", nil, nil, nil, "60.00", false},
	} {
		assertAccepted(t, pool, c.ok, c.what, insert, c.level, c.org, c.what, c.salary, c.rate, c.shift)
	}
}

func TestShiftRateEmployeeRolesOneFormOfPay(t *testing.T) {
	pool := peoplePool(t)
	const insert = `INSERT INTO employee_roles (id, employee_id, role_id, salary, hourly_rate,
		shift_rate, starts_on, ends_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $6, now(), now())`
	assertAccepted(t, pool, false, "a negative rate per shift",
		insert, peopleEmpID, peopleRoleID, nil, nil, -1, "2031-01-01")
	assertAccepted(t, pool, false, "a rate per shift and a salary",
		insert, peopleEmpID, peopleRoleID, 1000, nil, 60, "2031-01-02")
	assertAccepted(t, pool, false, "a rate per shift and an hourly rate",
		insert, peopleEmpID, peopleRoleID, nil, 10, 60, "2031-01-03")
	assertAccepted(t, pool, false, "a salary and an hourly rate",
		insert, peopleEmpID, peopleRoleID, 1000, 10, nil, "2031-01-04")
	assertAccepted(t, pool, true, "a rate per shift alone",
		insert, peopleEmpID, peopleRoleID, nil, nil, 60, "2031-01-05")
	assertAccepted(t, pool, true, "a rate per shift of zero",
		insert, peopleEmpID, peopleRoleID, nil, nil, 0, "2031-01-06")
	assertAccepted(t, pool, true, "no pay",
		insert, peopleEmpID, peopleRoleID, nil, nil, nil, "2031-01-07")
}

// Rows written before the migration are kept unchanged, and Down then Up again succeeds.
func TestShiftRateUpKeepsRowsAndRollsBack(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 10); err != nil {
		t.Fatalf("UpTo(10): %v", err)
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
			VALUES ($1, 'point', $2, 'Manager', 1000, now(), now())`, []any{peopleRoleID, peopleOrgID}},
		{`INSERT INTO roles (id, level, org_id, name, default_hourly_rate, created_at, updated_at)
			VALUES (gen_random_uuid(), 'point', $1, 'Barista', 9.50, now(), now())`, []any{peopleOrgID}},
		{`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, 'Accountant', now(), now())`, []any{peopleOrgID}},
		{`INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, ends_on, created_at,
			updated_at) VALUES ($1, $2, $3, 1000, '2026-01-01', '2026-12-31', now(), now())`,
			[]any{peopleERID, peopleEmpID, peopleRoleID}},
		{`INSERT INTO employee_roles (id, employee_id, role_id, hourly_rate, starts_on, created_at,
			updated_at) SELECT gen_random_uuid(), $1, id, 9.50, '2026-02-01', now(), now()
			FROM roles WHERE name = 'Barista'`, []any{peopleEmpID}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("before the migration: %s: %v", stmt.sql, err)
		}
	}
	rows := func() string {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT string_agg(name || ':' || COALESCE(default_salary::text, '-') || ':'
				|| COALESCE(default_hourly_rate::text, '-'), ',' ORDER BY name)
				FROM roles WHERE org_id = $1)
			|| ' | ' ||
			(SELECT string_agg(r.name || ':' || COALESCE(er.salary::text, '-') || ':'
				|| COALESCE(er.hourly_rate::text, '-') || ':' || er.starts_on::text || ':'
				|| COALESCE(er.ends_on::text, '-'), ',' ORDER BY r.name)
				FROM employee_roles er JOIN roles r ON r.id = er.role_id)`, peopleOrgID).Scan(&got); err != nil {
			t.Fatalf("rows: %v", err)
		}
		return got
	}
	hasColumn := func(table, column string) bool {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2`, table, column).
			Scan(&n); err != nil {
			t.Fatalf("columns: %v", err)
		}
		return n == 1
	}
	const employeeRole = `INSERT INTO employee_roles (id, employee_id, role_id, salary, hourly_rate,
		starts_on, ends_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $5, now(), now())`
	before := rows()

	if _, err := provider.UpTo(ctx, 11); err != nil {
		t.Fatalf("UpTo(11): %v", err)
	}
	if got := rows(); got != before {
		t.Errorf("rows after Up =\n%s\nwant\n%s", got, before)
	}
	var withShiftRate int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM roles WHERE default_shift_rate IS NOT NULL)
		+ (SELECT count(*) FROM employee_roles WHERE shift_rate IS NOT NULL)`).Scan(&withShiftRate); err != nil {
		t.Fatalf("count: %v", err)
	}
	if withShiftRate != 0 {
		t.Errorf("%d rows have a rate per shift after Up, want 0", withShiftRate)
	}

	if _, err := provider.DownTo(ctx, 10); err != nil {
		t.Fatalf("DownTo(10): %v", err)
	}
	if got := rows(); got != before {
		t.Errorf("rows after Down =\n%s\nwant\n%s", got, before)
	}
	if hasColumn("roles", "default_shift_rate") || hasColumn("employee_roles", "shift_rate") {
		t.Error("after Down a rate per shift column is left")
	}
	if err := insertRole(pool, "point", peopleOrgID, "Both", "1000.00", "9.50", false); err == nil {
		t.Error("after Down, a role with a salary and an hourly rate was accepted")
	}
	if err := insertRole(pool, "device", peopleOrgID, "Paid device", nil, "9.50", false); err == nil {
		t.Error("after Down, a device role with an hourly rate was accepted")
	}
	assertAccepted(t, pool, false, "after Down, an employee's role with a salary and an hourly rate",
		employeeRole, peopleEmpID, peopleRoleID, 1000, 10, "2031-01-01")
	assertAccepted(t, pool, true, "after Down, an employee's role with an hourly rate alone",
		employeeRole, peopleEmpID, peopleRoleID, nil, 10, "2031-01-02")

	if _, err := provider.UpTo(ctx, 11); err != nil {
		t.Fatalf("UpTo(11) again: %v", err)
	}
	if !hasColumn("roles", "default_shift_rate") || !hasColumn("employee_roles", "shift_rate") {
		t.Error("after Up again a rate per shift column is missing")
	}
	assertAccepted(t, pool, false, "after Up again, an employee's role with an hourly rate and a rate per shift",
		`INSERT INTO employee_roles (id, employee_id, role_id, hourly_rate, shift_rate, starts_on, ends_on,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 10, 60, '2031-01-03', '2031-01-03',
			now(), now())`, peopleEmpID, peopleRoleID)
}
