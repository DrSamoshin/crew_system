package shifts

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// grantLead adds rights to the Lead role, held by uManager at P1 and P2.
func grantLead(t *testing.T, pool *pgxpool.Pool, rights ...string) {
	t.Helper()
	for _, r := range rights {
		if _, err := pool.Exec(context.Background(), `INSERT INTO role_rights (id, role_id, "right")
			VALUES (gen_random_uuid(), $1, $2)`, lead, r); err != nil {
			t.Fatal(err)
		}
	}
}

func week(t *testing.T, pool *pgxpool.Pool, user string, monday time.Time) (Week, error) {
	t.Helper()
	return GetWeek(context.Background(), pool, subject(t, pool, user), uuid(t, p1), monday, false)
}

func TestAWeekShowsHoursShiftsRowsAndAssignments(t *testing.T) {
	pool := fixture(t)
	grantLead(t, pool, "point.shifts.view")
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "12:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, vera)}); err != nil {
		t.Fatal(err)
	}
	w, err := week(t, pool, uManager, day(14))
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	if w.PointName != "P1" || w.Timezone != "Europe/Vilnius" {
		t.Errorf("the point = %q, %q", w.PointName, w.Timezone)
	}
	if len(w.Days) != 7 || w.Days[0].Hours == nil || w.Days[0].Hours.Open != "08:00" || w.Days[5].Hours != nil ||
		w.Days[0].Shift == nil || w.Days[2].Shift != nil {
		t.Errorf("days = %+v", w.Days)
	}
	// Rows: every role valid at P1 or an org role, whatever its pay.
	var names []string
	for _, e := range w.Employees {
		names = append(names, e.Name)
	}
	if want := []string{"Anna", "Boris", "Dan", "Manager", "Vera"}; !slices.Equal(names, want) ||
		len(w.Employees[2].Roles) != 2 {
		t.Errorf("rows = %+v", w.Employees)
	}
	if len(w.Assignments) != 2 || w.Assignments[0].RoleName != "Barista" || w.Assignments[0].Worked() != 4*time.Hour ||
		w.Assignments[1].Worked() != 12*time.Hour || w.Assignments[0].Status != StatusScheduled {
		t.Errorf("assignments = %+v", w.Assignments)
	}
	// The shift's span: from the earliest start to the latest end, 08:00–12:00 in Vilnius.
	if sh := w.Days[0].Shift; sh == nil || !sh.StartsAt.Equal(*vilnius(14, 8, 0)) || !sh.EndsAt.Equal(*vilnius(14, 12, 0)) {
		t.Errorf("Monday's shift = %+v", w.Days[0].Shift)
	}
	// No pay without payroll.view.
	for _, e := range w.Employees {
		for _, r := range e.Roles {
			if r.Pay != nil || r.HourlyRate != nil {
				t.Errorf("%s's %s carries pay without payroll.view", e.Name, r.Name)
			}
		}
	}
}

func TestTheRolesPayNeedsPayrollViewAtThePoint(t *testing.T) {
	pool := fixture(t)
	grantLead(t, pool, "point.shifts.view", "point.payroll.view")
	if _, err := assign(t, pool, p1, day(11), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "12:00"}); err != nil {
		t.Fatal(err)
	}
	w, err := week(t, pool, uManager, day(7))
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	// Anna's Barista at 12.50 an hour and Vera's at 10.00, through point.payroll.view.
	if r := rateOf(t, w, anna); r == nil || !r.Equal(decimal.RequireFromString("12.50")) {
		t.Errorf("Anna's rate = %v, want 12.50", r)
	}
	if r := rateOf(t, w, vera); r == nil || !r.Equal(decimal.RequireFromString("10")) {
		t.Errorf("Vera's rate = %v, want 10.00", r)
	}
}

// rateOf is the hourly rate of the employee's first role in the week.
func rateOf(t *testing.T, w Week, employee string) *decimal.Decimal {
	t.Helper()
	for _, e := range w.Employees {
		if e.ID == uuid(t, employee) && len(e.Roles) > 0 {
			return e.Roles[0].HourlyRate
		}
	}
	t.Fatalf("no row of %s", employee)
	return nil
}

func TestAWeekStartsOnMondayAndNeedsShiftsView(t *testing.T) {
	pool := fixture(t)
	if _, err := week(t, pool, uOther, day(14)); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("no right: %v, want not found", err)
	}
	// point.shifts.edit, which the manager holds, includes seeing.
	if _, err := week(t, pool, uManager, day(15)); !errors.Is(err, ErrMonday) {
		t.Errorf("a Tuesday: %v, want %v", err, ErrMonday)
	}
}

func TestMarksAreShownAndOrgPayrollViewShowsPay(t *testing.T) {
	pool := fixture(t)
	grantLead(t, pool, "point.shifts.view")
	a, err := assign(t, pool, p1, day(11), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "12:00"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := record(t, pool, a.ID, Record{Late: true, ActualFrom: vilnius(11, 9, 0), LeftEarly: true,
		ActualTo: vilnius(11, 11, 0)}); err != nil {
		t.Fatal(err)
	}
	// The manager also holds an org role with org.payroll.view.
	if _, err := pool.Exec(context.Background(), `WITH r AS (
			INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, 'Payroll', now(), now()) RETURNING id),
		rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), id, 'org.payroll.view' FROM r)
		INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), $2, r.id, '2026-01-01', now(), now() FROM r`, orgID, manager); err != nil {
		t.Fatal(err)
	}
	w, err := week(t, pool, uManager, day(7))
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	got := w.Assignments[0]
	if !got.Late || !got.LeftEarly || got.ActualFrom == nil || got.Worked() != 2*time.Hour {
		t.Errorf("marks = %+v", got)
	}
	// Anna's rate, shown through the organisation's payroll.view.
	if r := rateOf(t, w, anna); r == nil || !r.Equal(decimal.RequireFromString("12.50")) {
		t.Errorf("Anna's rate = %v, want 12.50", r)
	}
}
