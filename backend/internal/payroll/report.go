package payroll

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/paytaxes"
)

// ErrMonth is returned for a month that is not YYYY-MM.
var ErrMonth = errors.New("payroll: the month is YYYY-MM")

// ParseMonth reads a month written YYYY-MM.
func ParseMonth(s string) (int, time.Month, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return 0, 0, ErrMonth
	}
	return t.Year(), t.Month(), nil
}

// Charged is a charge of one line of an employee's month.
type Charged struct {
	// Part is the line's part: salary, shifts or absence.
	Part Part
	Charge
}

// Part is a part of an employee's payroll.
type Part int

// The three parts of an employee's payroll. See docs/operations/staff/pay.md.
const (
	PartSalary Part = iota
	PartShifts
	PartAbsence
)

// ShiftsPart is the time worked at one point under one role at one rate: the formula of a shifts
// line, hours × rate. A part PerShift is the shifts at a rate per shift not missed instead,
// shifts × rate, with no seconds.
type ShiftsPart struct {
	PointID, RoleID string
	Rate            decimal.Decimal
	Seconds         int64
	Shifts          int
	PerShift        bool
}

// Hours are the part's time in hours, to two decimals.
func (p ShiftsPart) Hours() decimal.Decimal {
	return decimal.NewFromInt(p.Seconds).DivRound(decimal.NewFromInt(3600), 2)
}

// Calculation is an employee's month with the point each line is charged to.
type Calculation struct {
	EmployeeID string
	Name       string
	Month      Month
	Rows       []Row
	// Absences are the employee's absences touching the month.
	Absences []Absence
	// SalaryCharges, ShiftsCharges and AbsenceCharges hold each line's charges, in the order of
	// the month's lines.
	SalaryCharges  [][]Charge
	ShiftsCharges  []Charge
	AbsenceCharges [][]Charge
	// Parts are the shifts lines' formulas, by point, role and rate.
	Parts []ShiftsPart
	// Reader is set when the calculation is only a point-level reader's part (PartAt).
	Reader *ReaderPart
	// Taxes are set while pay_taxes is on and a list is in force in the month (WithTaxes).
	Taxes *Taxes
}

// Charges are every charge of the calculation with its part.
func (c Calculation) Charges() []Charged {
	var out []Charged
	for _, cs := range c.SalaryCharges {
		for _, x := range cs {
			out = append(out, Charged{PartSalary, x})
		}
	}
	for _, x := range c.ShiftsCharges {
		out = append(out, Charged{PartShifts, x})
	}
	for _, cs := range c.AbsenceCharges {
		for _, x := range cs {
			out = append(out, Charged{PartAbsence, x})
		}
	}
	return out
}

// AbsenceOf finds an absence of the calculation.
func (c Calculation) AbsenceOf(id string) (Absence, bool) {
	for _, a := range c.Absences {
		if a.ID == id {
			return a, true
		}
	}
	return Absence{}, false
}

func span(year int, month time.Month) Period {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	return Period{First: first, Last: first.AddDate(0, 1, -1)}
}

// weights are what an absence is charged by: the employee's earnings at each point over the
// absence's averaging period — a partial period too, before a full month has passed — and the
// points of their roles valid on its first day, for when there are no earnings. all are the
// employee's records covering both. See docs/operations/staff/absence.md#which-point-carries-it.
func weights(all records, a Absence, firstRoleDay time.Time, points []WorkingPoint) AbsenceWeights {
	var w AbsenceWeights
	w.FirstDayPoints = PointsOn(all.touching(Period{First: a.StartsOn, Last: a.StartsOn}).rows, a.StartsOn)
	p, _ := AveragingPeriod(a.StartsOn, firstRoleDay)
	if p.First.After(p.Last) {
		return w
	}
	e := all.touching(p)
	var months []Month
	var openings []Opening
	for m := time.Date(p.First.Year(), p.First.Month(), 1, 0, 0, 0, 0, time.UTC); !m.After(p.Last); m = m.AddDate(0, 1, 0) {
		months = append(months, Calculate(m.Year(), m.Month(), e.rows, e.shifts, e.absences))
		openings = append(openings, OpeningOf(points, m.Year(), m.Month()))
	}
	w.Earned = Earned(months, e.rows, ids(points), openings)
	return w
}

