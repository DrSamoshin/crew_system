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

// What assigning from the week of all points needs (#560). See docs/web/schedule.md#all-points.

func TestEachRowCarriesThePointsToOfferAndWhatToFillIn(t *testing.T) {
	pool := fixture(t)
	if _, err := assign(t, pool, p2, day(14), Request{EmployeeID: uuid(t, vera), From: "09:00", To: "11:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, dan), RoleID: uuid(t, baker),
		From: "07:00", To: "10:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO absences (id, employee_id, kind, starts_on, ends_on,
		created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'sick_leave', '2026-12-16', '2026-12-17', $2,
		now(), now())`, anna, uManager); err != nil {
		t.Fatal(err)
	}
	w, err := orgWeek(t, pool, uManager, day(14), "Europe/Vilnius")
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	row := func(id string) OrgWeekEmployee {
		t.Helper()
		for _, e := range w.Employees {
			if e.ID == uuid(t, id) {
				return e
			}
		}
		t.Fatalf("no row of %s", id)
		return OrgWeekEmployee{}
	}
	on := func(e OrgWeekEmployee, d int) *OrgWeekAssignDay {
		for i := range e.Days {
			if e.Days[i].Date.Equal(day(d)) {
				return &e.Days[i]
			}
		}
		return nil
	}

	// Anna: Barista at P1 only, her only role filled in; none on the days of her absence.
	a := row(anna)
	if len(a.Points) != 1 || a.Points[0].PointID != uuid(t, p1) || len(a.Points[0].Roles) != 1 {
		t.Errorf("Anna's points = %+v", a.Points)
	}
	if d := on(a, 14); d == nil || d.PointID != uuid(t, p1) || len(d.Points) != 1 || d.Points[0].RoleID != uuid(t, barista) {
		t.Errorf("Anna on Monday = %+v", d)
	}
	if on(a, 16) != nil || on(a, 17) != nil || len(a.Days) != 5 {
		t.Errorf("Anna's days = %+v, want none on 16 and 17 December", a.Days)
	}

	// Vera's org role reaches both points: no point to fill in until she has worked at one of them.
	v := row(vera)
	if len(v.Points) != 2 {
		t.Errorf("Vera's points = %+v", v.Points)
	}
	if d := on(v, 14); d == nil || len(d.Points) != 2 || d.PointID.Valid || d.Points[0].RoleID != uuid(t, cleaner) {
		t.Errorf("Vera on Monday = %+v, want both points and none filled in", d)
	}
	if d := on(v, 15); d == nil || d.PointID != uuid(t, p2) {
		t.Errorf("Vera on Tuesday = %+v, want P2, where she worked on Monday", d)
	}

	// Dan holds two roles at P1: none filled in until the role of his last assignment there.
	dn := row(dan)
	if d := on(dn, 14); d == nil || d.PointID != uuid(t, p1) || d.Points[0].RoleID.Valid {
		t.Errorf("Dan on Monday = %+v, want P1 with no role", d)
	}
	if d := on(dn, 15); d == nil || d.Points[0].RoleID != uuid(t, baker) {
		t.Errorf("Dan on Tuesday = %+v, want Baker", d)
	}

	// No pay without payroll.view.
	for _, e := range w.Employees {
		for _, p := range e.Points {
			for _, r := range p.Roles {
				if r.Pay != nil || r.HourlyRate != nil {
					t.Errorf("%s's %s carries pay without payroll.view", e.Name, r.Name)
				}
			}
		}
	}
	grantLead(t, pool, "point.payroll.view")
	if w, err = orgWeek(t, pool, uManager, day(14), "Europe/Vilnius"); err != nil {
		t.Fatal(err)
	}
	for _, e := range w.Employees {
		if e.ID != uuid(t, vera) {
			continue
		}
		for _, p := range e.Points {
			if r := p.Roles[0]; r.Pay == nil || r.Pay.HourlyRate != "10.00" || r.HourlyRate == nil {
				t.Errorf("Vera's role at %v = %+v, want 10.00 an hour", p.PointID, r)
			}
		}
	}
}

func TestTheRoleAndThePointToFillInGoByTheLastEarlierAssignment(t *testing.T) {
	pool := fixture(t)
	// Dan's Baker ends on Tuesday; his last assignment, as Baker on Tuesday, then fills in nothing.
	if _, err := pool.Exec(context.Background(), `UPDATE employee_roles SET ends_on = '2026-12-15'
		WHERE employee_id = $1 AND role_id = $2`, dan, baker); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, dan), RoleID: uuid(t, barista),
		From: "07:00", To: "10:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, dan), RoleID: uuid(t, baker),
		From: "07:00", To: "10:00"}); err != nil {
		t.Fatal(err)
	}
	// Vera worked at P2 on Monday and at P1 on Tuesday: from Wednesday P1 is filled in.
	if _, err := assign(t, pool, p2, day(14), Request{EmployeeID: uuid(t, vera), From: "09:00", To: "11:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, vera), From: "09:00", To: "11:00"}); err != nil {
		t.Fatal(err)
	}
	w, err := orgWeek(t, pool, uManager, day(14), "Europe/Vilnius")
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	day16 := func(id string) *OrgWeekAssignDay {
		for _, e := range w.Employees {
			if e.ID != uuid(t, id) {
				continue
			}
			for i := range e.Days {
				if e.Days[i].Date.Equal(day(16)) {
					return &e.Days[i]
				}
			}
		}
		return nil
	}
	if d := day16(dan); d == nil || len(d.Points) != 1 || d.Points[0].RoleID.Valid {
		t.Errorf("Dan on Wednesday = %+v, want P1 with no role: his last role there is no longer valid", d)
	}
	if d := day16(vera); d == nil || d.PointID != uuid(t, p1) {
		t.Errorf("Vera on Wednesday = %+v, want P1, her latest", d)
	}
}

func TestTheRolesPayShowsThroughTheOrganisationsPayrollView(t *testing.T) {
	pool := fixture(t)
	orgRight(t, pool, "org.payroll.view")
	w, err := orgWeek(t, pool, uManager, day(14), "Europe/Vilnius")
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	for _, e := range w.Employees {
		if e.ID != uuid(t, anna) {
			continue
		}
		if len(e.Points) != 1 || e.Points[0].Roles[0].Pay == nil || e.Points[0].Roles[0].Pay.HourlyRate != "12.50" {
			t.Errorf("Anna's points = %+v, want Barista at 12.50 an hour", e.Points)
		}
	}
}

func TestOnlyShiftsEditOffersAPoint(t *testing.T) {
	pool := fixture(t)
	// Other sees the schedule at P1 and changes nothing.
	if _, err := pool.Exec(context.Background(), `WITH r AS (
			INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'point', $1, 'Viewer', now(), now()) RETURNING id),
		rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), id, 'point.shifts.view' FROM r),
		er AS (INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), $2, id, '2026-01-01', now(), now() FROM r RETURNING id)
		INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		SELECT gen_random_uuid(), id, $3, now() FROM er`, orgID, other, p1); err != nil {
		t.Fatal(err)
	}
	w, err := orgWeek(t, pool, uOther, day(14), "Europe/Vilnius")
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	for _, e := range w.Employees {
		if len(e.Days) != 0 {
			t.Errorf("%s's days = %+v, want none without shifts.edit", e.Name, e.Days)
		}
		if e.ID == uuid(t, anna) && len(e.Points) != 1 {
			t.Errorf("Anna's points = %+v, want her roles at P1 all the same", e.Points)
		}
	}
}
