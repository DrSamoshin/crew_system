package payroll

import (
	"sort"
	"time"

	"github.com/shopspring/decimal"
)

// Shared is where an amount that reaches no point goes: a shared cost of the organisation,
// distributed onto points by working days, with the month_economics feature by opening hours. See
// docs/operations/staff/pay.md.
const Shared = ""

// Charge is an amount carried by a point, or by Shared.
type Charge struct {
	PointID string
	Amount  decimal.Decimal
	// Shifts are, for a salary divided by its shifts, the role's shifts at the point the share
	// follows; zero otherwise.
	Shifts int
	// OpeningMinutes are, for a line divided by the opening hours of its points, the minutes the point
	// was open in the month, that the share follows; zero otherwise.
	OpeningMinutes int64
}

// Opening is how many minutes each point was open in a month, by the point's id (OpeningOf). A nil one,
// without the month_economics feature, divides equally.
type Opening map[string]int64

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

// chargeHeld divides an amount that follows no work between the points a role is held at, keeping every
// cent: in proportion to their opening hours in the month, a point with none carrying nothing; equally
// when none of them has any, or with a nil opening. With no points it is a shared cost.
// See docs/operations/economics/point-economics.md#common-costs-go-by-working-hours.
func chargeHeld(amount decimal.Decimal, held []string, byCreation []string, opening Opening) []Charge {
	points := order(unique(held), byCreation)
	if len(points) == 0 {
		return []Charge{{PointID: Shared, Amount: amount}}
	}
	var working []string
	for _, p := range points {
		if opening[p] > 0 {
			working = append(working, p)
		}
	}
	byHours := len(working) > 0
	if byHours {
		points = working
	}
	weights := make([]int64, len(points))
	for i, p := range points {
		weights[i] = 1
		if byHours {
			weights[i] = opening[p]
		}
	}
	shares := Split(amount, weights)
	out := make([]Charge, len(points))
	for i, p := range points {
		out[i] = Charge{PointID: p, Amount: shares[i], OpeningMinutes: opening[p]}
	}
	return out
}

// ChargeSalary charges a row's salary line to the points of its shifts (ByShifts) in proportion to
// their number, keeping every cent. With no shift it is divided between the points the role is held at
// by their opening hours in the month, equally with a nil opening; an organisation role, which has no
// points, makes it a shared cost. See docs/operations/staff/pay.md#where-a-salary-is-charged and
// docs/operations/economics/point-economics.md#common-costs-go-by-working-hours.
func ChargeSalary(line SalaryLine, row Row, byCreation []string, opening Opening) []Charge {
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
	return chargeHeld(line.Amount, row.Points, byCreation, opening)
}

// ChargeShifts charges the month's shifts at a point to that point.
func ChargeShifts(line ShiftsLine) Charge {
	return Charge{PointID: line.PointID, Amount: line.Amount}
}

