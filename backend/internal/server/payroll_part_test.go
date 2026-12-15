package server

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// A point-level reader's divided salary line gives only their share: no salary, which with days
// and of would give the whole amount away. See docs/web/payroll.md#an-employees-calculation.
func TestADividedSalaryLineLeavesOutTheSalary(t *testing.T) {
	const (
		employee = "00000000-0000-0000-0000-0000000003e1"
		role     = "00000000-0000-0000-0000-0000000003f1"
		pointA   = "00000000-0000-0000-0000-0000000003a1"
	)
	salary := decimal.RequireFromString("500")
	share := decimal.RequireFromString("187.50")
	line := payroll.SalaryLine{RowID: "buyer", RoleID: role, Days: 3, Of: 4, Amount: share}
	c := payroll.Calculation{EmployeeID: employee, Name: "Anna",
		Month:         payroll.Month{Salaries: []payroll.SalaryLine{line}, Total: share},
		Rows:          []payroll.Row{{ID: "buyer", RoleID: role, Salary: &salary, Points: []string{pointA, "B"}}},
		SalaryCharges: [][]payroll.Charge{{{PointID: pointA, Amount: share}}},
		Reader:        &payroll.ReaderPart{Elsewhere: true, SalaryDivided: []bool{true}}}
	names := payroll.Names{Points: map[string]string{pointA: "A"}, Roles: map[string]string{role: "Buyer"}}

	out, err := calculationOut(c, names, 2026, time.February)
	if err != nil {
		t.Fatal(err)
	}
	l := out.Salaries[0]
	if l.Salary != nil || l.Divided == nil || !*l.Divided || l.Amount != "187.50" || len(l.Charges) != 1 ||
		*l.Charges[0].PointName != "A" || out.Total != "187.50" || out.ChargedElsewhere == nil ||
		!*out.ChargedElsewhere {
		t.Errorf("divided salary line = %+v, calculation %+v", l, out)
	}

	// The whole calculation keeps the salary and says nothing of parts.
	c.Reader = nil
	out, err = calculationOut(c, names, 2026, time.February)
	if err != nil {
		t.Fatal(err)
	}
	if l := out.Salaries[0]; l.Salary == nil || *l.Salary != "500.00" || l.Divided != nil ||
		out.ChargedElsewhere != nil {
		t.Errorf("whole salary line = %+v, calculation %+v", l, out)
	}
}
