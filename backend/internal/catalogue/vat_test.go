package catalogue

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/economics"
)

// The rate of a product's sales (#1321): given or following the organisation's, and none without the Product mark. See
// docs/operations/economics/point-economics.md#vat.
func TestTheVATOfTheSalesOfAProduct(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	nine, zero, tooMuch := "9", "0", "100.01"
	draft := Draft{Name: "Cola", CategoryID: w.beans.ID, BaseUnit: UnitPiece, Ingredient: true, Sold: true,
		VAT: economics.Entry{On: true, Rate: &nine}}
	p, err := CreateProduct(ctx, w.pool, w.s, draft, now)
	if err != nil {
		t.Fatal(err)
	}
	stored := func() string {
		t.Helper()
		c, err := ReadCard(ctx, w.pool, w.s, p.ID, pgtype.UUID{}, now, noHour)
		if err != nil {
			t.Fatal(err)
		}
		if c.VATRate == nil {
			return "follows"
		}
		return c.VATRate.StringFixed(2)
	}
	if got := stored(); got != "9.00" || p.VATRate == nil {
		t.Errorf("added = %s", got)
	}
	for _, c := range []struct {
		what   string
		change func(*Draft)
		want   string
	}{
		{"no VAT", func(d *Draft) { d.VAT.Rate = &zero }, "0.00"},
		{"with the feature off", func(d *Draft) { d.VAT = economics.Entry{} }, "0.00"},
		{"none given", func(d *Draft) { d.VAT.Rate = nil }, "follows"},
		{"given again", func(*Draft) {}, "9.00"},
		{"not sold", func(d *Draft) { d.Sold = false }, "follows"},
	} {
		d := draft
		c.change(&d)
		if _, err := UpdateProduct(ctx, w.pool, w.s, p.ID, d, now); err != nil {
			t.Fatalf("%s: %v", c.what, err)
		}
		if got := stored(); got != c.want {
			t.Errorf("%s: %s, want %s", c.what, got, c.want)
		}
	}
	draft.VAT.Rate = &tooMuch
	if _, err := UpdateProduct(ctx, w.pool, w.s, p.ID, draft, now); !errors.Is(err, economics.ErrRate) {
		t.Errorf("above 100: %v", err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records WHERE action = $1
		AND payload->'after'->(target_type || '/' || target_id::text)->>'vat_rate' = '9.00'`, ActionCreateProduct); n != 1 {
		t.Errorf("%d records of the rate, want 1", n)
	}
}
