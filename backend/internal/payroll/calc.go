// Package payroll calculates what an employee is owed for a month: a salary line for each row of a
// salaried role, a shifts line for each point, and each absence's share of the month. Nothing is
// stored; it is calculated from the rows when read.
//
// Arithmetic is exact (math/big.Rat) and each line is rounded half-up to cents only at the end;
// the total is the sum of the rounded lines. See docs/operations/staff/pay.md.
package payroll

import (
	"fmt"
	"math/big"
	"sort"
	"time"
)

// Row is one employee_roles row with what the calculation needs: its period, pay and, for a
// salary, the weekdays of its schedule. Salary and HourlyRate are nil when the row has none; EndsOn
// is nil while it runs on.
type Row struct {
	ID         string
	RoleID     string
	StartsOn   time.Time
	EndsOn     *time.Time
	Salary     *big.Rat
	HourlyRate *big.Rat
	// Points of a point role; empty for an org role.
	Points []string
	// Weekdays of the salary's schedule.
	Weekdays []time.Weekday
}

// Shift is one assignment of the employee: the shift's date and point, the role worked under and
// its hours — actual or planned, zero when missed.
type Shift struct {
	Date    time.Time
	PointID string
	RoleID  string
	Hours   *big.Rat
}

// Absence is one absence of the employee; Amount is nil for a sick leave still waiting for one,
// which counts as zero.
type Absence struct {
	ID       string
	StartsOn time.Time
	EndsOn   time.Time
	Amount   *big.Rat
}

// Cents is an amount rounded to cents.
type Cents int64

// String writes cents as an amount with two decimals.
func (c Cents) String() string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	return fmt.Sprintf("%s%d.%02d", sign, int64(c)/100, int64(c)%100)
}

// SalaryLine is a row's salary for the month.
type SalaryLine struct {
	RowID, RoleID string
	// Days are the schedule days the row is valid on, less absence days; Of is the schedule days
	// of the whole month.
	Days, Of int
	Amount   Cents
}

// ShiftsLine is the month's shifts at one point.
type ShiftsLine struct {
	PointID string
	Hours   *big.Rat
	Amount  Cents
}

// AbsenceLine is an absence's share of the month.
type AbsenceLine struct {
	AbsenceID string
	// Days are the absence's days in the month, of Of days in all.
	Days, Of int
	Amount   Cents
}

// Month is an employee's payroll for one month.
type Month struct {
	Salaries []SalaryLine
	Shifts   []ShiftsLine
	Absences []AbsenceLine
	Total    Cents
	// Unpaid are shifts whose role has no row with an hourly rate on their date. Writing a shift
	// checks the rate, so they are data out of line with the rules; they are named, not dropped
	// silently, and pay nothing until the row is put right.
	Unpaid []Shift
}

// HalfUp rounds an exact amount to cents, half away from zero: 0.005 becomes 0.01.
// See docs/operations/staff/pay.md#rounding.
func HalfUp(x *big.Rat) Cents {
	scaled := new(big.Rat).Mul(x, big.NewRat(100, 1))
	neg := scaled.Sign() < 0
	if neg {
		scaled.Neg(scaled)
	}
	scaled.Add(scaled, big.NewRat(1, 2))
	q := new(big.Int).Quo(scaled.Num(), scaled.Denom())
	if neg {
		q.Neg(q)
	}
	return Cents(q.Int64())
}

// Split divides an amount, never negative, by weights keeping every cent — the largest remainder: every share is
// rounded down, and the cents still missing go one by one to the shares with the largest
// remainder, a tie to the earlier share. Shares always add up to the amount rounded half-up.
func Split(amount *big.Rat, weights []int64) []Cents {
	total := HalfUp(amount)
	var sum int64
	for _, w := range weights {
		sum += w
	}
	out := make([]Cents, len(weights))
	if sum == 0 {
		return out
	}
	type rest struct {
		i   int
		rem *big.Rat
	}
	rests := make([]rest, len(weights))
	var given Cents
	for i, w := range weights {
		exact := new(big.Rat).SetFrac64(int64(total)*w, sum)
		floor := new(big.Int).Quo(exact.Num(), exact.Denom())
		out[i] = Cents(floor.Int64())
		given += out[i]
		rests[i] = rest{i, new(big.Rat).Sub(exact, new(big.Rat).SetInt(floor))}
	}
	sort.SliceStable(rests, func(a, b int) bool { return rests[a].rem.Cmp(rests[b].rem) > 0 })
	for k := 0; given < total; k++ {
		out[rests[k].i]++
		given++
	}
	return out
}

