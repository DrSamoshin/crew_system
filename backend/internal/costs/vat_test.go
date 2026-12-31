package costs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/economics"
)

// The rate of a cost (#1319): kept as entered, carried through a change and a correction, and never given to a
// recurring cost entered before the organisation paid VAT. The sums stay with VAT.
func TestTheVATRateOfACost(t *testing.T) {
	pool, rent, _ := costsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	if _, err := pool.Exec(ctx, `INSERT INTO org_vat (id, org_id, starts_on, pays, rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2027-01-01', true, 21, now(), now())`, orgID); err != nil {
		t.Fatal(err)
	}
	given := func(r string) economics.Entry { return economics.Entry{On: true, Rate: &r} }
	none := economics.Entry{On: true}
	draft := func(from string, vat economics.Entry) Draft {
		return Draft{PointID: uuid(t, pointB), CategoryID: rent, Name: "Contract", Kind: Recurring, PeriodMonths: 1,
			Amount: "121", VAT: vat, StartsOn: d(from)}
	}
	old, err := CreateCost(ctx, pool, s, draft("2026-06-01", none), now)
	if err != nil || old.VATRate != nil {
		t.Fatalf("before VAT: %+v %v", old, err)
	}
	if _, err := CreateCost(ctx, pool, s, draft("2027-01-01", none), now); !errors.Is(err, economics.ErrVATRateMissing) {
		t.Errorf("without a rate: %v, want %v", err, economics.ErrVATRateMissing)
	}
	c, err := CreateCost(ctx, pool, s, draft("2027-01-01", given("21")), now)
	if err != nil || economics.RateText(c.VATRate) == nil || *economics.RateText(c.VATRate) != "21.00" {
		t.Fatalf("with VAT: %+v %v", c, err)
	}
	m, err := MonthCosts(ctx, pool, s, 2027, time.January, Filter{})
	if err != nil || len(m.Costs) != 2 || m.Total.StringFixed(2) != "242.00" || m.Costs[0].VATRate != nil ||
		m.Costs[1].VATRate == nil {
		t.Errorf("January = %+v %v, want both whole and one rate", m, err)
	}

	// Nor does its date corrected into VAT give it one.
	if _, err := CorrectCost(ctx, pool, s, old.ID, draft("2027-01-01", given("21")), now); !errors.Is(err,
		economics.ErrVATNotTaken) {
		t.Errorf("a rate for the old one moved into VAT: %v, want %v", err, economics.ErrVATNotTaken)
	}
	changed, err := ChangeCost(ctx, pool, s, old.ID, d("2027-02-01"), "150", none, now)
	if err != nil || changed.VATRate != nil {
		t.Errorf("a change of the old one: %+v %v, want no rate", changed, err)
	}
	if _, err := ChangeCost(ctx, pool, s, changed.ID, d("2027-03-01"), "150", given("21"), now); !errors.Is(err,
		economics.ErrVATNotTaken) {
		t.Errorf("a rate for the old one: %v, want %v", err, economics.ErrVATNotTaken)
	}
	if _, err := CorrectCost(ctx, pool, s, changed.ID, draft("2027-02-01", given("21")), now); !errors.Is(err,
		economics.ErrVATNotTaken) {
		t.Errorf("a rate for the old one corrected: %v, want %v", err, economics.ErrVATNotTaken)
	}
	changed, err = ChangeCost(ctx, pool, s, c.ID, d("2027-02-01"), "150", given("9"), now)
	if err != nil || changed.VATRate == nil || changed.VATRate.StringFixed(2) != "9.00" {
		t.Errorf("a change with a rate: %+v %v", changed, err)
	}
	fixed, err := CorrectCost(ctx, pool, s, changed.ID, draft("2027-02-01", given("0")), now)
	if err != nil || fixed.VATRate == nil || !fixed.VATRate.IsZero() {
		t.Errorf("corrected to no VAT: %+v %v", fixed, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM costs WHERE id = $1 AND vat_rate = 0`, changed.ID); n != 1 {
		t.Error("the corrected rate was not kept")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1
		AND payload->'after'->('costs/' || $2::text)->>'vat_rate' = '0.00'`, ActionCorrectCost, uuidText(changed.ID)); n != 1 {
		t.Error("the correction of the rate was not recorded")
	}
}
