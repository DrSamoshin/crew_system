package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// A guest's request may be paid (#1126): with the sales feature it is written down and accepted with
// point.sales.edit, paid at once or when it is accepted; its order is written paid in Sales, passing on the method
// and the day it was paid. A new unpaid one is changed, declined and cancelled freely; a paid one is not. Without
// the feature it works as before. See docs/operations/transfers/requests.md#a-guests-request.
func TestAGuestsRequestMayBePaid(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(plain)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_shipment = true WHERE id = $1`, soho)
	price := func(on, amount string) {
		t.Helper()
		exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), p.id, $1, 'external', $2::numeric, $3, now(), now()
			FROM products p WHERE p.name = 'Croissant'`, soho, amount, on)
	}
	price("2026-01-01", "2.60")
	point := uuid(t, soho)
	croissant := productID(t, pool, "Croissant")
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Ola", "point.stock.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Mia", "point.sales.view")
	draft := func(method string) GuestDraft {
		return GuestDraft{Name: "Anna", Phone: "+100", Address: "Main st 1", DeliveryPrice: "5",
			NeededOn: day("2026-12-29"), Comment: "Ring twice", PaymentMethod: method,
			Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "3", Unit: "pcs"}}}
	}
	orderOf := func(requestID pgtype.UUID) pgtype.UUID {
		t.Helper()
		var id pgtype.UUID
		if err := pool.QueryRow(plain, `SELECT id FROM orders WHERE request_id = $1`, requestID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	// What a guest is offered and the request itself, with sales.edit alone; sales.view does neither.
	if got, err := GuestProducts(ctx, pool, seller, point, now); err != nil || len(got) != 1 {
		t.Errorf("offered with sales.edit = %+v %v", got, err)
	}
	if _, err := GuestProducts(ctx, pool, reader, point, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("offered with sales.view: %v", err)
	}
	if _, err := CreateGuestRequest(ctx, pool, reader, point, draft(""), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("written down with sales.view: %v", err)
	}
	if _, err := CreateGuestRequest(ctx, pool, seller, point, draft("cheque"), now); !errors.Is(err, ErrRequestPaymentMethod) {
		t.Errorf("paid by cheque: %v", err)
	}

	// Paid at once, on the 27th: it is not changed, cancelled or declined.
	paid, err := CreateGuestRequest(ctx, pool, seller, point, draft(PaymentCard), now)
	if err != nil {
		t.Fatal(err)
	}
	if paid.PaymentMethod != PaymentCard || paid.PaidOn == nil || paid.PaidOn.Format(time.DateOnly) != "2026-12-27" ||
		paid.Status != RequestNew || paid.Sum != "12.80" {
		t.Errorf("the paid request = %+v", paid)
	}
	if _, err := ChangeGuestRequest(ctx, pool, seller, point, paid.ID, draft(""), now); !errors.Is(err, ErrRequestPaid) {
		t.Errorf("a paid request changed: %v", err)
	}
	if _, err := CancelRequest(ctx, pool, seller, point, paid.ID, now); !errors.Is(err, ErrRequestPaid) {
		t.Errorf("a paid request cancelled: %v", err)
	}
	if _, err := DeclineRequest(ctx, pool, seller, point, paid.ID, "", now); !errors.Is(err, ErrRequestPaid) {
		t.Errorf("a paid request declined: %v", err)
	}
	// Accepted on the 28th, when the price has changed: its order is written paid with the card on the 27th, in
	// progress in Sales, the line at the price it was added at.
	price("2026-12-28", "3.00")
	next := now.Add(24 * time.Hour)
	accepted, err := AcceptRequest(ctx, pool, seller, point, paid.ID, PaymentCash, next)
	if err != nil {
		t.Fatal(err)
	}
	if accepted.Status != RequestAccepted || !accepted.OrderID.Valid || accepted.PaymentMethod != PaymentCard {
		t.Errorf("accepted = %+v", accepted)
	}
	o, err := ReadSaleOrder(ctx, pool, seller, point, orderOf(paid.ID), next)
	if err != nil {
		t.Fatal(err)
	}
	if o.Type != OrderTypeShipment || o.Status != OrderOpen || o.PaymentMethod != PaymentCard ||
		o.PaidOn.Format(time.DateOnly) != "2026-12-27" || o.Day.Format(time.DateOnly) != "2026-12-28" ||
		o.Total != "12.80" || o.GuestName != "Anna" || o.GuestPhone != "+100" || o.GuestAddress != "Main st 1" ||
		o.DeliveryPrice != "5.00" || o.Comment != "Ring twice" || o.NeededOn == nil ||
		o.NeededOn.Format(time.DateOnly) != "2026-12-29" {
		t.Errorf("its order = %+v", o)
	}
	if len(o.Lines) != 1 || o.Lines[0].Name != "Croissant" || o.Lines[0].UnitPrice != "2.60" ||
		o.Lines[0].Total != "7.80" || o.Lines[0].Quantity != "3.0000" {
		t.Errorf("its lines = %+v", o.Lines)
	}
	list, err := SaleOrders(ctx, pool, seller, point, next)
	if err != nil || len(list) != 1 || list[0].ID != o.ID {
		t.Errorf("in progress = %+v %v", list, err)
	}

	// With sales a guest's request is Sales' alone: stock.edit no longer writes one down or accepts one.
	if _, err := CreateGuestRequest(ctx, pool, keeper, point, draft(""), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("written down with stock.edit and sales on: %v", err)
	}
	// Unpaid: changed freely, then accepted with the method asked, paid on accepting.
	unpaid, err := CreateGuestRequest(ctx, pool, seller, point, draft(""), now)
	if err != nil || unpaid.PaymentMethod != "" || unpaid.PaidOn != nil {
		t.Fatalf("the unpaid request = %+v %v", unpaid, err)
	}
	changed := draft("")
	changed.Lines[0].Quantity = "2"
	if got, err := ChangeGuestRequest(ctx, pool, seller, point, unpaid.ID, changed, now); err != nil || got.Sum != "10.20" {
		t.Errorf("an unpaid request changed = %+v %v", got, err)
	}
	if _, err := AcceptRequest(ctx, pool, keeper, point, unpaid.ID, PaymentCash, next); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("accepted with stock.edit and sales on: %v", err)
	}
	if _, err := AcceptRequest(ctx, pool, seller, point, unpaid.ID, "", next); !errors.Is(err, ErrRequestPaymentMethod) {
		t.Errorf("accepted without a method: %v", err)
	}
	got, err := AcceptRequest(ctx, pool, seller, point, unpaid.ID, PaymentCash, next)
	if err != nil || got.PaymentMethod != PaymentCash || got.PaidOn == nil ||
		got.PaidOn.Format(time.DateOnly) != "2026-12-28" || got.Status != RequestAccepted {
		t.Errorf("accepted and paid = %+v %v", got, err)
	}
	if o, err := ReadSaleOrder(ctx, pool, seller, point, orderOf(unpaid.ID), next); err != nil ||
		o.PaymentMethod != PaymentCash || o.PaidOn.Format(time.DateOnly) != "2026-12-28" || o.Total != "10.20" {
		t.Errorf("its order = %+v %v", o, err)
	}

	// Unpaid ones are cancelled and declined with sales.edit.
	for name, act := range map[string]func(pgtype.UUID) (Request, error){
		"cancelled": func(id pgtype.UUID) (Request, error) { return CancelRequest(ctx, pool, seller, point, id, now) },
		"declined": func(id pgtype.UUID) (Request, error) {
			return DeclineRequest(ctx, pool, seller, point, id, "No courier", now)
		},
	} {
		r, err := CreateGuestRequest(ctx, pool, seller, point, draft(""), now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := act(r.ID); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	// Without the feature: sales.edit does nothing, no method is kept, and accepting opens an order in Stock,
	// unpaid until it is completed.
	if _, err := CreateGuestRequest(plain, pool, seller, point, draft(""), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("written down with sales.edit and sales off: %v", err)
	}
	old, err := CreateGuestRequest(plain, pool, keeper, point, draft(PaymentCard), now)
	if err != nil || old.PaymentMethod != "" || old.PaidOn != nil {
		t.Fatalf("written down with sales off = %+v %v", old, err)
	}
	if _, err := AcceptRequest(plain, pool, keeper, point, old.ID, PaymentCard, now); err != nil {
		t.Fatal(err)
	}
	var unpaidOrder bool
	if err := pool.QueryRow(plain, `SELECT NOT EXISTS (SELECT FROM order_transactions t WHERE t.order_id = o.id)
		FROM orders o WHERE o.request_id = $1`,
		old.ID).Scan(&unpaidOrder); err != nil || !unpaidOrder {
		t.Errorf("the order of a request with sales off is unpaid: %v %v", unpaidOrder, err)
	}
}