// averaged reads what the absences of the month are charged by, for every employee with one
// together: the day each first held a role, and their records from the earliest averaging period to
// the last absence's first day. inMonth are the employees' records of the month.
func averaged(ctx context.Context, q *db.Queries, orgID pgtype.UUID,
	inMonth map[pgtype.UUID]records) (map[pgtype.UUID]time.Time, map[pgtype.UUID]records, error) {
	var away []pgtype.UUID
	for e, r := range inMonth {
		if len(r.absences) > 0 {
			away = append(away, e)
		}
	}
	if len(away) == 0 {
		return nil, nil, nil
	}
	days, err := q.PayrollFirstRoleDays(ctx, away)
	if err != nil {
		return nil, nil, fmt.Errorf("payroll: read the first days with a role: %w", err)
	}
	firstRoleDays := make(map[pgtype.UUID]time.Time, len(days))
	for _, d := range days {
		firstRoleDays[d.EmployeeID] = d.StartsOn.Time
	}
	var all Period
	for _, e := range away {
		for _, a := range inMonth[e].absences {
			first, last := date(a.StartsOn), date(a.StartsOn)
			if p, _ := AveragingPeriod(a.StartsOn, firstRoleDays[e]); p.First.Before(first) {
				first = p.First
			}
			if all.First.IsZero() || first.Before(all.First) {
				all.First = first
			}
			if last.After(all.Last) {
				all.Last = last
			}
		}
	}
	r, err := read(ctx, q, orgID, away, all)
	return firstRoleDays, r, err
}

// calculate are the employees' months charged to points, in the employees' order; points are the
// organisation's, first created first. The number of queries does not depend on the number of
// employees.
func calculate(ctx context.Context, q *db.Queries, orgID pgtype.UUID, employees []db.PayrollEmployeesRow,
	year int, month time.Month, points []WorkingPoint) ([]Calculation, error) {
	all := make([]pgtype.UUID, len(employees))
	for i, e := range employees {
		all[i] = e.ID
	}
	inMonth, err := read(ctx, q, orgID, all, span(year, month))
	if err != nil {
		return nil, err
	}
	firstRoleDays, before, err := averaged(ctx, q, orgID, inMonth)
	if err != nil {
		return nil, err
	}
	byCreation := ids(points)
	opening := OpeningOf(points, year, month)

	out := make([]Calculation, 0, len(employees))
	for _, employee := range employees {
		e := inMonth[employee.ID]
		c := Calculation{EmployeeID: id(employee.ID), Name: employee.DisplayName, Rows: e.rows, Absences: e.absences,
			Month: Calculate(year, month, e.rows, e.shifts, e.absences),
			Parts: shiftsParts(year, month, e.rows, e.shifts)}
		byID := make(map[string]Row, len(e.rows))
		for _, r := range e.rows {
			byID[r.ID] = r
		}
		for _, l := range c.Month.Salaries {
			c.SalaryCharges = append(c.SalaryCharges, ChargeSalary(l, byID[l.RowID], byCreation, opening))
		}
		for _, l := range c.Month.Shifts {
			c.ShiftsCharges = append(c.ShiftsCharges, ChargeShifts(l))
		}
		for _, l := range c.Month.Absences {
			a, _ := c.AbsenceOf(l.AbsenceID)
			w := weights(before[employee.ID], a, firstRoleDays[employee.ID], points)
			c.AbsenceCharges = append(c.AbsenceCharges, ChargeAbsence(l, w.Earned, w.FirstDayPoints, byCreation,
				opening))
		}
		out = append(out, c)
	}
	return out, nil
}

