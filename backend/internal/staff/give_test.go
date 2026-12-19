package staff

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// giveFixture adds to the staff fixture: roles with pay and rights, an archived role, and a point
// of another organisation. It returns their ids by name.
func giveFixture(t *testing.T) (*pgxpool.Pool, map[string]pgtype.UUID) {
	t.Helper()
	pool := fixture(t)
	ctx := context.Background()
	ids := map[string]pgtype.UUID{}
	role := func(name, level string, salary, hourly any, archived bool, rights ...string) {
		t.Helper()
		var id pgtype.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, default_salary, default_hourly_rate,
			archived_at, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4::text::numeric, $5::text::numeric,
			CASE WHEN $6::boolean THEN now() END, now(), now()) RETURNING id`,
			level, orgID, name, salary, hourly, archived).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`,
				id, r); err != nil {
				t.Fatal(err)
			}
		}
		ids[name] = id
	}
	role("Cook", "point", nil, "12.50", false)
	role("Supervisor", "point", nil, nil, false, "point.shifts.edit", "point.shifts.view")
	role("Accountant", "org", "1500.00", nil, false)
	role("Old", "point", nil, nil, true)
	for _, q := range []string{
		`INSERT INTO organisations (id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000ad02', 'Other', now(), now())`,
		`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000bd09', '00000000-0000-0000-0000-00000000ad02', 'X',
			'Europe/Vilnius', '2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return pool, ids
}

// grantAdmin adds rights to the Admin role, held by uEdit.
func grantAdmin(t *testing.T, pool *pgxpool.Pool, rights ...string) {
	t.Helper()
	for _, r := range rights {
		if _, err := pool.Exec(context.Background(), `INSERT INTO role_rights (id, role_id, "right")
			SELECT gen_random_uuid(), id, $1 FROM roles WHERE org_id = $2 AND name = 'Admin'`, r, orgID); err != nil {
			t.Fatal(err)
		}
	}
}

var past = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

func give(t *testing.T, pool *pgxpool.Pool, user, employee string, a Assignment) (Role, error) {
	t.Helper()
	return GiveRole(context.Background(), pool, subject(t, pool, user), uuid(t, employee), a, now)
}

func TestARoleIsGivenFromAPastDayAtItsPoints(t *testing.T) {
	pool, ids := giveFixture(t)
	r, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1), uuid(t, p2)}})
	if err != nil {
		t.Fatalf("GiveRole: %v", err)
	}
	if r.Name != "Cook" || r.Level != "point" || !r.StartsOn.Equal(past) || len(r.Points) != 2 {
		t.Errorf("role = %+v", r)
	}
	var hourly string
	var points int
	if err := pool.QueryRow(context.Background(), `SELECT er.hourly_rate::text,
		(SELECT count(*) FROM employee_role_points WHERE employee_role_id = er.id)
		FROM employee_roles er WHERE er.id = $1`, r.ID).Scan(&hourly, &points); err != nil {
		t.Fatal(err)
	}
	// Pay starts as the role's defaults.
	if hourly != "12.50" || points != 2 {
		t.Errorf("hourly %q, points %d; want 12.50 at 2", hourly, points)
	}
	var action string
	var via bool
	if err := pool.QueryRow(context.Background(), `SELECT action, (payload->'actor'->>'via_platform_role')::boolean
		FROM audit_records WHERE target_type = 'employee_roles' AND target_id = $1`, r.ID).Scan(&action,
		&via); err != nil {
		t.Fatalf("audit record: %v", err)
	}
	if action != ActionGiveEmployeeRole || via {
		t.Errorf("recorded %q via platform %v; want %q by the employee's own rights", action, via,
			ActionGiveEmployeeRole)
	}
}

func TestAPointRoleNeedsPointsOfTheOrganisationAndAnOrgRoleNone(t *testing.T) {
	pool, ids := giveFixture(t)
	salary := []ScheduleDay{{Weekday: 1, StartsAt: "09:00", EndsAt: "18:00"}}
	for name, a := range map[string]Assignment{
		"no point":          {RoleID: ids["Cook"], StartsOn: past},
		"another org's":     {RoleID: ids["Cook"], StartsOn: past, Points: []pgtype.UUID{uuid(t, "00000000-0000-0000-0000-00000000bd09")}},
		"org role at point": {RoleID: ids["Accountant"], StartsOn: past, Points: []pgtype.UUID{uuid(t, p1)}, Schedule: salary},
	} {
		if _, err := give(t, pool, uEdit, eve, a); !errors.Is(err, ErrPoints) {
			t.Errorf("%s: error %v, want %v", name, err, ErrPoints)
		}
	}
}

func TestAnArchivedRoleIsNotGiven(t *testing.T) {
	pool, ids := giveFixture(t)
	_, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Old"], StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1)}})
	if !errors.Is(err, ErrArchived) {
		t.Errorf("error %v, want %v", err, ErrArchived)
	}
}

func TestTheGiverHoldsStaffEditAndEveryRightInTheScope(t *testing.T) {
	pool, ids := giveFixture(t)
	// Admin holds org.staff.edit but not point.shifts.edit.
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Supervisor"], StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1)}}); !errors.Is(err, ErrNotHeld) {
		t.Errorf("a right not held: error %v, want %v", err, ErrNotHeld)
	}
	// The lead holds point.staff.edit at P1 only.
	if _, err := give(t, pool, uPoint, eve, Assignment{RoleID: barista, StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p2)}}); !errors.Is(err, ErrNotHeld) {
		t.Errorf("a point outside the scope: error %v, want %v", err, ErrNotHeld)
	}
	if _, err := give(t, pool, uPoint, eve, Assignment{RoleID: barista, StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1)}}); err != nil {
		t.Errorf("at the lead's point: %v", err)
	}
	// Without staff.edit anywhere the employee is not found.
	if _, err := give(t, pool, uView, eve, Assignment{RoleID: barista, StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1)}}); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with view only: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestNobodyGivesTheirOwnEmployeeARole(t *testing.T) {
	pool, _ := giveFixture(t)
	if _, err := give(t, pool, uPoint, lead, Assignment{RoleID: barista, StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1)}}); !errors.Is(err, ErrOwnEmployee) {
		t.Errorf("error %v, want %v", err, ErrOwnEmployee)
	}
}

func TestDifferentPayNeedsPayrollEdit(t *testing.T) {
	pool, ids := giveFixture(t)
	at := []pgtype.UUID{uuid(t, p1)}
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: at,
		Pay: &Pay{HourlyRate: "15"}}); !errors.Is(err, ErrPayRight) {
		t.Errorf("without payroll.edit: error %v, want %v", err, ErrPayRight)
	}
	// The defaults given explicitly need nothing more.
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: at,
		Pay: &Pay{HourlyRate: "12.5"}}); err != nil {
		t.Errorf("the default pay given: %v", err)
	}
	grantAdmin(t, pool, "point.payroll.edit")
	r, err := give(t, pool, uEdit, boris, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: at,
		Pay: &Pay{HourlyRate: "15"}})
	if err != nil {
		t.Fatalf("with payroll.edit: %v", err)
	}
	var hourly string
	if err := pool.QueryRow(context.Background(), `SELECT hourly_rate::text FROM employee_roles WHERE id = $1`,
		r.ID).Scan(&hourly); err != nil || hourly != "15.00" {
		t.Errorf("hourly %q, %v; want 15.00", hourly, err)
	}
	if _, err := give(t, pool, uEdit, anna, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: at,
		Pay: &Pay{HourlyRate: "1.234"}}); !errors.Is(err, ErrPay) {
		t.Errorf("a malformed amount: error %v, want %v", err, ErrPay)
	}
}

func TestDifferentPayOnAnOrgRoleNeedsOrgPayrollEdit(t *testing.T) {
	pool, ids := giveFixture(t)
	salary := []ScheduleDay{{Weekday: 1, StartsAt: "09:00", EndsAt: "18:00"}}
	grantAdmin(t, pool, "point.payroll.edit")
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Accountant"], StartsOn: past,
		Pay: &Pay{Salary: "2000"}, Schedule: salary}); !errors.Is(err, ErrPayRight) {
		t.Errorf("with point.payroll.edit only: error %v, want %v", err, ErrPayRight)
	}
	grantAdmin(t, pool, "org.payroll.edit")
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Accountant"], StartsOn: past,
		Pay: &Pay{Salary: "2000"}, Schedule: salary}); err != nil {
		t.Errorf("with org.payroll.edit: %v", err)
	}
}

func TestDifferentPayAtSeveralPointsNeedsPayrollEditAtEach(t *testing.T) {
	pool, ids := giveFixture(t)
	ctx := context.Background()
	// Admin, with org.staff.edit everywhere, gets point.payroll.edit at P1 only, through a point
	// role held there.
	var payroll pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), 'point', $1, 'Pay clerk', now(), now()) RETURNING id`, orgID).Scan(&payroll); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'point.payroll.edit')`,
		`WITH er AS (INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000ee07', $1, '2026-01-01', now(), now())
			RETURNING id)
		INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
			SELECT gen_random_uuid(), er.id, '` + p1 + `', now() FROM er`,
	} {
		if _, err := pool.Exec(ctx, q, payroll); err != nil {
			t.Fatal(err)
		}
	}
	both := []pgtype.UUID{uuid(t, p1), uuid(t, p2)}
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: both,
		Pay: &Pay{HourlyRate: "15"}}); !errors.Is(err, ErrPayRight) {
		t.Errorf("payroll.edit missing at P2: error %v, want %v", err, ErrPayRight)
	}
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1)}, Pay: &Pay{HourlyRate: "15"}}); err != nil {
		t.Errorf("at P1 only: %v", err)
	}
}

func TestARightOnlyAPlatformRoleGivesIsRecordedSo(t *testing.T) {
	pool, ids := giveFixture(t)
	// Admin holds staff.edit through their own role and payroll.edit only as a platform
	// Administrator.
	if _, err := pool.Exec(context.Background(), `INSERT INTO platform_assignments (id, user_id, role_id, created_at)
		SELECT gen_random_uuid(), $1, id, now() FROM roles WHERE level = 'platform' AND name = 'Administrator'`,
		uEdit); err != nil {
		t.Fatal(err)
	}
	r, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1)}, Pay: &Pay{HourlyRate: "15"}})
	if err != nil {
		t.Fatalf("GiveRole: %v", err)
	}
	var via bool
	if err := pool.QueryRow(context.Background(), `SELECT (payload->'actor'->>'via_platform_role')::boolean FROM audit_records
		WHERE target_type = 'employee_roles' AND target_id = $1`, r.ID).Scan(&via); err != nil || !via {
		t.Errorf("via platform role %v, %v; want true", via, err)
	}
}

func TestASalaryHasAScheduleAndOnlyASalary(t *testing.T) {
	pool, ids := giveFixture(t)
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Accountant"], StartsOn: past}); !errors.Is(err, ErrSchedule) {
		t.Errorf("a salary without a schedule: error %v, want %v", err, ErrSchedule)
	}
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past,
		Points:   []pgtype.UUID{uuid(t, p1)},
		Schedule: []ScheduleDay{{Weekday: 1, StartsAt: "09:00", EndsAt: "18:00"}}}); !errors.Is(err, ErrSchedule) {
		t.Errorf("a schedule without a salary: error %v, want %v", err, ErrSchedule)
	}
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Accountant"], StartsOn: past,
		Schedule: []ScheduleDay{{Weekday: 8, StartsAt: "09:00", EndsAt: "18:00"}}}); !errors.Is(err, ErrSchedule) {
		t.Errorf("a weekday 8: error %v, want %v", err, ErrSchedule)
	}
	r, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Accountant"], StartsOn: past,
		Schedule: []ScheduleDay{{Weekday: 1, StartsAt: "09:00", EndsAt: "18:00"},
			{Weekday: 5, StartsAt: "22:00", EndsAt: "06:00"}}})
	if err != nil {
		t.Fatalf("a salary with its schedule: %v", err)
	}
	var days int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM employee_role_schedules
		WHERE employee_role_id = $1`, r.ID).Scan(&days); err != nil || days != 2 {
		t.Errorf("schedule days %d, %v; want 2", days, err)
	}
}

