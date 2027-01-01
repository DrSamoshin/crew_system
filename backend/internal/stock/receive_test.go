package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Receiving a shipment (#809). See docs/operations/transfers/shipment-and-receipt.md#what-a-receipt-does.

// Receiving the road of an order (#939): the goods enter at the order line's sum; a shortage is refunded on
// the order, not returned. See docs/operations/transfers/shipment-and-receipt.md#what-a-receipt-does and
// docs/operations/selling/refunds.md#accepted-fewer-than-sent.
func TestAReceiptOfAnOrderEntersAtItsSum(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	sender, receiver := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, sender); err != nil {
		t.Fatal(err)
	}
	// Twenty croissants at Mira: materials of 1.20, an internal price of 2.00.
	internal := dec("2")
	if _, err := Put(plain, q, Move{PointID: sender, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-26")},
		dec("20"), dec("1.20"), &internal, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	// And 500 g of flour at 0.002 a gram, with no internal price: it goes at its cost.
	if _, err := Put(plain, q, Move{PointID: sender, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("500"), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	o, err := OpenShipmentOrder(ctx, pool, s, sender, ShipOrderDraft{CustomerPointID: receiver,
		NeededOn: day("2026-12-28"), Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "20", Unit: "pcs"},
			{ProductID: flour, Quantity: "500", Unit: "g"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	done, err := CompleteOrder(ctx, pool, s, sender, o.ID, nil, "", true, now)
	if err != nil || !done.ShipmentID.Valid {
		t.Fatalf("completed = %+v %v", done, err)
	}
	leftAtMira, flourAtMira := stockOf(t, pool, sender, croissant), stockOf(t, pool, sender, flour)

	// Before the receipt the receiver sees what it pays: its share of the order line's sum, 19 of 40.00.
	preview, err := ReadShipment(ctx, pool, s, receiver, done.ShipmentID, map[pgtype.UUID]string{croissant: "19"}, now)
	if err != nil || preview.Lines[0].Pays != "38.00" || preview.Lines[1].Pays != "1.00" || preview.Pays != "39.00" {
		t.Errorf("the preview = %+v %v", preview, err)
	}

	// What the preview is refused, and to whom it shows nothing: the sender, and a reader without prices.view.
	for name, accepted := range map[string]map[pgtype.UUID]string{
		"above what was sent": {croissant: "21"},
		"a product not on it": {productID(t, pool, "Cappuccino"): "1"},
	} {
		if _, err := ReadShipment(ctx, pool, s, receiver, done.ShipmentID, accepted, now); !errors.Is(err,
			ErrShipmentAccepted) {
			t.Errorf("a preview %s: %v", name, err)
		}
	}
	for name, read := range map[string]func() (Shipment, error){
		"to the sender": func() (Shipment, error) { return ReadShipment(ctx, pool, s, sender, done.ShipmentID, nil, now) },
		"without prices.view": func() (Shipment, error) {
			return ReadShipment(ctx, pool, reader, receiver, done.ShipmentID, nil, now)
		},
	} {
		if got, err := read(); err != nil || got.Pays != "" || got.Lines[0].Pays != "" {
			t.Errorf("the preview %s = %+v %v", name, got, err)
		}
	}
	// A receipt confirms every line once, from zero up to what was sent, and something; only the receiver with
	// stock.edit receives it.
	both := func(c, f string) []ShipmentLineDraft {
		return []ShipmentLineDraft{{ProductID: croissant, Quantity: c, Unit: "pcs"}, {ProductID: flour, Quantity: f, Unit: "g"}}
	}
	for name, c := range map[string]struct {
		lines []ShipmentLineDraft
		want  error
	}{
		"a line missing":      {both("19", "0")[:1], ErrShipmentAccepted},
		"above what was sent": {both("21", "0"), ErrShipmentAccepted},
		"below zero":          {both("-1", "0"), ErrShipmentAccepted},
		"a line twice":        {append(both("19", "0"), both("1", "0")[0]), ErrShipmentAccepted},
		"nothing accepted":    {both("0", "0"), ErrShipmentNothingAccepted},
	} {
		if _, err := ReceiveShipment(ctx, pool, s, receiver, done.ShipmentID, c.lines, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, err := ReceiveShipment(ctx, pool, s, sender, done.ShipmentID, both("19", "0"), now); !errors.Is(err,
		access.ErrNotFound) {
		t.Errorf("received by the sender: %v", err)
	}
	if _, err := ReceiveShipment(ctx, pool, reader, receiver, done.ShipmentID, both("19", "0"), now); err == nil {
		t.Error("received with stock.view only")
	}

	// Nineteen croissants accepted: they enter Soho at 2.00 each; the twentieth is refunded on the order, not
	// returned. No flour arrived: its whole line is refunded, and nothing of it enters.
	got, err := ReceiveShipment(ctx, pool, s, receiver, done.ShipmentID,
		[]ShipmentLineDraft{{ProductID: croissant, Quantity: "19", Unit: "pcs"}, {ProductID: flour, Quantity: "0", Unit: "g"}}, now)
	if err != nil || got.Status != ShipmentReceived || got.Lines[0].Quantity != "20.0000" || got.Lines[0].Accepted != "19.0000" ||
		got.Lines[1].Accepted != "0.0000" {
		t.Fatalf("received = %+v %v", got, err)
	}
	if in := stockOf(t, pool, receiver, croissant); in != "2.000000×19.0000" {
		t.Errorf("croissants at Soho = %s", in)
	}
	if after := stockOf(t, pool, sender, croissant); after != leftAtMira {
		t.Errorf("croissants at Mira = %s, before the receipt %s", after, leftAtMira)
	}
	if _, err := ReceiveShipment(ctx, pool, s, receiver, done.ShipmentID, both("19", "0"), now); !errors.Is(err,
		ErrShipmentNotOpen) {
		t.Errorf("received twice: %v", err)
	}
	if at := stockOf(t, pool, receiver, flour); at != "" {
		t.Errorf("flour at Soho = %s", at)
	}
	if after := stockOf(t, pool, sender, flour); after != flourAtMira {
		t.Errorf("flour at Mira = %s, before the receipt %s", after, flourAtMira)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM order_lines WHERE order_id = '`+uuidText(o.ID)+`' AND is_refund
		AND quantity = 500 AND total = 1.00 AND NOT returned_to_stock`); n != 1 {
		t.Errorf("%d refund rows of the flour at 1.00", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE shipment_id = '`+uuidText(done.ShipmentID)+
		`' AND type = 'transfer_in' AND quantity = 19 AND amount = 38`); n != 1 {
		t.Errorf("%d transfer_in movements of 19 at 38.00", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM order_lines WHERE order_id = '`+uuidText(o.ID)+`' AND is_refund
		AND quantity = 1 AND total = 2.00 AND NOT returned_to_stock AND refunded_on = '2026-12-27'
		AND original_line_id IS NOT NULL`); n != 1 {
		t.Errorf("%d refund rows of one croissant at 2.00", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'receiveShipment'
		AND payload::text LIKE '%order_lines%'`); n != 1 {
		t.Errorf("the refund is not in the receipt's audit record")
	}
	// The same sum at both points, never the sender's cost.
	for _, p := range []pgtype.UUID{receiver, sender} {
		read, err := ReadShipment(ctx, pool, s, p, done.ShipmentID, nil, now)
		if err != nil || read.Lines[0].Settled != "38.00" || read.Lines[1].Settled != "0.00" || read.Settled != "38.00" {
			t.Errorf("settled at %v = %+v %v", p, read, err)
		}
		if read, err := ReadShipment(ctx, pool, reader, p, done.ShipmentID, nil, now); err != nil || read.Settled != "" ||
			read.Lines[0].Settled != "" {
			t.Errorf("without prices.view at %v = %+v %v", p, read, err)
		}
	}
	// The order lists the system's refunds and nets them out (#927): 19 croissants, the flour gone, 38.00 now.
	if order, err := ReadOrder(ctx, pool, s, sender, o.ID, nil, true, now); err != nil || len(order.Lines) != 1 ||
		order.Lines[0].Planned != "19.0000" || len(order.Refunds) != 2 || order.Refunded != RefundedPartly ||
		order.Brings != "41.00" || order.BringsNow != "38.00" {
		t.Errorf("the order = %+v %v", order, err)
	}
}

// How far a request has got is read from its order and shipment; received, it shows what came where it differs
// from what was asked, and it is closed (#940). See docs/operations/transfers/requests.md#statuses.
func TestARequestFollowsItsOrderAndShipment(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view")
	sender, receiver := uuid(t, mira), uuid(t, soho)
	croissant := productID(t, pool, "Croissant")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, sender); err != nil {
		t.Fatal(err)
	}
	internal := dec("2")
	if _, err := Put(plain, q, Move{PointID: sender, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-26")},
		dec("20"), dec("1.20"), &internal, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, err := CreateRequest(ctx, pool, s, receiver, sender, RequestDraft{NeededOn: day("2026-12-28"),
		Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "20", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000ea", "Ieva", "point.sales.view")
	both := func(open bool, want func(Request) bool, what string) {
		t.Helper()
		list, err := Requests(ctx, pool, s, receiver, !open, now)
		if err != nil || len(list) != 1 || !want(list[0]) {
			t.Errorf("%s at the asking point = %+v %v", what, list, err)
		}
		if list, err = SaleRequests(ctx, pool, seller, sender, true, now); err != nil || len(list) != 1 || !want(list[0]) {
			t.Errorf("%s at the asked point = %+v %v", what, list, err)
		}
	}
	accepted := acceptAsAsked(ctx, t, pool, s, sender, r.ID, now)
	// Being made: its order is open, there is no shipment yet.
	both(true, func(r Request) bool {
		return r.OrderStatus == OrderOpen && !r.ShipmentID.Valid && r.Lines[0].Came == ""
	}, "being made")
	done, err := CompleteOrder(ctx, pool, s, sender, accepted.OrderID, nil, "", true, now)
	if err != nil {
		t.Fatal(err)
	}
	both(true, func(r Request) bool {
		return r.OrderStatus == OrderCompleted && r.ShipmentStatus == ShipmentReady
	}, "ready")
	if _, err := SendShipment(ctx, pool, s, sender, done.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	both(true, func(r Request) bool { return r.ShipmentStatus == ShipmentOnTheWay }, "on the way")
	if _, err := ReceiveShipment(ctx, pool, s, receiver, done.ShipmentID,
		[]ShipmentLineDraft{{ProductID: croissant, Quantity: "19", Unit: "pcs"}}, now); err != nil {
		t.Fatal(err)
	}
	// Received: closed, what was asked stays as asked, and what came is shown.
	both(false, func(r Request) bool {
		return r.Status == RequestAccepted && r.ShipmentStatus == ShipmentReceived && r.Lines[0].Quantity == "20.0000" &&
			r.Lines[0].Came == "19.0000" && len(r.OrderLines) == 1 && r.OrderLines[0].Came == "19.0000"
	}, "received")
	if list, err := Requests(ctx, pool, s, receiver, false, now); err != nil || len(list) != 0 {
		t.Errorf("open once received = %+v %v", list, err)
	}
}
