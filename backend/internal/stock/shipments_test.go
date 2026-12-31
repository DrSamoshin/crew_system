package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// Shipments (#808, #911): the road of a completed order. See docs/operations/transfers/shipment-and-receipt.md.

func TestAShipmentFollowsItsCompletedOrder(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	sender, receiver := uuid(t, mira), uuid(t, soho)
	croissant := productID(t, pool, "Croissant")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, mira); err != nil {
		t.Fatal(err)
	}
	supply := func(qty string) {
		t.Helper()
		if _, err := pool.Exec(plain, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.5, $3::numeric, now(), now(), now())
			ON CONFLICT (point_id, product_id, unit_price, internal_price, is_internal, made_price, unit_vat,
				made_vat)
			DO UPDATE SET quantity = stock_balances.quantity + EXCLUDED.quantity`, mira, croissant, qty); err != nil {
			t.Fatal(err)
		}
	}
	supply("20")
	completed := func(qty string) Order {
		t.Helper()
		o, err := OpenShipmentOrder(ctx, pool, s, sender, ShipOrderDraft{CustomerPointID: receiver,
			NeededOn: day("2026-12-29"), Lines: []ShipLineDraft{{ProductID: croissant, Quantity: qty, Unit: "pcs"}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		done, err := CompleteOrder(ctx, pool, s, sender, o.ID, nil, "", true, now)
		if err != nil {
			t.Fatal(err)
		}
		return done
	}
	o := completed("8")
	// The shipment is the order's, ready, with exactly its lines; both points list it.
	out, err := Shipments(ctx, pool, reader, sender, ShipmentOpen, ShipmentOut, now)
	if err != nil || len(out) != 1 || out[0].ID != o.ShipmentID || out[0].OrderID != o.ID || out[0].OrderNumber != o.Number ||
		out[0].CustomerPointName != "Soho" || out[0].Status != ShipmentReady || out[0].NeededOn == nil ||
		len(out[0].Lines) != 1 || out[0].Lines[0].Quantity != "8.0000" {
		t.Fatalf("out of Mira = %+v %v", out, err)
	}
	in, err := Shipments(ctx, pool, reader, receiver, "", ShipmentIn, now)
	if err != nil || len(in) != 1 || in[0].Direction != ShipmentIn {
		t.Errorf("into Soho = %+v %v", in, err)
	}
	// A shipment reserves nothing: its goods left with the order.
	if page, err := ProductAtPoint(ctx, pool, s, sender, croissant, now); err != nil || page.Reserved != "0.0000" ||
		page.OnHand != "12.0000" {
		t.Errorf("croissants at Mira = %+v %v", page.Balance, err)
	}
	// Sent, then cancelled on the way: no goods move and the order stays completed.
	if _, err := SendShipment(ctx, pool, s, sender, o.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := SendShipment(ctx, pool, s, sender, o.ShipmentID, now); !errors.Is(err, ErrShipmentNotReady) {
		t.Errorf("sent twice: %v", err)
	}
	if _, err := CancelShipment(ctx, pool, reader, sender, o.ShipmentID, now); err == nil {
		t.Error("cancelled with stock.view")
	}
	if _, err := CancelShipment(ctx, pool, s, receiver, o.ShipmentID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("cancelled by the receiver: %v", err)
	}
	cancelled, err := CancelShipment(ctx, pool, s, sender, o.ShipmentID, now)
	if err != nil || cancelled.Status != ShipmentCancelled {
		t.Fatalf("cancelled = %+v %v", cancelled, err)
	}
	if page, err := ProductAtPoint(ctx, pool, s, sender, croissant, now); err != nil || page.OnHand != "12.0000" {
		t.Errorf("croissants after the cancellation = %+v %v", page.Balance, err)
	}
	if got, err := ReadOrder(ctx, pool, s, sender, o.ID, nil, true, now); err != nil || got.Status != OrderCompleted ||
		got.ShipmentStatus != ShipmentCancelled {
		t.Errorf("the order = %+v %v", got, err)
	}
	if _, err := CancelShipment(ctx, pool, s, sender, o.ShipmentID, now); !errors.Is(err, ErrShipmentNotOpen) {
		t.Errorf("cancelled twice: %v", err)
	}
	if list, err := Shipments(ctx, pool, reader, sender, ShipmentCancelled, ShipmentBoth, now); err != nil || len(list) != 1 {
		t.Errorf("the cancelled ones = %+v %v", list, err)
	}

	// One on the way for more than a day stands first.
	late := completed("2")
	if _, err := SendShipment(ctx, pool, s, sender, late.ShipmentID, now.Add(-50*time.Hour)); err != nil {
		t.Fatal(err)
	}
	completed("1")
	list, err := Shipments(ctx, pool, reader, sender, ShipmentOpen, ShipmentBoth, now)
	if err != nil || len(list) != 2 || list[0].ID != late.ShipmentID || list[0].DaysWaiting != 2 {
		t.Errorf("the open ones = %+v %v", list, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('sendShipment', 'cancelShipment')`); n != 3 {
		t.Errorf("audit records = %d, want 3", n)
	}
}