func TestTheSameRoleTwiceInOverlappingPeriodsIsRefused(t *testing.T) {
	pool, _ := giveFixture(t)
	// Anna holds Barista from 2026-01-01 with no end.
	if _, err := give(t, pool, uEdit, anna, Assignment{RoleID: barista, StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p2)}}); !errors.Is(err, ErrOverlap) {
		t.Errorf("error %v, want %v", err, ErrOverlap)
	}
	// Dan's Barista ended on 2026-06-30: from July it is given again.
	if _, err := give(t, pool, uEdit, dan, Assignment{RoleID: barista,
		StartsOn: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), Points: []pgtype.UUID{uuid(t, p1)}}); err != nil {
		t.Errorf("after the old period: %v", err)
	}
}

func TestAnEmployeesRoleIsPaidOneWay(t *testing.T) {
	pool, ids := giveFixture(t)
	grantAdmin(t, pool, "point.payroll.edit")
	at := []pgtype.UUID{uuid(t, p1)}
	both := &Pay{Salary: "1000", HourlyRate: "15"}
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: at, Pay: both,
		Schedule: []ScheduleDay{{Weekday: 1, StartsAt: "09:00", EndsAt: "17:00"}}, OneWay: true}); !errors.Is(err, ErrPayBoth) {
		t.Errorf("giving with both: error %v, want %v", err, ErrPayBoth)
	}
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: at,
		Pay: &Pay{HourlyRate: "15"}, OneWay: true}); err != nil {
		t.Errorf("giving with a rate alone: %v", err)
	}
	if _, err := give(t, pool, uEdit, boris, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: at,
		Pay: &Pay{}, OneWay: true}); err != nil {
		t.Errorf("giving with neither: %v", err)
	}
}

func TestBothPaysAreGivenWhileTheFeatureIsOff(t *testing.T) {
	pool, ids := giveFixture(t)
	grantAdmin(t, pool, "point.payroll.edit")
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1)}, Pay: &Pay{Salary: "1000", HourlyRate: "15"},
		Schedule: []ScheduleDay{{Weekday: 1, StartsAt: "09:00", EndsAt: "17:00"}}}); err != nil {
		t.Errorf("both while pay_one_way is off: %v", err)
	}
}
