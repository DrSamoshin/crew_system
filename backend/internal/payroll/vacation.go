package payroll

import (
	"math/big"
	"time"

	"github.com/shopspring/decimal"
)

// Period is a span of days, both inclusive.
type Period struct {
	First, Last time.Time
}

// Days are the calendar days of the period.
func (p Period) Days() int {
	return int(date(p.Last).Sub(date(p.First)).Hours()/24) + 1
}

// AveragingPeriod is what a paid vacation starting on start is averaged over: the 12 full calendar
// months before the month it starts in, or from the first day the employee held a role in the
// organisation when that is later. ok is false when the period holds no full calendar month: the
// suggestion is then zero. See docs/operations/staff/absence.md#the-amount-of-paid-vacation.
func AveragingPeriod(start, firstRoleDay time.Time) (p Period, ok bool) {
	s := date(start)
	thisMonth := time.Date(s.Year(), s.Month(), 1, 0, 0, 0, 0, time.UTC)
	p = Period{First: thisMonth.AddDate(-1, 0, 0), Last: thisMonth.AddDate(0, 0, -1)}
	if first := date(firstRoleDay); first.After(p.First) {
		p.First = first
	}
	if p.First.After(p.Last) {
		return p, false
	}
	// A full month: the first of a month inside the period, whose month ends inside it too — the
	// period always ends on a month's last day, so one first of a month is enough.
	f := p.First
	if f.Day() != 1 {
		f = time.Date(f.Year(), f.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	}
	return p, !f.After(p.Last)
}

// absenceDays are the days of the absences inside the period.
func absenceDays(p Period, absences []Absence) int {
	n := 0
	for d := date(p.First); !d.After(date(p.Last)); d = d.AddDate(0, 0, 1) {
		if absent(d, absences) {
			n++
		}
	}
	return n
}

// Suggestion is the system's amount of a paid vacation, with what it was calculated from so that
// it can be explained.
type Suggestion struct {
	Period Period
	// Full is false when the period holds no full calendar month; the amount is then zero.
	Full bool
	// Earnings are the shifts and salaries of the period, rounded half-up to cents for showing;
	// the amount is calculated from the exact figure. Absence amounts are not earnings.
	Earnings decimal.Decimal
	// Days are the calendar days of the period less the days of absence in it; with no day left
	// the amount is zero.
	Days int
	// VacationDays are the calendar days of the vacation, first to last inclusive.
	VacationDays int
	Amount       decimal.Decimal
}

func rat(d decimal.Decimal) *big.Rat { return d.Rat() }

// earned is what the month's salaries and shifts pay, exactly: no line is rounded, since only the
// suggestion is shown or stored. See docs/operations/staff/pay.md#rounding.
func earned(year int, month time.Month, rows []Row, shifts []Shift, absences []Absence) *big.Rat {
	sum := new(big.Rat)
	for _, r := range rows {
		if r.Salary == nil {
			continue
		}
		if line, ok := salary(r, year, month, absences); ok {
			sum.Add(sum, new(big.Rat).Mul(rat(*r.Salary), big.NewRat(int64(line.Days), int64(line.Of))))
		}
	}
	for _, s := range shifts {
		d := date(s.Date)
		if d.Year() != year || d.Month() != month {
			continue
		}
		if rate, counted, ok := perShift(rows, s, d); ok {
			if counted {
				sum.Add(sum, rat(*rate))
			}
			continue
		}
		if rate := rateOn(rows, s.RoleID, d); rate != nil {
			sum.Add(sum, new(big.Rat).Mul(rat(*rate), big.NewRat(s.Seconds, 3600)))
		}
	}
	return sum
}

// Suggest is the suggested amount of a paid vacation from starts to ends: average daily earnings
// over the averaging period times the days of the vacation, exact until the amount, which is
// rounded half-up to cents. rows, shifts and absences are the employee's in the organisation
// covering the period, without the vacation itself. See
// docs/operations/staff/absence.md#the-amount-of-paid-vacation.
func Suggest(starts, ends, firstRoleDay time.Time, rows []Row, shifts []Shift,
	absences []Absence) Suggestion {
	vacation := Period{First: starts, Last: ends}
	out := Suggestion{VacationDays: vacation.Days(), Earnings: decimal.Zero, Amount: decimal.Zero}
	p, ok := AveragingPeriod(starts, firstRoleDay)
	out.Period, out.Full = p, ok
	if !ok {
		return out
	}
	sum := new(big.Rat)
	first := time.Date(p.First.Year(), p.First.Month(), 1, 0, 0, 0, 0, time.UTC)
	for m := first; !m.After(p.Last); m = m.AddDate(0, 1, 0) {
		sum.Add(sum, earned(m.Year(), m.Month(), rows, shifts, absences))
	}
	out.Earnings = decimal.NewFromBigRat(sum, 2)
	out.Days = p.Days() - absenceDays(p, absences)
	if out.Days <= 0 {
		return out
	}
	amount := new(big.Rat).Mul(sum, big.NewRat(int64(out.VacationDays), int64(out.Days)))
	out.Amount = decimal.NewFromBigRat(amount, 2)
	return out
}

// FollowSuggestion is a paid vacation's amount after its dates change and the suggestion is
// recalculated: an amount never changed by hand — equal to the old suggestion — follows the new
// one; one changed by hand stays, shown as differing from the calculation. An amount set by hand
// to exactly the old suggestion cannot be told from one never changed, and follows too.
// See docs/operations/staff/absence.md#the-amount-of-paid-vacation.
func FollowSuggestion(oldCalculated, amount, newCalculated decimal.Decimal) decimal.Decimal {
	if amount.Equal(oldCalculated) {
		return newCalculated
	}
	return amount
}
