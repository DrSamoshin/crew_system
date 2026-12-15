package payroll

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestTheAveragingPeriodIsTwelveFullMonthsBeforeTheStart(t *testing.T) {
	cases := []struct {
		name         string
		start, first time.Time
		want         Period
		ok           bool
	}{
		{"a long-standing employee", day(2026, 7, 15), day(2020, 1, 1),
			Period{day(2025, 7, 1), day(2026, 6, 30)}, true},
		{"less than twelve months: from the first day with a role", day(2026, 7, 15), day(2026, 2, 10),
			Period{day(2026, 2, 10), day(2026, 6, 30)}, true},
		{"hired on the first of the previous month", day(2026, 7, 1), day(2026, 6, 1),
			Period{day(2026, 6, 1), day(2026, 6, 30)}, true},
		{"no full month", day(2026, 7, 15), day(2026, 6, 2),
			Period{day(2026, 6, 2), day(2026, 6, 30)}, false},
		{"hired in the vacation's month", day(2026, 7, 15), day(2026, 7, 1),
			Period{day(2026, 7, 1), day(2026, 6, 30)}, false},
	}
	for _, c := range cases {
		got, ok := AveragingPeriod(c.start, c.first)
		if ok != c.ok || (ok && (!got.First.Equal(c.want.First) || !got.Last.Equal(c.want.Last))) {
			t.Errorf("%s: AveragingPeriod = %v–%v %v, want %v–%v %v", c.name, got.First, got.Last, ok,
				c.want.First, c.want.Last, c.ok)
		}
	}
}

// A salary of 3000 a month for a year, every day of the week, and a vacation of 10 days: the year
// before July 2026 has 365 days, earnings 36000, so 36000 × 10 / 365 = 986.30.
func TestASuggestionIsAverageDailyEarningsTimesTheVacationsDays(t *testing.T) {
	rows := []Row{{ID: "r", RoleID: "r", StartsOn: day(2020, 1, 1), Salary: pay("3000"), Weekdays: everyDay}}
	got := Suggest(day(2026, 7, 6), day(2026, 7, 15), day(2020, 1, 1), rows, nil, nil)
	if !got.Full || got.Days != 365 || got.VacationDays != 10 || !got.Earnings.Equal(money("36000")) {
		t.Fatalf("suggestion = %+v", got)
	}
	if !got.Amount.Equal(money("986.30")) {
		t.Errorf("amount = %s, want 986.30", got.Amount)
	}
}

// Shifts count, absence days leave the days, and an absence's own amount is not earnings: a sick
// leave of 5 days with 500 paid takes 5/30 of June's salary and 5 days of the 365.
func TestAbsencesAreNotEarningsAndTheirDaysAreLeftOut(t *testing.T) {
	rows := []Row{
		{ID: "s", RoleID: "s", StartsOn: day(2020, 1, 1), Salary: pay("3000"), Weekdays: everyDay},
		{ID: "h", RoleID: "h", StartsOn: day(2020, 1, 1), HourlyRate: pay("10")},
	}
	shifts := []Shift{{Date: day(2026, 3, 3), PointID: "A", RoleID: "h", Seconds: hours(10)}}
	absences := []Absence{{ID: "sick", StartsOn: day(2026, 6, 1), EndsOn: day(2026, 6, 5), Amount: pay("500")}}
	got := Suggest(day(2026, 7, 6), day(2026, 7, 15), day(2020, 1, 1), rows, shifts, absences)
	// 36000 − 3000 × 5/30 + 100 = 35600 over 360 days.
	if got.Days != 360 || !got.Earnings.Equal(money("35600")) {
		t.Fatalf("suggestion = %+v", got)
	}
	// 35600 × 10 / 360 = 988.888… → 988.89.
	if !got.Amount.Equal(money("988.89")) {
		t.Errorf("amount = %s, want 988.89", got.Amount)
	}
}

func TestANewEmployeeIsAveragedFromTheirFirstDay(t *testing.T) {
	// Hired on 16 May at 3100 a month, every day: May pays 3100 × 16/31 = 1600 and June 3100.
	rows := []Row{{ID: "r", RoleID: "r", StartsOn: day(2026, 5, 16), Salary: pay("3100"), Weekdays: everyDay}}
	got := Suggest(day(2026, 7, 1), day(2026, 7, 2), day(2026, 5, 16), rows, nil, nil)
	if !got.Full || got.Days != 46 || !got.Earnings.Equal(money("4700")) {
		t.Fatalf("suggestion = %+v", got)
	}
	// 4700 × 2 / 46 = 204.347… → 204.35.
	if !got.Amount.Equal(money("204.35")) {
		t.Errorf("amount = %s, want 204.35", got.Amount)
	}
}

func TestNoFullMonthSuggestsZero(t *testing.T) {
	rows := []Row{{ID: "r", RoleID: "r", StartsOn: day(2026, 6, 10), Salary: pay("3000"), Weekdays: everyDay}}
	got := Suggest(day(2026, 7, 6), day(2026, 7, 10), day(2026, 6, 10), rows, nil, nil)
	if got.Full || !got.Amount.IsZero() {
		t.Errorf("suggestion = %+v, want zero with no full month", got)
	}
}

func TestTheAmountFollowsTheSuggestionUnlessChangedByHand(t *testing.T) {
	cases := []struct{ oldCalc, amount, newCalc, want string }{
		{"500.00", "500.00", "620.00", "620.00"},
		{"500.00", "450.00", "620.00", "450.00"},
	}
	for _, c := range cases {
		got := FollowSuggestion(money(c.oldCalc), money(c.amount), money(c.newCalc))
		if !got.Equal(decimal.RequireFromString(c.want)) {
			t.Errorf("FollowSuggestion(%s, %s, %s) = %s, want %s", c.oldCalc, c.amount, c.newCalc, got, c.want)
		}
	}
}

// Earnings are exact until the amount: 1000 a month on weekdays, hired on Tuesday 2 June 2026,
// pays 1000 × 21/22 = 954.5454… in June, which is not rounded to 954.55 before dividing.
func TestEarningsAreExactUntilTheAmount(t *testing.T) {
	rows := []Row{{ID: "r", RoleID: "r", StartsOn: day(2026, 6, 2), Salary: pay("1000"), Weekdays: weekdays}}
	// 2 June – 31 July: 29 + 31 = 60 days; June 954.5454… and July 1000.
	got := Suggest(day(2026, 8, 3), day(2026, 8, 8), day(2026, 6, 2), rows, nil, nil)
	if !got.Full || got.Days != 60 || !got.Earnings.Equal(money("1954.55")) {
		t.Fatalf("suggestion = %+v", got)
	}
	// Exact: 1954.5454… × 6 / 60 = 195.4545… → 195.45. From the rounded line it would be
	// 1954.55 × 6 / 60 = 195.455 → 195.46.
	if !got.Amount.Equal(money("195.45")) {
		t.Errorf("amount = %s, want 195.45 from the exact earnings", got.Amount)
	}
}
