package stock

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The rate of a guest's line (#1321). See docs/operations/economics/point-economics.md#vat.
func TestAGuestsLineKeepsTheRateItWasSoldWith(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool) // from December 2026, 21%
	toStock(t, pool)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_on_site = true WHERE id = $1`, mira)
	exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, is_active, vat_rate, created_at,
		updated_at) SELECT gen_random_uuid(), $1, c.id, v.name, 'pcs', false, true, true, v.rate, now(), now()
		FROM product_categories c, (VALUES ('Tea', 9), ('Book', 0)) AS v (name, rate) WHERE c.org_id = $1`, orgID)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $1, 'external', 2, '2026-01-01', now(), now()
		FROM products p WHERE p.name IN ('Croissant', 'Tea', 'Book')`, mira)
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	draft := SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash}
	for _, name := range []string{"Croissant", "Tea", "Book"} {
		draft.Lines = append(draft.Lines, SaleLineDraft{ProductID: productID(t, pool, name), Quantity: "1", Unit: "pcs"})
	}
	sell := func(ctx context.Context, on time.Time) SaleOrder {
		t.Helper()
		o, err := CreateSaleOrder(ctx, pool, seller, uuid(t, mira), draft, on)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	rates := func(order pgtype.UUID) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT string_agg(COALESCE(vat_rate::text, '-'), ' ' ORDER BY position, is_refund)
			FROM order_lines WHERE order_id = $1`, order).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	on := WithVAT(ctx)
	december := sell(on, now)
	if got := rates(december.ID); got != "21.00 9.00 0.00" {
		t.Errorf("in December: %s, want the organisation's, the product's own and none", got)
	}
	if got := rates(sell(on, now.AddDate(0, -1, 0)).ID); got != "- - -" {
		t.Errorf("before VAT was paid: %s", got)
	}
	if got := rates(sell(ctx, now).ID); got != "- - -" {
		t.Errorf("without the feature: %s", got)
	}

	// A later change moves no past sale, and a refund goes by the rate of its line.
	exec(`UPDATE products SET vat_rate = 5 WHERE name IN ('Croissant', 'Tea')`)
	quantity, err := numeric(dec("1"), 4)
	if err != nil {
		t.Fatal(err)
	}
	total, err := numeric(dec("2"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.New(pool).InsertRefundLine(ctx, db.InsertRefundLineParams{Quantity: quantity, Total: total,
		RefundedOn: pgtype.Date{Time: day("2026-12-28"), Valid: true}, Now: ts(now), OriginalID: december.Lines[1].ID}); err != nil {
		t.Fatal(err)
	}
	if got := rates(december.ID); got != "21.00 9.00 9.00 0.00" {
		t.Errorf("after the change and a refund: %s", got)
	}
	if got := rates(sell(on, now).ID); got != "5.00 5.00 0.00" {
		t.Errorf("the next sale: %s", got)
	}
}
