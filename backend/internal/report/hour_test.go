package report

import (
	"context"
	"testing"
	"time"
)

func TestTheHourOfAPointIsWhatItCostAfterDistributionOverTheHoursWorked(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	org, a, b := uuid(t, orgID), uuid(t, pointA), uuid(t, pointB)

	// Without a shift worked in the month there is no hour.
	if _, ok, err := Hour(ctx, pool, org, a, 2026, time.November, false); err != nil || ok {
		t.Fatalf("without shifts: ok %v, %v", ok, err)
	}

	// The owner works two shifts at A in November, 6 and 4 hours, and misses a third: 10 hours. The Owner
	// role carries no pay, so A cost its share of the shared costs, 200.00 — 20.00 an hour.
	var shift string
	if err := pool.QueryRow(ctx, `INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2026-11-10', '2026-11-10 08:00+02', '2026-11-12 20:00+02', now(), now())
		RETURNING id::text`, pointA).Scan(&shift); err != nil {
		t.Fatal(err)
	}
	assign := func(from, to, status string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from,
			planned_to, status, created_by, created_at, updated_at)
			SELECT gen_random_uuid(), $1, e.id, er.role_id, $2, $3, $4, e.user_id, now(), now()
			FROM employees e JOIN employee_roles er ON er.employee_id = e.id WHERE e.user_id = $5`,
			shift, from, to, status, owner); err != nil {
			t.Fatal(err)
		}
	}
	assign("2026-11-10 08:00+02", "2026-11-10 14:00+02", "scheduled")
	assign("2026-11-11 08:00+02", "2026-11-11 12:00+02", "scheduled")
	assign("2026-11-12 08:00+02", "2026-11-12 20:00+02", "missed")

	hour, ok, err := Hour(ctx, pool, org, a, 2026, time.November, false)
	if err != nil || !ok || hour.StringFixed(2) != "20.00" {
		t.Errorf("hour at A = %s %v %v", hour, ok, err)
	}
	// B worked no hour; December has no shift at A.
	if _, ok, err := Hour(ctx, pool, org, b, 2026, time.November, false); err != nil || ok {
		t.Errorf("B: ok %v, %v", ok, err)
	}
	if _, ok, err := Hour(ctx, pool, org, a, 2026, time.December, false); err != nil || ok {
		t.Errorf("December: ok %v, %v", ok, err)
	}

	// By opening hours (month_economics, #1312) with B open too, half as long a day: of the shared 200.00 A
	// carries 133.33 and B 66.67, in the report as in the hour of A; by working days 100.00 each.
	openBHalfDays(t, pool)
	for _, c := range []struct {
		opts       []Option
		a, b, hour string
	}{{nil, "100.00", "100.00", "10.00"}, {[]Option{WithOpeningHours()}, "133.33", "66.67", "13.33"}} {
		m, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, false, c.opts...)
		if err != nil || len(m.Points) != 2 || m.Points[0].Share.StringFixed(2) != c.a ||
			m.Points[1].Share.StringFixed(2) != c.b {
			t.Errorf("shares = %+v %v, want %s and %s", m.Points, err, c.a, c.b)
		}
		hour, ok, err := Hour(ctx, pool, org, a, 2026, time.November, false, c.opts...)
		if err != nil || !ok || hour.StringFixed(2) != c.hour {
			t.Errorf("hour at A = %s %v %v, want %s", hour, ok, err, c.hour)
		}
	}
}
