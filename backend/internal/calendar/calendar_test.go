package calendar

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

const (
	orgID   = "00000000-0000-0000-0000-00000000af01"
	p1      = "00000000-0000-0000-0000-00000000bf01"
	p2      = "00000000-0000-0000-0000-00000000bf02"
	anna    = "00000000-0000-0000-0000-00000000ef01" // Manager on a salary and Barista hourly, both at P1
	uAnna   = "00000000-0000-0000-0000-0000000000a1" // Anna's user, no right
	uStaff  = "00000000-0000-0000-0000-0000000000a2" // org.staff.view
	uPay    = "00000000-0000-0000-0000-0000000000a3" // org.staff.view and org.payroll.view
	uP2     = "00000000-0000-0000-0000-0000000000a4" // point.staff.view at P2
	uP1     = "00000000-0000-0000-0000-0000000000a5" // point.staff.view and point.payroll.view at P1
	manager = "00000000-0000-0000-0000-00000000cf01"
	barista = "00000000-0000-0000-0000-00000000cf02"
)

var now = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

// fixture: Anna is a Manager at P1 on a salary, Mondays 09:00–13:00, and a Barista at P1 at 10.00
// an hour. She works a shift at P2 on 3 December 10:00–12:00 UTC and one at P1 on 10 December
// 14:00–18:00, missed one on 15 December, is on sick leave 14–15 December with no amount yet and on
// paid vacation 28–29 December (180.00 suggested, 200.00 paid), and takes part in an event on
// 20 December.
func fixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Coffee', now(), now())`, orgID)
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at) VALUES
		($1, $3, 'P1', 'UTC', '2026-01-01', now(), now()), ($2, $3, 'P2', 'UTC', '2026-01-01', now(), now())`,
		p1, p2, orgID)
	exec(`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
		($1, 'point', $3, 'Manager', now(), now()), ($2, 'point', $3, 'Barista', now(), now())`, manager, barista, orgID)
	for _, u := range []string{uAnna, uStaff, uPay, uP2, uP1} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, u)
	}
	exec(`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
		VALUES ($1, $2, $3, 'Anna', now(), now())`, anna, orgID, uAnna)
	var managerRow, baristaRow string
	if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 3000, '2026-01-01', now(), now()) RETURNING id::text`,
		anna, manager).Scan(&managerRow); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, hourly_rate, starts_on,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 10, '2026-01-01', now(), now()) RETURNING id::text`,
		anna, barista).Scan(&baristaRow); err != nil {
		t.Fatal(err)
	}
	for _, row := range []string{managerRow, baristaRow} {
		exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
			VALUES (gen_random_uuid(), $1, $2, now())`, row, p1)
	}
	exec(`INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at, ends_at, created_at)
		VALUES (gen_random_uuid(), $1, 1, '09:00', '13:00', now())`, managerRow)

	// The readers, each with a role of their own.
	reader := func(user, level string, point string, rights ...string) {
		t.Helper()
		var role, emp, row string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, gen_random_uuid()::text, now(), now()) RETURNING id::text`,
			level, orgID).Scan(&role); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, role, r)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'R', now(), now()) RETURNING id::text`, orgID, user).Scan(&emp); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now()) RETURNING id::text`,
			emp, role).Scan(&row); err != nil {
			t.Fatal(err)
		}
		if point != "" {
			exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
				VALUES (gen_random_uuid(), $1, $2, now())`, row, point)
		}
	}
	reader(uStaff, "org", "", "org.staff.view")
	reader(uPay, "org", "", "org.staff.view", "org.payroll.view")
	reader(uP2, "point", p2, "point.staff.view")
	reader(uP1, "point", p1, "point.staff.view", "point.payroll.view")

	exec(`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at) VALUES
		('00000000-0000-0000-0000-0000000005a1', $1, '2026-12-10', '2026-12-10 14:00Z', '2026-12-10 18:00Z', now(), now()),
		('00000000-0000-0000-0000-0000000005a2', $1, '2026-12-15', '2026-12-15 14:00Z', '2026-12-15 18:00Z', now(), now())`,
		p1)
	exec(`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, status,
		created_by, created_at, updated_at)
		SELECT gen_random_uuid(), s.id, $1, $2, s.starts_at, s.ends_at,
			CASE WHEN s.date = '2026-12-15' THEN 'missed' ELSE 'scheduled' END, $3, now(), now()
		FROM shifts s WHERE s.point_id = $4`, anna, barista, uStaff, p1)
	exec(`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at) VALUES
		('00000000-0000-0000-0000-0000000005a3', $1, '2026-12-03', '2026-12-03 10:00Z', '2026-12-03 12:00Z', now(), now())`,
		p2)
	exec(`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, created_by,
		created_at, updated_at) VALUES (gen_random_uuid(), '00000000-0000-0000-0000-0000000005a3', $1, $2,
		'2026-12-03 10:00Z', '2026-12-03 12:00Z', $3, now(), now())`, anna, barista, uStaff)
	exec(`INSERT INTO absences (id, employee_id, kind, starts_on, ends_on, calculated_amount, amount, created_by,
		created_at, updated_at) VALUES
		(gen_random_uuid(), $1, 'sick_leave', '2026-12-14', '2026-12-15', NULL, NULL, $2, now(), now()),
		(gen_random_uuid(), $1, 'paid_vacation', '2026-12-28', '2026-12-29', 180, 200, $2, now(), now())`, anna, uStaff)
	exec(`INSERT INTO events (id, org_id, name, starts_at, ends_at, address, created_by, created_at, updated_at) VALUES
		('00000000-0000-0000-0000-0000000006e1', $1, 'Tasting', '2026-12-20 10:00Z', '2026-12-20 12:00Z', 'Supplier',
		 $2, now(), now()),
		('00000000-0000-0000-0000-0000000006e2', $1, 'Not hers', '2026-12-21 10:00Z', '2026-12-21 12:00Z', NULL,
		 $2, now(), now())`, orgID, uStaff)
	exec(`INSERT INTO event_participants (id, event_id, employee_id, created_at, updated_at)
		VALUES (gen_random_uuid(), '00000000-0000-0000-0000-0000000006e1', $1, now(), now())`, anna)
	return pool
}

