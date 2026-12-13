package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The tables of #83: vacation_norms, employees, employee_roles, employee_role_points,
// employee_role_schedules, registration_invitations.

const (
	peopleOrgID   = "00000000-0000-0000-0000-000000000202"
	peopleUserID  = "00000000-0000-0000-0000-000000000201"
	peopleUser2ID = "00000000-0000-0000-0000-000000000203"
	peopleEmpID   = "00000000-0000-0000-0000-000000000204"
	peopleRoleID  = "00000000-0000-0000-0000-000000000205"
	peopleERID    = "00000000-0000-0000-0000-000000000206"
	peoplePointID = "00000000-0000-0000-0000-000000000207"
)

// peoplePool has an organisation, two users, an employee, a point role and one employee role.
func peoplePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := migratedPool(t)
	ctx := context.Background()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{accessInsertOrg, []any{peopleOrgID}},
		{accessInsertUser, []any{peopleUserID}},
		{accessInsertUser, []any{peopleUser2ID}},
		{`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ($1, $2, $3, 'Ann', now(), now())`, []any{peopleEmpID, peopleOrgID, peopleUserID}},
		{`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ($1, 'point', $2, 'Barista', now(), now())`, []any{peopleRoleID, peopleOrgID}},
		{`INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, ends_on,
			created_at, updated_at)
			VALUES ($1, $2, $3, 1000, '2026-01-01', '2026-04-30', now(), now())`,
			[]any{peopleERID, peopleEmpID, peopleRoleID}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("%s: %v", stmt.sql, err)
		}
	}
	return pool
}

func assertAccepted(t *testing.T, pool *pgxpool.Pool, want bool, what, sql string, args ...any) {
	t.Helper()
	_, err := pool.Exec(context.Background(), sql, args...)
	if (err == nil) != want {
		t.Errorf("%s: error %v, want accepted %v", what, err, want)
	}
}

func TestOrgPeopleTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"vacation_norms": {
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NULL",
			"days_per_year smallint NOT NULL",
			"id uuid NOT NULL",
			"org_id uuid NOT NULL",
			"starts_on date NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"employees": {
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NULL",
			"display_name character varying(100) NOT NULL",
			"id uuid NOT NULL",
			"org_id uuid NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
			"user_id uuid NULL",
		},
		"employee_roles": {
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NULL",
			"employee_id uuid NOT NULL",
			"ends_on date NULL",
			"hourly_rate numeric(10,2) NULL",
			"id uuid NOT NULL",
			"role_id uuid NOT NULL",
			"salary numeric(10,2) NULL",
			"starts_on date NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"employee_role_points": {
			"created_at timestamp with time zone NOT NULL",
			"employee_role_id uuid NOT NULL",
			"id uuid NOT NULL",
			"point_id uuid NOT NULL",
		},
		"employee_role_schedules": {
			"created_at timestamp with time zone NOT NULL",
			"employee_role_id uuid NOT NULL",
			"ends_at time without time zone NOT NULL",
			"id uuid NOT NULL",
			"starts_at time without time zone NOT NULL",
			"weekday smallint NOT NULL",
		},
		"registration_invitations": {
			"code character varying(32) NOT NULL",
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NOT NULL",
			"expires_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"org_id uuid NULL",
			"revoked_at timestamp with time zone NULL",
			"used_at timestamp with time zone NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

func TestVacationNormsOnePerDayAndNotNegative(t *testing.T) {
	pool := peoplePool(t)
	const insert = `INSERT INTO vacation_norms (id, org_id, days_per_year, starts_on, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, $3, now(), now())`
	assertAccepted(t, pool, true, "the first norm", insert, peopleOrgID, 24, "2026-01-01")
	assertAccepted(t, pool, true, "a norm from a later day", insert, peopleOrgID, 28, "2027-01-01")
	assertAccepted(t, pool, false, "a second norm on the same day", insert, peopleOrgID, 30, "2026-01-01")
	assertAccepted(t, pool, false, "a negative norm", insert, peopleOrgID, -1, "2028-01-01")
}

func TestEmployeesOneUserPerOrganisation(t *testing.T) {
	pool := peoplePool(t)
	const insert = `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 'Bob', now(), now())`
	assertAccepted(t, pool, false, "a second employee of the same user", insert, peopleOrgID, peopleUserID)
	assertAccepted(t, pool, true, "an employee of another user", insert, peopleOrgID, peopleUser2ID)
	assertAccepted(t, pool, true, "an employee without a user", insert, peopleOrgID, nil)
	assertAccepted(t, pool, true, "a second employee without a user", insert, peopleOrgID, nil)
}

func TestEmployeeRolesNeverOverlapForTheSameRole(t *testing.T) {
	pool := peoplePool(t)
	const insert = `INSERT INTO employee_roles (id, employee_id, role_id, hourly_rate, starts_on,
		ends_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 9.50, $3, $4, now(), now())`
	// The existing row runs 2026-01-01 to 2026-04-30, both days included.
	assertAccepted(t, pool, false, "a row starting on the last day of the existing one",
		insert, peopleEmpID, peopleRoleID, "2026-04-30", nil)
	assertAccepted(t, pool, false, "an open row starting before the existing one",
		insert, peopleEmpID, peopleRoleID, "2025-06-01", nil)
	assertAccepted(t, pool, true, "a row from the next day, open-ended",
		insert, peopleEmpID, peopleRoleID, "2026-05-01", nil)
	assertAccepted(t, pool, false, "a row overlapping the open-ended one",
		insert, peopleEmpID, peopleRoleID, "2030-01-01", "2030-12-31")
}

func TestEmployeeRolesSeveralRolesAtOnce(t *testing.T) {
	pool := peoplePool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), 'point', $1, 'Baker', now(), now())`, peopleOrgID); err != nil {
		t.Fatalf("role: %v", err)
	}
	assertAccepted(t, pool, true, "another role in the same period", `INSERT INTO employee_roles (id,
		employee_id, role_id, hourly_rate, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), $1, id, 8, '2026-01-01', now(), now() FROM roles
		WHERE name = 'Baker'`, peopleEmpID)
}

func TestEmployeeRolesChecks(t *testing.T) {
	pool := peoplePool(t)
	const insert = `INSERT INTO employee_roles (id, employee_id, role_id, salary, hourly_rate,
		starts_on, ends_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, now(), now())`
	assertAccepted(t, pool, false, "ends before it starts",
		insert, peopleEmpID, peopleRoleID, nil, nil, "2027-02-01", "2027-01-31")
	assertAccepted(t, pool, true, "ends on the day it starts",
		insert, peopleEmpID, peopleRoleID, nil, nil, "2027-02-01", "2027-02-01")
	assertAccepted(t, pool, false, "a negative salary",
		insert, peopleEmpID, peopleRoleID, -1, nil, "2028-01-01", nil)
	assertAccepted(t, pool, false, "a negative hourly rate",
		insert, peopleEmpID, peopleRoleID, nil, -1, "2028-01-01", nil)
}

func TestEmployeeRolePointsAndSchedulesUnique(t *testing.T) {
	pool := peoplePool(t)
	const point = `INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		VALUES (gen_random_uuid(), $1, $2, now())`
	assertAccepted(t, pool, true, "a point", point, peopleERID, peoplePointID)
	assertAccepted(t, pool, false, "the same point twice", point, peopleERID, peoplePointID)

	const day = `INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at,
		ends_at, created_at) VALUES (gen_random_uuid(), $1, $2, '22:00', '06:00', now())`
	assertAccepted(t, pool, true, "Monday, past midnight", day, peopleERID, 1)
	assertAccepted(t, pool, true, "Sunday", day, peopleERID, 7)
	assertAccepted(t, pool, false, "Monday twice", day, peopleERID, 1)
	assertAccepted(t, pool, false, "weekday 0", day, peopleERID, 0)
	assertAccepted(t, pool, false, "weekday 8", day, peopleERID, 8)
}

func TestRegistrationInvitationCodeUnique(t *testing.T) {
	pool := peoplePool(t)
	const insert = `INSERT INTO registration_invitations (id, code, expires_at, created_by,
		created_at) VALUES (gen_random_uuid(), $1, now() + interval '14 days', $2, now())`
	assertAccepted(t, pool, true, "an invitation", insert, "ABC123", peopleUserID)
	assertAccepted(t, pool, false, "the same code twice", insert, "ABC123", peopleUserID)
}

// point_id has no reference until the points migration creates points.
func TestEmployeeRolePointsReferenceOnlyTheirRole(t *testing.T) {
	pool := migratedPool(t)
	var targets []string
	rows, err := pool.Query(context.Background(), `SELECT confrelid::regclass::text FROM pg_constraint
		WHERE conrelid = 'public.employee_role_points'::regclass AND contype = 'f'`)
	if err != nil {
		t.Fatalf("foreign keys: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var target string
		if err := rows.Scan(&target); err != nil {
			t.Fatalf("scan: %v", err)
		}
		targets = append(targets, target)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("foreign keys: %v", err)
	}
	if want := []string{"employee_roles"}; !slices.Equal(targets, want) {
		t.Errorf("employee_role_points references %v, want %v", targets, want)
	}
}
