package stock

import (
	"context"
	"errors"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// Deliveries to a guest (#810, #911): the shipment of a completed order for a guest. See
// docs/operations/transfers/shipment-and-receipt.md#delivery-to-a-guest.

func TestADeliveryIsCorrectedDeliveredOrNotAccepted(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view")
	point := uuid(t, mira)
	croissant := productID(t, pool, "Croissant")
	for _, sql := range []string{
		`UPDATE points SET orders_shipment = true WHERE id = '` + mira + `'`,
		`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), id, '` + mira + `', 'external', 2.60, '2026-01-01', now(), now() FROM products
			WHERE name = 'Croissant'`,
		`INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at, updated_at)
			SELECT gen_random_uuid(), '` + mira + `', id, 0.5, 20, now(), now(), now() FROM products WHERE name = 'Croissant'`,
	} {
		if _, err := pool.Exec(plain, sql); err != nil {
			t.Fatal(err)
		}
	}
	delivery := func() Shipment {
		t.Helper()
		o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{Guest: &Guest{Name: "Anna", Phone: "+100",
			Address: "Main st 1", DeliveryPrice: "5"}, NeededOn: day("2026-12-29"), Comment: "Ring",
			Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "3", Unit: "pcs"}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "cash", true, now)
		if err != nil {
			t.Fatal(err)
		}
		sh, err := ReadShipment(ctx, pool, s, point, done.ShipmentID, nil, now)
		if err != nil {
			t.Fatal(err)
		}
		return sh
	}
	onHand := func() string {
		t.Helper()
		page, err := ProductAtPoint(ctx, pool, s, point, croissant, now)
		if err != nil {
			t.Fatal(err)
		}
		return page.OnHand
	}
	d := delivery()
	// What the guest paid is the order's.
	if d.Customer != CustomerGuest || d.PaymentMethod != "cash" || !d.Paid || d.Sum != "12.80" ||
		d.Lines[0].UnitPrice != "2.60" || d.Lines[0].Amount != "7.80" || d.Comment != "Ring" {
		t.Errorf("the delivery = %+v", d)
	}
	// The guest and the comment are corrected on the order while it is ready.
	got, err := ChangeDeliveryGuest(ctx, pool, s, point, d.ID, GuestDraft{Name: "Anna", Phone: "+100",
		Address: "Main st 2", Comment: "Gate"}, now)
	if err != nil || got.GuestAddress != "Main st 2" || got.Comment != "Gate" || got.Sum != "12.80" {
		t.Errorf("corrected = %+v %v", got, err)
	}
	if _, err := ChangeDeliveryGuest(ctx, pool, s, point, d.ID, GuestDraft{Name: " ", Phone: "+100",
		Address: "Main st 2"}, now); !errors.Is(err, ErrOrderCustomer) {
		t.Errorf("a guest without a name: %v", err)
	}
	// Not accepted only once it is on the way; then nothing more is corrected.
	if _, err := NotAcceptShipment(ctx, pool, s, point, d.ID, now); !errors.Is(err, ErrShipmentNotOnTheWay) {
		t.Errorf("not accepted while ready: %v", err)
	}
	if _, err := SendShipment(ctx, pool, s, point, d.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeDeliveryGuest(ctx, pool, s, point, d.ID, GuestDraft{Name: "Anna", Phone: "+100",
		Address: "Main st 3"}, now); !errors.Is(err, ErrShipmentNotReady) {
		t.Errorf("corrected once it left: %v", err)
	}
	before := onHand()
	not, err := NotAcceptShipment(ctx, pool, s, point, d.ID, now)
	if err != nil || not.Status != ShipmentNotAccepted || onHand() != before {
		t.Errorf("not accepted = %+v %v, on hand %s", not, err, onHand())
	}
	if _, err := DeliverShipment(ctx, pool, s, point, d.ID, now); !errors.Is(err, ErrShipmentNotOpen) {
		t.Errorf("delivered once not accepted: %v", err)
	}

	// Another one is delivered while ready: received whole, no movement, no money.
	second := delivery()
	before = onHand()
	moves := countRows(t, pool, `SELECT count(*) FROM stock_movements`)
	got, err = DeliverShipment(ctx, pool, s, point, second.ID, now)
	if err != nil || got.Status != ShipmentReceived || got.Lines[0].Accepted != "3.0000" ||
		got.Since.Format("2006-01-02") != "2026-12-27" {
		t.Errorf("delivered = %+v %v", got, err)
	}
	if onHand() != before || countRows(t, pool, `SELECT count(*) FROM stock_movements`) != moves {
		t.Errorf("a delivery moved stock")
	}
	if _, err := CancelShipment(ctx, pool, s, point, second.ID, now); !errors.Is(err, ErrShipmentNotOpen) {
		t.Errorf("cancelled once delivered: %v", err)
	}
	// Only a guest's delivery is delivered or not accepted.
	toPoint, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: uuid(t, soho),
		NeededOn: day("2026-12-29"), Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	shipped, err := CompleteOrder(ctx, pool, s, point, toPoint.ID, nil, "", true, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SendShipment(ctx, pool, s, point, shipped.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := DeliverShipment(ctx, pool, s, point, shipped.ShipmentID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a shipment to a point delivered: %v", err)
	}
	if _, err := NotAcceptShipment(ctx, pool, s, point, shipped.ShipmentID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a shipment to a point not accepted: %v", err)
	}
	// The not accepted one is listed with the cancelled ones, since the day it was closed.
	closed, err := Shipments(ctx, pool, s, point, ShipmentCancelled, ShipmentBoth, now)
	if err != nil || len(closed) != 1 || closed[0].ID != d.ID || closed[0].Status != ShipmentNotAccepted ||
		closed[0].Since.Format("2006-01-02") != "2026-12-27" {
		t.Errorf("the cancelled ones = %+v %v", closed, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('changeDeliveryGuest',
		'notAcceptShipment', 'deliverShipment')`); n != 3 {
		t.Errorf("audit records = %d, want 3", n)
	}
}
