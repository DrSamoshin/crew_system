package payroll

import (
	"testing"
	"time"
)

// A salary charged to the points of its shifts, with the shifts_every_pay feature (#511).

func charged(cs []Charge) map[string]string {
	out := map[string]string{}
	for _, c := range cs {
		out[c.PointID] = c.Amount.StringFixed(2)
	}
	return out
}

func TestASalaryFollowsItsShifts(t *testing.T) {
	// 1200 with 10 shifts at A and 5 at B, one of those missed: 10 : 4.
	rows := []Row{{ID: "r", RoleID: "manager", StartsOn: nov(1).AddDate(0, -1, 0), Salary: pay("1200"),
		Points: []string{"A", "B", "C"}, EveryPay: true}}
	var shifts []Shift
	for d := 1; d <= 10; d++ {
		shifts = append(shifts, Shift{Date: nov(d), PointID: "A", RoleID: "manager", Seconds: hours(8)})
	}
	for d := 11; d <= 15; d++ {
		shifts = append(shifts, Shift{Date: nov(d), PointID: "B", RoleID: "manager", Seconds: hours(8), Missed: d == 15})
	}
	m := Calculate(2026, time.November, rows, shifts, nil)
	if len(m.Salaries) != 1 {
		t.Fatalf("salaries = %+v", m.Salaries)
	}
	got := ChargeSalary(m.Salaries[0], rows[0], []string{"A", "B", "C"})
	if c := charged(got); len(c) != 2 || c["A"] != "857.14" || c["B"] != "342.86" {
		t.Errorf("charges = %v, want A 857.14 and B 342.86", c)
	}
	for _, c := range got {
		if (c.PointID == "A" && c.Shifts != 10) || (c.PointID == "B" && c.Shifts != 4) {
			t.Errorf("%s carries %d shifts", c.PointID, c.Shifts)
		}
	}
}

func TestASalaryWithNoShiftIsChargedEquallyOrShared(t *testing.T) {
	point := Row{ID: "p", RoleID: "manager", StartsOn: nov(1), Salary: pay("1000"), Points: []string{"A", "B", "C"},
		EveryPay: true}
	m := Calculate(2026, time.November, []Row{point}, nil, nil)
	if c := charged(ChargeSalary(m.Salaries[0], point, []string{"A", "B", "C"})); c["A"] != "333.34" ||
		c["B"] != "333.33" || c["C"] != "333.33" {
		t.Errorf("charges = %v, want 333.34, 333.33, 333.33", c)
	}
	org := Row{ID: "o", RoleID: "accountant", StartsOn: nov(1), Salary: pay("1200"), EveryPay: true}
	m = Calculate(2026, time.November, []Row{org}, nil, nil)
	if c := charged(ChargeSalary(m.Salaries[0], org, nil)); len(c) != 1 || c[Shared] != "1200.00" {
		t.Errorf("charges = %v, want a shared cost of 1200.00", c)
	}
	// A missed shift does not hold the person at the point: with only that, it is charged equally.
	m = Calculate(2026, time.November, []Row{point}, []Shift{{Date: nov(3), PointID: "A", RoleID: "manager",
		Missed: true}}, nil)
	if c := charged(ChargeSalary(m.Salaries[0], point, []string{"A", "B", "C"})); len(c) != 3 {
		t.Errorf("charges = %v, want an equal division", c)
	}
}

func TestEachRowOfARoleIsDividedOnItsOwn(t *testing.T) {
	// At A from the 1st to the 15th, moved to B from the 16th; 6 shifts at each.
	rows := []Row{
		{ID: "r1", RoleID: "manager", StartsOn: nov(1), EndsOn: ptrTime(nov(15)), Salary: pay("1500"),
			Points: []string{"A"}, EveryPay: true},
		{ID: "r2", RoleID: "manager", StartsOn: nov(16), Salary: pay("1500"), Points: []string{"B"}, EveryPay: true},
	}
	var shifts []Shift
	for d := 1; d <= 6; d++ {
		shifts = append(shifts, Shift{Date: nov(d), PointID: "A", RoleID: "manager", Seconds: hours(8)},
			Shift{Date: nov(d + 16), PointID: "B", RoleID: "manager", Seconds: hours(8)})
	}
	m := Calculate(2026, time.November, rows, shifts, nil)
	if len(m.Salaries) != 2 {
		t.Fatalf("salaries = %+v", m.Salaries)
	}
	byID := map[string]Row{"r1": rows[0], "r2": rows[1]}
	for _, l := range m.Salaries {
		c := charged(ChargeSalary(l, byID[l.RowID], []string{"A", "B"}))
		want := map[string]string{"r1": "A", "r2": "B"}[l.RowID]
		if len(c) != 1 || c[want] != "750.00" {
			t.Errorf("%s charges = %v, want 750.00 wholly to %s", l.RowID, c, want)
		}
	}
}

