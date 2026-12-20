package shifts

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

func weekDetails(t *testing.T, pool *pgxpool.Pool, user string, monday time.Time) Week {
	t.Helper()
	w, err := GetWeek(context.Background(), pool, subject(t, pool, user), uuid(t, p1), monday, true, false)
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	return w
}

// orgRight gives the manager an org role holding the right.
func orgRight(t *testing.T, pool *pgxpool.Pool, right string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `WITH r AS (
			INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, $3, now(), now()) RETURNING id),
		rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), id, $3 FROM r)
		INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), $2, r.id, '2026-01-01', now(), now() FROM r`, orgID, manager, right); err != nil {
		t.Fatal(err)
	}
}

// event adds an event with its participants.
func event(t *testing.T, pool *pgxpool.Pool, name string, from, to time.Time, employees ...string) {
	t.Helper()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO events (id, org_id, name, starts_at, ends_at, created_by, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, now(), now()) RETURNING id::text`,
		orgID, name, from, to, uManager).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, e := range employees {
		if _, err := pool.Exec(ctx, `INSERT INTO event_participants (id, event_id, employee_id, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, now(), now())`, id, e); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheWeekCarriesTheRowEmployeesEventsOnThePointsClock(t *testing.T) {
	pool := fixture(t)
	grantLead(t, pool, "point.shifts.view")
	// Boris is not a row: he has no hourly rate.
	event(t, pool, "Tasting", time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC), time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC),
		anna, boris)
	// Monday 00:30 in Vilnius is Sunday 22:30 UTC: in the week. The next Monday 00:30 is not.
	event(t, pool, "Night training", time.Date(2026, 12, 13, 22, 30, 0, 0, time.UTC),
		time.Date(2026, 12, 13, 23, 30, 0, 0, time.UTC), vera)
	// One that started the Sunday before and runs into Monday meets the week; one that ended before
	// it does not.
	event(t, pool, "Inventory", time.Date(2026, 12, 13, 20, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 13, 22, 15, 0, 0, time.UTC), dan)
	event(t, pool, "Last week", time.Date(2026, 12, 13, 19, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC), dan)
	event(t, pool, "Next week", time.Date(2026, 12, 20, 22, 30, 0, 0, time.UTC),
		time.Date(2026, 12, 20, 23, 30, 0, 0, time.UTC), vera)

	w := weekDetails(t, pool, uManager, day(14))
	if len(w.Events) != 3 || w.Events[0].Name != "Inventory" || w.Events[0].EmployeeID != uuid(t, dan) ||
		w.Events[1].Name != "Night training" || w.Events[1].EmployeeID != uuid(t, vera) ||
		w.Events[2].Name != "Tasting" || w.Events[2].EmployeeID != uuid(t, anna) ||
		!w.Events[2].StartsAt.Equal(time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("events = %+v", w.Events)
	}
	// Without the details the week is as before.
	plain, err := week(t, pool, uManager, day(14))
	if err != nil {
		t.Fatal(err)
	}
	if plain.Events != nil {
		t.Errorf("events without the details: %+v", plain.Events)
	}
}

func TestAnAbsencesKindNeedsAbsencesView(t *testing.T) {
	pool := fixture(t)
	grantLead(t, pool, "point.shifts.view")
	if _, err := pool.Exec(context.Background(), `INSERT INTO absences (id, employee_id, kind, starts_on, ends_on,
		created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'sick_leave', '2026-12-16', '2026-12-17', $2,
		now(), now())`, anna, uManager); err != nil {
		t.Fatal(err)
	}
	w := weekDetails(t, pool, uManager, day(14))
	if len(w.Absences) != 1 || w.Absences[0].Kind != "" {
		t.Errorf("without absences.view: %+v", w.Absences)
	}
	orgRight(t, pool, "org.absences.view")
	w = weekDetails(t, pool, uManager, day(14))
	if len(w.Absences) != 1 || w.Absences[0].Kind != "sick_leave" {
		t.Errorf("with absences.view: %+v", w.Absences)
	}
	plain, err := week(t, pool, uManager, day(14))
	if err != nil || len(plain.Absences) != 1 || plain.Absences[0].Kind != "" {
		t.Errorf("without the details: %+v, %v", plain.Absences, err)
	}
}

func TestRolesCarryTheirRateOnlyWithPayrollView(t *testing.T) {
	pool := fixture(t)
	grantLead(t, pool, "point.shifts.view")
	ctx := context.Background()
	// Anna's rate rises from Thursday 17 December: the latest of the week is shown.
	if _, err := pool.Exec(ctx, `UPDATE employee_roles SET ends_on = '2026-12-16' WHERE employee_id = $1`, anna); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `WITH er AS (
			INSERT INTO employee_roles (id, employee_id, role_id, hourly_rate, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 14, '2026-12-17', now(), now()) RETURNING id)
		INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		SELECT gen_random_uuid(), id, $3, now() FROM er`, anna, barista, p1); err != nil {
		t.Fatal(err)
	}
	rate := func(w Week, employee, role string) *decimal.Decimal {
		t.Helper()
		for _, e := range w.Employees {
			for _, r := range e.Roles {
				if e.ID == uuid(t, employee) && r.ID == uuid(t, role) {
					return r.HourlyRate
				}
			}
		}
		t.Fatalf("no role %s of %s", role, employee)
		return nil
	}
	w := weekDetails(t, pool, uManager, day(14))
	if rate(w, anna, barista) != nil || rate(w, vera, cleaner) != nil {
		t.Errorf("rates without payroll.view")
	}
	grantLead(t, pool, "point.payroll.view")
	w = weekDetails(t, pool, uManager, day(14))
	money := decimal.RequireFromString
	if r := rate(w, anna, barista); r == nil || !r.Equal(money("14")) {
		t.Errorf("Anna = %v, want 14.00", r)
	}
	if r := rate(w, dan, baker); r == nil || !r.Equal(money("13")) {
		t.Errorf("Dan as baker = %v, want 13.00", r)
	}
	if len(w.Employees) != 3 || len(w.Employees[0].Roles) != 1 {
		t.Errorf("rows = %+v; Anna's two rows are one role", w.Employees)
	}
	plain, err := week(t, pool, uManager, day(14))
	if err != nil {
		t.Fatal(err)
	}
	if rate(plain, anna, barista) != nil {
		t.Error("a rate without the details")
	}
}
