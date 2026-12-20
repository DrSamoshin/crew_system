package calendar

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
)

const (
	cook    = "00000000-0000-0000-0000-00000000cf03" // paid per shift
	trainee = "00000000-0000-0000-0000-00000000cf04" // no pay
)

// everyPayFixture adds to the fixture, as the shifts_every_pay feature allows: Anna is also a Cook
// at P1 at 50.00 a shift and a Trainee there with no pay. She works a Manager shift on 7 December
// 09:00–13:00, a Cook shift on 8 December, a Trainee shift on 9 December, and misses a Cook shift on
// 14 December, a day of her sick leave.
func everyPayFixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
		($1, 'point', $3, 'Cook', now(), now()), ($2, 'point', $3, 'Trainee', now(), now())`, cook, trainee, orgID)
	exec(`WITH rows AS (
		INSERT INTO employee_roles (id, employee_id, role_id, shift_rate, starts_on, created_at, updated_at) VALUES
			(gen_random_uuid(), $1, $2, 50, '2026-01-01', now(), now()),
			(gen_random_uuid(), $1, $3, NULL, '2026-01-01', now(), now())
		RETURNING id)
		INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		SELECT gen_random_uuid(), id, $4, now() FROM rows`, anna, cook, trainee, p1)
	exec(`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at) VALUES
		('00000000-0000-0000-0000-0000000005b7', $1, '2026-12-07', '2026-12-07 09:00Z', '2026-12-07 13:00Z', now(), now()),
		('00000000-0000-0000-0000-0000000005b8', $1, '2026-12-08', '2026-12-08 09:00Z', '2026-12-08 13:00Z', now(), now()),
		('00000000-0000-0000-0000-0000000005b9', $1, '2026-12-09', '2026-12-09 09:00Z', '2026-12-09 13:00Z', now(), now()),
		('00000000-0000-0000-0000-0000000005c4', $1, '2026-12-14', '2026-12-14 09:00Z', '2026-12-14 13:00Z', now(), now())`,
		p1)
	exec(`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, status,
		created_by, created_at, updated_at)
		SELECT gen_random_uuid(), s.id, $1,
			CASE s.date WHEN '2026-12-07' THEN $2::uuid WHEN '2026-12-09' THEN $4::uuid ELSE $3::uuid END,
			s.starts_at, s.ends_at, CASE WHEN s.date = '2026-12-14' THEN 'missed' ELSE 'scheduled' END, $5, now(), now()
		FROM shifts s WHERE s.id IN ('00000000-0000-0000-0000-0000000005b7', '00000000-0000-0000-0000-0000000005b8',
			'00000000-0000-0000-0000-0000000005b9', '00000000-0000-0000-0000-0000000005c4')`,
		anna, manager, cook, trainee, uStaff)
	return pool
}

func byDay(m Month) map[int]Shift {
	out := map[int]Shift{}
	for _, sh := range m.Shifts {
		out[sh.Date.Day()] = sh
	}
	return out
}

// With shifts_every_pay the month has no salary days, and each shift, under any role, is worth what
// its form of pay gives. See docs/operations/staff/calendar.md#what-a-day-shows.
func TestEveryPayShowsShiftsByTheirFormOfPayAndNoSalaryDays(t *testing.T) {
	pool := everyPayFixture(t)
	m, err := Get(context.Background(), pool, subject(t, pool, uPay), uuid(t, anna), 2026, time.December, true)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(m.SalaryDays) != 0 {
		t.Errorf("salary days = %+v, want none", m.SalaryDays)
	}
	days := byDay(m)
	for _, c := range []struct {
		day    int
		role   string
		form   string
		amount string // empty for none
	}{
		{3, "Barista", shifts.PayHourlyRate, "20.00"},
		{7, "Manager", shifts.PaySalary, ""},
		{8, "Cook", shifts.PayShiftRate, "50.00"},
		{9, "Trainee", shifts.PayNone, ""},
		{10, "Barista", shifts.PayHourlyRate, "40.00"},
		{14, "Cook", shifts.PayShiftRate, "0.00"},     // missed on a day of absence
		{15, "Barista", shifts.PayHourlyRate, "0.00"}, // missed on a day of absence
	} {
		sh, ok := days[c.day]
		if !ok {
			t.Errorf("no shift on %d December", c.day)
			continue
		}
		if sh.RoleName != c.role || sh.PayForm != c.form {
			t.Errorf("%d December: role %q, form %q; want %q, %q", c.day, sh.RoleName, sh.PayForm, c.role, c.form)
		}
		switch {
		case c.amount == "" && sh.Amount != nil:
			t.Errorf("%d December: amount %s, want none", c.day, sh.Amount)
		case c.amount != "" && (sh.Amount == nil || sh.Amount.StringFixed(2) != c.amount):
			t.Errorf("%d December: amount %v, want %s", c.day, sh.Amount, c.amount)
		}
	}
	if len(m.Shifts) != 7 {
		t.Errorf("%d shifts, want 7", len(m.Shifts))
	}
}

// The form of pay comes only where the amount would: payroll.view at the shift's point, or one's own.
func TestEveryPayFormOfPayStaysInsideThePayrollScope(t *testing.T) {
	pool := everyPayFixture(t)
	ctx := context.Background()
	m, err := Get(ctx, pool, subject(t, pool, uStaff), uuid(t, anna), 2026, time.December, true)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	for _, sh := range m.Shifts {
		if sh.Amount != nil || sh.PayForm != "" {
			t.Errorf("pay without payroll.view: %+v", sh)
		}
	}
	m, err = Get(ctx, pool, subject(t, pool, uP1), uuid(t, anna), 2026, time.December, true)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	days := byDay(m)
	if days[3].PayForm != "" || days[3].Amount != nil || days[8].PayForm != shifts.PayShiftRate {
		t.Errorf("with point.payroll.view at P1: P2 %+v, P1 %+v", days[3], days[8])
	}
	mine, err := Mine(ctx, pool, subject(t, pool, uAnna), 2026, time.December, true)
	if err != nil {
		t.Fatalf("Mine: %v", err)
	}
	if len(mine.SalaryDays) != 0 || byDay(mine)[7].PayForm != shifts.PaySalary {
		t.Errorf("my calendar = %+v", mine)
	}
}

// With the flag off the calendar is as before: salary days, and the hourly amount alone.
func TestWithoutEveryPayTheCalendarIsAsBefore(t *testing.T) {
	pool := everyPayFixture(t)
	m, err := get(t, pool, uPay)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(m.SalaryDays) != 2 {
		t.Errorf("salary days = %+v, want 7 and 21 December", m.SalaryDays)
	}
	days := byDay(m)
	if days[8].PayForm != "" || days[8].Amount == nil || !days[8].Amount.IsZero() ||
		days[10].Amount == nil || days[10].Amount.StringFixed(2) != "40.00" {
		t.Errorf("without the feature: %+v, %+v", days[8], days[10])
	}
}
