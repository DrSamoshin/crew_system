package payroll

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

var everyDay = []time.Weekday{time.Sunday, time.Monday, time.Tuesday, time.Wednesday, time.Thursday,
	time.Friday, time.Saturday}

func wantTotals(t *testing.T, got map[string]decimal.Decimal, want map[string]string) {
	t.Helper()
	for k, w := range want {
		if !got[k].Equal(money(w)) {
			t.Errorf("%q = %s, want %s", k, got[k], w)
		}
	}
	for k, g := range got {
		if _, ok := want[k]; !ok && !g.IsZero() {
			t.Errorf("%q = %s, want nothing", k, g)
		}
	}
}

// The table of docs/operations/staff/pay.md#an-example, November 2026: 30 days.
func TestTheExampleTableOfPayMD(t *testing.T) {
	byCreation := []string{"A", "B", "C"}
	start := nov(1).AddDate(-1, 0, 0)
	anna, shifts, absences := examplePayMD()
	month := Calculate(2026, time.November, anna, shifts, absences)

	// Over the averaging period three quarters of her earnings were at A.
	weights := map[string]AbsenceWeights{"sick": {
		Earned: map[string]decimal.Decimal{"A": money("5400.00"), "B": money("1800.00")},
	}}
	charges := ChargeMonth(month, anna, weights, byCreation, nil)
	labour := Totals(charges)
	wantTotals(t, labour, map[string]string{"A": "970.00", "B": "518.00"})
	var sum decimal.Decimal
	for _, c := range charges {
		sum = sum.Add(c.Amount)
	}
	if !sum.Equal(month.Total) || !sum.Equal(money("1488")) {
		t.Errorf("charges add up to %s, want Anna's 1488", sum)
	}
	// Each line of the table.
	if len(month.Salaries) != 1 {
		t.Fatalf("salaries = %+v", month.Salaries)
	}
	wantTotals(t, Totals(ChargeSalary(month.Salaries[0], anna[0], byCreation, nil)),
		map[string]string{"A": "800.00", "B": "400.00"})
	var shiftCharges []Charge
	for _, l := range month.Shifts {
		shiftCharges = append(shiftCharges, ChargeShifts(l))
	}
	wantTotals(t, Totals(shiftCharges), map[string]string{"A": "80.00", "B": "88.00"})
	wantTotals(t, Totals(ChargeAbsence(month.Absences[0], weights["sick"].Earned, nil, byCreation, nil)),
		map[string]string{"A": "90.00", "B": "30.00"})

	// The accountant: 1200 in an organisation role with no shifts, a shared cost.
	accountant := []Row{{ID: "accountant", RoleID: "accountant", StartsOn: start, Salary: pay("1200")}}
	shared := Totals(ChargeMonth(Calculate(2026, time.November, accountant, nil, nil), accountant, nil,
		byCreation, nil))
	wantTotals(t, shared, map[string]string{Shared: "1200.00"})
	// The organisation's payroll is 2688, whichever point each part was charged to.
	if org := sum.Add(shared[Shared]); !org.Equal(money("2688")) {
		t.Errorf("the organisation's payroll = %s, want 2688", org)
	}

	// Three points working the whole month carry 400 each.
	var points []WorkingPoint
	for _, p := range byCreation {
		points = append(points, WorkingPoint{ID: p, OpensOn: start,
			Hours: []Hours{openEvery(start, 720, everyDay)}})
	}
	wantTotals(t, Totals(Distribute(shared[Shared], points, 2026, time.November)),
		map[string]string{"A": "400.00", "B": "400.00", "C": "400.00"})
}

func TestASalaryIsSharedEquallyTheExtraCentToThePointCreatedFirst(t *testing.T) {
	line := SalaryLine{RowID: "r", Amount: money("1000")}
	row := Row{ID: "r", Points: []string{"A", "B", "C"}}
	got := ChargeSalary(line, row, []string{"C", "A", "B"}, nil)
	want := []Charge{{PointID: "C", Amount: money("333.34")}, {PointID: "A", Amount: money("333.33")},
		{PointID: "B", Amount: money("333.33")}}
	if len(got) != len(want) {
		t.Fatalf("charges = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].PointID != want[i].PointID || !got[i].Amount.Equal(want[i].Amount) {
			t.Errorf("charge %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAnOrgRolesSalaryIsASharedCost(t *testing.T) {
	got := ChargeSalary(SalaryLine{RowID: "r", Amount: money("1200")}, Row{ID: "r"}, nil, nil)
	wantTotals(t, Totals(got), map[string]string{Shared: "1200.00"})
}

func TestAnAbsenceFollowsEarningsSharedIncluded(t *testing.T) {
	line := AbsenceLine{AbsenceID: "v", Amount: money("100")}
	earned := map[string]decimal.Decimal{"A": money("600"), Shared: money("300"), "B": money("100")}
	wantTotals(t, Totals(ChargeAbsence(line, earned, []string{"C"}, []string{"A", "B"}, nil)),
		map[string]string{"A": "60.00", "B": "10.00", Shared: "30.00"})
}

func TestAnAbsenceWithNoEarningsGoesToTheFirstDaysPointsOrShared(t *testing.T) {
	line := AbsenceLine{AbsenceID: "v", Amount: money("100")}
	rows := []Row{
		{ID: "old", StartsOn: feb(1), EndsOn: func() *time.Time { d := feb(9); return &d }(),
			Points: []string{"X"}},
		{ID: "a", StartsOn: feb(10), Points: []string{"B", "A"}},
		{ID: "b", StartsOn: feb(10), Points: []string{"C"}},
		{ID: "org", StartsOn: feb(10)},
	}
	first := PointsOn(rows, feb(10))
	got := ChargeAbsence(line, map[string]decimal.Decimal{}, first, []string{"A", "B", "C"}, nil)
	wantTotals(t, Totals(got), map[string]string{"A": "33.34", "B": "33.33", "C": "33.33"})

	none := ChargeAbsence(line, nil, PointsOn(rows[3:], feb(10)), nil, nil)
	wantTotals(t, Totals(none), map[string]string{Shared: "100.00"})
}