// shiftsParts are the shifts lines' formulas of the month: time by point, role and rate, and
// shifts at a rate per shift not missed, counted by point, role and rate. Sorted by point, role, by the hour before by the shift, and rate.
func shiftsParts(year int, month time.Month, rows []Row, shifts []Shift) []ShiftsPart {
	var out []ShiftsPart
	type key struct {
		point, role, rate string
		perShift          bool
	}
	seconds := map[key]int64{}
	counts := map[key]int{}
	rates := map[key]decimal.Decimal{}
	var keys []key
	for _, s := range shifts {
		d := date(s.Date)
		if d.Year() != year || d.Month() != month {
			continue
		}
		if rate, counted, ok := perShift(rows, s, d); ok {
			if counted {
				k := key{s.PointID, s.RoleID, rate.String(), true}
				if _, seen := counts[k]; !seen {
					keys = append(keys, k)
					rates[k] = *rate
				}
				counts[k]++
			}
			continue
		}
		rate := rateOn(rows, s.RoleID, d)
		if rate == nil {
			continue
		}
		k := key{point: s.PointID, role: s.RoleID, rate: rate.String()}
		if _, ok := seconds[k]; !ok {
			keys = append(keys, k)
			rates[k] = *rate
		}
		seconds[k] += s.Seconds
	}
	sort.Slice(keys, func(a, b int) bool {
		if keys[a].point != keys[b].point {
			return keys[a].point < keys[b].point
		}
		if keys[a].role != keys[b].role {
			return keys[a].role < keys[b].role
		}
		if keys[a].perShift != keys[b].perShift {
			return !keys[a].perShift
		}
		return rates[keys[a]].LessThan(rates[keys[b]])
	})
	for _, k := range keys {
		out = append(out, ShiftsPart{PointID: k.point, RoleID: k.role, Rate: rates[k], Seconds: seconds[k],
			Shifts: counts[k], PerShift: k.perShift})
	}
	return out
}

// Names are the names of the organisation's points and roles, for showing the lines.
type Names struct {
	Points map[string]string
	Roles  map[string]string
}

// orgPoints are the organisation's points first created first, with their working periods and
// hours, and the names of points and roles.
func orgPoints(ctx context.Context, q *db.Queries, orgID pgtype.UUID) ([]WorkingPoint, Names, error) {
	names := Names{Points: map[string]string{}, Roles: map[string]string{}}
	rows, err := q.PayrollPoints(ctx, orgID)
	if err != nil {
		return nil, names, fmt.Errorf("payroll: read the points: %w", err)
	}
	ids := make([]pgtype.UUID, 0, len(rows))
	points := make([]WorkingPoint, 0, len(rows))
	index := map[string]int{}
	for _, r := range rows {
		p := WorkingPoint{ID: id(r.ID), OpensOn: r.OpensOn.Time}
		if r.ClosesOn.Valid {
			c := r.ClosesOn.Time
			p.ClosesOn = &c
		}
		index[p.ID] = len(points)
		points = append(points, p)
		ids = append(ids, r.ID)
		names.Points[p.ID] = r.Name
	}
	hours, err := q.PointHoursOf(ctx, ids)
	if err != nil {
		return nil, names, fmt.Errorf("payroll: read the points' hours: %w", err)
	}
	for _, h := range hours {
		var week map[string]struct{ Open, Close string }
		if err := json.Unmarshal(h.Hours, &week); err != nil {
			return nil, names, fmt.Errorf("payroll: the hours of point %s: %w", id(h.PointID), err)
		}
		row := Hours{StartsOn: h.StartsOn.Time}
		for i, name := range []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday",
			"saturday"} {
			if day, ok := week[name]; ok {
				n, err := openMinutes(day.Open, day.Close)
				if err != nil {
					return nil, names, fmt.Errorf("payroll: the hours of point %s: %w", id(h.PointID), err)
				}
				row.Open = append(row.Open, time.Weekday(i))
				row.Minutes[i] = n
			}
		}
		i := index[id(h.PointID)]
		points[i].Hours = append(points[i].Hours, row)
	}
	roles, err := q.PayrollRoleNames(ctx, orgID)
	if err != nil {
		return nil, names, fmt.Errorf("payroll: read the roles: %w", err)
	}
	for _, r := range roles {
		names.Roles[id(r.ID)] = r.Name
	}
	return points, names, nil
}

func ids(points []WorkingPoint) []string {
	out := make([]string, len(points))
	for i, p := range points {
		out[i] = p.ID
	}
	return out
}

// PointFigures are a point's figures for the month. OpeningHours, Share and After are set only in
// the organisation's view.
type PointFigures struct {
	ID, Name                           string
	Shifts, Salaries, Absences, Labour decimal.Decimal
	OpeningHours                       *decimal.Decimal
	Share, After                       *decimal.Decimal
	// Taxes are the taxes on the pay charged to the point, set while the month has a list of taxes;
	// Labour then includes them.
	Taxes *decimal.Decimal
}

