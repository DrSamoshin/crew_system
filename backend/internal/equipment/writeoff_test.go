package equipment

import (
	"slices"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func d(y int, m time.Month, dd int) time.Time { return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC) }

func dp(y int, m time.Month, dd int) *time.Time { t := d(y, m, dd); return &t }

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func decp(s string) *decimal.Decimal { x := dec(s); return &x }

// grinder is the example of equipment.md: 2400 over 24 months.
func grinder(bought time.Time) Item {
	return Item{BoughtOn: bought, Price: dec("2400"), UsefulLifeMonths: 24}
}

func assertMonth(t *testing.T, item Item, y int, m time.Month, want string) {
	t.Helper()
	if got := Month(item, y, m); !got.Equal(dec(want)) {
		t.Errorf("%d-%02d = %s, want %s", y, m, got, want)
	}
}

// total adds up every month from the month bought to well after the useful life.
func total(item Item) decimal.Decimal {
	sum := decimal.Zero
	first := d(item.BoughtOn.Year(), item.BoughtOn.Month(), 1)
	for i := -2; i < item.UsefulLifeMonths+6; i++ {
		m := first.AddDate(0, i, 0)
		sum = sum.Add(Month(item, m.Year(), m.Month()))
	}
	return sum
}

func TestTheGrinderCostsAHundredAMonth(t *testing.T) {
	item := grinder(d(2026, 1, 1))
	assertMonth(t, item, 2025, 12, "0")
	assertMonth(t, item, 2026, 1, "100")
	assertMonth(t, item, 2026, 7, "100")
	assertMonth(t, item, 2027, 12, "100")
	// After its useful life an item costs nothing more.
	assertMonth(t, item, 2028, 1, "0")
	assertMonth(t, item, 2030, 6, "0")
	if got := total(item); !got.Equal(dec("2400")) {
		t.Errorf("total = %s, want 2400", got)
	}
}

func TestTheFirstMonthByDaysAndTheLastTakesWhatIsLeft(t *testing.T) {
	item := grinder(d(2026, 1, 15))
	// 17 of 31 days of January: 100 × 17 / 31 = 54.8387…
	assertMonth(t, item, 2026, 1, "54.84")
	assertMonth(t, item, 2026, 2, "100")
	assertMonth(t, item, 2027, 12, "100")
	// 2400 − 54.84 − 23 × 100.
	assertMonth(t, item, 2028, 1, "45.16")
	assertMonth(t, item, 2028, 2, "0")
	if got := total(item); !got.Equal(dec("2400")) {
		t.Errorf("total = %s, want 2400", got)
	}
}

func TestEachMonthIsRoundedAndTheWholeIsThePrice(t *testing.T) {
	item := Item{BoughtOn: d(2026, 3, 1), Price: dec("100"), UsefulLifeMonths: 3}
	assertMonth(t, item, 2026, 3, "33.33")
	assertMonth(t, item, 2026, 4, "33.33")
	assertMonth(t, item, 2026, 5, "33.34")
	assertMonth(t, item, 2026, 6, "0")

	for _, c := range []Item{
		{BoughtOn: d(2026, 2, 28), Price: dec("999.99"), UsefulLifeMonths: 7},
		{BoughtOn: d(2024, 2, 29), Price: dec("1234.56"), UsefulLifeMonths: 36},
		{BoughtOn: d(2026, 12, 31), Price: dec("10"), UsefulLifeMonths: 1},
		{BoughtOn: d(2026, 5, 1), Price: dec("10"), UsefulLifeMonths: 1},
		// A rounded month above the exact one, many times, never writes off more than the price.
		{BoughtOn: d(2026, 1, 1), Price: dec("0.15"), UsefulLifeMonths: 10},
		{BoughtOn: d(2026, 6, 17), Price: dec("0.15"), UsefulLifeMonths: 10},
	} {
		if got := total(c); !got.Equal(c.Price) {
			t.Errorf("%v: total = %s, want %s", c, got, c.Price)
		}
		first := d(c.BoughtOn.Year(), c.BoughtOn.Month(), 1)
		for i := 0; i <= c.UsefulLifeMonths; i++ {
			m := first.AddDate(0, i, 0)
			if got := Month(c, m.Year(), m.Month()); got.IsNegative() || !got.Equal(got.Round(2)) {
				t.Errorf("%v: %d-%02d = %s, want cents, never negative", c, m.Year(), m.Month(), got)
			}
		}
	}
}