// Earned is what the employee earned at each point over the given months — shifts at a point plus
// the salary shares charged to it — with salaries of organisation roles under Shared. Absence
// amounts are not earnings. rows are the employee's rows covering those months; openings, parallel to
// months, are the points' opening hours in each, nil to divide a salary with no shift equally.
// See docs/operations/staff/absence.md#which-point-carries-it.
func Earned(months []Month, rows []Row, byCreation []string, openings []Opening) map[string]decimal.Decimal {
	byID := make(map[string]Row, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	out := map[string]decimal.Decimal{}
	add := func(c Charge) {
		out[c.PointID] = out[c.PointID].Add(c.Amount)
	}
	for i, m := range months {
		var opening Opening
		if i < len(openings) {
			opening = openings[i]
		}
		for _, l := range m.Salaries {
			for _, c := range ChargeSalary(l, byID[l.RowID], byCreation, opening) {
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
// Shared makes the same part a shared cost. With no earnings, the amount goes to firstDayPoints — the
// points of their roles valid on the absence's first day (PointsOn) — by their opening hours in the
// month, equally with a nil opening, or to Shared when there are none. See
// docs/operations/staff/absence.md#which-point-carries-it and
// docs/operations/economics/point-economics.md#common-costs-go-by-working-hours.
func ChargeAbsence(line AbsenceLine, earned map[string]decimal.Decimal, firstDayPoints []string,
	byCreation []string, opening Opening) []Charge {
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
		return chargeHeld(line.Amount, firstDayPoints, byCreation, opening)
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
// The charges add up to the month's total. opening is the points' opening hours in the month, nil to
// divide equally what follows no work.
func ChargeMonth(m Month, rows []Row, absences map[string]AbsenceWeights,
	byCreation []string, opening Opening) []Charge {
	byID := make(map[string]Row, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	var out []Charge
	for _, l := range m.Salaries {
		out = append(out, ChargeSalary(l, byID[l.RowID], byCreation, opening)...)
	}
	for _, l := range m.Shifts {
		out = append(out, ChargeShifts(l))
	}
	for _, l := range m.Absences {
		w := absences[l.AbsenceID]
		out = append(out, ChargeAbsence(l, w.Earned, w.FirstDayPoints, byCreation, opening)...)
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
// row starts. Minutes are how long the point is open on each of them, by weekday; a day open past
// midnight counts whole on the day it opens.
type Hours struct {
	StartsOn time.Time
	Open     []time.Weekday
	Minutes  [7]int64
}

// WorkingPoint is what a point's working days and opening hours come from: its working period — ClosesOn is the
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

// eachWorkingDay calls visit with every day of the month inside the point's working period that its
// hours in force cover, and with those hours.
func eachWorkingDay(p WorkingPoint, year int, month time.Month, visit func(d time.Time, in Hours)) {
	hours := append([]Hours(nil), p.Hours...)
	sort.Slice(hours, func(a, b int) bool { return hours[a].StartsOn.Before(hours[b].StartsOn) })
	for _, d := range days(year, month) {
		if d.Before(date(p.OpensOn)) || (p.ClosesOn != nil && !d.Before(date(*p.ClosesOn))) {
			continue
		}
		var in Hours
		for _, h := range hours {
			if date(h.StartsOn).After(d) {
				break
			}
			in = h
		}
		if open(d, in.Open) {
			visit(d, in)
		}
	}
}

// WorkingDays are the days of the month inside the point's working period that its hours in force
// cover. See docs/operations/economics/profit.md#shared-costs-are-distributed-by-working-days.
func WorkingDays(p WorkingPoint, year int, month time.Month) int {
	n := 0
	eachWorkingDay(p, year, month, func(time.Time, Hours) { n++ })
	return n
}

// OpeningMinutes are the minutes the point was open in the month: on each of its working days by the
// hours in force that day.
// See docs/operations/economics/point-economics.md#common-costs-go-by-working-hours.
func OpeningMinutes(p WorkingPoint, year int, month time.Month) int64 {
	var n int64
	eachWorkingDay(p, year, month, func(d time.Time, in Hours) { n += in.Minutes[d.Weekday()] })
	return n
}

// OpeningOf are the opening minutes of every point in the month.
func OpeningOf(points []WorkingPoint, year int, month time.Month) Opening {
	out := make(Opening, len(points))
	for _, p := range points {
		out[p.ID] = OpeningMinutes(p, year, month)
	}
	return out
}

// OpeningHours are minutes in hours, to two decimals.
func OpeningHours(minutes int64) decimal.Decimal {
	return decimal.NewFromInt(minutes).DivRound(decimal.NewFromInt(60), 2)
}

// openMinutes is how long a day open from and to these times, HH:MM, lasts; a close earlier than the
// open runs past midnight.
func openMinutes(from, to string) (int64, error) {
	a, err := time.Parse("15:04", from)
	if err != nil {
		return 0, err
	}
	b, err := time.Parse("15:04", to)
	if err != nil {
		return 0, err
	}
	n := int64(b.Sub(a) / time.Minute)
	if n < 0 {
		n += 24 * 60
	}
	return n, nil
}

// Distribute divides a shared cost of the month onto points in proportion to their working days, or
// with byHours (the month_economics feature) to their opening hours, keeping every cent, a tie to the
// point created first. points are listed first created first. With no point open in the month nothing
// can carry it, and it stays a single Shared charge.
func Distribute(amount decimal.Decimal, points []WorkingPoint, year int, month time.Month,
	byHours bool) []Charge {
	weights := make([]int64, len(points))
	var sum int64
	for i, p := range points {
		if byHours {
			weights[i] = OpeningMinutes(p, year, month)
		} else {
			weights[i] = int64(WorkingDays(p, year, month))
		}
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
