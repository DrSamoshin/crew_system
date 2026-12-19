package staff

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// scheduleAnna puts Anna on P1 as a Barista on Sunday 20 December, 10:00–14:00 in Vilnius, and
// gives her Barista row an hourly rate.
func scheduleAnna(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`UPDATE employee_roles SET hourly_rate = 10 WHERE employee_id = '` + anna + `'`,
		`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-0000000005a1', '` + p1 + `', '2026-12-20', '2026-12-20 08:00Z',
			'2026-12-20 12:00Z', now(), now())`,
		`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, created_by,
			created_at, updated_at) SELECT gen_random_uuid(), '00000000-0000-0000-0000-0000000005a1', '` + anna + `',
			role_id, '2026-12-20 08:00Z', '2026-12-20 12:00Z', '` + uEdit + `', now(), now()
			FROM employee_roles WHERE employee_id = '` + anna + `'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

const named = "P1 on 2026-12-20, 10:00–14:00"

// salariedRole gives Anna a second role, an org role on a salary of 1000 since 2026-01-01 working
// Mondays 09:00–17:00, and returns its row.
func salariedRole(t *testing.T, pool *pgxpool.Pool) pgtype.UUID {
	t.Helper()
	const role, row = "00000000-0000-0000-0000-0000000005b1", "00000000-0000-0000-0000-0000000005b2"
	for _, q := range []string{
		`INSERT INTO roles (id, level, org_id, name, default_salary, created_at, updated_at)
			VALUES ('` + role + `', 'org', '` + orgID + `', 'Office manager', 1000, now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, created_at, updated_at)
			VALUES ('` + row + `', '` + anna + `', '` + role + `', 1000, '2026-01-01', now(), now())`,
		`INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at, ends_at, created_at)
			VALUES (gen_random_uuid(), '` + row + `', 1, '09:00', '17:00', now())`,
	} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return uuid(t, row)
}

func TestEndingARoleIsRefusedWhileItsAssignmentsLieAfter(t *testing.T) {
	pool := changeFixture(t)
	scheduleAnna(t, pool)
	ctx := context.Background()
	row, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	_, err := EndRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), row, date(2026, 12, 19), now)
	if !errors.Is(err, ErrScheduled) || !strings.HasSuffix(err.Error(), named) {
		t.Errorf("ending before the assignment: %v, want it named", err)
	}
	if _, err := EndRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), row, date(2026, 12, 20), now); err != nil {
		t.Errorf("ending on the assignment's day: %v", err)
	}
}

func TestDismissingIsRefusedWhileAssignmentsLieAfter(t *testing.T) {
	pool := changeFixture(t)
	scheduleAnna(t, pool)
	ctx := context.Background()
	if err := Dismiss(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), date(2026, 12, 19), now); !errors.Is(err, ErrScheduled) {
		t.Errorf("dismissing before the assignment: %v, want %v", err, ErrScheduled)
	}
	if err := Dismiss(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), date(2026, 12, 20), now); err != nil {
		t.Errorf("dismissing on the assignment's day: %v", err)
	}
}

func TestAChangeKeepsLaterAssignmentsValid(t *testing.T) {
	pool := changeFixture(t)
	scheduleAnna(t, pool)
	grantAdmin(t, pool, "point.payroll.edit")
	ctx := context.Background()
	row, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	change := func(c Change) error {
		_, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), row, c, now)
		return err
	}
	from := date(2026, 12, 16)
	// Moved to P2 only, the assignment at P1 loses its point.
	err := change(Change{From: from, Points: []pgtype.UUID{uuid(t, p2)}, PointsGiven: true})
	if !errors.Is(err, ErrChangeScheduled) || !strings.HasSuffix(err.Error(), named) {
		t.Errorf("losing the point: %v, want it named", err)
	}
	// Without an hourly rate it cannot be paid.
	if err := change(Change{From: from, Pay: &Pay{}}); !errors.Is(err, ErrChangeScheduled) {
		t.Errorf("losing the rate: %v, want %v", err, ErrChangeScheduled)
	}
	// A role is paid one way, so salary hours come from another role of hers: a manager on a salary
	// works a barista shift only at other hours. Salary hours on Sunday 09:00–12:00 meet the
	// assignment's 10:00–14:00.
	salaried := salariedRole(t, pool)
	changeSalaried := func(c Change) error {
		_, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), salaried, c, now)
		return err
	}
	sunday := []ScheduleDay{{Weekday: 7, StartsAt: "09:00", EndsAt: "12:00"}}
	if err := changeSalaried(Change{From: from, Schedule: sunday, ScheduleGiven: true}); !errors.Is(err, ErrChangeScheduled) {
		t.Errorf("salary hours at its time: %v, want %v", err, ErrChangeScheduled)
	}
	// Saturday's hours running past midnight into Sunday meet it too.
	saturday := []ScheduleDay{{Weekday: 6, StartsAt: "22:00", EndsAt: "11:00"}}
	if err := changeSalaried(Change{From: from, Schedule: saturday, ScheduleGiven: true}); !errors.Is(err, ErrChangeScheduled) {
		t.Errorf("the night before's hours: %v, want %v", err, ErrChangeScheduled)
	}
	// Salary hours at another time go through.
	if err := changeSalaried(Change{From: from,
		Schedule: []ScheduleDay{{Weekday: 7, StartsAt: "15:00", EndsAt: "18:00"}}, ScheduleGiven: true}); err != nil {
		t.Errorf("salary hours at another time: %v", err)
	}
	// Keeping the point goes through.
	if err := change(Change{From: date(2026, 12, 17), Points: []pgtype.UUID{uuid(t, p1), uuid(t, p2)},
		PointsGiven: true}); err != nil {
		t.Errorf("keeping the point: %v", err)
	}
}

func TestAnotherRolesSalaryHoursMayNotMeetTheAssignment(t *testing.T) {
	pool := changeFixture(t)
	scheduleAnna(t, pool)
	ctx := context.Background()
	// Anna also holds a salaried org role, Head, Mondays 09:00–13:00.
	var head pgtype.UUID
	if err := pool.QueryRow(ctx, `WITH r AS (
			INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, 'Head', now(), now()) RETURNING id),
		er AS (INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), $2, r.id, 1500, '2026-02-01', now(), now() FROM r RETURNING id)
		INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at, ends_at, created_at)
		SELECT gen_random_uuid(), er.id, 1, '09:00', '13:00', now() FROM er RETURNING employee_role_id`,
		orgID, anna).Scan(&head); err != nil {
		t.Fatal(err)
	}
	// Moving Head's hours to Sunday 12:00–20:00 meets her Barista shift of 10:00–14:00.
	_, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), head, Change{From: date(2026, 12, 16),
		Schedule: []ScheduleDay{{Weekday: 7, StartsAt: "12:00", EndsAt: "20:00"}}, ScheduleGiven: true}, now)
	if !errors.Is(err, ErrChangeScheduled) || !strings.HasSuffix(err.Error(), named) {
		t.Errorf("another role's salary hours: %v, want the Barista shift named", err)
	}
}

// annaAway records an unpaid vacation of Anna on 21–22 December.
func annaAway(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO absences (id, employee_id, kind, starts_on, ends_on,
		amount, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), '`+anna+`', 'unpaid_vacation', '2026-12-21', '2026-12-22', 0, '`+uEdit+`', now(), now())`); err != nil {
		t.Fatal(err)
	}
}

const away = "absence 2026-12-21–2026-12-22"

func TestEndingARoleIsRefusedWhileAbsencesLieAfterTheLastValidRole(t *testing.T) {
	pool := changeFixture(t)
	annaAway(t, pool)
	ctx := context.Background()
	row, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	_, err := EndRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), row, date(2026, 12, 21), now)
	if !errors.Is(err, ErrAbsences) || !strings.HasSuffix(err.Error(), away) {
		t.Errorf("ending inside the absence: %v, want it named", err)
	}
	if _, err := EndRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), row, date(2026, 12, 22), now); err != nil {
		t.Errorf("ending on its last day: %v", err)
	}
}

func TestDismissingIsRefusedWhileAbsencesLieAfter(t *testing.T) {
	pool := changeFixture(t)
	annaAway(t, pool)
	ctx := context.Background()
	if err := Dismiss(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), date(2026, 12, 20), now); !errors.Is(err, ErrAbsences) {
		t.Errorf("dismissing before the absence: %v, want %v", err, ErrAbsences)
	}
	if err := Dismiss(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), date(2026, 12, 22), now); err != nil {
		t.Errorf("dismissing on its last day: %v", err)
	}
}
