package payroll

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// What is common divided by opening hours (#1312). See
// docs/operations/economics/point-economics.md#common-costs-go-by-working-hours.

// openEvery is a row of hours from a day: the same minutes on each of the weekdays.
func openEvery(from time.Time, minutes int64, on []time.Weekday) Hours {
	h := Hours{StartsOn: from, Open: on}
	for _, d := range on {
		h.Minutes[d] = minutes
	}
	return h
}

func TestADayLastsFromOpenToCloseEvenPastMidnight(t *testing.T) {
	for _, c := range []struct {
		from, to string
		want     int64
	}{{"08:00", "20:30", 750}, {"18:00", "02:00", 480}, {"10:00", "00:00", 840}} {
		if got, err := openMinutes(c.from, c.to); err != nil || got != c.want {
			t.Errorf("%s–%s = %d %v, want %d", c.from, c.to, got, err, c.want)
		}
	}
	if _, err := openMinutes("8", "20:00"); err == nil {
		t.Error("a time that is not HH:MM is read")
	}
}

func TestOpeningHoursFollowTheHoursInForceAndTheWorkingPeriod(t *testing.T) {
	closes := feb(25)
	p := WorkingPoint{ID: "A", OpensOn: feb(15), ClosesOn: &closes, Hours: []Hours{
		openEvery(feb(20), 750, everyDay),
		openEvery(feb(15), 600, weekdays),
	}}
	// 16–19 February under weekday hours, 4 × 10 h; 20–24 every day, 5 × 12.5 h; closed from the 25th.
	if got := OpeningMinutes(p, 2026, time.February); got != 6150 || OpeningHours(got).StringFixed(2) != "102.50" {
		t.Errorf("opening minutes = %d, want 6150, 102.50 hours", got)
	}
	if got := OpeningMinutes(p, 2026, time.March); got != 0 {
		t.Errorf("opening minutes in March = %d, want 0", got)
	}
}

func TestSharedCostsAreDistributedByOpeningHours(t *testing.T) {
	long := feb(1).AddDate(-1, 0, 0)
	points := []WorkingPoint{
		{ID: "A", OpensOn: long, Hours: []Hours{openEvery(long, 720, everyDay)}},
		{ID: "B", OpensOn: long, Hours: []Hours{openEvery(long, 480, everyDay)}},
		{ID: "C", OpensOn: feb(1).AddDate(1, 0, 0), Hours: []Hours{openEvery(long, 720, everyDay)}},
	}
	// 12 hours a day carry more than 8; every cent is kept, and a point not open yet carries nothing.
	wantTotals(t, Totals(Distribute(money("100"), points, 2026, time.February)),
		map[string]string{"A": "60.00", "B": "40.00"})
	wantTotals(t, Totals(Distribute(money("0.01"), points, 2026, time.February)),
		map[string]string{"A": "0.01"})
	// Open since the fifteenth, half the month: half a share.
	half := WorkingPoint{ID: "D", OpensOn: feb(15), Hours: points[0].Hours}
	wantTotals(t, Totals(Distribute(money("90"), []WorkingPoint{points[0], half}, 2026, time.February)),
		map[string]string{"A": "60.00", "D": "30.00"})
	// Open equally long, a cent goes to the point created first, the first in the list.
	twin := WorkingPoint{ID: "E", OpensOn: long, Hours: points[0].Hours}
	wantTotals(t, Totals(Distribute(money("0.01"), []WorkingPoint{twin, points[0]}, 2026, time.February)),
		map[string]string{"E": "0.01"})
	// In a month when no point is open it stays with the organisation.
	wantTotals(t, Totals(Distribute(money("50"), points[2:], 2026, time.February)),
		map[string]string{Shared: "50.00"})
}

func TestASalaryWithNoShiftIsDividedByOpeningHours(t *testing.T) {
	line := SalaryLine{RowID: "r", Amount: money("1000")}
	row := Row{ID: "r", Points: []string{"C", "B", "A"}}
	byCreation := []string{"A", "B", "C"}
	got := ChargeSalary(line, row, byCreation, Opening{"A": 720, "B": 480, "C": 0})
	// C was not open: it carries nothing and is not named.
	if len(got) != 2 || got[0].PointID != "A" || got[0].Amount.StringFixed(2) != "600.00" ||
		got[0].OpeningMinutes != 720 || got[1].PointID != "B" || got[1].Amount.StringFixed(2) != "400.00" ||
		got[1].OpeningMinutes != 480 {
		t.Errorf("charges = %+v, want A 600.00 and B 400.00", got)
	}
	// None of its points was open: equally.
	got = ChargeSalary(line, row, byCreation, Opening{"D": 720})
	if c := charged(got); len(c) != 3 || c["A"] != "333.34" || c["B"] != "333.33" || c["C"] != "333.33" ||
		got[0].OpeningMinutes != 0 {
		t.Errorf("charges = %+v, want an equal division", got)
	}
	// With shifts it still follows them, and an organisation role with none is a shared cost.
	line.ByShifts = map[string]int{"A": 1, "B": 3}
	if c := charged(ChargeSalary(line, row, byCreation, Opening{"A": 720, "B": 480})); c["A"] != "250.00" ||
		c["B"] != "750.00" {
		t.Errorf("charges = %v, want A 250.00 and B 750.00 by shifts", c)
	}
	line.ByShifts = nil
	if c := charged(ChargeSalary(line, Row{ID: "r"}, byCreation, Opening{"A": 720})); c[Shared] != "1000.00" {
		t.Errorf("charges = %v, want a shared cost", c)
	}
}

func TestAnAbsenceWithNoEarningsIsDividedByOpeningHours(t *testing.T) {
	line := AbsenceLine{AbsenceID: "v", Amount: money("100")}
	byCreation := []string{"A", "B"}
	opening := Opening{"A": 720, "B": 480}
	wantTotals(t, Totals(ChargeAbsence(line, nil, byCreation, byCreation, opening)),
		map[string]string{"A": "60.00", "B": "40.00"})
	wantTotals(t, Totals(ChargeAbsence(line, nil, byCreation, byCreation, Opening{})),
		map[string]string{"A": "50.00", "B": "50.00"})
	// With earnings it follows them.
	earned := map[string]decimal.Decimal{"B": money("10")}
	wantTotals(t, Totals(ChargeAbsence(line, earned, byCreation, byCreation, opening)),
		map[string]string{"B": "100.00"})
}

func TestEarningsTakeEachMonthsOwnOpeningHours(t *testing.T) {
	rows := []Row{{ID: "r", Points: []string{"A", "B"}}}
	m := Month{Salaries: []SalaryLine{{RowID: "r", Amount: money("100")}}}
	// In the first month only A was open, in the second both equally long.
	got := Earned([]Month{m, m}, rows, []string{"A", "B"}, []Opening{{"A": 600}, {"A": 600, "B": 600}})
	wantTotals(t, got, map[string]string{"A": "150.00", "B": "50.00"})
}
