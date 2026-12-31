package catalogue

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

// What the lists are searched and filtered by (#1334). See
// docs/operations/catalog/product-fields.md#finding-by-a-field.

func TestWhatCardsHaveInTheFieldsOfTheirCategory(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	country := w.field("Country", FieldMany, "", w.beans)
	roast := w.field("Roast", FieldOne, "", w.beans)
	height := w.field("Grown at", FieldNumber, "m", w.beans)
	if err := AddCategoryField(ctx, w.pool, w.s, w.drip.ID, country.ID, now); err != nil {
		t.Fatal(err)
	}
	kenya, brazil, filter := w.option(country, "Kenya"), w.option(country, "Brazil"), w.option(roast, "Filter")
	if err := OrderCategoryFields(ctx, w.pool, w.s, w.beans.ID, []pgtype.UUID{height.ID, country.ID, roast.ID}, now); err != nil {
		t.Fatal(err)
	}
	blend, bags, empty := w.product("Blend", w.beans), w.product("Bags", w.drip), w.product("Empty", w.beans)
	for _, p := range []Product{blend, bags} {
		w.gives(p, country, kenya)
		w.gives(p, country, brazil)
		// Drip bags have no Roast: the value is kept unseen.
		w.gives(p, roast, filter)
	}
	w.number(blend, height, "1900")

	filled, err := FilledFields(ctx, w.pool, []pgtype.UUID{blend.ID, bags.ID, empty.ID})
	if err != nil {
		t.Fatal(err)
	}
	line := func(p Product) string { return filledLine(CategoryProduct{Fields: filled[p.ID]}) }
	if got := line(blend); got != "1900.0000m · Brazil,Kenya · Filter" {
		t.Errorf("the blend has %s", got)
	}
	if got := line(bags); got != "Brazil,Kenya" {
		t.Errorf("the drip bags have %s", got)
	}
	if got := line(empty); got != "" {
		t.Errorf("the empty one has %s", got)
	}
	if got := filled[blend.ID][1].Values[0].ID; got != brazil {
		t.Errorf("the id of Brazil = %v, want %v", got, brazil)
	}

	fields, err := FieldsOfCategories(ctx, w.pool, []pgtype.UUID{w.beans.ID, w.drip.ID})
	if err != nil {
		t.Fatal(err)
	}
	of := func(c Category) string {
		var out []string
		for _, f := range fields[c.ID] {
			out = append(out, f.Name+"="+namesOf(f.Options))
		}
		return strings.Join(out, "; ")
	}
	if got := of(w.beans); got != "Grown at=; Country=Brazil,Kenya; Roast=Filter" {
		t.Errorf("the fields of the beans = %s", got)
	}
	if got := of(w.drip); got != "Country=Brazil,Kenya" {
		t.Errorf("the fields of the drip bags = %s", got)
	}
}
