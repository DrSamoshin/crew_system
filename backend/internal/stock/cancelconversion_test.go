package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Cancelling a conversion (#997). See docs/operations/stock/conversion.md#a-mistake.

// packIntoCoffee enters a pack at 28.00 and converts it into 1000 g of coffee at mira, answering the conversion.
func packIntoCoffee(t *testing.T, pool *pgxpool.Pool, at time.Time) Conversion {
	t.Helper()
	ctx := context.Background()
	s := subject(t, pool, keeper)
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: pack, Quantity: "1", Unit: "pcs",
		Price: "28"}, at); err != nil {
		t.Fatal(err)
	}
	c, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs",
		ToProductID: coffee, ToQuantity: "1000", ToUnit: "g"}, at.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAConversionIsCancelledOnce(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := context.Background()
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	s := subject(t, pool, keeper)
	conv := packIntoCoffee(t, pool, now)
	got, err := CancelConversion(ctx, pool, s, point, conv.ID, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got.CancelledAt == nil || got.CancelledBy != s.UserID || got.From.Quantity != "1.0000" ||
		got.To.Quantity != "1000.0000" || got.Amount != "" {
		t.Errorf("cancelled = %+v", got)
	}
	// Both movements back on the conversion's own day at the figures they had, naming what they cancel.
	var back string
	if err := pool.QueryRow(ctx, `SELECT string_agg(m.type || ' ' || m.quantity::text || ' ' || m.amount::text || ' ' ||
			m.occurred_on::text || ' ' || (c.type = m.type)::text, ', ' ORDER BY m.type)
		FROM stock_movements m JOIN stock_movements c ON c.id = m.cancels_id
		WHERE m.point_id = $1 AND m.type IN ('converted_out', 'converted_in')`, point).Scan(&back); err != nil {
		t.Fatal(err)
	}
	if back != "converted_in -1000.0000 -28.0000 2026-12-27 true, converted_out 1.0000 28.0000 2026-12-27 true" {
		t.Errorf("the cancellation = %s", back)
	}
	// The pack is back at its price; no coffee is left, and it holds no last price.
	if got := stockOf(t, pool, point, pack); got != "28.000000×1.0000" {
		t.Errorf("pack = %s", got)
	}
	if got := stockOf(t, pool, point, coffee); got != "0.028000×0.0000" {
		t.Errorf("coffee = %s", got)
	}
	if _, ok, err := LastPrice(ctx, db.New(pool), point, coffee); err != nil || ok {
		t.Errorf("coffee still has a last price: %v %v", ok, err)
	}
	// Once only; it stays in the history.
	if _, err := CancelConversion(ctx, pool, s, point, conv.ID, now.Add(2*time.Hour)); !errors.Is(err, ErrConversionCancelled) {
		t.Errorf("cancelled twice: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'cancelConversion'
		AND user_id = '`+keeper+`' AND payload::text LIKE '%cancels_id%'`); n != 1 {
		t.Errorf("audit records = %d, want 1", n)
	}
	// Not found: another point, an unknown id, a supply's id.
	if _, err := CancelConversion(ctx, pool, s, point, uuid(t, orgID), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an unknown conversion: %v", err)
	}
	if _, err := CancelConversion(ctx, pool, subject(t, pool, counter), uuid(t, soho), conv.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with inventory only: %v", err)
	}
}

func TestAConversionIsNotCancelledAfterACountOrWhenItsGoodsAreGone(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := context.Background()
	point := uuid(t, mira)
	coffee, flour := productID(t, pool, "Coffee main"), productID(t, pool, "flour")
	s := subject(t, pool, keeper)
	// Half the coffee converted on: what came in is not all available any more.
	conv := packIntoCoffee(t, pool, now)
	if _, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: coffee, FromQuantity: "400", FromUnit: "g",
		ToProductID: flour, ToQuantity: "400", ToUnit: "g"}, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var gone *GoneError
	if _, err := CancelConversion(ctx, pool, s, point, conv.ID, now.Add(2*time.Hour)); !errors.As(err, &gone) ||
		len(gone.Products) != 1 || gone.Products[0].Available != "600.0000" || gone.Products[0].Name != "Coffee main" {
		t.Errorf("goods gone: %v", err)
	}
	// Both products counted since, for its day: refused, each named.
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-27', $3, $3, $4, $4, $4)
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, v.product, v.counted, $4, $4, $4
		FROM i, (VALUES ($2::uuid, 600), ($5::uuid, 0)) AS v (product, counted)`, point, coffee, keeper,
		now.Add(3*time.Hour), productID(t, pool, "Kenya pack")); err != nil {
		t.Fatal(err)
	}
	var counted *OrderProductsError
	if _, err := CancelConversion(ctx, pool, s, point, conv.ID, now.Add(4*time.Hour)); !errors.Is(err, ErrConversionCounted) ||
		!errors.As(err, &counted) || len(counted.Products) != 2 {
		t.Errorf("counted since: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE cancels_id IS NOT NULL`); n != 0 {
		t.Errorf("%d cancellations were written", n)
	}
}
