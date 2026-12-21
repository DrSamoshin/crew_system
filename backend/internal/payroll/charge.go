package payroll

import (
	"sort"
	"time"

	"github.com/shopspring/decimal"
)

// Shared is where an amount that reaches no point goes: a shared cost of the organisation,
// distributed onto points by working days. See docs/operations/staff/pay.md.
const Shared = ""

// Charge is an amount carried by a point, or by Shared.
type Charge struct {
	PointID string
	Amount  decimal.Decimal
	// Shifts are, for a salary divided by its shifts, the role's shifts at the point the share
	// follows; zero otherwise.
	Shifts int
}

// order puts point ids in the order of the points' creation, first created first, which is how a
// tie of the largest remainder is broken (docs/operations/staff/pay.md#rounding). byCreation lists
// the organisation's points first created first; an id it does not list comes after, by id.
func order(ids []string, byCreation []string) []string {
	rank := make(map[string]int, len(byCreation))
	for i, p := range byCreation {
		rank[p] = i
	}
	out := append([]string(nil), ids...)
	sort.SliceStable(out, func(a, b int) bool {
		ra, oka := rank[out[a]]
		rb, okb := rank[out[b]]
		switch {
		case oka && okb:
			return ra < rb
		case oka != okb:
			return oka
		default:
			return out[a] < out[b]
		}
	})
	return out
}

