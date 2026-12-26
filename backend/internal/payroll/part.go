package payroll

import "github.com/shopspring/decimal"

// ReaderPart marks a calculation cut down to a point-level reader's part (PartAt).
type ReaderPart struct {
	// Elsewhere says whether the employee has pay charged outside the reader's points in the month:
	// at another point or as a shared cost. Its amount is never given.
	Elsewhere bool
	// SalaryDivided and AbsenceDivided, parallel to Month.Salaries and Month.Absences, say which
	// lines are divided: their Amount is only the share charged to the reader's points.
	SalaryDivided, AbsenceDivided []bool
}

// mine splits a line's charges into those at the given points and whether any amount goes
// elsewhere.
func mine(cs []Charge, points map[string]bool) ([]Charge, bool) {
	var out []Charge
	elsewhere := false
	for _, c := range cs {
		switch {
		case c.PointID != Shared && points[c.PointID]:
			out = append(out, c)
		case !c.Amount.IsZero():
			elsewhere = true
		}
	}
	return out, elsewhere
}

func sum(cs []Charge) decimal.Decimal {
	var out decimal.Decimal
	for _, c := range cs {
		out = out.Add(c.Amount)
	}
	return out
}

// PartAt is the part of the calculation charged to the given points, as a point-level reader sees
// it: only the lines charged to those points, a divided line with only their share, and a total of
// that part only. found is false when nothing of the month is charged to them; the employee is then
// not found at point level, an organisation role's wholly shared salary included.
// See docs/web/payroll.md#an-employees-calculation.
func (c Calculation) PartAt(points map[string]bool) (Calculation, bool) {
	out := Calculation{EmployeeID: c.EmployeeID, Name: c.Name}
	p := &ReaderPart{}
	found := false
	for i, l := range c.Month.Salaries {
		cs, elsewhere := mine(c.SalaryCharges[i], points)
		p.Elsewhere = p.Elsewhere || elsewhere
		if len(cs) == 0 {
			continue
		}
		found = true
		l.Amount = sum(cs)
		out.Month.Salaries = append(out.Month.Salaries, l)
		out.SalaryCharges = append(out.SalaryCharges, cs)
		p.SalaryDivided = append(p.SalaryDivided, elsewhere)
		out.Month.Total = out.Month.Total.Add(l.Amount)
	}
	for i, l := range c.Month.Shifts {
		if !points[l.PointID] {
			p.Elsewhere = p.Elsewhere || !l.Amount.IsZero()
			continue
		}
		found = true
		out.Month.Shifts = append(out.Month.Shifts, l)
		out.ShiftsCharges = append(out.ShiftsCharges, c.ShiftsCharges[i])
		out.Month.Total = out.Month.Total.Add(l.Amount)
	}
	for _, x := range c.Parts {
		if points[x.PointID] {
			out.Parts = append(out.Parts, x)
		}
	}
	for i, l := range c.Month.Absences {
		cs, elsewhere := mine(c.AbsenceCharges[i], points)
		p.Elsewhere = p.Elsewhere || elsewhere
		if len(cs) == 0 {
			continue
		}
		found = true
		l.Amount = sum(cs)
		out.Month.Absences = append(out.Month.Absences, l)
		out.AbsenceCharges = append(out.AbsenceCharges, cs)
		p.AbsenceDivided = append(p.AbsenceDivided, elsewhere)
		out.Month.Total = out.Month.Total.Add(l.Amount)
	}
	// Only the rows and absences behind the remaining lines, so nothing else of the month is carried.
	for _, r := range c.Rows {
		for _, l := range out.Month.Salaries {
			if l.RowID == r.ID {
				out.Rows = append(out.Rows, r)
				break
			}
		}
	}
	for _, a := range c.Absences {
		for _, l := range out.Month.Absences {
			if l.AbsenceID == a.ID {
				out.Absences = append(out.Absences, a)
				break
			}
		}
	}
	for _, s := range c.Month.Unpaid {
		if points[s.PointID] {
			out.Month.Unpaid = append(out.Month.Unpaid, s)
		}
	}
	if c.Taxes != nil {
		out.Taxes = c.Taxes.taxesAt(points, out.Month.Total)
	}
	out.Reader = p
	return out, found
}
