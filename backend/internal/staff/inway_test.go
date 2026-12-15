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
	// Salary hours on Sunday 09:00–12:00 meet the assignment's 10:00–14:00.
	sunday := []ScheduleDay{{Weekday: 7, StartsAt: "09:00", EndsAt: "12:00"}}
	if err := change(Change{From: from, Pay: &Pay{Salary: "1000", HourlyRate: "10"}, Schedule: sunday,
		ScheduleGiven: true}); !errors.Is(err, ErrChangeScheduled) {
		t.Errorf("salary hours at its time: %v, want %v", err, ErrChangeScheduled)
	}
	// After the assignment, or at another hour, the change goes through.
	if err := change(Change{From: from, Points: []pgtype.UUID{uuid(t, p1), uuid(t, p2)}, PointsGiven: true}); err != nil {
		t.Errorf("keeping the point: %v", err)
	}
}
