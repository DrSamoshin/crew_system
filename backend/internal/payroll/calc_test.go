package payroll

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func money(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func pay(s string) *decimal.Decimal {
	d := money(s)
	return &d
}

func feb(d int) time.Time { return time.Date(2026, 2, d, 0, 0, 0, 0, time.UTC) }

func hours(h int64) int64 { return h * 3600 }

var weekdays = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}

// February 2026: 20 weekdays and 4 Mondays, the month of pay.md's example.
func TestTheExampleOfPayMD(t *testing.T) {
	rows := []Row{
		{ID: "manager", RoleID: "manager", StartsOn: feb(1).AddDate(-1, 0, 0), Salary: pay("1500"),
			Points: []string{"A"}, Weekdays: weekdays},
		{ID: "buyer", RoleID: "buyer", StartsOn: feb(1).AddDate(-1, 0, 0), Salary: pay("500"),
			Points: []string{"A", "B"}, Weekdays: []time.Weekday{time.Monday}},
		{ID: "barista", RoleID: "barista", StartsOn: feb(1).AddDate(-1, 0, 0), HourlyRate: pay("8.00"),
			Points: []string{"A", "B"}},
	}
	shifts := []Shift{
		{Date: feb(3), PointID: "A", RoleID: "barista", Seconds: hours(6)},
		{Date: feb(5), PointID: "A", RoleID: "barista", Seconds: hours(4)},
		{Date: feb(18), PointID: "B", RoleID: "barista", Seconds: hours(6)},
	}
	// Sick leave from Monday to Thursday of one week, 120.
	absences := []Absence{{ID: "sick", StartsOn: feb(9), EndsOn: feb(12), Amount: pay("120")}}

	m := Calculate(2026, time.February, rows, shifts, absences)
	want := map[string]decimal.Decimal{"manager": money("1200"), "buyer": money("375")}
	for _, l := range m.Salaries {
		if !l.Amount.Equal(want[l.RowID]) {
			t.Errorf("%s = %s, want %s", l.RowID, l.Amount, want[l.RowID])
		}
	}
	if len(m.Salaries) != 2 || m.Salaries[0].Days != 16 || m.Salaries[0].Of != 20 || m.Salaries[1].Days != 3 ||
		m.Salaries[1].Of != 4 {
		t.Errorf("salaries = %+v, want 16/20 and 3/4", m.Salaries)
	}
	if len(m.Shifts) != 2 || !m.Shifts[0].Amount.Equal(money("80")) || !m.Shifts[1].Amount.Equal(money("48")) {
		t.Errorf("shifts = %+v, want A 80.00 and B 48.00", m.Shifts)
	}
	if len(m.Absences) != 1 || !m.Absences[0].Amount.Equal(money("120")) {
		t.Errorf("absences = %+v, want 120.00", m.Absences)
	}
	// Anna's payroll is 1823.
	if !m.Total.Equal(money("1823")) || m.Total.StringFixed(2) != "1823.00" {
		t.Errorf("total = %s, want 1823.00", m.Total)
	}
}

