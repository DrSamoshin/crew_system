package stock

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Conversions in the movements of a product at a point (#998). See docs/web/stock.md#balances.

func conversionMovement(t *testing.T, got ProductStock, kind string, cancels bool) MovementRow {
	t.Helper()
	for _, m := range got.Movements {
		if m.Type == kind && m.CancelsID.Valid == cancels {
			return m
		}
	}
	t.Fatalf("no %s (cancels %v) among %+v", kind, cancels, got.Movements)
	return MovementRow{}
}

func TestAProductAtAPointShowsItsConversions(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := WithConversions(context.Background())
	point := uuid(t, mira)
	pack, coffee, flour := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main"), productID(t, pool, "flour")
	s := subject(t, pool, keeper)
	conv := packIntoCoffee(t, pool, now)
	read := func(product pgtype.UUID) ProductStock {
		t.Helper()
		got, err := ProductAtPoint(ctx, pool, s, point, product, now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// At the pack: converted into coffee, 1000 g; at the coffee: converted from the pack, 1 pc. Both cancellable.
	out := conversionMovement(t, read(pack), MoveConvertedOut, false)
	if c := out.Conversion; c == nil || c.ID != conv.ID || c.ProductID != coffee || c.ProductName != "Coffee main" ||
		c.Quantity != "1000.0000" || c.BaseUnit != "g" || !c.Cancellable || c.NotCancellable != "" {
		t.Errorf("at the pack = %+v", out.Conversion)
	}
	if out.Amount != "" {
		t.Errorf("an amount without prices.view: %s", out.Amount)
	}
	in := conversionMovement(t, read(coffee), MoveConvertedIn, false)
	if c := in.Conversion; c == nil || c.ID != conv.ID || c.ProductID != pack || c.Quantity != "1.0000" ||
		c.BaseUnit != "pcs" || !c.Cancellable {
		t.Errorf("at the coffee = %+v", in.Conversion)
	}
	// Some of the coffee converted on: not all available any more.
	next, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: coffee, FromQuantity: "100", FromUnit: "g",
		ToProductID: flour, ToQuantity: "100", ToUnit: "g"}, now.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if c := conversionMovement(t, read(pack), MoveConvertedOut, false).Conversion; c == nil || c.Cancellable ||
		c.NotCancellable != NotCancellableGone {
		t.Errorf("goods gone = %+v", c)
	}
	// The later one cancelled: it and its cancellation read as a cancelled supply does.
	if _, err := CancelConversion(ctx, pool, s, point, next.ID, now.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	flourStock := read(flour)
	cancelled := conversionMovement(t, flourStock, MoveConvertedIn, false)
	if cancelled.CancelledAt == nil || cancelled.CancelledBy != s.UserID || cancelled.Conversion == nil ||
		cancelled.Conversion.NotCancellable != NotCancellableCancelled {
		t.Errorf("cancelled = %+v %+v", cancelled, cancelled.Conversion)
	}
	if back := conversionMovement(t, flourStock, MoveConvertedIn, true); back.Conversion != nil || back.CancelsID != cancelled.ID {
		t.Errorf("its cancellation = %+v", back)
	}
	// The first is cancellable again; a count of either product since makes it not.
	if c := conversionMovement(t, read(coffee), MoveConvertedIn, false).Conversion; c == nil || !c.Cancellable {
		t.Errorf("after the other was cancelled = %+v", c)
	}
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-27', $3, $3, $4, $4, $4)
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 0, $4, $4, $4 FROM i`, point, pack, keeper, now.Add(4*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if c := conversionMovement(t, read(coffee), MoveConvertedIn, false).Conversion; c == nil || c.Cancellable ||
		c.NotCancellable != NotCancellableCounted {
		t.Errorf("counted since = %+v", c)
	}
	// With prices.view the amounts are there.
	got, err := ProductAtPoint(ctx, pool, pricer(t, pool), point, pack, now.Add(5*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if m := conversionMovement(t, got, MoveConvertedOut, false); m.Amount != "-28.00" {
		t.Errorf("the amount with prices.view = %s", m.Amount)
	}
}

func TestWithoutTheFeatureMovementsShowNoConversion(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	packIntoCoffee(t, pool, now)
	got, err := ProductAtPoint(context.Background(), pool, subject(t, pool, keeper), uuid(t, mira),
		productID(t, pool, "Kenya pack"), now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if m := conversionMovement(t, got, MoveConvertedOut, false); m.Conversion != nil {
		t.Errorf("a conversion without the feature: %+v", m.Conversion)
	}
}
