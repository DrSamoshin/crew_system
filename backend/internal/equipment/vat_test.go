package equipment

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/economics"
)

// The rates of an item (#1319): of its price by the date bought, of its sale price by the date out of use; the whole
// sale price is taken off the rest.
func TestTheVATRatesOfAnItem(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	if _, err := pool.Exec(ctx, `INSERT INTO org_vat (id, org_id, starts_on, pays, rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2027-01-01', true, 21, now(), now())`, orgID); err != nil {
		t.Fatal(err)
	}
	given := func(r string) economics.Entry { return economics.Entry{On: true, Rate: &r} }
	none := economics.Entry{On: true}
	b := uuid(t, pointB)
	draft := Draft{Name: "Mixer", PointID: b, BoughtOn: on("2027-01-10"), Price: "1210", UsefulLifeMonths: 60, VAT: none}
	if _, err := Create(ctx, pool, s, draft, now); !errors.Is(err, economics.ErrVATRateMissing) {
		t.Errorf("bought with no rate: %v, want %v", err, economics.ErrVATRateMissing)
	}
	draft.VAT = given("21")
	mixer, err := Create(ctx, pool, s, draft, now)
	if err != nil || mixer.VATRate == nil || mixer.VATRate.StringFixed(2) != "21.00" ||
		mixer.Monthly.StringFixed(2) != "20.17" {
		t.Fatalf("bought = %+v %v, want the write-off of the whole price", mixer, err)
	}

	// Bought before VAT, sold with it: 2400 over 24 months from 1 January 2026, 1200 left after December.
	g := addGrinder(t, pool, pointB)
	sale := OutOfUse{On: on("2027-01-31"), SalePrice: "500", SaleVAT: none}
	if _, err := TakeOutOfUse(ctx, pool, s, g.ID, sale, now); !errors.Is(err, economics.ErrVATRateMissing) {
		t.Errorf("sold with no rate: %v, want %v", err, economics.ErrVATRateMissing)
	}
	sale.SaleVAT = given("21")
	sold, err := TakeOutOfUse(ctx, pool, s, g.ID, sale, now)
	if err != nil || sold.VATRate != nil || sold.SaleVATRate == nil || sold.SaleVATRate.StringFixed(2) != "21.00" {
		t.Fatalf("sold = %+v %v", sold, err)
	}
	item := Item{BoughtOn: sold.BoughtOn, Price: sold.Price, UsefulLifeMonths: sold.UsefulLifeMonths,
		OutOfUseOn: sold.OutOfUseOn, SalePrice: sold.SalePrice}
	if got := Month(item, 2027, time.January); got.StringFixed(2) != "700.00" {
		t.Errorf("written off in January = %s, want 700.00: 1200 left less the whole 500", got)
	}

	c := Correction{Name: "Grinder", BoughtOn: on("2026-01-01"), Price: "2400", UsefulLifeMonths: 24, VAT: none,
		OutOfUseOn: sold.OutOfUseOn, SalePrice: "500", SaleVAT: given("9"),
		Places: []PlaceDraft{{PointID: b, StartsOn: on("2026-01-01")}}}
	fixed, err := Correct(ctx, pool, s, g.ID, c, now)
	if err != nil || fixed.VATRate != nil || fixed.SaleVATRate == nil || fixed.SaleVATRate.StringFixed(2) != "9.00" {
		t.Errorf("the sale corrected = %+v %v", fixed, err)
	}
	c.OutOfUseOn = nil
	if fixed, err = Correct(ctx, pool, s, g.ID, c, now); err != nil || fixed.SaleVATRate != nil {
		t.Errorf("back in use = %+v %v, want no rate of a sale", fixed, err)
	}
	c.VAT = given("21")
	if _, err := Correct(ctx, pool, s, g.ID, c, now); !errors.Is(err, economics.ErrVATNotTaken) {
		t.Errorf("a rate for one bought before VAT: %v, want %v", err, economics.ErrVATNotTaken)
	}
}
