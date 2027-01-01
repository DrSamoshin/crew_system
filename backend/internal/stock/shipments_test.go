package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Shipments (#808, #911): the road of a completed order. See docs/operations/transfers/shipment-and-receipt.md.

func TestAShipmentFollowsItsCompletedOrder(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view",
		"point.sales.view")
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
	completed := func(qty, needed string) Order {
		t.Helper()
		o, err := OpenShipmentOrder(ctx, pool, s, sender, ShipOrderDraft{CustomerPointID: receiver,
			NeededOn: day(needed), Lines: []ShipLineDraft{{ProductID: croissant, Quantity: qty, Unit: "pcs"}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		done, err := CompleteOrder(ctx, pool, s, sender, o.ID, nil, "", true, now)
		if err != nil {
			t.Fatal(err)
		}
		return done
	}
	o := completed("8", "2026-12-29")
	// The shipment is the order's, ready, with exactly its lines; both points list it.
	leaving, err := SaleShipments(ctx, pool, reader, sender, now)
	out := leaving.Shipments
	if err != nil || len(out) != 1 || out[0].ID != o.ShipmentID || out[0].OrderID != o.ID || out[0].OrderNumber != o.Number ||
		out[0].CustomerPointName != "Soho" || out[0].Status != ShipmentReady || out[0].NeededOn == nil ||
		!out[0].SinceAt.Equal(now) || !out[0].OrderDay.Equal(o.Day) || leaving.Timezone == "" ||
		len(out[0].Lines) != 1 || out[0].Lines[0].Quantity != "8.0000" {
		t.Fatalf("out of Mira = %+v %v", out, err)
	}
	in, err := Shipments(ctx, pool, reader, receiver, "", now)
	if err != nil || len(in.Shipments) != 1 || in.Shipments[0].Direction != ShipmentIn {
		t.Errorf("into Soho = %+v %v", in, err)
	}
	// What leaves a point is not in its Stock, and what comes to it is not in its Sales.
	if got, err := Shipments(ctx, pool, reader, sender, "", now); err != nil || len(got.Shipments) != 0 {
		t.Errorf("into Mira = %+v %v", got, err)
	}
	if got, err := SaleShipments(ctx, pool, reader, receiver, now); err != nil || len(got.Shipments) != 0 {
		t.Errorf("out of Soho = %+v %v", got, err)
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
	if list, err := Shipments(ctx, pool, reader, receiver, ShipmentCancelled, now); err != nil || len(list.Shipments) != 1 {
		t.Errorf("the cancelled ones = %+v %v", list, err)
	}
	// Ended, it has left the tab of the sender.
	if list, err := SaleShipments(ctx, pool, reader, sender, now); err != nil || len(list.Shipments) != 0 {
		t.Errorf("out of Mira once cancelled = %+v %v", list, err)
	}

	// One on the way for more than a day stands first; then those ready, by the day they are needed; then the rest.
	sent := completed("1", "2026-12-28")
	if _, err := SendShipment(ctx, pool, s, sender, sent.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	farther, nearer := completed("1", "2026-12-31"), completed("1", "2026-12-30")
	late := completed("2", "2027-01-02")
	if _, err := SendShipment(ctx, pool, s, sender, late.ShipmentID, now.Add(-50*time.Hour)); err != nil {
		t.Fatal(err)
	}
	list, err := SaleShipments(ctx, pool, reader, sender, now)
	if err != nil || len(list.Shipments) != 4 || list.Shipments[0].DaysWaiting != 2 {
		t.Fatalf("the open ones = %+v %v", list, err)
	}
	for i, want := range []Order{late, nearer, farther, sent} {
		if list.Shipments[i].ID != want.ShipmentID {
			t.Errorf("place %d is order %d, want order %d", i, list.Shipments[i].OrderNumber, want.Number)
		}
	}
	if in, err := Shipments(ctx, pool, reader, receiver, ShipmentOpen, now); err != nil || len(in.Shipments) != 4 ||
		in.Shipments[0].ID != late.ShipmentID {
		t.Errorf("the open ones into Soho = %+v %v", in, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('sendShipment', 'cancelShipment')`); n != 4 {
		t.Errorf("audit records = %d, want 4", n)
	}
}

// What leaves a point is sales, what comes to it is stock (#1368): sales.view at the sending point sees it, sales.edit
// sends and cancels; stock there gives neither; stock.edit at the receiving point receives. See
// docs/operations/transfers/shipment-and-receipt.md#rights.
func TestWhatLeavesAPointIsSales(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithOrderReserve(plain))
	toStock(t, pool)
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ola", "point.stock.edit", "point.stock.view")
	sender, receiver := uuid(t, mira), uuid(t, soho)
	flour := productID(t, pool, "flour")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, sender); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(plain, db.New(pool), Move{PointID: sender, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("5000"), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	o, err := OpenShipmentOrder(ctx, pool, seller, sender, ShipOrderDraft{CustomerPointID: receiver,
		NeededOn: day("2026-12-29"), Complete: true, Lines: []ShipLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	id := o.ShipmentID
	if list, err := SaleShipments(ctx, pool, reader, sender, now); err != nil || len(list.Shipments) != 1 {
		t.Errorf("seen with sales.view = %+v %v", list, err)
	}
	if got, err := ReadShipment(ctx, pool, reader, sender, id, nil, now); err != nil || got.ID != id {
		t.Errorf("read with sales.view = %+v %v", got, err)
	}
	for name, try := range map[string]func() error{
		"listed with stock": func() error { _, err := SaleShipments(ctx, pool, keeper, sender, now); return err },
		"read with stock":   func() error { _, err := ReadShipment(ctx, pool, keeper, sender, id, nil, now); return err },
		"sent with stock":   func() error { _, err := SendShipment(ctx, pool, keeper, sender, id, now); return err },
		"cancelled with stock": func() error {
			_, err := CancelShipment(ctx, pool, keeper, sender, id, now)
			return err
		},
		"sent with sales.view": func() error { _, err := SendShipment(ctx, pool, reader, sender, id, now); return err },
		"read at the receiver with sales": func() error {
			_, err := ReadShipment(ctx, pool, seller, receiver, id, nil, now)
			return err
		},
		"listed at the receiver with sales": func() error {
			_, err := Shipments(ctx, pool, seller, receiver, "", now)
			return err
		},
		"received with sales": func() error {
			_, err := ReceiveShipment(ctx, pool, seller, receiver, id,
				[]ShipmentLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}, now)
			return err
		},
	} {
		if err := try(); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Shipment switched off with one left there: the point still opens in Sales, or nobody could send it.
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = false WHERE id = $1`, sender); err != nil {
		t.Fatal(err)
	}
	if got, err := SalePoints(ctx, pool, seller); err != nil || len(got) != 1 || got[0].ID != sender || got[0].Shipment {
		t.Errorf("the points while one is left = %+v %v", got, err)
	}
	if got, err := SendShipment(ctx, pool, seller, sender, id, now); err != nil || got.Status != ShipmentOnTheWay {
		t.Errorf("sent with sales.edit = %+v %v", got, err)
	}
	if got, err := ReadShipment(ctx, pool, keeper, receiver, id, nil, now); err != nil || got.Direction != ShipmentIn {
		t.Errorf("read at the receiver with stock = %+v %v", got, err)
	}
	if got, err := ReceiveShipment(ctx, pool, keeper, receiver, id,
		[]ShipmentLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}, now); err != nil || got.Status != ShipmentReceived {
		t.Errorf("received with stock.edit = %+v %v", got, err)
	}
	if _, err := SalePoints(ctx, pool, seller); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the points once it has ended: %v", err)
	}
}
