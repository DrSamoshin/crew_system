package stock

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Limits and low in the stock of a point (#1017). See docs/operations/supply/restocking.md#low.

// A product is low when what is available is below its minimum, never without limits.
func TestLowIsAvailableBelowTheMinimum(t *testing.T) {
	id := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	limits := map[pgtype.UUID]Limits{id: {Minimum: "10.0000", UpTo: "40.0000"}}
	for available, want := range map[string]bool{"9.9999": true, "10.0000": false, "-5.0000": true, "40.0000": false} {
		b := Balance{Card: StockCard{ID: id}, Available: available}
		if err := withLimits(&b, limits); err != nil || b.Low != want || b.Limits == nil || b.Limits.Minimum != "10.0000" {
			t.Errorf("available %s: low %v limits %+v %v, want low %v", available, b.Low, b.Limits, err, want)
		}
	}
	b := Balance{Card: StockCard{ID: pgtype.UUID{Bytes: [16]byte{2}, Valid: true}}, Available: "-5.0000"}
	if err := withLimits(&b, limits); err != nil || b.Low || b.Limits != nil {
		t.Errorf("without limits: low %v limits %+v %v", b.Low, b.Limits, err)
	}
}

func TestLimitsAndLowInTheStockOfAPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	buyerOf := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.purchasing.edit")
	reader := subject(t, pool, keeper)
	point := uuid(t, mira)
	flour, croissant, oldCup := productID(t, pool, "flour"), productID(t, pool, "Croissant"), productID(t, pool, "Old cup")
	for product, quantity := range map[pgtype.UUID]string{flour: "8000", croissant: "50"} {
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: product, Type: MoveSupply, Day: day("2026-12-27")},
			dec(quantity), dec("0.01"), nil, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, l := range []struct {
		product     pgtype.UUID
		minimum, up string
	}{{flour, "10000", "40000"}, {croissant, "10", "20"}, {oldCup, "1", "2"}} {
		if _, err := SetLimits(ctx, pool, buyerOf, point, l.product, strp(l.minimum), strp(l.up), now); err != nil {
			t.Fatal(err)
		}
	}

	// With the flag off the balances are as before: no limits, nothing low, nothing added.
	before, err := PointStock(ctx, pool, reader, point, now)
	if err != nil {
		t.Fatal(err)
	}
	if before.Low != 0 || len(before.Products) != 2 {
		t.Errorf("off: low %d, %d products, want 0 and 2", before.Low, len(before.Products))
	}
	for _, b := range before.Products {
		if b.Limits != nil || b.Low {
			t.Errorf("off: %s carries limits %+v low %v", b.Card.Name, b.Limits, b.Low)
		}
	}

	on := WithLimits(ctx)
	got, err := PointStock(on, pool, reader, point, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Low != 2 {
		t.Errorf("low = %d, want 2", got.Low)
	}
	var order []string
	for _, b := range got.Products {
		order = append(order, b.Card.Name)
		if b.Limits == nil {
			t.Errorf("%s carries no limits", b.Card.Name)
		}
	}
	// What is low follows what is below zero; a product with limits and nothing here is low too.
	if len(order) != 3 || order[0] != "flour" || order[1] != "Old cup" || order[2] != "Croissant" {
		t.Fatalf("order = %v, want flour, Old cup, Croissant", order)
	}
	if b := got.Products[0]; !b.Low || b.Available != "8000.0000" || b.Limits.Minimum != "10000.0000" ||
		b.Limits.UpTo != "40000.0000" {
		t.Errorf("flour = %+v %+v", b, b.Limits)
	}
	if b := got.Products[1]; !b.Low || b.OnHand != "0.0000" || b.Available != "0.0000" {
		t.Errorf("Old cup = %+v", b)
	}
	if b := got.Products[2]; b.Low || b.Limits.Minimum != "10.0000" {
		t.Errorf("Croissant = %+v %+v", b, b.Limits)
	}

	// A product at a point carries them too, read with stock.view.
	p, err := ProductAtPoint(on, pool, reader, point, flour, now)
	if err != nil || p.Limits == nil || p.Limits.UpTo != "40000.0000" || !p.Low {
		t.Errorf("flour at the point = %+v %v", p.Balance, err)
	}
	if err := RemoveLimits(ctx, pool, buyerOf, point, flour, now); err != nil {
		t.Fatal(err)
	}
	p, err = ProductAtPoint(on, pool, reader, point, flour, now)
	if err != nil || p.Limits != nil || p.Low {
		t.Errorf("flour without limits = %+v %v", p.Balance, err)
	}
	if p, err = ProductAtPoint(ctx, pool, reader, point, croissant, now); err != nil || p.Limits != nil {
		t.Errorf("croissant with the flag off = %+v %v", p.Balance, err)
	}
}
