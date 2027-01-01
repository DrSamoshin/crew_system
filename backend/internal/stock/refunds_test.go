package stock

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// Ship again and refunds by hand (#927). See docs/operations/selling/refunds.md and
// docs/operations/transfers/shipment-and-receipt.md#statuses.

func TestAnOrderIsShippedAgainAndRefunded(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view")
	point, soho := uuid(t, mira), uuid(t, soho)
	croissant := productID(t, pool, "Croissant")
	for _, sql := range []string{
		`UPDATE points SET orders_shipment = true WHERE id = '` + mira + `'`,
		`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), id, '` + mira + `', 'external', 2.60, '2026-01-01', now(), now() FROM products
			WHERE name = 'Croissant'`,
		`INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at, updated_at)
			SELECT gen_random_uuid(), '` + mira + `', id, 0.5, 30, now(), now(), now() FROM products WHERE name = 'Croissant'`,
	} {
		if _, err := pool.Exec(plain, sql); err != nil {
			t.Fatal(err)
		}
	}
	onHand := func() string {
		t.Helper()
		page, err := ProductAtPoint(ctx, pool, s, point, croissant, now)
		if err != nil {
			t.Fatal(err)
		}
		return page.OnHand
	}
	complete := func(d ShipOrderDraft, payment string) Order {
		t.Helper()
		o, err := OpenShipmentOrder(ctx, pool, s, point, d, now)
		if err != nil {
			t.Fatal(err)
		}
		done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, payment, true, now)
		if err != nil {
			t.Fatal(err)
		}
		return done
	}

	// For Soho: twenty croissants at their cost, 10.00.
	o := complete(ShipOrderDraft{CustomerPointID: soho, NeededOn: day("2026-12-29"),
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "20", Unit: "pcs"}}}, "")
	five := RefundDraft{Lines: []RefundLineDraft{{ProductID: croissant, Quantity: "5", Unit: "pcs", BackInStock: true}}}
	// While its shipment is ready it is neither refunded nor shipped again.
	if _, err := RefundOrder(ctx, pool, s, point, o.ID, five, now); !errors.Is(err, ErrOrderShipmentOpen) {
		t.Errorf("refunded while ready: %v", err)
	}
	if _, err := ShipOrderAgain(ctx, pool, s, point, o.ID, now); !errors.Is(err, ErrOrderNotShippedAgain) {
		t.Errorf("shipped again while ready: %v", err)
	}
	if _, err := CancelShipment(ctx, pool, s, point, o.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	// Cancelled: five come back into stock at the last price, the refund row at its share, 2.50.
	before := onHand()
	got, err := RefundOrder(ctx, pool, s, point, o.ID, five, now)
	if err != nil || len(got.Refunds) != 1 || got.Refunds[0].Quantity != "5.0000" || got.Refunds[0].Total != "2.50" ||
		!got.Refunds[0].BackInStock || got.Refunded != RefundedPartly || got.Brings != "10.00" || got.BringsNow != "7.50" {
		t.Fatalf("refunded = %+v %v", got, err)
	}
	if after := onHand(); before != "10.0000" || after != "15.0000" {
		t.Errorf("croissants on hand = %s, then %s", before, after)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'refund' AND order_id = '`+
		uuidText(o.ID)+`' AND quantity = 5 AND amount = 2.5`); n != 1 {
		t.Errorf("%d refund movements of five at 0.50", n)
	}
	// Never above what is left of a line, a product not on it, or nothing at all.
	for name, d := range map[string]RefundDraft{
		"above what is left": {Lines: []RefundLineDraft{{ProductID: croissant, Quantity: "16", Unit: "pcs"}}},
		"not on the order":   {Lines: []RefundLineDraft{{ProductID: productID(t, pool, "flour"), Quantity: "1", Unit: "g"}}},
		"nothing":            {},
		"a point's delivery": {Delivery: true},
	} {
		if _, err := RefundOrder(ctx, pool, s, point, o.ID, d, now); !errors.Is(err, ErrRefund) {
			t.Errorf("%s: %v", name, err)
		}
	}
	byCash := five
	byCash.Method = PaymentCash
	if _, err := RefundOrder(ctx, pool, s, point, o.ID, byCash, now); !errors.Is(err, ErrRefundMethod) {
		t.Errorf("a point's refund given back in cash: %v", err)
	}
	// Shipped again with what is left; listed as partly refunded.
	again, err := ShipOrderAgain(ctx, pool, s, point, o.ID, now)
	if err != nil || again.ShipmentStatus != ShipmentReady || again.ShipmentID == o.ShipmentID {
		t.Fatalf("shipped again = %+v %v", again, err)
	}
	sh, err := ReadShipment(ctx, pool, s, point, again.ShipmentID, nil, now)
	if err != nil || len(sh.Lines) != 1 || sh.Lines[0].Quantity != "15.0000" {
		t.Errorf("the new shipment = %+v %v", sh, err)
	}
	list, err := Orders(ctx, pool, s, point, "", OrderTypeShipment, true, now)
	if err != nil || len(list) != 1 || list[0].Refunded != RefundedPartly {
		t.Errorf("the list = %+v %v", list, err)
	}
	// On the way it is not refunded either.
	if _, err := SendShipment(ctx, pool, s, point, again.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := RefundOrder(ctx, pool, s, point, o.ID, five, now); !errors.Is(err, ErrOrderShipmentOpen) {
		t.Errorf("refunded while on the way: %v", err)
	}
	// Soho accepts 14 of 15: the system refunds one; the order lists both refunds and nets them out.
	if _, err := ReceiveShipment(ctx, pool, s, soho, again.ShipmentID,
		[]ShipmentLineDraft{{ProductID: croissant, Quantity: "14", Unit: "pcs"}}, now); err != nil {
		t.Fatal(err)
	}
	read, err := ReadOrder(ctx, pool, s, point, o.ID, nil, true, now)
	system := 0
	for _, r := range read.Refunds {
		if r.Quantity == "1.0000" && r.Total == "0.50" && !r.BackInStock {
			system++
		}
	}
	if err != nil || len(read.Refunds) != 2 || system != 1 || len(read.Lines) != 1 || read.Lines[0].Planned != "14.0000" || read.Refunded != RefundedPartly ||
		read.BringsNow != "7.00" {
		t.Errorf("the order once received = %+v %v", read, err)
	}
	// Once another point received it, it is not refunded by hand.
	if _, err := RefundOrder(ctx, pool, s, point, o.ID, RefundDraft{Lines: []RefundLineDraft{{ProductID: croissant,
		Quantity: "1", Unit: "pcs"}}}, now); !errors.Is(err, ErrOrderReceived) {
		t.Errorf("refunded once received: %v", err)
	}

	// For a guest: two at 2.60 and the delivery price, 8.70; not accepted, refunded whole, lost.
	g := complete(ShipOrderDraft{Guest: &Guest{Name: "Anna", Phone: "+100", Address: "Main st 1", DeliveryPrice: "3.5"},
		NeededOn: day("2026-12-29"), Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}}}, "cash")
	if _, err := SendShipment(ctx, pool, s, point, g.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := NotAcceptShipment(ctx, pool, s, point, g.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	// Not accepted, it may be shipped again; that one cancelled, it is refunded.
	g, err = ShipOrderAgain(ctx, pool, s, point, g.ID, now)
	if err != nil || g.ShipmentStatus != ShipmentReady {
		t.Fatalf("a guest's shipped again = %+v %v", g, err)
	}
	if _, err := CancelShipment(ctx, pool, s, point, g.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	before = onHand()
	whole, err := RefundOrder(ctx, pool, s, point, g.ID, RefundDraft{Delivery: true,
		Lines: []RefundLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}}}, now)
	if err != nil || whole.Refunded != RefundedWhole || whole.Brings != "8.70" || whole.BringsNow != "0.00" ||
		whole.DeliveryRefundedOn == nil || len(whole.Refunds) != 1 || whole.Refunds[0].Total != "5.20" ||
		whole.Refunds[0].BackInStock {
		t.Fatalf("refunded whole = %+v %v", whole, err)
	}
	if after := onHand(); after != before {
		t.Errorf("lost goods came back: %s, then %s", before, after)
	}
	if _, err := RefundOrder(ctx, pool, s, point, g.ID, RefundDraft{Delivery: true}, now); !errors.Is(err, ErrRefund) {
		t.Errorf("the delivery price given back twice: %v", err)
	}
	if _, err := ShipOrderAgain(ctx, pool, s, point, g.ID, now); !errors.Is(err, ErrOrderRefundedWhole) {
		t.Errorf("shipped again once refunded whole: %v", err)
	}
	// The money went back the way it came, in one row: the lines and the delivery price (#1364).
	if got := transactionsOf(t, pool, g.ID); got != "payment 8.70 cash 2026-12-27, refund -8.70 cash 2026-12-27" {
		t.Errorf("the money of the guest's order = %s", got)
	}
	// An order for a point has none, its refunds neither, and its refund says no method.
	if got := transactionsOf(t, pool, o.ID); got != "" {
		t.Errorf("the money of a point's order = %s", got)
	}
	// A guest's delivered order is refunded: one of two, lost.
	delivered := complete(ShipOrderDraft{Guest: &Guest{Name: "Ona", Phone: "+101", Address: "Main st 2",
		DeliveryPrice: "0"}, NeededOn: day("2026-12-29"),
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}}}, "card")
	if _, err := SendShipment(ctx, pool, s, point, delivered.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := DeliverShipment(ctx, pool, s, point, delivered.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	if got, err := RefundOrder(ctx, pool, s, point, delivered.ID, RefundDraft{Lines: []RefundLineDraft{{
		ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, now); err != nil || got.Refunded != RefundedPartly ||
		got.BringsNow != "2.60" {
		t.Errorf("a delivered one refunded = %+v %v", got, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('refundOrder', 'shipOrderAgain')`); n != 5 {
		t.Errorf("%d audit records of refunds and shipping again, want 5", n)
	}
	// With sales (#1123) a guest's order is refunded with sales.edit, not stock.edit, and the reason is kept.
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ola", "point.sales.edit")
	sales := WithSales(ctx)
	one := RefundDraft{Lines: []RefundLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}, Method: PaymentCash, Reason: "Cold"}
	if _, err := RefundOrder(sales, pool, s, point, delivered.ID, one, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a guest's order refunded with stock.edit under sales: %v", err)
	}
	long := one
	long.Reason = strings.Repeat("a", 301)
	if _, err := RefundOrder(sales, pool, seller, point, delivered.ID, long, now); !errors.Is(err, ErrRefundReason) {
		t.Errorf("a long reason: %v", err)
	}
	for _, method := range []string{"", "cheque"} {
		unsaid := one
		unsaid.Method = method
		if _, err := RefundOrder(sales, pool, seller, point, delivered.ID, unsaid, now); !errors.Is(err, ErrRefundMethod) {
			t.Errorf("given back by %q: %v", method, err)
		}
	}
	withDelivery := one
	withDelivery.Delivery = true
	if got, err := RefundOrder(sales, pool, seller, point, delivered.ID, withDelivery, now); err != nil ||
		got.Refunded != RefundedWhole || got.BringsNow != "0.00" || got.DeliveryRefundedOn == nil {
		t.Errorf("refunded with sales.edit = %+v %v", got, err)
	}
	if _, err := RefundOrder(sales, pool, seller, point, delivered.ID, RefundDraft{Delivery: true,
		Method: PaymentCash}, now); !errors.Is(err, ErrRefund) {
		t.Errorf("the delivery price given back twice with sales.edit: %v", err)
	}
	// So does an order for another point (#1367), which takes no method: nobody paid it.
	if _, err := RefundOrder(sales, pool, s, point, o.ID, one, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an order for a point refunded with stock.edit under sales: %v", err)
	}
	if _, err := RefundOrder(sales, pool, seller, point, o.ID, one, now); !errors.Is(err, ErrRefundMethod) {
		t.Errorf("an order for a point refunded with sales.edit: %v", err)
	}
	var reason string
	if err := pool.QueryRow(plain, `SELECT refund_reason FROM order_lines WHERE order_id = $1 AND is_refund
		AND refund_reason IS NOT NULL`, delivered.ID).Scan(&reason); err != nil || reason != "Cold" {
		t.Errorf("the reason = %q %v", reason, err)
	}
}
