package payroll

import (
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/paytaxes"
)

// The list of pay-taxes.md#the-list-of-rates.
var pageRates = []paytaxes.Rate{
	{Name: "Income tax", Kind: paytaxes.Withheld, Percent: "13.00"},
	{Name: "Social fund", Kind: paytaxes.Withheld, Percent: "1.00"},
	{Name: "Social fund", Kind: paytaxes.OnTop, Percent: "34.00"},
	{Name: "Accident insurance", Kind: paytaxes.OnTop, Percent: "0.60"},
}

func TestNoListLeavesTheCalculationAsItIs(t *testing.T) {
	if c := anna(t, false).WithTaxes(nil, []string{"A", "B"}); c.Taxes != nil {
		t.Errorf("taxes with no list: %+v", c.Taxes)
	}
}

// Anna's month is 1848.00: A 1570.00 (salaries 1400, shifts 80, sick leave 90) and B 278.00.
func TestTaxesOnTheWholeMonthDividedByPoint(t *testing.T) {
	c := anna(t, false).WithTaxes(pageRates, []string{"A", "B"})
	if c.Taxes == nil {
		t.Fatal("no taxes")
	}
	want := []string{"279.35", "21.49", "730.60", "12.89"}
	for i, w := range want {
		l := c.Taxes.Lines[i]
		if l.Amount.StringFixed(2) != w || l.Name != pageRates[i].Name || l.Kind != pageRates[i].Kind {
			t.Errorf("line %d = %s %s %s, want %s", i, l.Name, l.Kind, l.Amount.StringFixed(2), w)
		}
		// Every cent kept: the charges add up to the tax.
		if got := sum(l.Charges); !got.Equal(l.Amount) {
			t.Errorf("line %d charges add up to %s, want %s", i, got, l.Amount)
		}
	}
	if c.Taxes.TakeHome.StringFixed(2) != "1848.00" || c.Taxes.Total.StringFixed(2) != "2892.33" {
		t.Errorf("take-home %s, total %s, want 1848.00 and 2892.33", c.Taxes.TakeHome, c.Taxes.Total)
	}
	// Income tax 279.35 by 1570 : 278 is 237.33 to A and 42.02 to B, the largest remainder to A.
	income := c.Taxes.Lines[0].Charges
	if len(income) != 2 || income[0].PointID != "A" || income[0].Amount.StringFixed(2) != "237.33" ||
		income[1].PointID != "B" || income[1].Amount.StringFixed(2) != "42.02" {
		t.Errorf("income tax charges = %+v, want A 237.33, B 42.02", income)
	}
}

func TestAPointLevelReaderSeesTheirPointsPartOfEachTax(t *testing.T) {
	whole := anna(t, false).WithTaxes(pageRates, []string{"A", "B"})
	part, found := whole.PartAt(map[string]bool{"B": true})
	if !found || part.Taxes == nil {
		t.Fatalf("B's part: found %v, taxes %+v", found, part.Taxes)
	}
	if part.Taxes.TakeHome.StringFixed(2) != "278.00" || !part.Taxes.BeforeTaxes.IsZero() {
		t.Errorf("B's take-home %s, before taxes %s, want 278.00 and none", part.Taxes.TakeHome,
			part.Taxes.BeforeTaxes)
	}
	total := part.Taxes.TakeHome
	for i, l := range part.Taxes.Lines {
		var b string
		for _, x := range whole.Taxes.Lines[i].Charges {
			if x.PointID == "B" {
				b = x.Amount.StringFixed(2)
			}
		}
		if l.Amount.StringFixed(2) != b || l.Percent != pageRates[i].Percent {
			t.Errorf("B's line %d = %s at %s, want %s at %s", i, l.Amount.StringFixed(2), l.Percent, b,
				pageRates[i].Percent)
		}
		total = total.Add(l.Amount)
	}
	if !part.Taxes.Total.Equal(total) || part.Taxes.Lines[0].Amount.StringFixed(2) != "42.02" {
		t.Errorf("B's total %s, want %s; income tax %s, want 42.02", part.Taxes.Total, total,
			part.Taxes.Lines[0].Amount.StringFixed(2))
	}
}

// Ivan's salary is wholly a shared cost: so are his taxes.
func TestTaxesOnASharedSalaryAreShared(t *testing.T) {
	c := anna(t, true).WithTaxes(pageRates, []string{"A", "B"})
	for i, l := range c.Taxes.Lines {
		if len(l.Charges) != 1 || l.Charges[0].PointID != Shared || !l.Charges[0].Amount.Equal(l.Amount) {
			t.Errorf("line %d charges = %+v, want all shared", i, l.Charges)
		}
	}
}
