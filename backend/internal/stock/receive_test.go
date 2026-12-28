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

func TestAReceiptMovesStockAtTheInternalPrice(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.prices.view")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	sender, receiver := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	// Soho is fourteen hours ahead: its day is already the 28th when Mira's is the 27th.
	if _, err := pool.Exec(ctx, `UPDATE points SET timezone = 'Pacific/Kiritimati' WHERE id = $1`, soho); err != nil {
		t.Fatal(err)
	}
	// Flour in two batches: 1000 g at 2.00 a kilogram, then 500 g at 3.00.
	if _, err := Put(ctx, q, Move{PointID: sender, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("1000"), dec("0.002"), nil, now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, Move{PointID: sender, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("500"), dec("0.003"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	// Croissants made at Mira: materials of 1.20, an internal price of 2.00.
	internal := dec("2")
	if _, err := Put(ctx, q, Move{PointID: sender, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-26")},
		dec("20"), dec("1.20"), &internal, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	// Only a point with the order type Shipment is asked for goods (#924).
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_shipment = true WHERE id = $1`, sender); err != nil {
		t.Fatal(err)
	}
	// Asked by Soho, accepted by Mira, shipped as asked.
	r, err := CreateRequest(ctx, pool, s, receiver, sender, RequestDraft{NeededOn: day("2026-12-28"),
		Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "20", Unit: "pcs"}, {ProductID: flour, Quantity: "1200", Unit: "g"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AcceptRequest(ctx, pool, s, sender, r.ID, now); err != nil {
		t.Fatal(err)
	}
	sh, err := handShipment(ctx, pool, s, sender, handDraft{RequestID: r.ID}, now)
	if err != nil {
		t.Fatal(err)
	}

	// Before the receipt the receiver sees what it would pay: the internal price, or the cost without one,
	// oldest batch first — 1000 g at 2.00 and 200 g at 3.00.
	preview, err := ReadShipment(ctx, pool, s, receiver, sh.ID, map[pgtype.UUID]string{croissant: "19"}, now)
	if err != nil || len(preview.Lines) != 2 || preview.Lines[0].Pays != "38.00" || preview.Lines[1].Pays != "2.60" ||
		preview.Pays != "40.60" {
		t.Errorf("the preview = %+v %v", preview, err)
	}
	if got, err := ReadShipment(ctx, pool, reader, receiver, sh.ID, nil, now); err != nil || got.Pays != "" || got.Lines[0].Pays != "" {
		t.Errorf("without prices.view = %+v %v", got, err)
	}
	if got, err := ReadShipment(ctx, pool, s, sender, sh.ID, nil, now); err != nil || got.Pays != "" {
		t.Errorf("to the sender = %+v %v", got, err)
	}
	if _, err := ReadShipment(ctx, pool, s, receiver, sh.ID, map[pgtype.UUID]string{croissant: "21"}, now); !errors.Is(err, ErrShipmentAccepted) {
		t.Errorf("a preview above what was sent: %v", err)
	}
	if _, err := ReadShipment(ctx, pool, s, receiver, sh.ID, map[pgtype.UUID]string{uuid(t, soho): "1"}, now); !errors.Is(err, ErrShipmentAccepted) {
		t.Errorf("a preview of a product not on it: %v", err)
	}

	// What a receipt refuses.
	all := func(c, f string) []ShipmentLineDraft {
		return []ShipmentLineDraft{{ProductID: croissant, Quantity: c, Unit: "pcs"}, {ProductID: flour, Quantity: f, Unit: "g"}}
	}
	for name, c := range map[string]struct {
		lines []ShipmentLineDraft
		want  error
	}{
		"a line missing": {all("19", "1200")[:1], ErrShipmentAccepted},
		"above sent":     {all("21", "1200"), ErrShipmentAccepted},
		"below zero":     {all("-1", "1200"), ErrShipmentAccepted},
		"twice":          {append(all("19", "1200"), all("1", "1")[0]), ErrShipmentAccepted},
		"nothing":        {all("0", "0"), ErrShipmentNothingAccepted},
	} {
		if _, err := ReceiveShipment(ctx, pool, s, receiver, sh.ID, c.lines, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, err := ReceiveShipment(ctx, pool, s, sender, sh.ID, all("19", "1200"), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("received by the sender: %v", err)
	}
	if _, err := ReceiveShipment(ctx, pool, reader, receiver, sh.ID, all("19", "1200"), now); err == nil {
		t.Errorf("received with stock.view: %v", err)
	}

	// Received while ready — on the way skipped — with one croissant short.
	got, err := ReceiveShipment(ctx, pool, s, receiver, sh.ID, []ShipmentLineDraft{{ProductID: croissant, Quantity: "19",
		Unit: "pcs"}, {ProductID: flour, Quantity: "1.2", Unit: "kg"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != ShipmentReceived || got.Since.Format(time.DateOnly) != "2026-12-27" || got.Lines[0].Accepted != "19.0000" ||
		got.Lines[1].Accepted != "1200.0000" || got.Pays != "" {
		t.Errorf("received = %+v", got)
	}
	// Out of Mira oldest first at cost, the short one staying; into Soho at the internal price, with none of its own.
	for _, c := range []struct {
		point, product pgtype.UUID
		want           string
	}{
		{sender, croissant, "1.200000×1.0000"}, {sender, flour, "0.003000×300.0000"},
		{receiver, croissant, "2.000000×19.0000"}, {receiver, flour, "0.002000×1000.0000,0.003000×200.0000"},
	} {
		if got := stockOf(t, pool, c.point, c.product); got != c.want {
			t.Errorf("stock = %s, want %s", got, c.want)
		}
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_balances WHERE internal_price IS NOT NULL AND point_id = '`+soho+`'`); n != 0 {
		t.Errorf("%d batches at Soho with an internal price", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE shipment_id IS NOT NULL
		AND ((type = 'transfer_out' AND point_id = '`+mira+`' AND occurred_on = '2026-12-27')
		  OR (type = 'transfer_in' AND point_id = '`+soho+`' AND occurred_on = '2026-12-28'))`); n != 5 {
		t.Errorf("%d transfer movements on each point's day, want 5: one in for each price", n)
	}
	var amounts string
	if err := pool.QueryRow(ctx, `SELECT string_agg(type || ' ' || amount::text, ', ' ORDER BY type, amount)
		FROM stock_movements WHERE shipment_id = $1 AND product_id = $2`, sh.ID, flour).Scan(&amounts); err != nil ||
		amounts != "transfer_in 0.6000, transfer_in 2.0000, transfer_out -2.6000" {
		t.Errorf("flour's movements = %s %v", amounts, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM shipments WHERE received_on = '2026-12-27'
		AND received_by = '00000000-0000-0000-0000-0000000000fa'`); n != 1 {
		t.Errorf("%d shipments received on Mira's day by Tomas", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'receiveShipment'
		AND payload::text LIKE '%stock_balances%'`); n != 1 {
		t.Errorf("the batches are not in the receipt's audit record")
	}
	// The reserve is gone; the request keeps its status: how far it has got is read from its order (#924).
	if page, err := ProductAtPoint(ctx, pool, reader, sender, croissant, now); err != nil || page.Reserved != "0.0000" ||
		page.Available != "1.0000" {
		t.Errorf("croissants at Mira = %+v %v", page, err)
	}
	for _, p := range []pgtype.UUID{receiver, sender} {
		list, err := Requests(ctx, pool, reader, p, true, now)
		if err != nil || len(list) != 1 || list[0].Status != RequestAccepted || list[0].Lines[0].Quantity != "20.0000" {
			t.Errorf("the request = %+v %v", list, err)
		}
	}
	// What the receipt settled, from its transfer_in movements: the same at both points, with prices.view only.
	for _, p := range []pgtype.UUID{receiver, sender} {
		got, err := ReadShipment(ctx, pool, s, p, sh.ID, nil, now)
		if err != nil || got.Lines[0].Settled != "38.00" || got.Lines[1].Settled != "2.60" || got.Settled != "40.60" ||
			got.Pays != "" {
			t.Errorf("settled = %+v %v", got, err)
		}
	}
	if got, err := ReadShipment(ctx, pool, reader, receiver, sh.ID, nil, now); err != nil || got.Settled != "" ||
		got.Lines[0].Settled != "" || got.Lines[0].Accepted != "19.0000" || got.Lines[0].Quantity != "20.0000" {
		t.Errorf("settled without prices.view = %+v %v", got, err)
	}
	if list, err := Shipments(ctx, pool, reader, sender, ShipmentReceived, ShipmentBoth, now); err != nil || len(list) != 1 ||
		list[0].Lines[0].Accepted != "19.0000" || list[0].Settled != "" {
		t.Errorf("the received ones = %+v %v", list, err)
	}
	if _, err := ReceiveShipment(ctx, pool, s, receiver, sh.ID, all("19", "1200"), now); !errors.Is(err, ErrShipmentNotOpen) {
		t.Errorf("received twice: %v", err)
	}

	// The sender's profit on the day: 19 × (2.00 − 1.20) = 15.20; the flour went at cost.
	profit, err := SenderProfit(ctx, q, sender, day("2026-12-01"), day("2026-12-31"))
	if err != nil || profit.StringFixed(2) != "15.20" {
		t.Errorf("Mira's profit = %s %v", profit, err)
	}

	// Goods received are ordinary stock: a return goes back at what they cost Soho, with no second markup.
	back, err := handShipment(ctx, pool, s, receiver, handDraft{ToPointID: sender,
		Lines: []ShipmentLineDraft{{ProductID: croissant, Quantity: "5", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SendShipment(ctx, pool, s, receiver, back.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ReceiveShipment(ctx, pool, s, sender, back.ID, []ShipmentLineDraft{{ProductID: croissant, Quantity: "5",
		Unit: "pcs"}}, now); err != nil {
		t.Fatal(err)
	}
	if got := stockOf(t, pool, sender, croissant); got != "1.200000×1.0000,2.000000×5.0000" {
		t.Errorf("croissants back at Mira = %s", got)
	}
	if profit, err := SenderProfit(ctx, q, receiver, day("2026-12-01"), day("2026-12-31")); err != nil || !profit.IsZero() {
		t.Errorf("Soho's profit on the return = %s %v", profit, err)
	}

	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'receiveShipment'`); n != 2 {
		t.Errorf("%d audit records, want 2", n)
	}
}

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
	// Its profit is not read from the receipt: it came when the order was completed.
	if profit, err := SenderProfit(plain, q, sender, day("2026-12-01"), day("2026-12-31")); err != nil || !profit.IsZero() {
		t.Errorf("the sender's profit from the receipt = %s %v", profit, err)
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
	both := func(open bool, want func(Request) bool, what string) {
		t.Helper()
		for _, p := range []pgtype.UUID{receiver, sender} {
			list, err := Requests(ctx, pool, s, p, !open, now)
			if err != nil || len(list) != 1 || !want(list[0]) {
				t.Errorf("%s at %v = %+v %v", what, p, list, err)
			}
		}
	}
	accepted, err := AcceptRequest(ctx, pool, s, sender, r.ID, now)
	if err != nil {
		t.Fatal(err)
	}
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
			r.Lines[0].Came == "19.0000"
	}, "received")
	for _, p := range []pgtype.UUID{receiver, sender} {
		if list, err := Requests(ctx, pool, s, p, false, now); err != nil || len(list) != 0 {
			t.Errorf("open at %v once received = %+v %v", p, list, err)
		}
	}
}
