package shifts

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/points"
)

// The week of all points (#559). See docs/web/schedule.md#all-points.

func orgWeek(t *testing.T, pool *pgxpool.Pool, user string, monday time.Time, timezone string) (OrgWeek, error) {
	t.Helper()
	return GetOrgWeek(context.Background(), pool, subject(t, pool, user), monday, timezone, now)
}

func TestTheWeekOfAllPointsHoldsTheOfferedPointsInOneListOfEmployees(t *testing.T) {
	pool := fixture(t)
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "12:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p2, day(15), Request{EmployeeID: uuid(t, vera), From: "09:00", To: "11:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, dan), RoleID: uuid(t, baker),
		From: "07:00", To: "10:00"}); err != nil {
		t.Fatal(err)
	}
	w, err := orgWeek(t, pool, uManager, day(14), "Europe/Vilnius")
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	// The manager holds shifts at P1 and P2, the one already closing on 20 December included; not at P3.
	if len(w.Points) != 2 || w.Points[0].ID != uuid(t, p1) || w.Points[1].ID != uuid(t, p2) ||
		w.Points[0].Name != "P1" || w.Points[0].Timezone != "Europe/Vilnius" {
		t.Fatalf("points = %+v", w.Points)
	}
	for _, p := range w.Points {
		if len(p.Days) != 7 || !p.Days[0].Date.Equal(day(14)) || p.Days[0].Hours == nil ||
			p.Days[0].Hours.Open != "08:00" || p.Days[5].Hours != nil || p.Days[6].Hours != nil {
			t.Errorf("%s's days = %+v", p.Name, p.Days)
		}
	}
	// Vera's org role and the manager's Lead reach both points: each is one row. Other holds no role.
	var names []string
	for _, e := range w.Employees {
		names = append(names, e.Name)
	}
	if want := []string{"Anna", "Boris", "Dan", "Manager", "Vera"}; !slices.Equal(names, want) {
		t.Errorf("rows = %v, want %v", names, want)
	}
	// By date and planned start, each with its point.
	if len(w.Assignments) != 3 {
		t.Fatalf("assignments = %+v", w.Assignments)
	}
	a, d, v := w.Assignments[0], w.Assignments[1], w.Assignments[2]
	if a.EmployeeID != uuid(t, anna) || a.PointID != uuid(t, p1) || !a.Date.Equal(day(14)) || a.Worked() != 4*time.Hour ||
		a.RoleName != "Barista" {
		t.Errorf("Anna's = %+v", a)
	}
	if d.EmployeeID != uuid(t, dan) || d.PointID != uuid(t, p1) || d.RoleName != "Baker" {
		t.Errorf("Dan's = %+v", d)
	}
	if v.EmployeeID != uuid(t, vera) || v.PointID != uuid(t, p2) || !v.Date.Equal(day(15)) || v.Status != StatusScheduled {
		t.Errorf("Vera's = %+v", v)
	}
}

func TestTheWeekOfAllPointsShowsOnlyTheOfferedPoints(t *testing.T) {
	pool := fixture(t)
	if _, err := assign(t, pool, p2, day(15), Request{EmployeeID: uuid(t, vera), From: "09:00", To: "11:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, anna), From: "09:00", To: "11:00"}); err != nil {
		t.Fatal(err)
	}
	// Other leads at P1 only.
	if _, err := pool.Exec(context.Background(), `WITH er AS (
			INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now()) RETURNING id)
		INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		SELECT gen_random_uuid(), id, $3, now() FROM er`, other, lead, p1); err != nil {
		t.Fatal(err)
	}
	w, err := orgWeek(t, pool, uOther, day(14), "Europe/Vilnius")
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	if len(w.Points) != 1 || w.Points[0].ID != uuid(t, p1) {
		t.Errorf("points = %+v, want P1 only", w.Points)
	}
	// Vera's shift at P2 is not shown, though she is a row through her org role.
	if len(w.Assignments) != 1 || w.Assignments[0].EmployeeID != uuid(t, anna) {
		t.Errorf("assignments = %+v, want Anna's at P1 only", w.Assignments)
	}
	if !slices.ContainsFunc(w.Employees, func(e OrgWeekEmployee) bool { return e.ID == uuid(t, vera) }) {
		t.Errorf("rows = %+v, want Vera among them", w.Employees)
	}
}

func TestTheWeekOfAllPointsNeedsShiftsAMondayAndATimezone(t *testing.T) {
	pool := fixture(t)
	if _, err := orgWeek(t, pool, uOther, day(14), "Europe/Vilnius"); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("no point with shifts: %v, want not found", err)
	}
	if _, err := orgWeek(t, pool, uManager, day(15), "Europe/Vilnius"); !errors.Is(err, ErrMonday) {
		t.Errorf("a Tuesday: %v, want %v", err, ErrMonday)
	}
	for _, tz := range []string{"", "Local", "Mars/Olympus", "not a zone"} {
		if _, err := orgWeek(t, pool, uManager, day(14), tz); !errors.Is(err, points.ErrTimezone) {
			t.Errorf("timezone %q: %v, want %v", tz, err, points.ErrTimezone)
		}
	}
}

func TestTheWeekOfAllPointsCarriesAbsencesAndTheEventsOnTheReadersClock(t *testing.T) {
	pool := fixture(t)
	if _, err := pool.Exec(context.Background(), `INSERT INTO absences (id, employee_id, kind, starts_on, ends_on,
		created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'sick_leave', '2026-12-16', '2026-12-17', $2,
		now(), now())`, anna, uManager); err != nil {
		t.Fatal(err)
	}
	// Sunday 22:30 UTC: Monday 00:30 in Vilnius, still Sunday in New York.
	event(t, pool, "Night training", time.Date(2026, 12, 13, 22, 30, 0, 0, time.UTC),
		time.Date(2026, 12, 13, 23, 30, 0, 0, time.UTC), vera)
	// Monday 02:00 UTC of the next week: the week's Sunday 21:00 in New York, the next Monday in Vilnius.
	event(t, pool, "Late inventory", time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC), dan)
	// One for each row taking part; Other is not a row: they hold no role.
	event(t, pool, "Tasting", time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC), anna, boris, other)

	names := func(w OrgWeek) []string {
		var out []string
		for _, e := range w.Events {
			out = append(out, e.Name)
		}
		return out
	}
	vilnius, err := orgWeek(t, pool, uManager, day(14), "Europe/Vilnius")
	if err != nil {
		t.Fatal(err)
	}
	if got := names(vilnius); !slices.Equal(got, []string{"Night training", "Tasting", "Tasting"}) {
		t.Errorf("events in Vilnius = %v", got)
	}
	newYork, err := orgWeek(t, pool, uManager, day(14), "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if got := names(newYork); !slices.Equal(got, []string{"Tasting", "Tasting", "Late inventory"}) {
		t.Errorf("events in New York = %v", got)
	}
	// The absence's kind only with absences.view.
	if len(vilnius.Absences) != 1 || vilnius.Absences[0].EmployeeID != uuid(t, anna) || vilnius.Absences[0].Kind != "" {
		t.Errorf("without absences.view: %+v", vilnius.Absences)
	}
	orgRight(t, pool, "org.absences.view")
	w, err := orgWeek(t, pool, uManager, day(14), "Europe/Vilnius")
	if err != nil || len(w.Absences) != 1 || w.Absences[0].Kind != "sick_leave" {
		t.Errorf("with absences.view: %+v, %v", w.Absences, err)
	}
}