func date(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// days are the days of the month.
func days(year int, month time.Month) []time.Time {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	var out []time.Time
	for d := first; d.Month() == month; d = d.AddDate(0, 0, 1) {
		out = append(out, d)
	}
	return out
}

func within(d, from time.Time, to *time.Time) bool {
	return !d.Before(date(from)) && (to == nil || !d.After(date(*to)))
}

func absent(d time.Time, absences []Absence) bool {
	for _, a := range absences {
		end := a.EndsOn
		if within(d, a.StartsOn, &end) {
			return true
		}
	}
	return false
}

func scheduled(d time.Time, weekdays []time.Weekday) bool {
	for _, w := range weekdays {
		if d.Weekday() == w {
			return true
		}
	}
	return false
}

// salary is a row's salary for the month: salary × (schedule days inside the row's period −
// absence days on them) / schedule days of the whole month by that row's schedule.
// See docs/operations/staff/pay.md#part-of-a-month.
func salary(r Row, year int, month time.Month, absences []Absence) (SalaryLine, bool) {
	line := SalaryLine{RowID: r.ID, RoleID: r.RoleID}
	inside := 0
	for _, d := range days(year, month) {
		if !scheduled(d, r.Weekdays) {
			continue
		}
		line.Of++
		if within(d, r.StartsOn, r.EndsOn) {
			inside++
			if !absent(d, absences) {
				line.Days++
			}
		}
	}
	// A row valid on none of its schedule days this month — or with no schedule, which writing a
	// salary refuses — has no line.
	if inside == 0 || line.Of == 0 {
		return line, false
	}
	exact := new(big.Rat).Mul(r.Salary, big.NewRat(int64(line.Days), int64(line.Of)))
	line.Amount = HalfUp(exact)
	return line, true
}

// rateOn is the hourly rate of the employee's row of the role in force on the day.
func rateOn(rows []Row, roleID string, d time.Time) *big.Rat {
	for _, r := range rows {
		if r.RoleID == roleID && r.HourlyRate != nil && within(d, r.StartsOn, r.EndsOn) {
			return r.HourlyRate
		}
	}
	return nil
}

// share is an absence's share of the month: its amount split by its days across the months it
// touches, the months' shares adding up to the amount. See
// docs/operations/staff/absence.md#which-month-carries-it.
func share(a Absence, year int, month time.Month) (AbsenceLine, bool) {
	line := AbsenceLine{AbsenceID: a.ID}
	var weights []int64
	at := -1
	from, to := date(a.StartsOn), date(a.EndsOn)
	for d := from; !d.After(to); {
		first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
		last := first.AddDate(0, 1, -1)
		if last.After(to) {
			last = to
		}
		n := int64(last.Sub(d).Hours()/24) + 1
		if d.Year() == year && d.Month() == month {
			at = len(weights)
			line.Days = int(n)
		}
		weights = append(weights, n)
		line.Of += int(n)
		d = last.AddDate(0, 0, 1)
	}
	if at < 0 {
		return line, false
	}
	amount := a.Amount
	if amount == nil {
		amount = new(big.Rat)
	}
	line.Amount = Split(amount, weights)[at]
	return line, true
}

// Calculate is the employee's payroll for the month from their rows, shifts and absences.
func Calculate(year int, month time.Month, rows []Row, shifts []Shift, absences []Absence) Month {
	var out Month
	for _, r := range rows {
		if r.Salary == nil {
			continue
		}
		if line, ok := salary(r, year, month, absences); ok {
			out.Salaries = append(out.Salaries, line)
			out.Total += line.Amount
		}
	}

	byPoint := map[string]*big.Rat{}
	hours := map[string]*big.Rat{}
	var points []string
	for _, s := range shifts {
		d := date(s.Date)
		if d.Year() != year || d.Month() != month {
			continue
		}
		rate := rateOn(rows, s.RoleID, d)
		if rate == nil {
			out.Unpaid = append(out.Unpaid, s)
			continue
		}
		if byPoint[s.PointID] == nil {
			byPoint[s.PointID], hours[s.PointID] = new(big.Rat), new(big.Rat)
			points = append(points, s.PointID)
		}
		byPoint[s.PointID].Add(byPoint[s.PointID], new(big.Rat).Mul(rate, s.Hours))
		hours[s.PointID].Add(hours[s.PointID], s.Hours)
	}
	sort.Strings(points)
	for _, p := range points {
		line := ShiftsLine{PointID: p, Hours: hours[p], Amount: HalfUp(byPoint[p])}
		out.Shifts = append(out.Shifts, line)
		out.Total += line.Amount
	}

	for _, a := range absences {
		if line, ok := share(a, year, month); ok {
			out.Absences = append(out.Absences, line)
			out.Total += line.Amount
		}
	}
	return out
}