func TestOutOfUseWritesTheRestOffAtOnce(t *testing.T) {
	broken := grinder(d(2026, 1, 1))
	broken.OutOfUseOn = dp(2026, 11, 10)
	// Ten months have cost 1000; the month it broke costs the other 1400, and no later month costs.
	assertMonth(t, broken, 2026, 10, "100")
	assertMonth(t, broken, 2026, 11, "1400")
	assertMonth(t, broken, 2026, 12, "0")
	assertMonth(t, broken, 2027, 6, "0")
	if got := total(broken); !got.Equal(dec("2400")) {
		t.Errorf("broken: total = %s, want 2400", got)
	}

	sold := broken
	sold.SalePrice = decp("500")
	assertMonth(t, sold, 2026, 11, "900")
	if got := total(sold); !got.Equal(dec("1900")) {
		t.Errorf("sold: total = %s, want 1900", got)
	}

	// Sold for more than the rest, the difference lowers the costs of the month.
	dear := broken
	dear.SalePrice = decp("1600")
	assertMonth(t, dear, 2026, 11, "-200")

	// After its useful life nothing is left; a sale only lowers the month.
	late := grinder(d(2026, 1, 1))
	late.OutOfUseOn = dp(2028, 3, 5)
	late.SalePrice = decp("100")
	assertMonth(t, late, 2028, 3, "-100")
	assertMonth(t, late, 2028, 4, "0")

	// Out of use in the month bought: the whole price, less the sale.
	quick := grinder(d(2026, 1, 15))
	quick.OutOfUseOn = dp(2026, 1, 20)
	quick.SalePrice = decp("2000")
	assertMonth(t, quick, 2026, 1, "400")
}

func TestAMonthDividedByAMoveIsDividedByDays(t *testing.T) {
	item := grinder(d(2026, 1, 1))
	places := []Place{
		{PointID: "A", StartsOn: d(2026, 1, 1), EndsOn: dp(2026, 3, 10)},
		{PointID: "B", StartsOn: d(2026, 3, 11)},
	}
	check := func(y int, m time.Month, want []Share) {
		t.Helper()
		got := WriteOff(item, places, nil, y, m)
		if !slices.EqualFunc(got, want, func(a, b Share) bool { return a.PointID == b.PointID && a.Amount.Equal(b.Amount) }) {
			t.Errorf("%d-%02d = %v, want %v", y, m, got, want)
		}
	}
	// Past months stay where they were.
	check(2026, 2, []Share{{"A", dec("100")}})
	// 10 and 21 of 31 days: 32.258… and 67.741…, the missing cent to the larger remainder.
	check(2026, 3, []Share{{"A", dec("32.26")}, {"B", dec("67.74")}})
	check(2026, 4, []Share{{"B", dec("100")}})
	check(2025, 12, nil)
	check(2028, 1, nil)
}

func TestTheFirstMonthIsDividedFromTheDayBought(t *testing.T) {
	item := grinder(d(2026, 1, 15))
	places := []Place{
		{PointID: "", StartsOn: d(2026, 1, 15), EndsOn: dp(2026, 1, 20)},
		{PointID: "A", StartsOn: d(2026, 1, 21)},
	}
	got := WriteOff(item, places, []string{"A"}, 2026, 1)
	// 54.84 over 6 shared days and 11 days at A: 19.355… and 35.484…; a point comes first.
	want := []Share{{"A", dec("35.48")}, {"", dec("19.36")}}
	if !slices.EqualFunc(got, want, func(a, b Share) bool { return a.PointID == b.PointID && a.Amount.Equal(b.Amount) }) {
		t.Errorf("January = %v, want %v", got, want)
	}
}

func TestOutOfUseIsChargedWhereTheItemStands(t *testing.T) {
	item := grinder(d(2026, 1, 1))
	item.OutOfUseOn = dp(2026, 4, 5)
	item.SalePrice = decp("100")
	places := []Place{
		{PointID: "A", StartsOn: d(2026, 1, 1), EndsOn: dp(2026, 3, 31)},
		// The last place stays open when the item goes out of use.
		{PointID: "B", StartsOn: d(2026, 4, 1)},
	}
	// 2400 − 3 × 100 − 100, all at B, though A held it earlier in the year.
	got := WriteOff(item, places, nil, 2026, 4)
	if len(got) != 1 || got[0].PointID != "B" || !got[0].Amount.Equal(dec("2000")) {
		t.Errorf("April = %v, want [{B 2000}]", got)
	}
	if got := WriteOff(item, places, nil, 2026, 5); got != nil {
		t.Errorf("May = %v, want nothing", got)
	}

	// Sold above the rest: the negative figure is charged where it stands.
	item.SalePrice = decp("2500")
	got = WriteOff(item, places, nil, 2026, 4)
	if len(got) != 1 || got[0].PointID != "B" || !got[0].Amount.Equal(dec("-400")) {
		t.Errorf("April sold dear = %v, want [{B -400}]", got)
	}
}

