package payroll

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

func TestEmployeeMonthReadsRowsShiftsAndAbsences(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		org      = "00000000-0000-0000-0000-00000000a501"
		point    = "00000000-0000-0000-0000-00000000b501"
		user     = "00000000-0000-0000-0000-00000000c501"
		employee = "00000000-0000-0000-0000-00000000e501"
		manager  = "00000000-0000-0000-0000-00000000d501"
		barista  = "00000000-0000-0000-0000-00000000d502"
		salaried = "00000000-0000-0000-0000-00000000f501"
		hourly   = "00000000-0000-0000-0000-00000000f502"
	)
	for _, q := range []string{
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + org + `', 'Coffee', now(), now())`,
		`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ('` + point + `', '` + org + `', 'A', 'UTC', '2025-01-01', now(), now())`,
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + user + `', 'M', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
			('` + manager + `', 'point', '` + org + `', 'Manager', now(), now()),
			('` + barista + `', 'point', '` + org + `', 'Barista', now(), now())`,
		`INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			VALUES ('` + employee + `', '` + org + `', 'Anna', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, salary, hourly_rate, starts_on, created_at, updated_at) VALUES
			('` + salaried + `', '` + employee + `', '` + manager + `', 1500, NULL, '2025-01-01', now(), now()),
			('` + hourly + `', '` + employee + `', '` + barista + `', NULL, 8, '2025-01-01', now(), now())`,
		`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at) VALUES
			(gen_random_uuid(), '` + salaried + `', '` + point + `', now()),
			(gen_random_uuid(), '` + hourly + `', '` + point + `', now())`,
		`INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at, ends_at, created_at)
			SELECT gen_random_uuid(), '` + salaried + `', d, '09:00', '13:00', now() FROM generate_series(1, 5) d`,
		`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at) VALUES
			('00000000-0000-0000-0000-000000005501', '` + point + `', '2026-02-03', '2026-02-03 14:00Z', '2026-02-03 20:00Z', now(), now()),
			('00000000-0000-0000-0000-000000005502', '` + point + `', '2026-02-04', '2026-02-04 14:00Z', '2026-02-04 20:00Z', now(), now())`,
		// Six hours planned, four and a half worked; and a missed one.
		`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, actual_from,
			actual_to, status, created_by, created_at, updated_at) VALUES
			(gen_random_uuid(), '00000000-0000-0000-0000-000000005501', '` + employee + `', '` + barista + `',
			 '2026-02-03 14:00Z', '2026-02-03 20:00Z', '2026-02-03 15:30Z', NULL, 'scheduled', '` + user + `', now(), now()),
			(gen_random_uuid(), '00000000-0000-0000-0000-000000005502', '` + employee + `', '` + barista + `',
			 '2026-02-04 14:00Z', '2026-02-04 20:00Z', NULL, NULL, 'missed', '` + user + `', now(), now())`,
		`INSERT INTO absences (id, employee_id, kind, starts_on, ends_on, amount, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + employee + `', 'sick_leave', '2026-02-09', '2026-02-12', 120, '` + user + `', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var o, e pgtype.UUID
	_ = o.Scan(org)
	_ = e.Scan(employee)
	m, err := EmployeeMonth(ctx, pool, o, e, 2026, time.February)
	if err != nil {
		t.Fatalf("EmployeeMonth: %v", err)
	}
	// 1500 × 16/20 = 1200; 4.5 h × 8 = 36; sick leave 120.
	if len(m.Salaries) != 1 || !m.Salaries[0].Amount.Equal(money("1200")) || m.Salaries[0].RowID != salaried {
		t.Errorf("salaries = %+v", m.Salaries)
	}
	if len(m.Shifts) != 1 || !m.Shifts[0].Amount.Equal(money("36")) || m.Shifts[0].PointID != point {
		t.Errorf("shifts = %+v", m.Shifts)
	}
	if !m.Total.Equal(money("1356")) {
		t.Errorf("total = %s, want 1356.00", m.Total)
	}
}

func TestSuggestVacationAveragesFromTheFirstDayWithARole(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		org      = "00000000-0000-0000-0000-00000000a601"
		point    = "00000000-0000-0000-0000-00000000b601"
		user     = "00000000-0000-0000-0000-00000000c601"
		employee = "00000000-0000-0000-0000-00000000e601"
		manager  = "00000000-0000-0000-0000-00000000d601"
		salaried = "00000000-0000-0000-0000-00000000f601"
	)
	for _, q := range []string{
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + org + `', 'Coffee', now(), now())`,
		`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ('` + point + `', '` + org + `', 'A', 'UTC', '2025-01-01', now(), now())`,
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + user + `', 'M', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
			('` + manager + `', 'point', '` + org + `', 'Manager', now(), now())`,
		`INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			VALUES ('` + employee + `', '` + org + `', 'Anna', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, salary, hourly_rate, starts_on, created_at, updated_at) VALUES
			('` + salaried + `', '` + employee + `', '` + manager + `', 3100, NULL, '2026-05-16', now(), now())`,
		`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at) VALUES
			(gen_random_uuid(), '` + salaried + `', '` + point + `', now())`,
		`INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at, ends_at, created_at)
			SELECT gen_random_uuid(), '` + salaried + `', d, '09:00', '13:00', now() FROM generate_series(1, 7) d`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var o, e pgtype.UUID
	_ = o.Scan(org)
	_ = e.Scan(employee)
	// The vacation itself, at its old dates in June, moving to July: its old days are left out.
	const vacation = "00000000-0000-0000-0000-000000006601"
	if _, err := pool.Exec(ctx, `INSERT INTO absences (id, employee_id, kind, starts_on, ends_on,
		calculated_amount, amount, created_by, created_at, updated_at) VALUES ('`+vacation+`', '`+employee+`',
		'paid_vacation', '2026-06-10', '2026-06-11', 100, 100, '`+user+`', now(), now())`); err != nil {
		t.Fatalf("insert the vacation: %v", err)
	}
	got, err := SuggestVacation(ctx, pool, o, e, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 7, 2, 0, 0, 0, 0, time.UTC), vacation, false)
	if err != nil {
		t.Fatalf("SuggestVacation: %v", err)
	}
	// 16 May – 30 June: 1600 + 3100 over 46 days, × 2 days = 204.35.
	if got.Days != 46 || !got.Earnings.Equal(money("4700")) || !got.Amount.Equal(money("204.35")) {
		t.Errorf("suggestion = %+v, want 4700 over 46 days, 204.35", got)
	}
	// Without leaving it out its two June days would count: 1600 + 3100 × 28/30 over 44 days.
	other, err := SuggestVacation(ctx, pool, o, e, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 7, 2, 0, 0, 0, 0, time.UTC), "", false)
	if err != nil {
		t.Fatalf("SuggestVacation: %v", err)
	}
	if other.Days != 44 {
		t.Errorf("days with the vacation counted = %d, want 44", other.Days)
	}
}
