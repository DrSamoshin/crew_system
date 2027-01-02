package catalogue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
)

// What is inside one piece of a card in pieces, the pack_contents feature (#989): Draft.Contents is
// the feature. See docs/operations/catalog/units.md#what-is-inside-a-pack and products.md#rules.

func TestACardInPiecesSaysWhatIsInsideOne(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	contents := func(id any) string {
		t.Helper()
		var c string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(content_quantity::text, '') || '|' || COALESCE(content_unit, '')
			FROM products WHERE id = $1`, id).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	dairy, err := CreateCategory(ctx, pool, s, "Dairy", now)
	if err != nil {
		t.Fatal(err)
	}
	pack := Draft{Name: "Milk pack", CategoryID: dairy.ID, BaseUnit: UnitPiece, Ingredient: true, Contents: true,
		ContentQuantity: " 1000 ", ContentUnit: UnitMillilitre}
	milk, err := CreateProduct(ctx, pool, s, pack, now)
	if err != nil {
		t.Fatal(err)
	}
	if milk.ContentQuantity != "1000.0000" || milk.ContentUnit != UnitMillilitre {
		t.Errorf("created = %+v", milk)
	}
	if got := contents(milk.ID); got != "1000.0000|ml" {
		t.Errorf("stored %q, want 1000.0000|ml", got)
	}
	// Read back in the list and on the card.
	list, err := Products(ctx, pool, subject(t, pool, viewer), Filter{Kind: KindAll}, now)
	if err != nil || len(list) != 1 || list[0].ContentQuantity != "1000.0000" || list[0].ContentUnit != UnitMillilitre {
		t.Errorf("list = %+v, %v", list, err)
	}
	card, err := ReadCard(ctx, pool, subject(t, pool, viewer), milk.ID, pgtype.UUID{}, now,
		func(context.Context, pgtype.UUID, int, time.Month) (decimal.Decimal, bool, error) {
			return decimal.Zero, false, nil
		})
	if err != nil || card.ContentQuantity != "1000.0000" || card.ContentUnit != UnitMillilitre {
		t.Errorf("card = %+v, %v", card.Product, err)
	}

	// Refused: on a card not in pieces, not above zero, more than four decimals, another unit, one
	// without the other.
	for _, c := range []struct {
		what, base, quantity, unit string
	}{
		{"a card in grams", UnitGram, "250", UnitGram},
		{"zero", UnitPiece, "0", UnitGram},
		{"below zero", UnitPiece, "-1", UnitGram},
		{"five decimals", UnitPiece, "1.00001", UnitGram},
		{"not a number", UnitPiece, "a lot", UnitGram},
		{"an exponent", UnitPiece, "1e3", UnitGram},
		{"too large", UnitPiece, "10000000000", UnitGram},
		{"kilograms", UnitPiece, "1", "kg"},
		{"pieces in a card in millilitres", UnitMillilitre, "6", UnitPiece},
		{"zero pieces", UnitPiece, "0", UnitPiece},
		{"a quantity without a unit", UnitPiece, "330", ""},
		{"a unit without a quantity", UnitPiece, "", UnitMillilitre},
	} {
		d := Draft{Name: "Can", CategoryID: dairy.ID, BaseUnit: c.base, Ingredient: true, Contents: true,
			ContentQuantity: c.quantity, ContentUnit: c.unit}
		if _, err := CreateProduct(ctx, pool, s, d, now); !errors.Is(err, ErrContents) {
			t.Errorf("%s: error %v, want %v", c.what, err, ErrContents)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM products WHERE name = 'Can'`); n != 0 {
		t.Errorf("%d refused cards were written", n)
	}
	// Left empty: none.
	can, err := CreateProduct(ctx, pool, s, Draft{Name: "Can", CategoryID: dairy.ID, BaseUnit: UnitPiece,
		Sold: true, Contents: true}, now)
	if err != nil || can.ContentQuantity != "" || contents(can.ID) != "|" {
		t.Errorf("a card that says nothing: %+v, %v", can, err)
	}

	// Pieces inside a piece: a box of tea holds 20 tea bags (#1402).
	tea, err := CreateProduct(ctx, pool, s, Draft{Name: "Box of tea", CategoryID: dairy.ID, BaseUnit: UnitPiece,
		Ingredient: true, Contents: true, ContentQuantity: "20", ContentUnit: UnitPiece}, now)
	if err != nil || tea.ContentQuantity != "20.0000" || tea.ContentUnit != UnitPiece ||
		contents(tea.ID) != "20.0000|pcs" {
		t.Errorf("a box of 20 pieces: %+v, %v", tea, err)
	}

	// The card is used, so its unit is fixed; what is inside one still changes and is cleared.
	exec(t, pool, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 'internal', 1, '2026-12-01', now(), now())`, milk.ID, vilnius)
	pack.ContentQuantity, pack.ContentUnit = "0.5", UnitGram
	changed, err := UpdateProduct(ctx, pool, s, milk.ID, pack, now)
	if err != nil || changed.ContentQuantity != "0.5000" || changed.ContentUnit != UnitGram ||
		contents(milk.ID) != "0.5000|g" {
		t.Errorf("changed on a card whose unit is fixed: %+v, %v", changed, err)
	}
	pack.ContentQuantity, pack.ContentUnit = "", ""
	if cleared, err := UpdateProduct(ctx, pool, s, milk.ID, pack, now); err != nil || cleared.ContentQuantity != "" ||
		contents(milk.ID) != "|" {
		t.Errorf("cleared: %+v, %v", cleared, err)
	}

	// A card that stops being pieces keeps none: given with the new unit it is refused, and left out
	// it is cleared. Without the feature the columns are not touched.
	box, err := CreateProduct(ctx, pool, s, Draft{Name: "Box", CategoryID: dairy.ID, BaseUnit: UnitPiece,
		Ingredient: true, Contents: true, ContentQuantity: "330", ContentUnit: UnitGram}, now)
	if err != nil {
		t.Fatal(err)
	}
	grams := Draft{Name: "Box", CategoryID: dairy.ID, BaseUnit: UnitGram, Ingredient: true, Contents: true,
		ContentQuantity: "330", ContentUnit: UnitGram}
	if _, err := UpdateProduct(ctx, pool, s, box.ID, grams, now); !errors.Is(err, ErrContents) {
		t.Errorf("contents on a card turned into grams: error %v, want %v", err, ErrContents)
	}
	grams.ContentQuantity, grams.ContentUnit = "", ""
	if _, err := UpdateProduct(ctx, pool, s, box.ID, grams, now); err != nil || contents(box.ID) != "|" {
		t.Errorf("a card turned into grams keeps contents: %q, %v", contents(box.ID), err)
	}
	exec(t, pool, `UPDATE products SET base_unit = 'pcs', content_quantity = 330, content_unit = 'g' WHERE id = $1`,
		box.ID)
	if _, err := UpdateProduct(ctx, pool, s, box.ID, Draft{Name: "Box", CategoryID: dairy.ID, BaseUnit: UnitGram,
		Ingredient: true}, now); err != nil || contents(box.ID) != "330.0000|g" {
		t.Errorf("without the feature the contents changed: %q, %v", contents(box.ID), err)
	}

	// Without the feature nothing is taken and a card in pieces keeps what it says.
	exec(t, pool, `UPDATE products SET base_unit = 'pcs', content_quantity = 330, content_unit = 'g' WHERE id = $1`,
		box.ID)
	if _, err := UpdateProduct(ctx, pool, s, box.ID, Draft{Name: "Box", CategoryID: dairy.ID, BaseUnit: UnitPiece,
		Ingredient: true, ContentQuantity: "1", ContentUnit: UnitMillilitre}, now); err != nil ||
		contents(box.ID) != "330.0000|g" {
		t.Errorf("without the feature: %q, %v", contents(box.ID), err)
	}
	cup, err := CreateProduct(ctx, pool, s, Draft{Name: "Cup", CategoryID: dairy.ID, BaseUnit: UnitPiece,
		Ingredient: true, ContentQuantity: "1", ContentUnit: UnitMillilitre}, now)
	if err != nil || cup.ContentQuantity != "" || contents(cup.ID) != "|" {
		t.Errorf("created without the feature: %+v %q, %v", cup, contents(cup.ID), err)
	}

	// It needs catalog.edit.
	if _, err := UpdateProduct(ctx, pool, subject(t, pool, viewer), milk.ID, pack, now); err == nil {
		t.Error("a reader changed what is inside one")
	}
}

func TestWhatIsInsideOneIsRecorded(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	dairy, err := CreateCategory(ctx, pool, s, "Dairy", now)
	if err != nil {
		t.Fatal(err)
	}
	d := Draft{Name: "Milk pack", CategoryID: dairy.ID, BaseUnit: UnitPiece, Ingredient: true, Contents: true,
		ContentQuantity: "1000", ContentUnit: UnitMillilitre}
	milk, err := CreateProduct(ctx, pool, s, d, now)
	if err != nil {
		t.Fatal(err)
	}
	d.ContentQuantity, d.ContentUnit = "", ""
	if _, err := UpdateProduct(ctx, pool, s, milk.ID, d, now); err != nil {
		t.Fatal(err)
	}
	v, _ := milk.ID.Value()
	key := "products/" + v.(string)
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND org_id = $2
		AND payload->'after'->$3::text->>'content_quantity' = '1000.0000'
		AND payload->'after'->$3::text->>'content_unit' = 'ml'`, ActionCreateProduct, orgID, key); n != 1 {
		t.Errorf("created: %d records, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND org_id = $2
		AND payload->'before'->$3::text->>'content_quantity' = '1000.0000'
		AND payload->'before'->$3::text->>'content_unit' = 'ml'
		AND payload->'after'->$3::text ? 'content_quantity'
		AND payload->'after'->$3::text->>'content_quantity' IS NULL`, ActionUpdateProduct, orgID, key); n != 1 {
		t.Errorf("cleared: %d records, want 1", n)
	}
	// Without the feature the records are as before: no contents.
	d.Contents = false
	if _, err := UpdateProduct(ctx, pool, s, milk.ID, d, now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND org_id = $2
		AND (payload->'after'->$3::text ? 'content_quantity' OR payload->'request' ? 'content_quantity')`,
		ActionUpdateProduct, orgID, key); n != 1 {
		t.Errorf("records with contents: %d, want 1 (the one with the feature)", n)
	}
}
