package catalogue

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// Filling in the fields of a card (#1333). See docs/operations/catalog/product-fields.md.

func (w *fieldsWorld) saves(id pgtype.UUID, name string, c Category, entries ...FieldEntry) error {
	w.t.Helper()
	_, err := UpdateProduct(context.Background(), w.pool, w.s, id, Draft{Name: name, CategoryID: c.ID,
		BaseUnit: UnitPiece, Ingredient: true, Fields: entries}, now)
	return err
}

// filled is what a card has: "Country=Brazil,Ethiopia; (Grown at=1900.0000m)", the unseen in brackets.
func (w *fieldsWorld) filled(id pgtype.UUID) string {
	w.t.Helper()
	c, err := ReadCard(context.Background(), w.pool, w.s, id, pgtype.UUID{}, now, noHour, WithFields())
	if err != nil {
		w.t.Fatal(err)
	}
	var out []string
	for _, f := range c.Fields {
		value := namesOf(f.Values)
		if f.Number != "" {
			value = f.Number + f.Unit
		}
		line := f.Name + "=" + value
		if !f.InCategory {
			line = "(" + line + ")"
		}
		out = append(out, line)
	}
	return strings.Join(out, "; ")
}

func TestACardIsFilledIn(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	country := w.field("Country", FieldMany, "", w.beans)
	roast := w.field("Roast", FieldOne, "", w.beans)
	height := w.field("Grown at", FieldNumber, "m", w.beans)
	brazil := w.option(country, "Brazil")
	if err := AddCategoryField(ctx, w.pool, w.s, w.drip.ID, country.ID, now); err != nil {
		t.Fatal(err)
	}

	p, err := CreateProduct(ctx, w.pool, w.s, Draft{Name: "Blend", CategoryID: w.beans.ID, BaseUnit: UnitPiece,
		Ingredient: true, Fields: []FieldEntry{
			{FieldID: country.ID, OptionIDs: []pgtype.UUID{brazil}, NewValues: []string{" Rwanda ", "RWANDA", "brazil"}},
			{FieldID: roast.ID, NewValues: []string{"Filter"}},
			{FieldID: height.ID, Number: "1900.5"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.filled(p.ID); got != "Country=Brazil,Rwanda; Roast=Filter; Grown at=1900.5000m" {
		t.Errorf("created = %s", got)
	}
	if got := optionLine(w.detail(country)); got != "Brazil:1,Rwanda:1" {
		t.Errorf("the values = %s, want Rwanda once", got)
	}
	// The values are in the record of the card.
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records, jsonb_object_keys(payload->'after') k
		WHERE action = $1 AND k LIKE 'product_field_values%'`, ActionCreateProduct); n != 4 {
		t.Errorf("%d values in the record of the new card, want 4", n)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records, jsonb_object_keys(payload->'after') k
		WHERE action = $1 AND k LIKE 'product_field_options%'`, ActionCreateProduct); n != 2 {
		t.Errorf("%d new values in the record of the new card, want 2", n)
	}

	// One entered meanwhile is taken; a field not named keeps what it has; an entry with nothing empties.
	w.option(roast, "Espresso")
	if err := w.saves(p.ID, "Blend", w.beans, FieldEntry{FieldID: roast.ID, NewValues: []string{"ESPRESSO"}},
		FieldEntry{FieldID: height.ID}); err != nil {
		t.Fatal(err)
	}
	if got := w.filled(p.ID); got != "Country=Brazil,Rwanda; Roast=Espresso; Grown at=" {
		t.Errorf("changed = %s", got)
	}
	// What was replaced and emptied is in the record too.
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records, jsonb_object_keys(payload->'before') k
		WHERE action = $1 AND k LIKE 'product_field_values%'`, ActionUpdateProduct); n != 2 {
		t.Errorf("%d removed values in the record of the change, want 2", n)
	}
	if got := optionLine(w.detail(roast)); got != "Espresso:1,Filter:0" {
		t.Errorf("the values = %s, want no second Espresso", got)
	}

	// Another category keeps the values both have; the others are unseen, and back with their category.
	if err := w.saves(p.ID, "Blend", w.drip); err != nil {
		t.Fatal(err)
	}
	if got := w.filled(p.ID); got != "Country=Brazil,Rwanda; (Roast=Espresso)" {
		t.Errorf("in another category = %s", got)
	}
	if err := w.saves(p.ID, "Blend", w.beans); err != nil {
		t.Fatal(err)
	}
	if got := w.filled(p.ID); got != "Country=Brazil,Rwanda; Roast=Espresso; Grown at=" {
		t.Errorf("back in its category = %s", got)
	}

	// Zero is a number, and saving what is there already records no value.
	zero := FieldEntry{FieldID: height.ID, Number: "0"}
	for range 2 {
		if err := w.saves(p.ID, "Blend", w.beans, zero); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.filled(p.ID); !strings.HasSuffix(got, "Grown at=0.0000m") {
		t.Errorf("zero = %s", got)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records, jsonb_object_keys(payload->'after') k
		WHERE action = $1 AND k LIKE 'product_field_values%'`, ActionUpdateProduct); n != 2 {
		t.Errorf("%d values in the records of the changes, want the roast and the height once each", n)
	}

	fields, err := FieldsToFill(ctx, w.pool, subject(t, w.pool, viewer), w.beans.ID)
	if err != nil || len(fields) != 3 || namesOf(fields[0].Options) != "Brazil,Rwanda" || fields[2].Unit != "m" ||
		len(fields[2].Options) != 0 {
		t.Errorf("the form asks %+v, %v", fields, err)
	}
	if _, err := FieldsToFill(ctx, w.pool, w.s, w.foreign); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("another organisation's category: %v", err)
	}
	if _, err := FieldsToFill(ctx, w.pool, subject(t, w.pool, nobody), w.beans.ID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without catalog.view: %v", err)
	}
}

func TestWhatDoesNotFitAFieldIsRefusedWithTheCard(t *testing.T) {
	w := fieldsFixture(t)
	country := w.field("Country", FieldMany, "", w.beans)
	roast := w.field("Roast", FieldOne, "", w.beans)
	height := w.field("Grown at", FieldNumber, "m", w.beans)
	brazil, filter := w.option(country, "Brazil"), w.option(roast, "Filter")
	p := w.product("Blend", w.beans)
	var theirs pgtype.UUID
	if err := w.pool.QueryRow(context.Background(), `INSERT INTO product_fields (id, org_id, name, kind, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Country', 'one', now(), now()) RETURNING id`, otherID).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	records := count(t, w.pool, `SELECT count(*) FROM audit_records`)
	for what, c := range map[string]struct {
		entry FieldEntry
		want  error
	}{
		"two values of one": {FieldEntry{FieldID: roast.ID, OptionIDs: []pgtype.UUID{filter}, NewValues: []string{"Dark"}},
			ErrFieldValue},
		"a number of a value":            {FieldEntry{FieldID: country.ID, Number: "1"}, ErrFieldValue},
		"a value of a number":            {FieldEntry{FieldID: height.ID, NewValues: []string{"high"}}, ErrFieldValue},
		"below zero":                     {FieldEntry{FieldID: height.ID, Number: "-1"}, ErrFieldValue},
		"five decimals":                  {FieldEntry{FieldID: height.ID, Number: "1.00001"}, ErrFieldValue},
		"too long":                       {FieldEntry{FieldID: country.ID, NewValues: []string{strings.Repeat("a", 101)}}, ErrOptionName},
		"another field's value":          {FieldEntry{FieldID: roast.ID, OptionIDs: []pgtype.UUID{brazil}}, ErrFieldsChanged},
		"another organisation's field":   {FieldEntry{FieldID: theirs, NewValues: []string{"Kenya"}}, ErrFieldsChanged},
		"a new value with a refused one": {FieldEntry{FieldID: country.ID, NewValues: []string{"Kenya", " "}}, ErrOptionName},
	} {
		if err := w.saves(p.ID, "Renamed", w.beans, c.entry); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", what, err, c.want)
		}
	}
	twice := FieldEntry{FieldID: roast.ID}
	if err := w.saves(p.ID, "Renamed", w.beans, twice, twice); !errors.Is(err, ErrFieldValue) {
		t.Errorf("a field given twice: %v", err)
	}
	if got := w.filled(p.ID); got != "Country=; Roast=; Grown at=" {
		t.Errorf("after refusals = %s", got)
	}
	if got := optionLine(w.detail(country)); got != "Brazil:0" {
		t.Errorf("a refused card left a value: %s", got)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records`); n != records {
		t.Errorf("refused cards left %d records", n-records)
	}
}

func TestSimilarCardsAreNotTied(t *testing.T) {
	w := fieldsFixture(t)
	country := w.field("Country", FieldMany, "", w.beans)
	brazil := w.option(country, "Brazil")
	has := FieldEntry{FieldID: country.ID, OptionIDs: []pgtype.UUID{brazil}}
	small, large := w.product("250 g", w.beans), w.product("1 kg", w.beans)
	for _, p := range []Product{small, large} {
		if err := w.saves(p.ID, p.Name, w.beans, has); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.saves(large.ID, "1 kg", w.beans, FieldEntry{FieldID: country.ID, NewValues: []string{"Kenya"}}); err != nil {
		t.Fatal(err)
	}
	if got := w.filled(small.ID) + "; " + w.filled(large.ID); got != "Country=Brazil; Country=Kenya" {
		t.Errorf("after a change of one = %s", got)
	}
}
