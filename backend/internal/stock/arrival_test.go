package stock

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A conversion is an arrival, neither used nor sold (#995). See docs/operations/stock/conversion.md#how-it-works
// and balances.md#the-last-price.

func TestAConversionSetsTheLastPriceOfWhatCameIn(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := context.Background()
	q := db.New(pool)
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	s := subject(t, pool, keeper)
	supply := func(product pgtype.UUID, qty, unit, price string, at time.Time) Supply {
		t.Helper()
		got, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: product, Quantity: qty, Unit: unit,
			Price: price}, at)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	last := func(product pgtype.UUID) string {
		t.Helper()
		p, ok, err := LastPrice(ctx, q, point, product)
		if err != nil || !ok {
			t.Fatalf("last price: %v %v", ok, err)
		}
		return p.StringFixed(6)
	}
	// Coffee was bought at 20.00 a kilogram, then the point made some; a pack of 1 kg at 28.00 is then poured in.
	supply(coffee, "1", "kg", "20", now)
	if _, err := pool.Exec(ctx, `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount,
		occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'made', 100, 2, '2026-12-27', $3)`,
		point, coffee, now.Add(30*time.Second)); err != nil {
		t.Fatal(err)
	}
	if made, err := q.LastCameMade(ctx, db.LastCameMadeParams{PointID: point, ProductID: coffee}); err != nil || !made {
		t.Fatalf("before the conversion last came made = %v %v, want true", made, err)
	}
	supply(pack, "1", "pcs", "28", now.Add(time.Minute))
	if _, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs",
		ToProductID: coffee, ToQuantity: "1000", ToUnit: "g"}, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := last(coffee); got != "0.028000" {
		t.Errorf("the last price after the conversion = %s, want 0.028000", got)
	}
	// It came last by the conversion, not by what an order made: the card costs its last price there.
	made, err := q.LastCameMade(ctx, db.LastCameMadeParams{PointID: point, ProductID: coffee})
	if err != nil || made {
		t.Errorf("last came made = %v %v, want false", made, err)
	}
	// A supply after it, cancelled: the conversion is the arrival before, and decides again.
	later := supply(coffee, "1", "kg", "25", now.Add(3*time.Minute))
	if got := last(coffee); got != "0.025000" {
		t.Errorf("the last price after a later supply = %s", got)
	}
	if _, err := CancelSupply(ctx, pool, s, point, later.ID, now.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := last(coffee); got != "0.028000" {
		t.Errorf("the last price after the supply was cancelled = %s, want the conversion's 0.028000", got)
	}
	// Neither movement is used or sold: the month report's ingredients count nothing.
	rows, err := q.MonthIngredients(ctx, db.MonthIngredientsParams{OrgID: uuid(t, orgID),
		FromDay: pgtype.Date{Time: day("2026-12-01"), Valid: true}, ToDay: pgtype.Date{Time: day("2026-12-31"), Valid: true}})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.PointID == point {
			t.Errorf("the month's ingredients at the point = %s, want none", r.Ingredients)
		}
	}
}

func TestAConversionIntoANegativeBatchSetsItsPrice(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := context.Background()
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	s := subject(t, pool, keeper)
	// 300 g of coffee went out before any came: a batch at a price of zero below zero.
	if _, err := pool.Exec(ctx, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0, -300, '0001-01-01', now(), now())`, point, coffee); err != nil {
		t.Fatal(err)
	}
	if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: pack, Quantity: "1", Unit: "pcs",
		Price: "28"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs",
		ToProductID: coffee, ToQuantity: "1000", ToUnit: "g"}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	// The debt is paid at the conversion's price, as a supply pays it: one batch of 700 g at 0.028.
	if got := stockOf(t, pool, point, coffee); got != "0.028000×700.0000" {
		t.Errorf("coffee = %s, want 0.028000×700.0000", got)
	}
}