func unique(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range ids {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func cents(x decimal.Decimal) int64 { return HalfUp(x).Shift(2).IntPart() }

// ChargeSalary charges a row's salary line equally to the points the role is held at; an
// organisation role, which has no points, makes it a shared cost. A line with shifts (ByShifts) is
// divided between their points in proportion to their number instead, keeping every cent; with none
// it is charged as above.
// See docs/operations/staff/pay.md#where-a-salary-is-charged.
func ChargeSalary(line SalaryLine, row Row, byCreation []string) []Charge {
	if len(line.ByShifts) > 0 {
		var ids []string
		for p := range line.ByShifts {
			ids = append(ids, p)
		}
		points := order(ids, byCreation)
		weights := make([]int64, len(points))
		for i, p := range points {
			weights[i] = int64(line.ByShifts[p])
		}
		shares := Split(line.Amount, weights)
		out := make([]Charge, len(points))
		for i, p := range points {
			out[i] = Charge{PointID: p, Amount: shares[i], Shifts: line.ByShifts[p]}
		}
		return out
	}
	points := order(unique(row.Points), byCreation)
	if len(points) == 0 {
		return []Charge{{PointID: Shared, Amount: line.Amount}}
	}
	weights := make([]int64, len(points))
	for i := range weights {
		weights[i] = 1
	}
	shares := Split(line.Amount, weights)
	out := make([]Charge, len(points))
	for i, p := range points {
		out[i] = Charge{PointID: p, Amount: shares[i]}
	}
	return out
}

// ChargeShifts charges the month's shifts at a point to that point.
func ChargeShifts(line ShiftsLine) Charge {
	return Charge{PointID: line.PointID, Amount: line.Amount}
}

// Earned is what the employee earned at each point over the given months — shifts at a point plus
// the salary shares charged to it — with salaries of organisation roles under Shared. Absence
// amounts are not earnings. rows are the employee's rows covering those months.
// See docs/operations/staff/absence.md#which-point-carries-it.
func Earned(months []Month, rows []Row, byCreation []string) map[string]decimal.Decimal {
	byID := make(map[string]Row, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	out := map[string]decimal.Decimal{}
	add := func(c Charge) {
		out[c.PointID] = out[c.PointID].Add(c.Amount)
	}
	for _, m := range months {
		for _, l := range m.Salaries {
			for _, c := range ChargeSalary(l, byID[l.RowID], byCreation) {
				add(c)
			}
		}
		for _, l := range m.Shifts {
			add(ChargeShifts(l))
		}
	}
	return out
}

// PointsOn are the points of the employee's point roles valid on the day; organisation roles
// reach no point of their own.
func PointsOn(rows []Row, day time.Time) []string {
	var out []string
	d := date(day)
	for _, r := range rows {
		if within(d, r.StartsOn, r.EndsOn) {
			out = append(out, r.Points...)
		}
	}
	return unique(out)
}

// ChargeAbsence charges an absence's share of the month to points in proportion to what the
// employee earned at each over the averaging period (earned, from Earned); what was earned under
// Shared makes the same part a shared cost. With no earnings, the amount goes equally to
// firstDayPoints — the points of their roles valid on the absence's first day (PointsOn) — or to
// Shared when there are none. See docs/operations/staff/absence.md#which-point-carries-it.
func ChargeAbsence(line AbsenceLine, earned map[string]decimal.Decimal, firstDayPoints []string,
	byCreation []string) []Charge {
	var keys []string
	var weights []int64
	var points []string
	for p, x := range earned {
		if p != Shared && cents(x) > 0 {
			points = append(points, p)
		}
	}
	for _, p := range order(points, byCreation) {
		keys = append(keys, p)
		weights = append(weights, cents(earned[p]))
	}
	// Shared comes after every point: a tie goes to a point.
	if x := earned[Shared]; cents(x) > 0 {
		keys = append(keys, Shared)
		weights = append(weights, cents(x))
	}
	if len(keys) == 0 {
		keys = order(unique(firstDayPoints), byCreation)
		for range keys {
			weights = append(weights, 1)
		}
	}
	if len(keys) == 0 {
		return []Charge{{PointID: Shared, Amount: line.Amount}}
	}
	shares := Split(line.Amount, weights)
	out := make([]Charge, len(keys))
	for i, k := range keys {
		out[i] = Charge{PointID: k, Amount: shares[i]}
	}
	return out
}

// ChargeMonth charges every line of an employee's month: salaries to the role's points or Shared,
// shifts to their point, each absence by ChargeAbsence with its own earnings and first-day points.
// The charges add up to the month's total.
func ChargeMonth(m Month, rows []Row, absences map[string]AbsenceWeights,
	byCreation []string) []Charge {
	byID := make(map[string]Row, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	var out []Charge
	for _, l := range m.Salaries {
		out = append(out, ChargeSalary(l, byID[l.RowID], byCreation)...)
	}
	for _, l := range m.Shifts {
		out = append(out, ChargeShifts(l))
	}
	for _, l := range m.Absences {
		w := absences[l.AbsenceID]
		out = append(out, ChargeAbsence(l, w.Earned, w.FirstDayPoints, byCreation)...)
	}
	return out
}

// AbsenceWeights are what an absence is charged by: the earnings at each point over its averaging
// period, and the points of the roles valid on its first day.
type AbsenceWeights struct {
	Earned         map[string]decimal.Decimal
	FirstDayPoints []string
}

// Totals sums charges by point, Shared included.
func Totals(charges []Charge) map[string]decimal.Decimal {
	out := map[string]decimal.Decimal{}
	for _, c := range charges {
		out[c.PointID] = out[c.PointID].Add(c.Amount)
	}
	return out
}

// Hours is one point_hours row: the weekdays its hours cover, in force from StartsOn until the next
// row starts.
type Hours struct {
	StartsOn time.Time
	Open     []time.Weekday
}

// WorkingPoint is what a point's working days come from: its working period — ClosesOn is the
// first day it no longer works, nil while it works — and its hours with their history.
type WorkingPoint struct {
	ID       string
	OpensOn  time.Time
	ClosesOn *time.Time
	Hours    []Hours
}

// open says whether the day falls on one of the weekdays.
func open(d time.Time, weekdays []time.Weekday) bool {
	for _, w := range weekdays {
		if d.Weekday() == w {
			return true
		}
	}
	return false
}

// WorkingDays are the days of the month inside the point's working period that its hours in force
// cover. See docs/operations/economics/profit.md#shared-costs-are-distributed-by-working-days.
func WorkingDays(p WorkingPoint, year int, month time.Month) int {
	hours := append([]Hours(nil), p.Hours...)
	sort.Slice(hours, func(a, b int) bool { return hours[a].StartsOn.Before(hours[b].StartsOn) })
	n := 0
	for _, d := range days(year, month) {
		if d.Before(date(p.OpensOn)) || (p.ClosesOn != nil && !d.Before(date(*p.ClosesOn))) {
			continue
		}
		var weekdays []time.Weekday
		for _, h := range hours {
			if date(h.StartsOn).After(d) {
				break
			}
			weekdays = h.Open
		}
		if open(d, weekdays) {
			n++
		}
	}
	return n
}

// Distribute divides a shared cost of the month onto points in proportion to their working days,
// keeping every cent, a tie to the point created first. points are listed first created first.
// With no working day at any point nothing can carry it, and it stays a single Shared charge.
func Distribute(amount decimal.Decimal, points []WorkingPoint, year int, month time.Month) []Charge {
	weights := make([]int64, len(points))
	var sum int64
	for i, p := range points {
		weights[i] = int64(WorkingDays(p, year, month))
		sum += weights[i]
	}
	if sum == 0 {
		return []Charge{{PointID: Shared, Amount: HalfUp(amount)}}
	}
	shares := Split(amount, weights)
	out := make([]Charge, len(points))
	for i, p := range points {
		out[i] = Charge{PointID: p.ID, Amount: shares[i]}
	}
	return out
}
