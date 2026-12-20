package shifts

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
)

// The week with the shifts_every_pay feature (#509): every role at the point, its pay, what each
// assignment is worth, and the role to suggest.

func TestWithShiftsEveryPayTheWeekHoldsEveryRoleWithItsPay(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	grantLead(t, pool, "point.shifts.view", "point.payroll.view")
	// Vera's salaried Head, an org role, ends on Thursday 17 December.
	salaried(t, pool, map[int][2]string{})
	if _, err := pool.Exec(ctx, `UPDATE employee_roles SET ends_on = '2026-12-17' WHERE salary IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	var head pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM roles WHERE org_id = $1 AND name = 'Head'`, orgID).Scan(&head); err != nil {
		t.Fatal(err)
	}
	// Other holds Runner at P1, 50.00 a shift.
	var runner pgtype.UUID
	if err := pool.QueryRow(ctx, `WITH r AS (
			INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'point', $1, 'Runner', now(), now()) RETURNING id),
		er AS (INSERT INTO employee_roles (id, employee_id, role_id, shift_rate, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), $2, r.id, 50, '2026-01-01', now(), now() FROM r RETURNING id, role_id),
		erp AS (INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
			SELECT gen_random_uuid(), er.id, $3, now() FROM er)
		SELECT role_id FROM er`, orgID, other, p1).Scan(&runner); err != nil {
		t.Fatal(err)
	}
	add := func(on time.Time, r Request) Assignment {
		t.Helper()
		r.EveryPay = true
		a, err := assign(t, pool, p1, on, r)
		if err != nil {
			t.Fatalf("assign %+v on %s: %v", r, on.Format(time.DateOnly), err)
		}
		return a
	}
	// Friday before the week: Vera as Cleaner.
	add(day(11), Request{EmployeeID: uuid(t, vera), RoleID: uuid(t, cleaner), From: "08:00", To: "10:00"})
	add(day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "12:00"})
	add(day(14), Request{EmployeeID: uuid(t, boris), From: "08:00", To: "12:00"})
	add(day(15), Request{EmployeeID: uuid(t, vera), RoleID: head, From: "08:00", To: "12:00"})
	add(day(15), Request{EmployeeID: uuid(t, other), From: "09:00", To: "12:00"})
	missed := add(day(16), Request{EmployeeID: uuid(t, other), From: "09:00", To: "12:00"})
	if _, err := pool.Exec(ctx, `UPDATE shift_assignments SET status = 'missed' WHERE id = $1`, missed.ID); err != nil {
		t.Fatal(err)
	}

	w, err := GetWeek(ctx, pool, subject(t, pool, uManager), uuid(t, p1), day(14), true, true)
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	// Rows: every role valid at P1 or an org role, whatever its pay.
	var names []string
	for _, e := range w.Employees {
		names = append(names, e.Name)
	}
	if want := []string{"Anna", "Boris", "Dan", "Manager", "Other", "Vera"}; !slices.Equal(names, want) {
		t.Fatalf("rows = %v, want %v", names, want)
	}
	row := func(name string) WeekEmployee {
		for _, e := range w.Employees {
			if e.Name == name {
				return e
			}
		}
		return WeekEmployee{}
	}
	// Each role carries its pay in force; no field is no pay.
	vr := row("Vera").Roles
	if len(vr) != 2 || vr[0].Name != "Cleaner" || vr[0].Pay == nil || *vr[0].Pay != (RolePay{HourlyRate: "10.00"}) ||
		vr[1].Name != "Head" || vr[1].Pay == nil || *vr[1].Pay != (RolePay{Salary: "1500.00"}) {
		t.Errorf("Vera's roles = %+v", vr)
	}
	if br := row("Boris").Roles; len(br) != 1 || br[0].Pay == nil || *br[0].Pay != (RolePay{}) {
		t.Errorf("Boris's roles = %+v, want Barista with no pay", br)
	}
	if or := row("Other").Roles; len(or) != 1 || or[0].Pay == nil || *or[0].Pay != (RolePay{ShiftRate: "50.00"}) {
		t.Errorf("Other's roles = %+v, want Runner at 50.00 a shift", or)
	}

	// What each assignment is worth, and the days' totals.
	money := decimal.RequireFromString
	for _, a := range w.Assignments {
		var form string
		var cost *decimal.Decimal
		switch {
		case a.EmployeeID == uuid(t, anna):
			form, cost = PayHourlyRate, ptr(money("50"))
		case a.EmployeeID == uuid(t, boris):
			form = PayNone
		case a.EmployeeID == uuid(t, vera):
			form = PaySalary
		case a.ID == missed.ID:
			form, cost = PayShiftRate, ptr(money("0"))
		default:
			form, cost = PayShiftRate, ptr(money("50"))
		}
		if a.PayForm != form || (cost == nil) != (a.Cost == nil) || (cost != nil && !a.Cost.Equal(*cost)) {
			t.Errorf("%s on %s: %s %v, want %s %v", a.RoleName, a.Date.Format(time.DateOnly), a.PayForm, a.Cost, form, cost)
		}
	}
	for i, want := range []string{"50", "50", "0"} {
		if tot := w.Days[i].Total; tot == nil || !tot.Equal(money(want)) {
			t.Errorf("day %d total %v, want %s", i, tot, want)
		}
	}

	// The role to suggest: the latest earlier assignment at P1 whose role is valid that day.
	suggested := func(name string) map[string]pgtype.UUID {
		out := map[string]pgtype.UUID{}
		for _, sg := range row(name).Suggested {
			out[sg.Date.Format(time.DateOnly)] = sg.RoleID
		}
		return out
	}
	v := suggested("Vera")
	for date, want := range map[string]pgtype.UUID{
		"2026-12-14": uuid(t, cleaner), // Friday's Cleaner
		"2026-12-15": uuid(t, cleaner), // Head is that day, not before
		"2026-12-16": head,             // Tuesday's Head
		"2026-12-17": head,
		"2026-12-18": uuid(t, cleaner), // Head has ended
	} {
		if v[date] != want {
			t.Errorf("Vera on %s: suggested %v, want %v", date, v[date], want)
		}
	}
	a := suggested("Anna")
	if _, ok := a["2026-12-14"]; ok || a["2026-12-15"] != uuid(t, barista) {
		t.Errorf("Anna's suggestions = %v, want none on Monday and Barista after", a)
	}
	if d := suggested("Dan"); len(d) != 0 {
		t.Errorf("Dan's suggestions = %v, want none", d)
	}
}

