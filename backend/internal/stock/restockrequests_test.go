package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A request made from restock lines follows them back and forth (#1029). See
// docs/operations/transfers/requests.md#made-from-a-restock-request.

func TestARequestMadeFromRestocking(t *testing.T) {
	pool := fixture(t)
	off := context.Background()
	plain := WithRestocking(off)
	ctx := WithOrderReserve(plain)
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view", "point.purchasing.edit")
	kitchen, asking := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, kitchen); err != nil {
		t.Fatal(err)
	}
	internal := dec("2")
	if _, err := Put(plain, q, Move{PointID: kitchen, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-26")},
		dec("20"), dec("1.20"), &internal, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	line := func(product pgtype.UUID, quantity, unit string) []RequestLineDraft {
		return []RequestLineDraft{{ProductID: product, Quantity: quantity, Unit: unit}}
	}
	ask := func(product pgtype.UUID, quantity, unit string) (RestockLine, pgtype.UUID) {
		t.Helper()
		lines, err := AskToRestock(plain, pool, s, asking, RestockDraft{Lines: line(product, quantity, unit)}, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RequestRestockLines(plain, pool, s, kitchen, day("2026-12-28"),
			[]OrderedDraft{{LineID: lines[0].ID}}, now); err != nil {
			t.Fatal(err)
		}
		var request pgtype.UUID
		if err := pool.QueryRow(plain, `SELECT request_id FROM restock_lines WHERE id = $1`, lines[0].ID).
			Scan(&request); err != nil {
			t.Fatal(err)
		}
		return lines[0], request
	}
	lineOf := func(id pgtype.UUID) (string, string, bool) {
		t.Helper()
		var status, reason string
		var request pgtype.UUID
		if err := pool.QueryRow(plain, `SELECT status, coalesce(reason, ''), request_id FROM restock_lines WHERE id = $1`,
			id).Scan(&status, &reason, &request); err != nil {
			t.Fatal(err)
		}
		return status, reason, request.Valid
	}

	// The asking point does not change it, only cancels it while it is new; its lines then wait again.
	cancelled, request := ask(flour, "2", "kg")
	// Without the feature requests behave as before: the refusal is not made (the change itself then fails
	// on something else or goes through; either way it is not refused as made from restocking).
	if _, err := ChangeRequest(off, pool, s, asking, request, RequestDraft{NeededOn: day("2026-12-29"),
		Lines: line(flour, "2", "kg")}, now); errors.Is(err, ErrRequestFromRestock) {
		t.Errorf("changing it with the feature off: %v", err)
	}
	if _, err := ChangeRequest(plain, pool, s, asking, request, RequestDraft{NeededOn: day("2026-12-29"),
		Lines: line(flour, "3", "kg")}, now); !errors.Is(err, ErrRequestFromRestock) {
		t.Errorf("changing it: %v", err)
	}
	if _, err := CancelRequest(plain, pool, s, asking, request, now); err != nil {
		t.Fatal(err)
	}
	if st, reason, linked := lineOf(cancelled.ID); st != RestockWaiting || reason != "" || linked {
		t.Errorf("after cancelling = %s %q %v", st, reason, linked)
	}

	// Declined by the kitchen, its lines wait again with the reason.
	declined, request := ask(flour, "2", "kg")
	if declined.ID != cancelled.ID {
		t.Errorf("the waiting line was asked again as %v", declined.ID)
	}
	if _, err := DeclineRequest(plain, pool, s, kitchen, request, "Out of flour", now); err != nil {
		t.Fatal(err)
	}
	if st, reason, linked := lineOf(declined.ID); st != RestockWaiting || reason != "Out of flour" || linked {
		t.Errorf("after declining = %s %q %v", st, reason, linked)
	}

	// Declined after its order was cancelled, its lines wait again with the reason too.
	reordered, request := ask(croissant, "5", "pcs")
	opened, err := AcceptRequest(ctx, pool, s, kitchen, request, now)
	if err != nil || !opened.OrderID.Valid {
		t.Fatalf("accepted = %+v %v", opened, err)
	}
	if _, err := CancelOrder(ctx, pool, s, kitchen, opened.OrderID, true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := DeclineRequest(plain, pool, s, kitchen, request, "Oven broken", now); err != nil {
		t.Fatal(err)
	}
	if st, reason, linked := lineOf(reordered.ID); st != RestockWaiting || reason != "Oven broken" || linked {
		t.Errorf("declined after its order was cancelled = %s %q %v", st, reason, linked)
	}

	// When its shipment is received its lines become received and keep the request's id.
	received, request := ask(croissant, "10", "pcs")
	accepted, err := AcceptRequest(ctx, pool, s, kitchen, request, now)
	if err != nil || !accepted.OrderID.Valid {
		t.Fatalf("accepted = %+v %v", accepted, err)
	}
	done, err := CompleteOrder(ctx, pool, s, kitchen, accepted.OrderID, nil, "", true, now)
	if err != nil || !done.ShipmentID.Valid {
		t.Fatalf("completed = %+v %v", done, err)
	}
	if st, _, _ := lineOf(received.ID); st != RestockRequested {
		t.Errorf("before the receipt = %s", st)
	}
	if _, err := ReceiveShipment(ctx, pool, s, asking, done.ShipmentID,
		[]ShipmentLineDraft{{ProductID: croissant, Quantity: "10", Unit: "pcs"}}, now); err != nil {
		t.Fatal(err)
	}
	if st, _, linked := lineOf(received.ID); st != RestockReceived || !linked {
		t.Errorf("after the receipt = %s %v", st, linked)
	}

	// Other requests behave as before: one the point made itself is changed.
	own, err := CreateRequest(plain, pool, s, asking, kitchen, RequestDraft{NeededOn: day("2026-12-28"),
		Lines: line(flour, "1", "kg")}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeRequest(plain, pool, s, asking, own.ID, RequestDraft{NeededOn: day("2026-12-29"),
		Lines: line(flour, "2", "kg")}, now); err != nil {
		t.Errorf("changing an ordinary request: %v", err)
	}
}
