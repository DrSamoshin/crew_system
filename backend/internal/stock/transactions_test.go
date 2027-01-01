package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The money of guests' orders (#1364). See docs/operations/selling/order-transactions.md.

// transactionsOf is the money of an order in the order it was written, a payment first.
func transactionsOf(t *testing.T, pool *pgxpool.Pool, orderID pgtype.UUID) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(string_agg(type || ' ' || amount::text || ' ' || method
		|| ' ' || occurred_on::text, ', ' ORDER BY type, created_at, occurred_on), '') FROM order_transactions
		WHERE order_id = $1`, orderID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// A payment with the order, one row for each refund by its own method on its own day, none for nothing; what the
// days brought by method; each row in the audit log.
func TestTheMoneyOfAGuestsOrder(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithConsumables(plain))
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_on_site = true, orders_shipment = true WHERE id = $1`, mira)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $1, 'external', CASE WHEN p.name = 'Croissant' THEN 4.10 ELSE 24.80 END,
			'2026-01-01', now(), now() FROM products p WHERE p.name IN ('Croissant', 'Cappuccino')`, mira)
	var free pgtype.UUID
	if err := pool.QueryRow(plain, `INSERT INTO discounts (id, org_id, name, kind, value, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Free', 'percent', 100, true, now(), now()) RETURNING id`, orgID).Scan(&free); err != nil {
		t.Fatal(err)
	}
	point := uuid(t, mira)
	croissant, cappuccino := productID(t, pool, "Croissant"), productID(t, pool, "Cappuccino")
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	lines := []SaleLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}, {ProductID: cappuccino, Quantity: "1", Unit: "pcs"}}
	brought := func(on time.Time, f SaleDayFilter) string {
		t.Helper()
		d, err := ReadSaleDay(ctx, pool, seller, point, f, on)
		if err != nil {
			t.Fatal(err)
		}
		return d.Sum + " " + d.Cash + " " + d.Card + " " + d.Transfer
	}

	// 33.00 by card, 8.20 of it given back in cash three days later: it is taken from the cash of that day.
	o, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCard,
		Lines: lines, Complete: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	later := now.Add(72 * time.Hour)
	got, err := RefundSaleOrder(ctx, pool, seller, point, o.ID, SaleRefundDraft{Method: PaymentCash,
		Lines: []SaleRefundLineDraft{{LineID: o.Lines[0].ID, Quantity: "2", Unit: "pcs"}}}, later)
	if err != nil || len(got.Refunds) != 1 || got.Refunds[0].Method != PaymentCash || got.PaymentMethod != PaymentCard ||
		got.PaidOn.Format(time.DateOnly) != "2026-12-27" || !got.PaidAt.Equal(now) || got.BringsNow != "24.80" {
		t.Fatalf("refunded = %+v %v", got, err)
	}
	// The moment it was paid is its payment's, not the order's own (#1376).
	paidAt := now.Add(5 * time.Minute)
	exec(`UPDATE order_transactions SET created_at = $2 WHERE order_id = $1 AND type = 'payment'`, o.ID, paidAt)
	if got, err := ReadSaleOrder(ctx, pool, seller, point, o.ID, later); err != nil || !got.PaidAt.Equal(paidAt) ||
		!got.CreatedAt.Equal(now) {
		t.Errorf("paid at %v, written at %v, %v", got.PaidAt, got.CreatedAt, err)
	}
	if got := transactionsOf(t, pool, o.ID); got != "payment 33.00 card 2026-12-27, refund -8.20 cash 2026-12-30" {
		t.Errorf("the money = %s", got)
	}
	if got := brought(now, SaleDayFilter{}); got != "33.00 0.00 33.00 0.00" {
		t.Errorf("the day it was paid = %s", got)
	}
	if got := brought(later, SaleDayFilter{}); got != "-8.20 -8.20 0.00 0.00" {
		t.Errorf("the day it was given back = %s", got)
	}
	// The filter is by how the order was paid: its refund goes with it.
	if got := brought(later, SaleDayFilter{Payment: PaymentCard}); got != "-8.20 -8.20 0.00 0.00" {
		t.Errorf("the refunds of orders paid by card = %s", got)
	}
	if got := brought(later, SaleDayFilter{Payment: PaymentCash}); got != "0.00 0.00 0.00 0.00" {
		t.Errorf("the refunds of orders paid in cash = %s", got)
	}
	var recorded int
	if err := pool.QueryRow(plain, `SELECT count(*) FROM order_transactions t JOIN audit_records r ON r.target_id = t.order_id
		WHERE t.order_id = $1 AND t.created_by = r.user_id AND r.payload -> 'after' -> ('order_transactions/' || t.id::text)
			->> 'method' = t.method`, o.ID).Scan(&recorded); err != nil || recorded != 2 {
		t.Errorf("the rows in the audit log = %d %v, want 2", recorded, err)
	}

	// Everything taken off: a payment of zero, and a refund of nothing writes none and has no method.
	gift, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash,
		Lines: lines, DiscountID: free, Complete: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	got, err = RefundSaleOrder(ctx, pool, seller, point, gift.ID, SaleRefundDraft{Method: PaymentCash,
		Lines: []SaleRefundLineDraft{{LineID: gift.Lines[0].ID, Quantity: "1", Unit: "pcs"}}}, now)
	if err != nil || len(got.Refunds) != 1 || got.Refunds[0].Method != "" {
		t.Errorf("a refund of nothing = %+v %v", got, err)
	}
	if got := transactionsOf(t, pool, gift.ID); got != "payment 0.00 cash 2026-12-27" {
		t.Errorf("the money of a gift = %s", got)
	}

	// A delivery: two lines and its price given back together are one row.
	d, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeShipment, PaymentMethod: PaymentTransfer,
		Delivery: &SaleDelivery{Name: "Mantas", Phone: "+370 600", Address: "Gedimino 1", NeededOn: day("2026-12-28"),
			DeliveryPrice: "3.50"}, Lines: lines}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompleteSaleOrder(ctx, pool, seller, point, d.ID, now); err != nil {
		t.Fatal(err)
	}
	var shipment pgtype.UUID
	if err := pool.QueryRow(plain, `SELECT id FROM shipments WHERE order_id = $1`, d.ID).Scan(&shipment); err != nil {
		t.Fatal(err)
	}
	if _, err := CancelShipment(ctx, pool, seller, point, shipment, now); err != nil {
		t.Fatal(err)
	}
	back := RefundDraft{Delivery: true, Lines: []RefundLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"},
		{ProductID: cappuccino, Quantity: "1", Unit: "pcs"}}}
	if _, err := RefundOrder(ctx, pool, seller, point, d.ID, back, now); !errors.Is(err, ErrRefundMethod) {
		t.Errorf("a delivery given back without a method: %v", err)
	}
	back.Method = PaymentCash
	if _, err := RefundOrder(ctx, pool, seller, point, d.ID, back, now); err != nil {
		t.Fatal(err)
	}
	if got := transactionsOf(t, pool, d.ID); got != "payment 36.50 transfer 2026-12-27, refund -32.40 cash 2026-12-27" {
		t.Errorf("the money of a delivery = %s", got)
	}
	// Given back again the same day by another method: each refund says its own.
	back = RefundDraft{Method: PaymentCard, Lines: []RefundLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}
	if _, err := RefundOrder(ctx, pool, seller, point, d.ID, back, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	read, err := ReadSaleOrder(ctx, pool, seller, point, d.ID, now)
	if err != nil || len(read.Refunds) != 3 || read.Refunds[0].Method != PaymentCash ||
		read.Refunds[1].Method != PaymentCash || read.Refunds[2].Method != PaymentCard {
		t.Errorf("its refunds = %+v %v", read.Refunds, err)
	}
}
