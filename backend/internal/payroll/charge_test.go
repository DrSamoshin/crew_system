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

// The table of docs/operations/staff/pay.md#an-example, February 2026: 20 weekdays and 4 Mondays.
func TestTheExampleTableOfPayMD(t *testing.T) {
	byCreation := []string{"A", "B", "C"}
	start := feb(1).AddDate(-1, 0, 0)
	anna := []Row{
		{ID: "manager", RoleID: "manager", StartsOn: start, Salary: pay("1500"),
			Points: []string{"A"}, Weekdays: weekdays},
		{ID: "buyer", RoleID: "buyer", StartsOn: start, Salary: pay("500"),
			Points: []string{"A", "B"}, Weekdays: []time.Weekday{time.Monday}},
		{ID: "barista", RoleID: "barista", StartsOn: start, HourlyRate: pay("8.00"),
			Points: []string{"A", "B"}},
	}
	shifts := []Shift{
		{Date: feb(3), PointID: "A", RoleID: "barista", Seconds: hours(6)},
		{Date: feb(5), PointID: "A", RoleID: "barista", Seconds: hours(4)},
		{Date: feb(18), PointID: "B", RoleID: "barista", Seconds: hours(6)},
	}
	absences := []Absence{{ID: "sick", StartsOn: feb(9), EndsOn: feb(12), Amount: pay("120")}}
	month := Calculate(2026, time.February, anna, shifts, absences)

	// Over the averaging period three quarters of her earnings were at A.
	weights := map[string]AbsenceWeights{"sick": {
		Earned: map[string]decimal.Decimal{"A": money("5400.00"), "B": money("1800.00")},
	}}
	charges := ChargeMonth(month, anna, weights, byCreation)
	labour := Totals(charges)
	wantTotals(t, labour, map[string]string{"A": "1557.50", "B": "265.50"})
	var sum decimal.Decimal
	for _, c := range charges {
		sum = sum.Add(c.Amount)
	}
	if !sum.Equal(month.Total) || !sum.Equal(money("1823")) {
		t.Errorf("charges add up to %s, want Anna's 1823", sum)
	}
	// Each line of the table.
	lines := map[string][]Charge{}
	for _, l := range month.Salaries {
		lines[l.RowID] = ChargeSalary(l, anna[map[string]int{"manager": 0, "buyer": 1}[l.RowID]], byCreation)
	}
	wantTotals(t, Totals(lines["manager"]), map[string]string{"A": "1200.00"})
	wantTotals(t, Totals(lines["buyer"]), map[string]string{"A": "187.50", "B": "187.50"})
	var shiftCharges []Charge
	for _, l := range month.Shifts {
		shiftCharges = append(shiftCharges, ChargeShifts(l))
	}
	wantTotals(t, Totals(shiftCharges), map[string]string{"A": "80.00", "B": "48.00"})
	wantTotals(t, Totals(ChargeAbsence(month.Absences[0], weights["sick"].Earned, nil, byCreation)),
		map[string]string{"A": "90.00", "B": "30.00"})

	// The accountant: 1200 in an organisation role, a shared cost.
	accountant := []Row{{ID: "accountant", RoleID: "accountant", StartsOn: start, Salary: pay("1200"),
		Weekdays: weekdays}}
	shared := Totals(ChargeMonth(Calculate(2026, time.February, accountant, nil, nil), accountant, nil,
		byCreation))
	wantTotals(t, shared, map[string]string{Shared: "1200.00"})
	// The organisation's payroll is 3023, whichever point each part was charged to.
	if org := sum.Add(shared[Shared]); !org.Equal(money("3023")) {
		t.Errorf("the organisation's payroll = %s, want 3023", org)
	}

	// Three points working the whole month carry 400 each.
	var points []WorkingPoint
	for _, p := range byCreation {
		points = append(points, WorkingPoint{ID: p, OpensOn: start,
			Hours: []Hours{{StartsOn: start, Open: everyDay}}})
	}
	wantTotals(t, Totals(Distribute(shared[Shared], points, 2026, time.February)),
		map[string]string{"A": "400.00", "B": "400.00", "C": "400.00"})
}