func TestWithShiftsEveryPayNoPayWithoutPayrollView(t *testing.T) {
	pool := fixture(t)
	grantLead(t, pool, "point.shifts.view")
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "12:00",
		EveryPay: true}); err != nil {
		t.Fatal(err)
	}
	w, err := GetWeek(context.Background(), pool, subject(t, pool, uManager), uuid(t, p1), day(14), true, true)
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	for _, e := range w.Employees {
		for _, r := range e.Roles {
			if r.Pay != nil || r.HourlyRate != nil {
				t.Errorf("%s's %s carries pay without payroll.view", e.Name, r.Name)
			}
		}
	}
	for _, a := range w.Assignments {
		if a.Cost != nil || a.PayForm != "" {
			t.Errorf("an assignment carries %v %q without payroll.view", a.Cost, a.PayForm)
		}
	}
	for _, d := range w.Days {
		if d.Total != nil {
			t.Errorf("%s has a total without payroll.view", d.Date.Format(time.DateOnly))
		}
	}
}

func TestWithoutShiftsEveryPayTheWeekIsAsBefore(t *testing.T) {
	pool := fixture(t)
	grantLead(t, pool, "point.shifts.view", "point.payroll.view")
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "12:00"}); err != nil {
		t.Fatal(err)
	}
	w, err := GetWeek(context.Background(), pool, subject(t, pool, uManager), uuid(t, p1), day(14), true, false)
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	if len(w.Employees) != 3 {
		t.Errorf("rows = %+v, want the three with an hourly rate", w.Employees)
	}
	if r := w.Employees[0].Roles; len(r) != 1 || r[0].HourlyRate == nil || !r[0].HourlyRate.Equal(decimal.RequireFromString("12.5")) {
		t.Errorf("Anna's roles = %+v, want Barista at 12.50", r)
	}
	if len(w.Assignments) != 1 || w.Assignments[0].PayForm != "" || w.Assignments[0].Cost == nil ||
		!w.Assignments[0].Cost.Equal(decimal.RequireFromString("50")) ||
		w.Days[0].Total == nil || !w.Days[0].Total.Equal(decimal.RequireFromString("50")) {
		t.Errorf("assignments = %+v, Monday's total %v; want 50.00 with no form of pay", w.Assignments, w.Days[0].Total)
	}
	for _, e := range w.Employees {
		if e.Suggested != nil {
			t.Errorf("%s has suggestions without the feature", e.Name)
		}
		for _, r := range e.Roles {
			if r.Pay != nil {
				t.Errorf("%s's %s has pay without the feature", e.Name, r.Name)
			}
		}
	}
}

func ptr(d decimal.Decimal) *decimal.Decimal { return &d }
