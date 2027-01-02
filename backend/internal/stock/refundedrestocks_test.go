package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The lines a request was made from wait again once its order is refunded whole without having been received
// (#1409). See docs/operations/supply/restocking.md#deciding and
// docs/operations/selling/refunds.md#an-order-with-a-shipment.
func TestRestockLinesWaitAgainOnceTheirOrderIsRefundedWhole(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithRestocking(WithSales(WithOrderReserve(plain)))
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view", "point.sales.edit", "point.purchasing.edit")
	kitchen, asking := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, kitchen); err != nil {
		t.Fatal(err)
	}
	for product, quantity := range map[pgtype.UUID]string{flour: "50000", croissant: "100"} {
		if _, err := Put(plain, db.New(pool), Move{PointID: kitchen, ProductID: product, Type: MoveSupply,
			Day: day("2026-12-26")}, dec(quantity), dec("0.5"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}

	at := now
	tick := func() time.Time { at = at.Add(time.Minute); return at }
	type want struct {
		product        pgtype.UUID
		quantity, unit string
	}
	ask := func(wants ...want) []RestockLine {
		t.Helper()
		var d RestockDraft
		for _, w := range wants {
			d.Lines = append(d.Lines, RequestLineDraft{ProductID: w.product, Quantity: w.quantity, Unit: w.unit})
		}
		lines, err := AskToRestock(ctx, pool, s, asking, d, tick())
		if err != nil || len(lines) != len(wants) {
			t.Fatalf("asked = %+v %v", lines, err)
		}
		return lines
	}
	type state struct {
		status, decided, reason string
		request                 pgtype.UUID
	}
	lineOf := func(id pgtype.UUID) state {
		t.Helper()
		var got state
		if err := pool.QueryRow(plain, `SELECT status, coalesce(decided_quantity::text, ''), coalesce(reason, ''), request_id
			FROM restock_lines WHERE id = $1`, id).Scan(&got.status, &got.decided, &got.reason, &got.request); err != nil {
			t.Fatal(err)
		}
		return got
	}
	// order takes the lines from the kitchen and completes the order of their request: its shipment is ready.
	order := func(lines ...RestockLine) Order {
		t.Helper()
		var drafts []OrderedDraft
		for _, l := range lines {
			drafts = append(drafts, OrderedDraft{LineID: l.ID})
		}
		if _, err := RequestRestockLines(ctx, pool, s, kitchen, day("2026-12-28"), drafts, tick()); err != nil {
			t.Fatal(err)
		}
		r := acceptAsAsked(ctx, t, pool, s, kitchen, lineOf(lines[0].ID).request, tick())
		done, err := CompleteOrder(ctx, pool, s, kitchen, r.OrderID, nil, "", true, tick())
		if err != nil || !done.ShipmentID.Valid {
			t.Fatalf("completed = %+v %v", done, err)
		}
		return done
	}
	cancelShipment := func(id pgtype.UUID) {
		t.Helper()
		if _, err := CancelShipment(ctx, pool, s, kitchen, id, tick()); err != nil {
			t.Fatal(err)
		}
	}
	refund := func(o Order, reason string, wants ...want) Order {
		t.Helper()
		d := RefundDraft{Reason: reason}
		for _, w := range wants {
			d.Lines = append(d.Lines, RefundLineDraft{ProductID: w.product, Quantity: w.quantity, Unit: w.unit,
				BackInStock: true})
		}
		got, err := RefundOrder(ctx, pool, s, kitchen, o.ID, d, tick())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	stays := func(when, status string, lines ...RestockLine) {
		t.Helper()
		for _, l := range lines {
			if got := lineOf(l.ID); got.status != status || !got.request.Valid || got.decided == "" {
				t.Errorf("%s = %+v, want %s with its request", when, got, status)
			}
		}
	}
	waits := func(when, reason string, lines ...RestockLine) {
		t.Helper()
		for _, l := range lines {
			if got := lineOf(l.ID); got != (state{status: RestockWaiting, reason: reason}) {
				t.Errorf("%s = %+v, want waiting with the reason %q and nothing decided", when, got, reason)
			}
		}
	}

	// Refunded in parts: only the refund that gives back the last of it returns the lines, with its own reason.
	lines := ask(want{flour, "2", "kg"}, want{croissant, "5", "pcs"})
	o := order(lines...)
	stays("before its shipment ended", RestockRequested, lines...)
	cancelShipment(o.ShipmentID)
	stays("its shipment cancelled", RestockRequested, lines...)
	refund(o, "Late", want{flour, "2", "kg"})
	stays("one line of two refunded", RestockRequested, lines...)
	refund(o, "Later", want{croissant, "3", "pcs"})
	stays("a part of the last line refunded", RestockRequested, lines...)
	request := lineOf(lines[0].ID).request
	if got := refund(o, "Never came", want{croissant, "2", "pcs"}); got.Refunded != RefundedWhole {
		t.Errorf("refunded = %q", got.Refunded)
	}
	waits("the last of it refunded", "Never came", lines...)
	// Each line's change is in the record of that refund alone.
	for _, l := range lines {
		var before, after string
		if err := pool.QueryRow(plain, `SELECT
				(payload->'before'->k->>'status') || ' ' || (payload->'before'->k->>'request_id'),
				(payload->'after'->k->>'status') || ' ' || (payload->'after'->k->>'reason') || ' ' ||
					(payload->'after'->k->>'request_id' IS NULL)::text || ' ' ||
					(payload->'after'->k->>'decided_quantity' IS NULL)::text
			FROM audit_records, (SELECT 'restock_lines/' || $1::uuid::text AS k) key
			WHERE action = 'refundOrder' AND payload->'after' ? k`, l.ID).Scan(&before, &after); err != nil {
			t.Fatal(err)
		}
		if before != "requested "+uuidText(request) || after != "waiting Never came true true" {
			t.Errorf("recorded = %q, then %q", before, after)
		}
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'refundOrder'
		AND payload::text LIKE '%restock_lines/%'`); n != 1 {
		t.Errorf("%d refunds recorded with restock lines, want the last one", n)
	}
	// Among those to decide again; the point may withdraw one.
	toDecide, err := PurchasingToDecide(ctx, pool, s, pgtype.UUID{}, at)
	if err != nil || len(toDecide) != 2 || len(toDecide[0].Lines) != 1 || toDecide[0].Lines[0].Reason != "Never came" {
		t.Errorf("to decide = %+v %v", toDecide, err)
	}
	if _, err := WithdrawRestockLine(ctx, pool, s, asking, lines[1].ID, tick()); err != nil {
		t.Errorf("withdrawn: %v", err)
	}

	// The other is decided again. Meanwhile the point asks for flour once more; refunded whole at once, without a
	// reason, both wait, and the reason of before is gone.
	first := lines[0]
	o = order(first)
	later := ask(want{flour, "3", "kg"})[0]
	if later.ID == first.ID {
		t.Fatal("asking for a requested product changed its line")
	}
	cancelShipment(o.ShipmentID)
	refund(o, "", want{flour, "2", "kg"})
	waits("refunded whole at once", "", first, later)
	if got := ask(want{flour, "4", "kg"})[0]; got.ID != later.ID {
		t.Errorf("asking once more changed %v, want the later line", got.ID)
	}
	var quantities string
	if err := pool.QueryRow(plain, `SELECT (SELECT quantity::text FROM restock_lines WHERE id = $1) || ' ' ||
		(SELECT quantity::text FROM restock_lines WHERE id = $2)`, first.ID, later.ID).Scan(&quantities); err != nil ||
		quantities != "2000.0000 4000.0000" {
		t.Errorf("the two lines = %q %v", quantities, err)
	}
	// Each is decided by itself.
	if _, err := OrderRestockLines(ctx, pool, s, []OrderedDraft{{LineID: first.ID}}, tick()); err != nil {
		t.Fatal(err)
	}
	if a, b := lineOf(first.ID), lineOf(later.ID); a.status != RestockOrdered || b.status != RestockWaiting {
		t.Errorf("one decided = %+v, the other %+v", a, b)
	}

	// Refunded in part, shipped again and received with fewer: the lines are received, though the system refunded
	// the rest, and the order is not refunded by hand any more.
	o = order(later)
	cancelShipment(o.ShipmentID)
	refund(o, "", want{flour, "1", "kg"})
	again, err := ShipOrderAgain(ctx, pool, s, kitchen, o.ID, tick())
	if err != nil {
		t.Fatal(err)
	}
	stays("shipped again", RestockRequested, later)
	if _, err := ReceiveShipment(ctx, pool, s, asking, again.ShipmentID,
		[]ShipmentLineDraft{{ProductID: flour, Quantity: "2", Unit: "kg"}}, tick()); err != nil {
		t.Fatal(err)
	}
	stays("received with fewer", RestockReceived, later)
	if _, err := RefundOrder(ctx, pool, s, kitchen, o.ID, RefundDraft{Lines: []RefundLineDraft{{ProductID: flour,
		Quantity: "2", Unit: "kg"}}}, tick()); !errors.Is(err, ErrOrderReceived) {
		t.Errorf("refunded once received: %v", err)
	}
	stays("once a refund was refused", RestockReceived, later)

	// An order without a request, and one of a request the point made itself, are refunded as before and touch no
	// line.
	before := countRows(t, pool, `SELECT count(*) FROM restock_lines WHERE status = 'waiting'`)
	own, err := OpenShipmentOrder(ctx, pool, s, kitchen, ShipOrderDraft{CustomerPointID: asking,
		NeededOn: day("2026-12-28"), Lines: []ShipLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}}, tick())
	if err != nil {
		t.Fatal(err)
	}
	asked, err := CreateRequest(ctx, pool, s, asking, kitchen, RequestDraft{NeededOn: day("2026-12-28"),
		Lines: []RequestLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}}, tick())
	if err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]pgtype.UUID{"without a request": own.ID,
		"of a request of its own": acceptAsAsked(ctx, t, pool, s, kitchen, asked.ID, tick()).OrderID} {
		done, err := CompleteOrder(ctx, pool, s, kitchen, id, nil, "", true, tick())
		if err != nil {
			t.Fatal(err)
		}
		cancelShipment(done.ShipmentID)
		if got := refund(done, "Spoiled", want{flour, "1", "kg"}); got.Refunded != RefundedWhole {
			t.Errorf("%s: refunded = %q", name, got.Refunded)
		}
	}
	// Nor does a guest's order.
	if _, err := pool.Exec(plain, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'external', 2.60, '2026-01-01', now(), now())`,
		croissant, kitchen); err != nil {
		t.Fatal(err)
	}
	reserve := WithOrderReserve(plain)
	guest, err := OpenShipmentOrder(reserve, pool, s, kitchen, ShipOrderDraft{Guest: &Guest{Name: "Anna", Phone: "+100",
		Address: "Main st 1", DeliveryPrice: "3.5"}, NeededOn: day("2026-12-28"),
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}}}, tick())
	if err != nil {
		t.Fatal(err)
	}
	if guest, err = CompleteOrder(reserve, pool, s, kitchen, guest.ID, nil, PaymentCash, true, tick()); err != nil {
		t.Fatal(err)
	}
	if _, err := CancelShipment(reserve, pool, s, kitchen, guest.ShipmentID, tick()); err != nil {
		t.Fatal(err)
	}
	if got, err := RefundOrder(ctx, pool, s, kitchen, guest.ID, RefundDraft{Delivery: true, Method: PaymentCash,
		Lines: []RefundLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}}}, tick()); err != nil ||
		got.Refunded != RefundedWhole {
		t.Errorf("a guest's order refunded = %+v %v", got, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM restock_lines WHERE status = 'waiting'`); n != before {
		t.Errorf("waiting lines = %d, want %d as before", n, before)
	}
}
