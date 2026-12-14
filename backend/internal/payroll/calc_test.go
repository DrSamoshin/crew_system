package payroll

import (
	"math/big"
	"testing"
	"time"
)

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic(s)
	}
	return r
}

func feb(d int) time.Time { return time.Date(2026, 2, d, 0, 0, 0, 0, time.UTC) }

var weekdays = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}

// February 2026: 20 weekdays and 4 Mondays, the month of pay.md's example.
func TestTheExampleOfPayMD(t *testing.T) {
	rows := []Row{
		{ID: "manager", RoleID: "manager", StartsOn: feb(1).AddDate(-1, 0, 0), Salary: rat("1500"),
			Points: []string{"A"}, Weekdays: weekdays},
		{ID: "buyer", RoleID: "buyer", StartsOn: feb(1).AddDate(-1, 0, 0), Salary: rat("500"),
			Points: []string{"A", "B"}, Weekdays: []time.Weekday{time.Monday}},
		{ID: "barista", RoleID: "barista", StartsOn: feb(1).AddDate(-1, 0, 0), HourlyRate: rat("8.00"),
			Points: []string{"A", "B"}},
	}
	shifts := []Shift{
		{Date: feb(3), PointID: "A", RoleID: "barista", Hours: rat("6")},
		{Date: feb(5), PointID: "A", RoleID: "barista", Hours: rat("4")},
		{Date: feb(18), PointID: "B", RoleID: "barista", Hours: rat("6")},
	}
	// Sick leave from Monday to Thursday of one week, 120.
	absences := []Absence{{ID: "sick", StartsOn: feb(9), EndsOn: feb(12), Amount: rat("120")}}

	m := Calculate(2026, time.February, rows, shifts, absences)
	want := map[string]Cents{"manager": 120000, "buyer": 37500}
	for _, l := range m.Salaries {
		if l.Amount != want[l.RowID] {
			t.Errorf("%s = %s, want %s", l.RowID, l.Amount, want[l.RowID])
		}
	}
	if len(m.Salaries) != 2 || m.Salaries[0].Days != 16 || m.Salaries[0].Of != 20 || m.Salaries[1].Days != 3 ||
		m.Salaries[1].Of != 4 {
		t.Errorf("salaries = %+v, want 16/20 and 3/4", m.Salaries)
	}
	if len(m.Shifts) != 2 || m.Shifts[0].Amount != 8000 || m.Shifts[1].Amount != 4800 {
		t.Errorf("shifts = %+v, want A 80.00 and B 48.00", m.Shifts)
	}
	if len(m.Absences) != 1 || m.Absences[0].Amount != 12000 {
		t.Errorf("absences = %+v, want 120.00", m.Absences)
	}
	// Anna's payroll is 1823.
	if m.Total != 182300 || m.Total.String() != "1823.00" {
		t.Errorf("total = %s, want 1823.00", m.Total)
	}
}