func subject(t *testing.T, pool *pgxpool.Pool, user string) *access.Subject {
	t.Helper()
	s, err := access.Load(context.Background(), pool, uuid(t, user), uuid(t, orgID), now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func get(t *testing.T, pool *pgxpool.Pool, user string) (Month, error) {
	t.Helper()
	return Get(context.Background(), pool, subject(t, pool, user), uuid(t, anna), 2026, time.December, false)
}

func TestADayShowsSalaryDaysShiftsAbsencesAndEvents(t *testing.T) {
	pool := fixture(t)
	m, err := get(t, pool, uPay)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	// Mondays of December: 7, 14, 21, 28; the sick leave and the vacation replace 14 and 28.
	var dates []int
	for _, d := range m.SalaryDays {
		dates = append(dates, d.Date.Day())
		if d.RoleName != "Manager" || d.StartsAt != "09:00" || d.EndsAt != "13:00" {
			t.Errorf("salary day = %+v", d)
		}
	}
	if len(dates) != 2 || dates[0] != 7 || dates[1] != 21 {
		t.Errorf("salary days on %v, want 7 and 21", dates)
	}
	// Shifts at any point with their amounts; the missed one beside the absence with zero.
	if len(m.Shifts) != 3 || m.Shifts[0].PointName != "P2" || m.Shifts[0].Amount == nil ||
		m.Shifts[0].Amount.StringFixed(2) != "20.00" || m.Shifts[1].PointName != "P1" ||
		m.Shifts[1].RoleName != "Barista" || m.Shifts[1].Amount == nil || m.Shifts[1].Amount.StringFixed(2) != "40.00" ||
		m.Shifts[2].Status != "missed" || m.Shifts[2].Amount == nil || !m.Shifts[2].Amount.IsZero() {
		t.Errorf("shifts = %+v", m.Shifts)
	}
	// The sick leave waiting for its amount; the paid vacation with its amount beside the suggestion.
	if len(m.Absences) != 2 || m.Absences[0].Kind != "sick_leave" || m.Absences[0].Amount != nil || !m.Absences[0].Shown ||
		m.Absences[1].Amount == nil || m.Absences[1].Amount.StringFixed(2) != "200.00" ||
		m.Absences[1].Calculated == nil || m.Absences[1].Calculated.StringFixed(2) != "180.00" {
		t.Errorf("absences = %+v", m.Absences)
	}
	// Only the events she takes part in.
	if len(m.Events) != 1 || m.Events[0].Name != "Tasting" || m.Events[0].Address != "Supplier" {
		t.Errorf("events = %+v", m.Events)
	}
	if m.Name != "Anna" {
		t.Errorf("month = %+v", m)
	}
}

func TestAmountsStayInsideThePayrollScope(t *testing.T) {
	pool := fixture(t)
	m, err := get(t, pool, uStaff)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	for _, sh := range m.Shifts {
		if sh.Amount != nil {
			t.Errorf("a shift's amount without payroll.view: %+v", sh)
		}
	}
	if m.Absences[1].Shown || m.Absences[1].Amount != nil {
		t.Errorf("an absence's amount without payroll.view: %+v", m.Absences[1])
	}
	// payroll.view at P1 shows the shifts there, not the one at P2 nor the absences.
	m, err = get(t, pool, uP1)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if m.Shifts[0].Amount != nil || m.Shifts[1].Amount == nil || m.Absences[1].Amount != nil {
		t.Errorf("with point.payroll.view at P1: shifts %+v, absences %+v", m.Shifts, m.Absences)
	}
}

func TestSomebodyElsesCalendarNeedsStaffViewReachingThem(t *testing.T) {
	pool := fixture(t)
	if _, err := get(t, pool, uP2); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("staff.view at a point her roles do not reach: %v, want %v", err, access.ErrNotFound)
	}
}

func TestMyCalendarNeedsNoRightAndHasAmounts(t *testing.T) {
	pool := fixture(t)
	m, err := Mine(context.Background(), pool, subject(t, pool, uAnna), 2026, time.December, false)
	if err != nil {
		t.Fatalf("Mine: %v", err)
	}
	if m.EmployeeID != uuid(t, anna) || len(m.Shifts) != 3 || m.Shifts[0].Amount == nil || !m.Absences[0].Shown ||
		m.Absences[1].Amount == nil {
		t.Errorf("my calendar = %+v", m)
	}
	// Her own through the staff address too: no right needed, every amount.
	own, err := get(t, pool, uAnna)
	if err != nil || own.Shifts[0].Amount == nil || own.Absences[1].Amount == nil {
		t.Errorf("her own through the staff address: %v, %+v", err, own)
	}
}

func TestAnEmployeeWithNoRoleIsReachedOnlyByTheOrganisation(t *testing.T) {
	pool := fixture(t)
	const fresh = "00000000-0000-0000-0000-00000000ef09"
	if _, err := pool.Exec(context.Background(), `INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
		VALUES ($1, $2, 'New', now(), now())`, fresh, orgID); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := Get(ctx, pool, subject(t, pool, uP1), uuid(t, fresh), 2026, time.December, false); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a point scope: %v, want %v", err, access.ErrNotFound)
	}
	if _, err := Get(ctx, pool, subject(t, pool, uStaff), uuid(t, fresh), 2026, time.December, false); err != nil {
		t.Errorf("the organisation's scope: %v", err)
	}
}

func TestParticipantsComeOnlyWithEventsEdit(t *testing.T) {
	pool := fixture(t)
	m, err := get(t, pool, uStaff)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(m.Events) != 1 || m.Events[0].Participants != nil {
		t.Errorf("without events.edit: %+v", m.Events)
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO role_rights (id, role_id, "right")
		SELECT gen_random_uuid(), er.role_id, 'org.events.edit' FROM employee_roles er
		JOIN employees e ON e.id = er.employee_id WHERE e.user_id = $1`, uStaff); err != nil {
		t.Fatal(err)
	}
	m, err = get(t, pool, uStaff)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(m.Events) != 1 || len(m.Events[0].Participants) != 1 || m.Events[0].Participants[0] != uuid(t, anna) {
		t.Errorf("with events.edit: %+v", m.Events)
	}
}