func TestASalaryIsSharedEquallyTheExtraCentToThePointCreatedFirst(t *testing.T) {
	line := SalaryLine{RowID: "r", Amount: money("1000")}
	row := Row{ID: "r", Points: []string{"A", "B", "C"}}
	got := ChargeSalary(line, row, []string{"C", "A", "B"})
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
	got := ChargeSalary(SalaryLine{RowID: "r", Amount: money("1200")}, Row{ID: "r"}, nil)
	wantTotals(t, Totals(got), map[string]string{Shared: "1200.00"})
}

func TestAnAbsenceFollowsEarningsSharedIncluded(t *testing.T) {
	line := AbsenceLine{AbsenceID: "v", Amount: money("100")}
	earned := map[string]decimal.Decimal{"A": money("600"), Shared: money("300"), "B": money("100")}
	wantTotals(t, Totals(ChargeAbsence(line, earned, []string{"C"}, []string{"A", "B"})),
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
	got := ChargeAbsence(line, map[string]decimal.Decimal{}, first, []string{"A", "B", "C"})
	wantTotals(t, Totals(got), map[string]string{"A": "33.34", "B": "33.33", "C": "33.33"})

	none := ChargeAbsence(line, nil, PointsOn(rows[3:], feb(10)), nil)
	wantTotals(t, Totals(none), map[string]string{Shared: "100.00"})
}

func TestWorkingDaysAreTheWorkingPeriodCoveredByTheHoursInForce(t *testing.T) {
	closes := feb(25)
	p := WorkingPoint{
		ID:       "A",
		OpensOn:  feb(15),
		ClosesOn: &closes,
		Hours: []Hours{
			{StartsOn: feb(20), Open: everyDay},
			{StartsOn: feb(15), Open: weekdays},
		},
	}
	// 15–19 February under weekday hours: 16–19 (the 15th is a Sunday) — 4 days; 20–24 every day —
	// 5 days; the 25th is the first day it no longer works.
	if got := WorkingDays(p, 2026, time.February); got != 9 {
		t.Errorf("working days = %d, want 9", got)
	}
	if got := WorkingDays(p, 2026, time.March); got != 0 {
		t.Errorf("working days in March = %d, want 0", got)
	}
}

func TestSharedCostsAreDistributedByWorkingDays(t *testing.T) {
	all := []Hours{{StartsOn: feb(1).AddDate(-1, 0, 0), Open: everyDay}}
	points := []WorkingPoint{
		{ID: "A", OpensOn: feb(1).AddDate(-1, 0, 0), Hours: all},
		// Opened on the fifteenth: about half a share.
		{ID: "B", OpensOn: feb(15), Hours: all},
		{ID: "C", OpensOn: feb(1).AddDate(-1, 0, 0), Hours: all},
	}
	// 28 + 14 + 28 = 70 days; 100 × 28/70 = 40, 100 × 14/70 = 20.
	got := Distribute(money("100"), points, 2026, time.February)
	wantTotals(t, Totals(got), map[string]string{"A": "40.00", "B": "20.00", "C": "40.00"})

	// Two equal points share 10 evenly; a single cent goes to the point created first.
	equal := Distribute(money("10"), []WorkingPoint{points[2], points[0]}, 2026, time.February)
	if equal[0].PointID != "C" || !equal[0].Amount.Equal(money("5")) {
		t.Errorf("charges = %+v", equal)
	}
	odd := Distribute(money("0.01"), []WorkingPoint{points[2], points[0]}, 2026, time.February)
	if !odd[0].Amount.Equal(money("0.01")) || !odd[1].Amount.IsZero() {
		t.Errorf("a cent goes to the point created first, got %+v", odd)
	}

	closed := Distribute(money("50"), []WorkingPoint{{ID: "Z", OpensOn: feb(1).AddDate(1, 0, 0)}}, 2026,
		time.February)
	wantTotals(t, Totals(closed), map[string]string{Shared: "50.00"})
}
