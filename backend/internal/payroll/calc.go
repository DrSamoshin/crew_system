// Package payroll calculates what an employee is owed for a month: a salary line for each row of a
// salaried role, a shifts line for each point, and each absence's share of the month. Nothing is
// stored; it is calculated from the rows when read.
//
// Money is shopspring/decimal, the money type of docs/architecture.md#backend. Arithmetic is exact:
// a division is done once, at the end of a line, and rounded half-up to cents there; the total is
// the sum of the rounded lines. See docs/operations/staff/pay.md.
package payroll

import (
	"sort"
	"time"

	"github.com/shopspring/decimal"
)

// Row is one employee_roles row with what the calculation needs: its period, pay and, for a
// salary, the weekdays of its schedule. Salary, HourlyRate and ShiftRate are nil when the row has
// none; EndsOn is nil while it runs on.
type Row struct {
	ID         string
	RoleID     string
	StartsOn   time.Time
	EndsOn     *time.Time
	Salary     *decimal.Decimal
	HourlyRate *decimal.Decimal
	ShiftRate  *decimal.Decimal
	// EveryPay is the shifts_every_pay feature, given only while its flag is on: a salary is
	// counted by calendar days with no schedule, a shift at a rate per shift adds the rate unless
	// missed, and a shift under a salary or no pay adds no line. See docs/operations/staff/pay.md.
	EveryPay bool
	// Points of a point role; empty for an org role.
	Points []string
	// Weekdays of the salary's schedule.
	Weekdays []time.Weekday
}

// Shift is one assignment of the employee: the shift's date and point, the role worked under and
// its time in seconds — actual or planned, zero when missed. Seconds keep a third of an hour exact.
type Shift struct {
	Date    time.Time
	PointID string
	RoleID  string
	Seconds int64
	Missed  bool
}

// Absence is one absence of the employee; Amount is nil for a sick leave still waiting for one,
// which counts as zero.
type Absence struct {
	ID       string
	StartsOn time.Time
	EndsOn   time.Time
	Amount   *decimal.Decimal
	// Kind is paid_vacation, unpaid_vacation or sick_leave; Calculated is a paid vacation's
	// suggestion, nil for the other kinds. Neither changes what the absence pays.
	Kind       string
	Calculated *decimal.Decimal
}

// SalaryLine is a row's salary for the month.
type SalaryLine struct {
	RowID, RoleID string
	// Days are the schedule days the row is valid on, less absence days; Of is the schedule days
	// of the whole month. With the shifts_every_pay feature both are calendar days.
	Days, Of int
	Amount   decimal.Decimal
	// ByShifts are, with the shifts_every_pay feature, the role's shifts at each point dated within
	// the row's period in the month, missed ones left out: what the salary is charged by. Empty
	// without the feature or with no such shift.
	ByShifts map[string]int
}

// ShiftsLine is the month's shifts at one point: Seconds of those by the hour, Shifts the number at
// a rate per shift not missed (with the shifts_every_pay feature), and what they pay together.
type ShiftsLine struct {
	PointID string
	Seconds int64
	Shifts  int
	Amount  decimal.Decimal
}

// Hours are the line's time in hours, to two decimals.
func (l ShiftsLine) Hours() decimal.Decimal {
	return decimal.NewFromInt(l.Seconds).DivRound(decimal.NewFromInt(3600), 2)
}

// AbsenceLine is an absence's share of the month.
type AbsenceLine struct {
	AbsenceID string
	// Days are the absence's days in the month, of Of days in all.
	Days, Of int
	Amount   decimal.Decimal
}

// Month is an employee's payroll for one month.
type Month struct {
	Salaries []SalaryLine
	Shifts   []ShiftsLine
	Absences []AbsenceLine
	Total    decimal.Decimal
	// Unpaid are shifts whose role has no row with an hourly rate on their date — with the
	// shifts_every_pay feature, no row at all. Writing a shift checks the row, so they are data out
	// of line with the rules; they are named, not dropped silently, and pay nothing until the row
	// is put right.
	Unpaid []Shift
}

