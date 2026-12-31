package payroll

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// anna is a calculation for November 2026, 30 days, charged to points, her salaries with no shifts
// and so charged equally: manager 1500 × 24/30 = 1200 → A; buyer 500 × 24/30 = 400 → A 200, B 200;
// shifts A 80, B 48; six days of sick leave, 120 → A 90, B 30. With ivan, Ivan's accountant row
// instead, an organisation role of 1000 with no shifts: a shared cost.
func anna(t *testing.T, ivan bool) Calculation {
	t.Helper()
	byCreation := []string{"A", "B"}
	start := nov(1).AddDate(-1, 0, 0)
	rows := []Row{
		{ID: "manager", RoleID: "manager", StartsOn: start, Salary: pay("1500"),
			Points: []string{"A"}},
		{ID: "buyer", RoleID: "buyer", StartsOn: start, Salary: pay("500"),
			Points: []string{"A", "B"}},
		{ID: "barista", RoleID: "barista", StartsOn: start, HourlyRate: pay("8.00"),
			Points: []string{"A", "B"}},
	}
	shifts := []Shift{
		{Date: nov(13), PointID: "A", RoleID: "barista", Seconds: hours(6)},
		{Date: nov(14), PointID: "A", RoleID: "barista", Seconds: hours(4)},
		{Date: nov(25), PointID: "B", RoleID: "barista", Seconds: hours(6)},
	}
	absences := []Absence{{ID: "sick", StartsOn: nov(1), EndsOn: nov(6), Amount: pay("120")}}
	if ivan {
		rows = []Row{{ID: "accountant", RoleID: "accountant", StartsOn: start, Salary: pay("1000")}}
		shifts, absences = nil, nil
	}
	c := Calculation{Month: Calculate(2026, time.November, rows, shifts, absences), Rows: rows,
		Absences: absences}
	byID := map[string]Row{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	for _, l := range c.Month.Salaries {
		c.SalaryCharges = append(c.SalaryCharges, ChargeSalary(l, byID[l.RowID], byCreation, nil))
	}
	for _, l := range c.Month.Shifts {
		c.ShiftsCharges = append(c.ShiftsCharges, ChargeShifts(l))
	}
	// The shifts lines' formulas, as calculate builds them from the shifts.
	for _, l := range c.Month.Shifts {
		c.Parts = append(c.Parts, ShiftsPart{PointID: l.PointID, RoleID: "barista", Rate: money("8.00"),
			Seconds: l.Seconds})
	}
	earned := map[string]decimal.Decimal{"A": money("5400.00"), "B": money("1800.00")}
	for _, l := range c.Month.Absences {
		c.AbsenceCharges = append(c.AbsenceCharges, ChargeAbsence(l, earned, nil, byCreation, nil))
	}
	return c
}

func TestAPointLevelReaderSeesOnlyTheirPointsPart(t *testing.T) {
	c := anna(t, false)
	if !c.Month.Total.Equal(money("1848")) {
		t.Fatalf("Anna's total = %s, want 1848", c.Month.Total)
	}

	b, found := c.PartAt(map[string]bool{"B": true})
	if !found || b.Reader == nil || !b.Reader.Elsewhere {
		t.Fatalf("B's part: found %v, part %+v; want found, charged elsewhere", found, b.Reader)
	}
	if len(b.Month.Salaries) != 1 || b.Month.Salaries[0].RoleID != "buyer" ||
		!b.Month.Salaries[0].Amount.Equal(money("200")) || !b.Reader.SalaryDivided[0] ||
		len(b.SalaryCharges[0]) != 1 || b.SalaryCharges[0][0].PointID != "B" {
		t.Errorf("B's salaries = %+v, charges %+v, divided %v", b.Month.Salaries, b.SalaryCharges,
			b.Reader.SalaryDivided)
	}
	if len(b.Month.Shifts) != 1 || b.Month.Shifts[0].PointID != "B" || len(b.Parts) != 1 ||
		b.Parts[0].PointID != "B" {
		t.Errorf("B's shifts = %+v, parts %+v", b.Month.Shifts, b.Parts)
	}
	if len(b.Month.Absences) != 1 || !b.Month.Absences[0].Amount.Equal(money("30")) ||
		!b.Reader.AbsenceDivided[0] || len(b.AbsenceCharges[0]) != 1 || b.AbsenceCharges[0][0].PointID != "B" {
		t.Errorf("B's absences = %+v, charges %+v", b.Month.Absences, b.AbsenceCharges)
	}
	if len(b.Rows) != 1 || b.Rows[0].ID != "buyer" || len(b.Absences) != 1 {
		t.Errorf("B's part carries rows %+v and absences %+v, want only those behind its lines", b.Rows,
			b.Absences)
	}
	if !b.Month.Total.Equal(money("278")) {
		t.Errorf("B's total = %s, want 278.00, B's labour", b.Month.Total)
	}

	a, found := c.PartAt(map[string]bool{"A": true})
	if !found || !a.Month.Total.Equal(money("1570")) || len(a.Month.Salaries) != 2 ||
		a.Reader.SalaryDivided[0] || !a.Reader.SalaryDivided[1] {
		t.Errorf("A's part: found %v, total %s, salaries %+v, divided %v", found, a.Month.Total,
			a.Month.Salaries, a.Reader.SalaryDivided)
	}

	// Both points: the whole calculation, nothing elsewhere and nothing divided.
	ab, _ := c.PartAt(map[string]bool{"A": true, "B": true})
	if !ab.Month.Total.Equal(money("1848")) || ab.Reader.Elsewhere || ab.Reader.SalaryDivided[1] ||
		ab.Reader.AbsenceDivided[0] {
		t.Errorf("A and B: total %s, part %+v", ab.Month.Total, ab.Reader)
	}
}

func TestAnOrgRolesWhollySharedSalaryIsNotFoundAtPointLevel(t *testing.T) {
	c := anna(t, true)
	part, found := c.PartAt(map[string]bool{"A": true, "B": true})
	if found {
		t.Errorf("Ivan found at point level: %+v", part)
	}
}