// EmployeeFigures are an employee's parts for the month, or in a point's view only the part
// charged to its points.
type EmployeeFigures struct {
	ID, Name                          string
	Salaries, Shifts, Absences, Total decimal.Decimal
	// Taxes, set while the month has a list of taxes, are each tax by name, parallel to the report's
	// TaxNames; Withheld and OnTop sum them by side, and TotalWithTaxes is Total plus both. Total
	// is then the take-home.
	Taxes                           []decimal.Decimal
	Withheld, OnTop, TotalWithTaxes decimal.Decimal
}

// BeforeTaxes is take-home plus the withheld taxes.
func (f EmployeeFigures) BeforeTaxes() decimal.Decimal { return f.Total.Add(f.Withheld) }

// Warning is something in the month for somebody with payroll.edit to settle.
type Warning struct {
	// Kind is sick_leave_waiting or vacation_differs.
	Kind         string
	EmployeeID   string
	EmployeeName string
	Absence      Absence
}

// OrgTotals are the organisation's figures for the month. Undistributed are the shared costs of a
// month in which no point is open, kept on the organisation; zero otherwise. See
// docs/operations/economics/point-economics.md#common-costs-go-by-working-hours.
type OrgTotals struct {
	Payroll, Labour, Shared, Undistributed decimal.Decimal
	// Taxes and TotalWithTaxes are set while the month has a list of taxes: Payroll is then the
	// take-home, and Labour and Shared are with taxes.
	Taxes, TotalWithTaxes decimal.Decimal
}

// Report is the month's payroll as the reader may see it: the organisation's view, with Totals
// and Warnings, or a point's view of the points listed.
type Report struct {
	Totals    *OrgTotals
	Points    []PointFigures
	Employees []EmployeeFigures
	Warnings  []Warning
	// TaxNames are the taxes of the list in force in the month by name, in the order first entered;
	// nil when the month has none or taxes are not asked for.
	TaxNames []string
}

func (f *PointFigures) add(part Part, x decimal.Decimal) {
	switch part {
	case PartSalary:
		f.Salaries = f.Salaries.Add(x)
	case PartShifts:
		f.Shifts = f.Shifts.Add(x)
	case PartAbsence:
		f.Absences = f.Absences.Add(x)
	}
	f.Labour = f.Labour.Add(x)
}

func (f *PointFigures) addTax(x decimal.Decimal) {
	t := x
	if f.Taxes != nil {
		t = f.Taxes.Add(x)
	}
	f.Taxes = &t
	f.Labour = f.Labour.Add(x)
}

// addTax adds an amount of the tax line l to the employee's tax of that name.
func (f *EmployeeFigures) addTax(index map[string]int, l TaxLine, x decimal.Decimal) {
	i := index[paytaxes.Key(l.Name)]
	f.Taxes[i] = f.Taxes[i].Add(x)
	if l.Kind == paytaxes.Withheld {
		f.Withheld = f.Withheld.Add(x)
	} else {
		f.OnTop = f.OnTop.Add(x)
	}
}

func (f *EmployeeFigures) add(part Part, x decimal.Decimal) {
	switch part {
	case PartSalary:
		f.Salaries = f.Salaries.Add(x)
	case PartShifts:
		f.Shifts = f.Shifts.Add(x)
	case PartAbsence:
		f.Absences = f.Absences.Add(x)
	}
	f.Total = f.Total.Add(x)
}