// HalfUp rounds an exact amount to cents, half away from zero: 0.005 becomes 0.01.
// See docs/operations/staff/pay.md#rounding.
func HalfUp(x decimal.Decimal) decimal.Decimal { return x.Round(2) }

// divHalfUp is x / by, rounded half-up to cents from the exact quotient.
func divHalfUp(x decimal.Decimal, by int64) decimal.Decimal {
	return x.DivRound(decimal.NewFromInt(by), 2)
}

// Split divides an amount, never negative, by weights keeping every cent — the largest remainder:
// every share is rounded down, and the cents still missing go one by one to the shares with the
// largest remainder, a tie to the earlier share. Shares always add up to the amount rounded half-up.
func Split(amount decimal.Decimal, weights []int64) []decimal.Decimal {
	total := HalfUp(amount).Shift(2).IntPart()
	var sum int64
	for _, w := range weights {
		sum += w
	}
	cents := make([]int64, len(weights))
	out := make([]decimal.Decimal, len(weights))
	if sum == 0 {
		for i := range out {
			out[i] = decimal.Zero
		}
		return out
	}
	// The exact share is total × w / sum; its remainder over sum is compared as a whole number.
	type rest struct{ i, rem int64 }
	rests := make([]rest, len(weights))
	var given int64
	for i, w := range weights {
		cents[i] = total * w / sum
		given += cents[i]
		rests[i] = rest{int64(i), total * w % sum}
	}
	sort.SliceStable(rests, func(a, b int) bool { return rests[a].rem > rests[b].rem })
	for k := 0; given < total; k++ {
		cents[rests[k].i]++
		given++
	}
	for i, c := range cents {
		out[i] = decimal.New(c, -2)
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
// absence days on them) / schedule days of the whole month by that row's schedule. With the
// shifts_every_pay feature (r.EveryPay) calendar days take the place of schedule days.
// See docs/operations/staff/pay.md#part-of-a-month.
func salary(r Row, year int, month time.Month, absences []Absence) (SalaryLine, bool) {
	line := SalaryLine{RowID: r.ID, RoleID: r.RoleID}
	inside := 0
	for _, d := range days(year, month) {
		if !r.EveryPay && !scheduled(d, r.Weekdays) {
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
	line.Amount = divHalfUp(r.Salary.Mul(decimal.NewFromInt(int64(line.Days))), int64(line.Of))
	return line, true
}

// countSalaryShifts sets each salary line's ByShifts, with the shifts_every_pay feature: the shifts
// of the month under the line's row — of its role, dated within its period — at each point, missed
// ones left out. See docs/operations/staff/pay.md#where-a-salary-is-charged.
func countSalaryShifts(lines []SalaryLine, year int, month time.Month, rows []Row, shifts []Shift) {
	index := map[string]int{}
	for i, l := range lines {
		index[l.RowID] = i
	}
	for _, s := range shifts {
		d := date(s.Date)
		if d.Year() != year || d.Month() != month || s.Missed {
			continue
		}
		r := rowOn(rows, s.RoleID, d)
		if r == nil || !r.EveryPay || r.Salary == nil {
			continue
		}
		i, ok := index[r.ID]
		if !ok {
			continue
		}
		if lines[i].ByShifts == nil {
			lines[i].ByShifts = map[string]int{}
		}
		lines[i].ByShifts[s.PointID]++
	}
}

// rowOn is the employee's row of the role in force on the day; nil when there is none. Rows of one
// role never overlap.
func rowOn(rows []Row, roleID string, d time.Time) *Row {
	for i := range rows {
		if rows[i].RoleID == roleID && within(d, rows[i].StartsOn, rows[i].EndsOn) {
			return &rows[i]
		}
	}
	return nil
}

// perShift is what a shift pays at a rate per shift, with the shifts_every_pay feature: the rate
// unless missed; ok is false when the shift is not paid by the shift — by the hour, under a salary
// or no pay, or with no row, which the caller tells apart.
// See docs/operations/staff/pay.md#an-employees-payroll-for-a-month.
func perShift(rows []Row, s Shift, d time.Time) (rate *decimal.Decimal, counted, ok bool) {
	r := rowOn(rows, s.RoleID, d)
	if r == nil || !r.EveryPay || r.HourlyRate != nil {
		return nil, false, false
	}
	if r.ShiftRate == nil {
		// A salary or no pay: the shift adds no line.
		return nil, false, true
	}
	return r.ShiftRate, !s.Missed, true
}

// rateOn is the hourly rate of the employee's row of the role in force on the day.
func rateOn(rows []Row, roleID string, d time.Time) *decimal.Decimal {
	for _, r := range rows {
		if r.RoleID == roleID && r.HourlyRate != nil && within(d, r.StartsOn, r.EndsOn) {
			return r.HourlyRate
		}
	}
	return nil
}

// share is an absence's share of the month: its amount split by its days across the months it
// touches, the months' shares adding up to the amount, a tie to the earlier month. See
// docs/operations/staff/absence.md#which-month-carries-it and docs/operations/staff/pay.md#rounding.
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
	amount := decimal.Zero
	if a.Amount != nil {
		amount = *a.Amount
	}
	line.Amount = Split(amount, weights)[at]
	return line, true
}

// Calculate is the employee's payroll for the month from their rows, shifts and absences.
func Calculate(year int, month time.Month, rows []Row, shifts []Shift, absences []Absence) Month {
	out := Month{Total: decimal.Zero}
	for _, r := range rows {
		if r.Salary == nil {
			continue
		}
		if line, ok := salary(r, year, month, absences); ok {
			out.Salaries = append(out.Salaries, line)
			out.Total = out.Total.Add(line.Amount)
		}
	}
	countSalaryShifts(out.Salaries, year, month, rows, shifts)

	// Rate × seconds per point, exact; divided by 3600 once, when the line is rounded.
	byPoint := map[string]decimal.Decimal{}
	seconds := map[string]int64{}
	counts := map[string]int{}
	var points []string
	for _, s := range shifts {
		d := date(s.Date)
		if d.Year() != year || d.Month() != month {
			continue
		}
		if rate, counted, ok := perShift(rows, s, d); ok {
			if !counted {
				continue
			}
			if _, seen := byPoint[s.PointID]; !seen {
				byPoint[s.PointID] = decimal.Zero
				points = append(points, s.PointID)
			}
			// Kept in rate-seconds with the hourly shifts: an hour of the rate is the rate.
			byPoint[s.PointID] = byPoint[s.PointID].Add(rate.Mul(decimal.NewFromInt(3600)))
			counts[s.PointID]++
			continue
		}
		rate := rateOn(rows, s.RoleID, d)
		if rate == nil {
			out.Unpaid = append(out.Unpaid, s)
			continue
		}
		if _, ok := byPoint[s.PointID]; !ok {
			byPoint[s.PointID] = decimal.Zero
			points = append(points, s.PointID)
		}
		byPoint[s.PointID] = byPoint[s.PointID].Add(rate.Mul(decimal.NewFromInt(s.Seconds)))
		seconds[s.PointID] += s.Seconds
	}
	sort.Strings(points)
	for _, p := range points {
		line := ShiftsLine{PointID: p, Seconds: seconds[p], Shifts: counts[p], Amount: divHalfUp(byPoint[p], 3600)}
		out.Shifts = append(out.Shifts, line)
		out.Total = out.Total.Add(line.Amount)
	}

	for _, a := range absences {
		if line, ok := share(a, year, month); ok {
			out.Absences = append(out.Absences, line)
			out.Total = out.Total.Add(line.Amount)
		}
	}
	return out
}
