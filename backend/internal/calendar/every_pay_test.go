package calendar

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// The calendar with the shifts_every_pay feature (#512): no salary days, and every shift with its
// form of pay and, where pay is seen, what it is worth.

const runner = "00000000-0000-0000-0000-00000000cf03"

// everyPayShifts adds to the fixture a shift under Anna's salaried Manager on 11 December, and a
// Runner role at P1 at 30.00 a shift with a shift on 12 December and one missed on 14 December,
// a day of her sick leave.
func everyPayShifts(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('` + runner + `', 'point', '` + orgID + `', 'Runner', now(), now())`,
		`WITH er AS (INSERT INTO employee_roles (id, employee_id, role_id, shift_rate, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + anna + `', '` + runner + `', 30, '2026-01-01', now(), now()) RETURNING id)
		INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
			SELECT gen_random_uuid(), er.id, '` + p1 + `', now() FROM er`,
		`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at) VALUES
			('00000000-0000-0000-0000-0000000005b1', '` + p1 + `', '2026-12-11', '2026-12-11 09:00Z', '2026-12-11 13:00Z', now(), now()),
			('00000000-0000-0000-0000-0000000005b2', '` + p1 + `', '2026-12-12', '2026-12-12 09:00Z', '2026-12-12 13:00Z', now(), now()),
			('00000000-0000-0000-0000-0000000005b3', '` + p1 + `', '2026-12-14', '2026-12-14 09:00Z', '2026-12-14 13:00Z', now(), now())`,
		`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, status,
			created_by, created_at, updated_at)
			SELECT gen_random_uuid(), s.id, '` + anna + `',
				CASE WHEN s.date = '2026-12-11' THEN '` + manager + `'::uuid ELSE '` + runner + `'::uuid END,
				s.starts_at, s.ends_at, CASE WHEN s.date = '2026-12-14' THEN 'missed' ELSE 'scheduled' END,
				'` + uStaff + `', now(), now()
			FROM shifts s WHERE s.id IN ('00000000-0000-0000-0000-0000000005b1',
				'00000000-0000-0000-0000-0000000005b2', '00000000-0000-0000-0000-0000000005b3')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func TestWithShiftsEveryPayEveryShiftCarriesWhatItIsWorth(t *testing.T) {
	pool := fixture(t)
	everyPayShifts(t, pool)
	m, err := Get(context.Background(), pool, subject(t, pool, uPay), uuid(t, anna), 2026, time.December, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.SalaryDays) != 0 {
		t.Errorf("salary days = %+v, want none", m.SalaryDays)
	}
	want := map[string]struct {
		form   string
		amount string // empty for none
	}{
		"2026-12-03": {"hourly_rate", "20"},
		"2026-12-10": {"hourly_rate", "40"},
		"2026-12-11": {"salary", ""},
		"2026-12-12": {"shift_rate", "30"},
		"2026-12-14": {"shift_rate", "0"}, // missed, a day of absence
		"2026-12-15": {"hourly_rate", "0"},
	}
	if len(m.Shifts) != len(want) {
		t.Fatalf("shifts = %+v", m.Shifts)
	}
	for _, sh := range m.Shifts {
		w := want[sh.Date.Format(time.DateOnly)]
		ok := sh.PayForm == w.form && (w.amount == "") == (sh.Amount == nil) &&
			(sh.Amount == nil || sh.Amount.Equal(decimal.RequireFromString(w.amount)))
		if !ok {
			t.Errorf("%s: %s %v, want %s %q", sh.Date.Format(time.DateOnly), sh.PayForm, sh.Amount, w.form, w.amount)
		}
	}
	// Without pay seen, neither the form of pay nor an amount: both are pay.
	m, err = Get(context.Background(), pool, subject(t, pool, uStaff), uuid(t, anna), 2026, time.December, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, sh := range m.Shifts {
		if sh.Amount != nil || sh.PayForm != "" {
			t.Errorf("%s without pay seen: %q %v", sh.Date.Format(time.DateOnly), sh.PayForm, sh.Amount)
		}
	}
	// payroll.view at P1 alone: P1's shifts with what they are worth, P2's without.
	m, err = Get(context.Background(), pool, subject(t, pool, uP1), uuid(t, anna), 2026, time.December, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, sh := range m.Shifts {
		atP1 := sh.PointName == "P1"
		if atP1 != (sh.PayForm != "") {
			t.Errorf("%s at %s: form of pay %q", sh.Date.Format(time.DateOnly), sh.PointName, sh.PayForm)
		}
	}
}

func TestWithoutShiftsEveryPayTheCalendarIsAsBefore(t *testing.T) {
	pool := fixture(t)
	m, err := Get(context.Background(), pool, subject(t, pool, uPay), uuid(t, anna), 2026, time.December, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.SalaryDays) == 0 {
		t.Error("no salary days without the feature")
	}
	for _, sh := range m.Shifts {
		if sh.PayForm != "" || sh.Amount == nil {
			t.Errorf("%s: %q %v, want an hourly amount and no form of pay", sh.Date.Format(time.DateOnly), sh.PayForm,
				sh.Amount)
		}
	}
}
