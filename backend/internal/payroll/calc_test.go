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
	// A salary is rounded from the exact quotient: 100 × 1/28 = 3.5714… → 3.57. February 2026 has
	// 28 days; the row is valid on the 2nd only.
	ends := feb(2)
	rows := []Row{{ID: "s", StartsOn: feb(2), EndsOn: &ends, Salary: pay("100")}}
	if m := Calculate(2026, time.February, rows, nil, nil); !m.Total.Equal(money("3.57")) {
		t.Errorf("salary = %s, want 3.57", m.Total)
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
