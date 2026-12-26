package payroll

import (
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/paytaxes"
)

// TaxLine is one tax of an employee's month with the points it is charged to.
type TaxLine struct {
	paytaxes.Line
	// Charges divide the amount between the points and Shared, in proportion to the pay charged to
	// each; they add up to the amount.
	Charges []Charge
}

// Taxes are the taxes on an employee's month, while a list is in force in it. In a point-level
// reader's part (PartAt) TakeHome is the part's total, each line's amount and charges only what is
// charged to the reader's points, and Total their sum.
type Taxes struct {
	TakeHome decimal.Decimal
	// BeforeTaxes is set only in a whole calculation.
	BeforeTaxes decimal.Decimal
	Lines       []TaxLine
	Total       decimal.Decimal
}

// taxWeights are the points and Shared that carry the employee's pay in the month, points first
// created first and Shared last, with the pay charged to each in cents: what a tax is divided by.
func taxWeights(c Calculation, byCreation []string) ([]string, []int64) {
	totals := map[string]decimal.Decimal{}
	for _, x := range c.Charges() {
		totals[x.PointID] = totals[x.PointID].Add(x.Amount)
	}
	var points []string
	for p, x := range totals {
		if p != Shared && cents(x) > 0 {
			points = append(points, p)
		}
	}
	var keys []string
	var weights []int64
	for _, p := range order(points, byCreation) {
		keys = append(keys, p)
		weights = append(weights, cents(totals[p]))
	}
	// Shared comes after every point: a tie goes to a point.
	if x := totals[Shared]; cents(x) > 0 {
		keys = append(keys, Shared)
		weights = append(weights, cents(x))
	}
	return keys, weights
}

// WithTaxes adds the taxes on the month's total from the rates of the list in force: each tax
// rounded to cents half-up, and divided between the points and Shared in proportion to the pay
// charged to each, keeping every cent. With no rates the calculation is returned as it is.
// See docs/operations/staff/pay-taxes.md#the-calculation.
func (c Calculation) WithTaxes(rates []paytaxes.Rate, byCreation []string) Calculation {
	if len(rates) == 0 {
		return c
	}
	t := paytaxes.Calculate(c.Month.Total, rates)
	keys, weights := taxWeights(c, byCreation)
	out := &Taxes{TakeHome: t.TakeHome, BeforeTaxes: t.BeforeTaxes, Total: t.Total,
		Lines: make([]TaxLine, 0, len(t.Lines))}
	for _, l := range t.Lines {
		line := TaxLine{Line: l}
		if len(keys) == 0 {
			// Nothing is paid: every tax is nothing, and stays with Shared.
			line.Charges = []Charge{{PointID: Shared, Amount: l.Amount}}
		} else {
			for i, share := range Split(l.Amount, weights) {
				line.Charges = append(line.Charges, Charge{PointID: keys[i], Amount: share})
			}
		}
		out.Lines = append(out.Lines, line)
	}
	c.Taxes = out
	return c
}

// taxesAt is the part of the taxes charged to the given points, on a part whose total is takeHome.
func (t *Taxes) taxesAt(points map[string]bool, takeHome decimal.Decimal) *Taxes {
	out := &Taxes{TakeHome: takeHome, Total: takeHome, Lines: make([]TaxLine, 0, len(t.Lines))}
	for _, l := range t.Lines {
		cs, _ := mine(l.Charges, points)
		part := TaxLine{Line: paytaxes.Line{Rate: l.Rate, Amount: sum(cs)}, Charges: cs}
		out.Lines = append(out.Lines, part)
		out.Total = out.Total.Add(part.Amount)
	}
	return out
}
