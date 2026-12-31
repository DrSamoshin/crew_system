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

	// With B open too, half as long a day, A carries 133.33 of the shared 200.00.
	openBHalfDays(t, pool)
	hour, ok, err = Hour(ctx, pool, org, a, 2026, time.November, false)
	if err != nil || !ok || hour.StringFixed(2) != "13.33" {
		t.Errorf("hour at A by opening hours = %s %v %v, want 13.33", hour, ok, err)
	}
}