// OrgMonth is the month's payroll. With org.payroll.view the organisation's view: totals, every
// point with its opening hours, its share of the shared costs by them and the figure after distribution, every
// employee, and the warnings. With point.payroll.view only, the points where it is held: their
// labour, and the employees part of whose pay is charged to them, that part only. Nobody else
// finds it. See docs/web/payroll.md#the-organisations-view and docs/web/payroll.md#a-points-view.
//
// With taxes (the pay_taxes feature) and a list in force in the month, each employee's taxes are added
// and charged as the pay is: a point's labour includes the taxes on it, the shared costs include
// the taxes on shared pay and are distributed with them, and each employee carries each tax by
// name. See docs/web/payroll.md#with-taxes.
func OrgMonth(ctx context.Context, conn db.DBTX, s *access.Subject, year int, month time.Month,
	taxes bool) (Report, error) {
	_, err := s.Can(access.OrgPayrollView, access.OrgResource{ID: s.OrgID})
	org := err == nil
	all, listed, _ := s.PointsWith(access.PointPayrollView)
	if !org && !all && len(listed) == 0 {
		return Report{}, access.ErrNotFound
	}

	q := db.New(conn)
	points, names, err := orgPoints(ctx, q, s.OrgID)
	if err != nil {
		return Report{}, err
	}
	// The points of a point's view: those listed, or every point through a right reaching them all.
	seen := map[string]bool{}
	for _, p := range listed {
		seen[id(p)] = true
	}
	if all {
		for _, p := range points {
			seen[p.ID] = true
		}
	}
	byCreation := ids(points)
	m := span(year, month)
	employees, err := q.PayrollEmployees(ctx, db.PayrollEmployeesParams{OrgID: s.OrgID,
		First: pgtype.Date{Time: m.First, Valid: true}, Last: pgtype.Date{Time: m.Last, Valid: true}})
	if err != nil {
		return Report{}, fmt.Errorf("payroll: read the employees: %w", err)
	}

	figures := make(map[string]*PointFigures, len(points))
	for _, p := range points {
		figures[p.ID] = &PointFigures{ID: p.ID, Name: names.Points[p.ID]}
	}
	var out Report
	var rates []paytaxes.Rate
	if taxes {
		if rates, err = paytaxes.InForce(ctx, conn, s.OrgID, year, month); err != nil {
			return Report{}, err
		}
	}
	// The column of each tax by name.
	taxIndex := map[string]int{}
	out.TaxNames = paytaxes.Names(rates)
	for i, n := range out.TaxNames {
		taxIndex[paytaxes.Key(n)] = i
	}
	if len(rates) > 0 {
		// A point's taxes are shown even when nothing is charged to it.
		for _, f := range figures {
			zero := decimal.Zero
			f.Taxes = &zero
		}
	}
	totals := OrgTotals{}
	calculations, err := calculate(ctx, q, s.OrgID, employees, year, month, points)
	if err != nil {
		return Report{}, err
	}
	for _, c := range calculations {
		c = c.WithTaxes(rates, byCreation)
		ef := EmployeeFigures{ID: c.EmployeeID, Name: c.Name}
		shown := org
		for _, x := range c.Charges() {
			if x.PointID == Shared {
				totals.Shared = totals.Shared.Add(x.Amount)
				if org {
					ef.add(x.Part, x.Amount)
				}
				continue
			}
			if !org && !seen[x.PointID] {
				continue
			}
			shown = true
			figures[x.PointID].add(x.Part, x.Amount)
			ef.add(x.Part, x.Amount)
		}
		if c.Taxes != nil {
			ef.Taxes = make([]decimal.Decimal, len(out.TaxNames))
			for _, l := range c.Taxes.Lines {
				for _, x := range l.Charges {
					if x.PointID == Shared {
						totals.Shared = totals.Shared.Add(x.Amount)
						if org {
							ef.addTax(taxIndex, l, x.Amount)
						}
						continue
					}
					if !org && !seen[x.PointID] {
						continue
					}
					figures[x.PointID].addTax(x.Amount)
					ef.addTax(taxIndex, l, x.Amount)
				}
			}
			ef.TotalWithTaxes = ef.Total.Add(ef.Withheld).Add(ef.OnTop)
			totals.Taxes = totals.Taxes.Add(c.Taxes.Total.Sub(c.Taxes.TakeHome))
		}
		if shown {
			out.Employees = append(out.Employees, ef)
		}
		totals.Payroll = totals.Payroll.Add(c.Month.Total)
		if org {
			for _, a := range c.Absences {
				switch {
				case a.Kind == "sick_leave" && a.Amount == nil:
					out.Warnings = append(out.Warnings, Warning{Kind: "sick_leave_waiting", EmployeeID: c.EmployeeID,
						EmployeeName: c.Name, Absence: a})
				case a.Kind == "paid_vacation" && a.Amount != nil && a.Calculated != nil &&
					!a.Amount.Equal(*a.Calculated):
					out.Warnings = append(out.Warnings, Warning{Kind: "vacation_differs", EmployeeID: c.EmployeeID,
						EmployeeName: c.Name, Absence: a})
				}
			}
		}
	}

	if org {
		shares := map[string]decimal.Decimal{}
		if !totals.Shared.IsZero() {
			for _, x := range Distribute(totals.Shared, points, year, month) {
				// With no point open the shared costs stay on the organisation.
				if x.PointID == Shared {
					totals.Undistributed = x.Amount
					continue
				}
				shares[x.PointID] = x.Amount
			}
		}
		for _, p := range points {
			f := figures[p.ID]
			minutes := OpeningMinutes(p, year, month)
			share := shares[p.ID]
			if minutes == 0 && f.Labour.IsZero() && share.IsZero() {
				continue
			}
			hours, after := OpeningHours(minutes), f.Labour.Add(share)
			f.OpeningHours, f.Share, f.After = &hours, &share, &after
			totals.Labour = totals.Labour.Add(f.Labour)
			out.Points = append(out.Points, *f)
		}
		totals.TotalWithTaxes = totals.Payroll.Add(totals.Taxes)
		out.Totals = &totals
		return out, nil
	}
	for _, p := range points {
		if seen[p.ID] {
			out.Points = append(out.Points, *figures[p.ID])
		}
	}
	return out, nil
}