// The table of pay.md#part-of-a-month, in February 2026: 20 weekdays, 10 before the 16th.
func TestPartOfAMonth(t *testing.T) {
	ends := feb(15)
	for name, c := range map[string]struct {
		rows     []Row
		absences []Absence
		want     Cents
	}{
		"hired on the 15th": {rows: []Row{{ID: "r", StartsOn: feb(15), Salary: rat("1500"), Weekdays: weekdays}},
			want: 75000},
		"raised from the 16th": {rows: []Row{
			{ID: "r1", StartsOn: feb(1).AddDate(0, -1, 0), EndsOn: &ends, Salary: rat("1500"), Weekdays: weekdays},
			{ID: "r2", StartsOn: feb(16), Salary: rat("1800"), Weekdays: weekdays},
		}, want: 165000},
		"hired on the 15th, 2 days sick": {
			rows:     []Row{{ID: "r", StartsOn: feb(15), Salary: rat("1500"), Weekdays: weekdays}},
			absences: []Absence{{ID: "a", StartsOn: feb(16), EndsOn: feb(17), Amount: rat("0")}},
			want:     60000,
		},
	} {
		if got := Calculate(2026, time.February, c.rows, nil, c.absences).Total; got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestAnAbsenceIsSplitByDaysAcrossMonths(t *testing.T) {
	// 25 November to 8 December: 6/14 in November, 8/14 in December, adding up to the amount.
	a := Absence{ID: "v", StartsOn: time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
		EndsOn: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC), Amount: rat("100")}
	nov := Calculate(2026, time.November, nil, nil, []Absence{a})
	dec := Calculate(2026, time.December, nil, nil, []Absence{a})
	if nov.Absences[0].Days != 6 || nov.Absences[0].Of != 14 || dec.Absences[0].Days != 8 {
		t.Errorf("days: %+v / %+v", nov.Absences, dec.Absences)
	}
	// 42.857… and 57.142…: rounded down 42.85 and 57.14, the missing cent to the larger remainder.
	if nov.Total+dec.Total != 10000 || nov.Total != 4286 || dec.Total != 5714 {
		t.Errorf("November %s + December %s, want 42.86 + 57.14 = 100.00", nov.Total, dec.Total)
	}
	// A sick leave waiting for its amount counts as zero.
	if got := Calculate(2026, time.December, nil, nil, []Absence{{ID: "s", StartsOn: a.StartsOn, EndsOn: a.EndsOn}}).Total; got != 0 {
		t.Errorf("waiting for an amount: %s, want 0", got)
	}
}

func TestShiftsArePaidAtTheRateInForceOnTheirDateAndMissedOnesAreZero(t *testing.T) {
	ends := feb(15)
	rows := []Row{
		{ID: "r1", RoleID: "barista", StartsOn: feb(1), EndsOn: &ends, HourlyRate: rat("8.00")},
		{ID: "r2", RoleID: "barista", StartsOn: feb(16), HourlyRate: rat("9.00")},
	}
	shifts := []Shift{
		{Date: feb(10), PointID: "A", RoleID: "barista", Hours: rat("7.5")},
		{Date: feb(20), PointID: "A", RoleID: "barista", Hours: rat("7.5")},
		{Date: feb(21), PointID: "A", RoleID: "barista", Hours: rat("0")},
	}
	m := Calculate(2026, time.February, rows, shifts, nil)
	// 7.5 × 8 + 7.5 × 9 = 127.50
	if len(m.Shifts) != 1 || m.Shifts[0].Amount != 12750 || m.Shifts[0].Hours.Cmp(rat("15")) != 0 {
		t.Errorf("shifts = %+v, want 15 hours, 127.50", m.Shifts)
	}
	// A shift under a role with no rate that day is named, not dropped silently.
	m = Calculate(2026, time.February, rows, []Shift{{Date: feb(3), PointID: "A", RoleID: "baker", Hours: rat("4")}}, nil)
	if len(m.Unpaid) != 1 || m.Total != 0 {
		t.Errorf("unpaid = %+v, total %s", m.Unpaid, m.Total)
	}
}

func TestRoundingIsHalfUpPerLineAndTheTotalIsTheirSum(t *testing.T) {
	if got := HalfUp(rat("0.005")); got != 1 {
		t.Errorf("0.005 = %d cents, want 1", got)
	}
	if got := HalfUp(rat("1/3")); got != 33 {
		t.Errorf("1/3 = %d cents, want 33", got)
	}
	// 1000 over three: 333.34, 333.33 and 333.33.
	shares := Split(rat("1000"), []int64{1, 1, 1})
	if shares[0] != 33334 || shares[1] != 33333 || shares[2] != 33333 {
		t.Errorf("shares = %v", shares)
	}
	// Twenty minutes at each of two points, at 1.00 an hour: 0.33 + 0.33 = 0.66, not the 0.67
	// the exact sum would round to.
	rows := []Row{{ID: "r", RoleID: "x", StartsOn: feb(1), HourlyRate: rat("1")}}
	shifts := []Shift{
		{Date: feb(2), PointID: "A", RoleID: "x", Hours: rat("1/3")},
		{Date: feb(2), PointID: "B", RoleID: "x", Hours: rat("1/3")},
	}
	if m := Calculate(2026, time.February, rows, shifts, nil); m.Total != 66 {
		t.Errorf("total = %s, want 0.66", m.Total)
	}
	if Cents(-150).String() != "-1.50" || Cents(5).String() != "0.05" {
		t.Errorf("cents written %s, %s", Cents(-150), Cents(5))
	}
}