// The table of pay.md#part-of-a-month, in February 2026: 20 weekdays, 10 before the 16th.
func TestPartOfAMonth(t *testing.T) {
	ends := feb(15)
	for name, c := range map[string]struct {
		rows     []Row
		absences []Absence
		want     string
	}{
		"hired on the 15th": {rows: []Row{{ID: "r", StartsOn: feb(15), Salary: pay("1500"), Weekdays: weekdays}},
			want: "750"},
		"raised from the 16th": {rows: []Row{
			{ID: "r1", StartsOn: feb(1).AddDate(0, -1, 0), EndsOn: &ends, Salary: pay("1500"), Weekdays: weekdays},
			{ID: "r2", StartsOn: feb(16), Salary: pay("1800"), Weekdays: weekdays},
		}, want: "1650"},
		"hired on the 15th, 2 days sick": {
			rows:     []Row{{ID: "r", StartsOn: feb(15), Salary: pay("1500"), Weekdays: weekdays}},
			absences: []Absence{{ID: "a", StartsOn: feb(16), EndsOn: feb(17), Amount: pay("0")}},
			want:     "600",
		},
	} {
		if got := Calculate(2026, time.February, c.rows, nil, c.absences).Total; !got.Equal(money(c.want)) {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestAnAbsenceIsSplitByDaysAcrossMonths(t *testing.T) {
	// 25 November to 8 December: 6/14 in November, 8/14 in December, adding up to the amount.
	a := Absence{ID: "v", StartsOn: time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
		EndsOn: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC), Amount: pay("100")}
	nov := Calculate(2026, time.November, nil, nil, []Absence{a})
	dec := Calculate(2026, time.December, nil, nil, []Absence{a})
	if nov.Absences[0].Days != 6 || nov.Absences[0].Of != 14 || dec.Absences[0].Days != 8 {
		t.Errorf("days: %+v / %+v", nov.Absences, dec.Absences)
	}
	// 42.857… and 57.142…: rounded down 42.85 and 57.14, the missing cent to the larger remainder.
	if !nov.Total.Add(dec.Total).Equal(money("100")) || !nov.Total.Equal(money("42.86")) ||
		!dec.Total.Equal(money("57.14")) {
		t.Errorf("November %s + December %s, want 42.86 + 57.14 = 100.00", nov.Total, dec.Total)
	}
	// 30 November to 1 December, 0.01: a tie between the months goes to the earlier one.
	tie := Absence{ID: "t", StartsOn: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
		EndsOn: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Amount: pay("0.01")}
	if n, d := Calculate(2026, time.November, nil, nil, []Absence{tie}).Total,
		Calculate(2026, time.December, nil, nil, []Absence{tie}).Total; !n.Equal(money("0.01")) || !d.IsZero() {
		t.Errorf("tie: November %s, December %s, want 0.01 and 0", n, d)
	}
	// A sick leave waiting for its amount counts as zero.
	if got := Calculate(2026, time.December, nil, nil, []Absence{{ID: "s", StartsOn: a.StartsOn, EndsOn: a.EndsOn}}).Total; !got.IsZero() {
		t.Errorf("waiting for an amount: %s, want 0", got)
	}
}

func TestShiftsArePaidAtTheRateInForceOnTheirDateAndMissedOnesAreZero(t *testing.T) {
	ends := feb(15)
	rows := []Row{
		{ID: "r1", RoleID: "barista", StartsOn: feb(1), EndsOn: &ends, HourlyRate: pay("8.00")},
		{ID: "r2", RoleID: "barista", StartsOn: feb(16), HourlyRate: pay("9.00")},
	}
	shifts := []Shift{
		{Date: feb(10), PointID: "A", RoleID: "barista", Seconds: 27000},
		{Date: feb(20), PointID: "A", RoleID: "barista", Seconds: 27000},
		{Date: feb(21), PointID: "A", RoleID: "barista", Seconds: 0},
	}
	m := Calculate(2026, time.February, rows, shifts, nil)
	// 7.5 × 8 + 7.5 × 9 = 127.50
	if len(m.Shifts) != 1 || !m.Shifts[0].Amount.Equal(money("127.5")) || !m.Shifts[0].Hours().Equal(money("15")) {
		t.Errorf("shifts = %+v, want 15 hours, 127.50", m.Shifts)
	}
	// A shift under a role with no rate that day is named, not dropped silently.
	m = Calculate(2026, time.February, rows, []Shift{{Date: feb(3), PointID: "A", RoleID: "baker", Seconds: hours(4)}}, nil)
	if len(m.Unpaid) != 1 || !m.Total.IsZero() {
		t.Errorf("unpaid = %+v, total %s", m.Unpaid, m.Total)
	}
}

func TestRoundingIsHalfUpPerLineAndTheTotalIsTheirSum(t *testing.T) {
	if got := HalfUp(money("0.005")); !got.Equal(money("0.01")) {
		t.Errorf("0.005 = %s, want 0.01", got)
	}
	if got := HalfUp(money("-0.005")); !got.Equal(money("-0.01")) {
		t.Errorf("-0.005 = %s, want -0.01", got)
	}
	// 1000 over three: 333.34, 333.33 and 333.33.
	shares := Split(money("1000"), []int64{1, 1, 1})
	if !shares[0].Equal(money("333.34")) || !shares[1].Equal(money("333.33")) || !shares[2].Equal(money("333.33")) {
		t.Errorf("shares = %v", shares)
	}
	// A salary is rounded from the exact quotient: 100 × 1/12 = 8.333… → 8.33. February 2026 has
	// 12 Mondays, Tuesdays and Wednesdays; the row is valid on Monday the 2nd only.
	ends := feb(2)
	rows := []Row{{ID: "s", StartsOn: feb(1), EndsOn: &ends, Salary: pay("100"),
		Weekdays: []time.Weekday{time.Monday, time.Tuesday, time.Wednesday}}}
	if m := Calculate(2026, time.February, rows, nil, nil); !m.Total.Equal(money("8.33")) {
		t.Errorf("salary = %s, want 8.33", m.Total)
	}
	// Twenty minutes at each of two points, at 1.00 an hour: 0.33 + 0.33 = 0.66, not the 0.67
	// the exact sum would round to.
	rows = []Row{{ID: "r", RoleID: "x", StartsOn: feb(1), HourlyRate: pay("1")}}
	shifts := []Shift{
		{Date: feb(2), PointID: "A", RoleID: "x", Seconds: 1200},
		{Date: feb(2), PointID: "B", RoleID: "x", Seconds: 1200},
	}
	if m := Calculate(2026, time.February, rows, shifts, nil); !m.Total.Equal(money("0.66")) {
		t.Errorf("total = %s, want 0.66", m.Total)
	}
	// Three twenty-minute shifts at one point make exactly 1.00, never 0.99 from rounded thirds.
	shifts = append(shifts, Shift{Date: feb(3), PointID: "A", RoleID: "x", Seconds: 1200},
		Shift{Date: feb(4), PointID: "A", RoleID: "x", Seconds: 1200})
	if m := Calculate(2026, time.February, rows, shifts, nil); !m.Shifts[0].Amount.Equal(money("1")) {
		t.Errorf("point A = %s, want 1.00", m.Shifts[0].Amount)
	}
}