// EmployeeCalculation is an employee's calculation for the month, with every line and the points
// it is charged to. mine reads the subject's own employee, which needs no right; otherwise
// org.payroll.view gives the whole calculation, and point.payroll.view alone only the part charged
// to the points where it is held (PartAt), finding only an employee with pay charged to them in the
// month. See docs/web/payroll.md#an-employees-calculation.
//
// With taxes (the pay_taxes feature) the taxes of the list in force in the month are added to the
// whole calculation before it is cut to a reader's part. See
// docs/operations/staff/pay-taxes.md#the-calculation.
func EmployeeCalculation(ctx context.Context, conn db.DBTX, s *access.Subject, employeeID pgtype.UUID,
	mine bool, year int, month time.Month, taxes bool) (Calculation, Names, error) {
	if mine {
		if !s.EmployeeID.Valid {
			return Calculation{}, Names{}, access.ErrNotFound
		}
		employeeID = s.EmployeeID
	}
	q := db.New(conn)
	e, err := q.PayrollEmployee(ctx, db.PayrollEmployeeParams{OrgID: s.OrgID, ID: employeeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Calculation{}, Names{}, access.ErrNotFound
	}
	if err != nil {
		return Calculation{}, Names{}, fmt.Errorf("payroll: read the employee: %w", err)
	}
	// part is a point-level reader's: only the part charged to their points.
	part := false
	if !mine {
		if _, err := s.Can(access.OrgPayrollView, access.OrgResource{ID: s.OrgID}); err != nil {
			// A shortcut: with no point.payroll.view anywhere PartAt would find nothing either.
			if all, listed, _ := s.PointsWith(access.PointPayrollView); !all && len(listed) == 0 {
				return Calculation{}, Names{}, access.ErrNotFound
			}
			part = true
		}
	}
	points, names, err := orgPoints(ctx, q, s.OrgID)
	if err != nil {
		return Calculation{}, Names{}, err
	}
	calculations, err := calculate(ctx, q, s.OrgID, []db.PayrollEmployeesRow{db.PayrollEmployeesRow(e)}, year,
		month, points)
	if err != nil {
		return Calculation{}, Names{}, err
	}
	c := calculations[0]
	if taxes {
		rates, err := paytaxes.InForce(ctx, conn, s.OrgID, year, month)
		if err != nil {
			return Calculation{}, Names{}, err
		}
		c = c.WithTaxes(rates, ids(points))
	}
	if part {
		all, listed, _ := s.PointsWith(access.PointPayrollView)
		held := map[string]bool{}
		for _, p := range listed {
			held[id(p)] = true
		}
		if all {
			for _, p := range points {
				held[p.ID] = true
			}
		}
		pc, found := c.PartAt(held)
		if !found {
			return Calculation{}, Names{}, access.ErrNotFound
		}
		return pc, names, nil
	}
	return c, names, nil
}

// OrgPoints are the organisation's points first created first, with their working periods and
// hours, and their names by id.
func OrgPoints(ctx context.Context, conn db.DBTX, orgID pgtype.UUID) ([]WorkingPoint, map[string]string, error) {
	points, names, err := orgPoints(ctx, db.New(conn), orgID)
	return points, names.Points, err
}
