package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// What a conversion would give and cost (#996). See docs/operations/stock/conversion.md#how-it-works.

func TestAConversionIsPreviewed(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := context.Background()
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	s := subject(t, pool, keeper)
	// A pack of 1000 g inside; two at 28.00, then one at 30.00.
	if _, err := pool.Exec(ctx, `UPDATE products SET content_quantity = 1000, content_unit = 'g' WHERE id = $1`, pack); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct{ qty, price string }{{"2", "28"}, {"1", "30"}} {
		if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: pack, Quantity: c.qty, Unit: "pcs",
			Price: c.price}, now.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	preview := func(subject *access.Subject, d PreviewDraft) ConversionPreview {
		t.Helper()
		got, err := PreviewConversion(ctx, pool, subject, point, d, now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// What is taken alone: what is available.
	if got := preview(s, PreviewDraft{FromProductID: pack}); got.Available != "3.0000" || got.FromBaseUnit != "pcs" ||
		got.ComesOut != "" || got.Amount != "" {
		t.Errorf("what is taken alone = %+v", got)
	}
	// A pack into a card in grams: the quantity times what is inside; with prices the sum by batches, oldest first.
	r := roaster(t, pool)
	got := preview(r, PreviewDraft{FromProductID: pack, FromQuantity: "3", FromUnit: "pcs", ToProductID: coffee})
	if got.ComesOut != "3000.0000" || got.ToBaseUnit != "g" || got.Amount != "86.0000" || got.Price != "28.6667" {
		t.Errorf("a pack into coffee = %+v", got)
	}
	// Corrected by hand: the price follows what comes out.
	got = preview(r, PreviewDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs", ToProductID: coffee,
		ToQuantity: "0.9", ToUnit: "kg"})
	if got.ComesOut != "1000.0000" || got.Amount != "28.0000" || got.Price != "31.1111" {
		t.Errorf("corrected = %+v", got)
	}
	// Without prices.view no sum and no price.
	if got := preview(s, PreviewDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs", ToProductID: coffee}); got.Amount != "" ||
		got.Price != "" || got.ComesOut != "1000.0000" {
		t.Errorf("without prices = %+v", got)
	}
	// Two cards with one unit: the same quantity, kilograms read as grams.
	if got := preview(s, PreviewDraft{FromProductID: coffee, FromQuantity: "0.5", FromUnit: "kg", ToProductID: flour}); got.ComesOut != "500.0000" {
		t.Errorf("one unit = %+v", got)
	}
	// A pack into a card in pieces has one unit: the same quantity. Grams into pieces: nothing is suggested.
	if got := preview(s, PreviewDraft{FromProductID: pack, FromQuantity: "2", FromUnit: "pcs", ToProductID: croissant}); got.ComesOut != "2.0000" {
		t.Errorf("pieces into pieces = %+v", got)
	}
	if got := preview(s, PreviewDraft{FromProductID: coffee, FromQuantity: "100", FromUnit: "g", ToProductID: croissant}); got.ComesOut != "" {
		t.Errorf("grams into pieces = %+v", got)
	}
	// Refusals.
	for name, c := range map[string]struct {
		d    PreviewDraft
		want error
	}{
		"no quantity":    {PreviewDraft{FromProductID: pack, FromQuantity: "0", FromUnit: "pcs"}, ErrConversionQuantity},
		"no unit":        {PreviewDraft{FromProductID: pack, FromQuantity: "1"}, ErrConversionUnit},
		"into itself":    {PreviewDraft{FromProductID: pack, ToProductID: pack}, ErrConversionSame},
		"unknown card":   {PreviewDraft{FromProductID: uuid(t, orgID)}, access.ErrNotFound},
		"unknown to":     {PreviewDraft{FromProductID: pack, ToProductID: uuid(t, orgID)}, access.ErrNotFound},
		"a product only": {PreviewDraft{FromProductID: productID(t, pool, "Cappuccino")}, ErrConversionNotIngredient},
		"a hidden card":  {PreviewDraft{FromProductID: pack, ToProductID: productID(t, pool, "Old cup")}, ErrConversionNotIngredient},
	} {
		if _, err := PreviewConversion(ctx, pool, s, point, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	// stock.view at the point is needed: inventory there is not enough.
	if _, err := PreviewConversion(ctx, pool, subject(t, pool, counter), uuid(t, soho), PreviewDraft{FromProductID: pack}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with inventory only: %v", err)
	}
	if _, err := PreviewConversion(ctx, pool, s, uuid(t, soho), PreviewDraft{FromProductID: pack}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("at another point: %v", err)
	}
	// Nothing was written.
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type IN ('converted_out', 'converted_in')`); n != 0 {
		t.Errorf("%d conversion movements were written", n)
	}
}