// Every month's shares, added up over the item's whole life, come to the price less the sale.
func TestSharesAddUpToThePriceLessTheSale(t *testing.T) {
	item := Item{BoughtOn: d(2026, 2, 13), Price: dec("1999.99"), UsefulLifeMonths: 13,
		OutOfUseOn: dp(2026, 12, 2), SalePrice: decp("123.45")}
	places := []Place{
		{PointID: "A", StartsOn: d(2026, 2, 13), EndsOn: dp(2026, 5, 17)},
		{PointID: "", StartsOn: d(2026, 5, 18), EndsOn: dp(2026, 8, 3)},
		{PointID: "B", StartsOn: d(2026, 8, 4)},
	}
	sum := decimal.Zero
	for m := d(2026, 1, 1); m.Before(d(2028, 6, 1)); m = m.AddDate(0, 1, 0) {
		month := Month(item, m.Year(), m.Month())
		shares := decimal.Zero
		for _, s := range WriteOff(item, places, []string{"B", "A"}, m.Year(), m.Month()) {
			shares = shares.Add(s.Amount)
		}
		if !shares.Equal(month) {
			t.Errorf("%d-%02d: shares %s, month %s", m.Year(), m.Month(), shares, month)
		}
		sum = sum.Add(shares)
	}
	if want := dec("1876.54"); !sum.Equal(want) {
		t.Errorf("total = %s, want %s", sum, want)
	}
}

func TestATieGoesToThePointCreatedFirst(t *testing.T) {
	// 100.01 a month; April divided 15 and 15 days leaves one cent for a tie.
	item := Item{BoughtOn: d(2026, 1, 1), Price: dec("2400.24"), UsefulLifeMonths: 24}
	same := func(a, b Share) bool { return a.PointID == b.PointID && a.Amount.Equal(b.Amount) }

	places := []Place{
		{PointID: "B", StartsOn: d(2026, 1, 1), EndsOn: dp(2026, 4, 15)},
		{PointID: "A", StartsOn: d(2026, 4, 16)},
	}
	got := WriteOff(item, places, []string{"A", "B"}, 2026, 4)
	if want := []Share{{"A", dec("50.01")}, {"B", dec("50.00")}}; !slices.EqualFunc(got, want, same) {
		t.Errorf("A created first: %v, want %v", got, want)
	}
	got = WriteOff(item, places, []string{"B", "A"}, 2026, 4)
	if want := []Share{{"B", dec("50.01")}, {"A", dec("50.00")}}; !slices.EqualFunc(got, want, same) {
		t.Errorf("B created first: %v, want %v", got, want)
	}

	// Shared first in the month, then a point: the point is first in the tie.
	places = []Place{
		{PointID: "", StartsOn: d(2026, 1, 1), EndsOn: dp(2026, 4, 15)},
		{PointID: "A", StartsOn: d(2026, 4, 16)},
	}
	got = WriteOff(item, places, []string{"A"}, 2026, 4)
	if want := []Share{{"A", dec("50.01")}, {"", dec("50.00")}}; !slices.EqualFunc(got, want, same) {
		t.Errorf("shared and A: %v, want %v", got, want)
	}
}

// The VAT in a month's write-off goes by the rate of the price; in the month the item is sold the whole rest is an expense
// and the sale price has a VAT of its own, also when the two are equal and nothing is written off (#1321).
func TestTheVATOfAWriteOff(t *testing.T) {
	item := grinder(d(2026, 1, 1))
	places := []Place{{PointID: "A", StartsOn: d(2026, 1, 1), EndsOn: dp(2026, 1, 10)}, {PointID: "B", StartsOn: d(2026, 1, 11)}}
	text := func(shares []Share) string {
		out := ""
		for _, s := range shares {
			out += s.PointID + ":" + s.Amount.StringFixed(4) + " "
		}
		return out
	}
	check := func(what string, month time.Month, writtenOff, sold string) {
		t.Helper()
		if w, s := VAT(item, places, []string{"A", "B"}, 2026, month); text(w) != writtenOff || text(s) != sold {
			t.Errorf("%s: %q %q, want %q %q", what, text(w), text(s), writtenOff, sold)
		}
	}
	check("without a rate", time.January, "A:0.0000 B:0.0000 ", "")
	item.VATRate = decp("20")
	check("between places", time.January, "A:5.3767 B:11.2900 ", "")
	item.OutOfUseOn = dp(2026, 3, 5)
	check("thrown away", time.March, "B:366.6667 ", "")
	item.SalePrice, item.SaleVATRate = decp("2200"), decp("10")
	check("sold for the rest", time.March, "B:366.6667 ", "B:200.0000 ")
	item.VATRate = nil
	check("bought before VAT", time.March, "B:0.0000 ", "B:200.0000 ")
	check("after it", time.April, "", "")
}