func TestWithoutShiftsEveryPayASalaryIsChargedEqually(t *testing.T) {
	rows := []Row{{ID: "r", RoleID: "manager", StartsOn: nov(1).AddDate(0, -1, 0), Salary: pay("1000"),
		Points: []string{"A", "B"}, Weekdays: weekdays}}
	shifts := []Shift{{Date: nov(2), PointID: "A", RoleID: "manager", Seconds: hours(8)}}
	m := Calculate(2026, time.November, rows, shifts, nil)
	if c := charged(ChargeSalary(m.Salaries[0], rows[0], []string{"A", "B"})); c["A"] != "500.00" || c["B"] != "500.00" {
		t.Errorf("charges = %v, want 500.00 each", c)
	}
}

// pay.md's example: Anna's manager salary of 1200 by her shifts 12 : 6, A 800.00 and B 400.00.
func TestTheExampleOfPayMDChargesTheSalaryByShifts(t *testing.T) {
	rows, shifts, absences := exampleEveryPay()
	m := Calculate(2026, time.November, rows, shifts, absences)
	if len(m.Salaries) != 1 {
		t.Fatalf("salaries = %+v", m.Salaries)
	}
	if c := charged(ChargeSalary(m.Salaries[0], rows[0], []string{"A", "B", "C"})); len(c) != 2 ||
		c["A"] != "800.00" || c["B"] != "400.00" {
		t.Errorf("charges = %v, want A 800.00 and B 400.00", c)
	}
}

// An organisation role has no points of its own: with shifts its salary goes to their points, so a
// point-level reader at A finds the employee, with the share charged there; with none it is shared.
func TestAnOrgRolesSalaryReachesThePointsOfItsShifts(t *testing.T) {
	row := Row{ID: "o", RoleID: "head", StartsOn: nov(1), Salary: pay("900"), EveryPay: true}
	shifts := []Shift{
		{Date: nov(2), PointID: "A", RoleID: "head", Seconds: hours(8)},
		{Date: nov(3), PointID: "A", RoleID: "head", Seconds: hours(8)},
		{Date: nov(4), PointID: "B", RoleID: "head", Seconds: hours(8)},
	}
	m := Calculate(2026, time.November, []Row{row}, shifts, nil)
	cs := ChargeSalary(m.Salaries[0], row, []string{"A", "B"})
	if c := charged(cs); len(c) != 2 || c["A"] != "600.00" || c["B"] != "300.00" {
		t.Fatalf("charges = %v, want A 600.00 and B 300.00", c)
	}
	calc := Calculation{Month: m, Rows: []Row{row}, SalaryCharges: [][]Charge{cs}}
	part, found := calc.PartAt(map[string]bool{"A": true})
	if !found || len(part.SalaryCharges) != 1 || len(part.SalaryCharges[0]) != 1 ||
		part.SalaryCharges[0][0].PointID != "A" || part.SalaryCharges[0][0].Shifts != 2 {
		t.Errorf("A's part = %+v, %v; want the share charged to A by 2 shifts", part.SalaryCharges, found)
	}
	none := Calculate(2026, time.November, []Row{row}, nil, nil)
	shared := Calculation{Month: none, Rows: []Row{row},
		SalaryCharges: [][]Charge{ChargeSalary(none.Salaries[0], row, []string{"A", "B"})}}
	if _, found := shared.PartAt(map[string]bool{"A": true}); found {
		t.Error("a salary with no shift, a shared cost, is found at point level")
	}
}
