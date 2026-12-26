package paytaxes

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestCalculateTheExampleOfThePage(t *testing.T) {
	// pay-taxes.md#the-calculation: take-home 1000.00 with the list of the page.
	got := Calculate(decimal.RequireFromString("1000.00"), []Rate{
		{Name: "Income tax", Kind: Withheld, Percent: "13.00"},
		{Name: "Social fund", Kind: Withheld, Percent: "1.00"},
		{Name: "Social fund", Kind: OnTop, Percent: "34.00"},
		{Name: "Accident insurance", Kind: OnTop, Percent: "0.60"},
	})
	want := []string{"151.16", "11.63", "395.35", "6.98"}
	if len(got.Lines) != len(want) {
		t.Fatalf("lines = %+v", got.Lines)
	}
	for i, w := range want {
		if got.Lines[i].Amount.StringFixed(2) != w {
			t.Errorf("line %d (%s) = %s, want %s", i, got.Lines[i].Name, got.Lines[i].Amount.StringFixed(2), w)
		}
	}
	if got.Total.StringFixed(2) != "1565.12" || got.BeforeTaxes.StringFixed(2) != "1162.79" ||
		got.TakeHome.StringFixed(2) != "1000.00" {
		t.Errorf("take-home %s, before taxes %s, total %s, want 1000.00, 1162.79, 1565.12",
			got.TakeHome.StringFixed(2), got.BeforeTaxes.StringFixed(2), got.Total.StringFixed(2))
	}
}

func TestCalculateThePayrollExample(t *testing.T) {
	// docs/web/payroll.md#an-employees-calculation: take-home 1488.00 gives 2328.89.
	got := Calculate(decimal.RequireFromString("1488.00"), []Rate{
		{Name: "Income tax", Kind: Withheld, Percent: "13.00"},
		{Name: "Social fund", Kind: Withheld, Percent: "1.00"},
		{Name: "Social fund", Kind: OnTop, Percent: "34.00"},
		{Name: "Accident insurance", Kind: OnTop, Percent: "0.60"},
	})
	want := []string{"224.93", "17.30", "588.28", "10.38"}
	for i, w := range want {
		if got.Lines[i].Amount.StringFixed(2) != w {
			t.Errorf("line %d = %s, want %s", i, got.Lines[i].Amount.StringFixed(2), w)
		}
	}
	if got.Total.StringFixed(2) != "2328.89" {
		t.Errorf("total = %s, want 2328.89", got.Total.StringFixed(2))
	}
}

func TestCalculateRoundsHalfUp(t *testing.T) {
	// 0.50 × 1% = 0.005 exactly, with nothing withheld: half-up gives 0.01.
	got := Calculate(decimal.RequireFromString("0.50"), []Rate{{Name: "On top", Kind: OnTop, Percent: "1.00"}})
	if got.Lines[0].Amount.StringFixed(2) != "0.01" || got.Total.StringFixed(2) != "0.51" {
		t.Errorf("tax %s, total %s, want 0.01 and 0.51", got.Lines[0].Amount.StringFixed(2), got.Total.StringFixed(2))
	}
	zero := Calculate(decimal.Zero, []Rate{{Name: "Income tax", Kind: Withheld, Percent: "13.00"}})
	if !zero.Lines[0].Amount.IsZero() || !zero.Total.IsZero() {
		t.Errorf("no pay: %+v, want no taxes", zero)
	}
}

func TestBeforeTaxesIsTakeHomePlusTheRoundedWithheldTaxes(t *testing.T) {
	// 1.00 with two taxes of 0.5% withheld: each is 1 × 0.5 / 99 = 0.00505…, so 0.01, and before taxes
	// is 1.02, the sum of the rounded figures, where 1 / 0.99 alone would round to 1.01.
	got := Calculate(decimal.RequireFromString("1.00"), []Rate{{Name: "A", Kind: Withheld, Percent: "0.50"},
		{Name: "B", Kind: Withheld, Percent: "0.50"}, {Name: "C", Kind: OnTop, Percent: "10.00"}})
	if got.Lines[0].Amount.StringFixed(2) != "0.01" || got.BeforeTaxes.StringFixed(2) != "1.02" {
		t.Errorf("withheld %s, before taxes %s, want 0.01 and 1.02", got.Lines[0].Amount.StringFixed(2),
			got.BeforeTaxes.StringFixed(2))
	}
}

func TestNamesReadANameOnBothSidesAsOneTax(t *testing.T) {
	got := Names([]Rate{{Name: "Income tax", Kind: Withheld}, {Name: "Social fund", Kind: Withheld},
		{Name: "social fund", Kind: OnTop}, {Name: "Accident insurance", Kind: OnTop}})
	want := []string{"Income tax", "Social fund", "Accident insurance"}
	if len(got) != len(want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("names = %v, want %v", got, want)
		}
	}
}
