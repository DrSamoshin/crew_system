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

// Shipments between points and the reserve (#808). See docs/operations/transfers/shipment-and-receipt.md.

func TestAShipmentReservesAndIsSentOrCancelled(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	sender, receiver := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	for _, p := range []pgtype.UUID{flour, croissant} {
		if _, err := Put(ctx, q, Move{PointID: sender, ProductID: p, Type: MoveSupply, Day: day("2026-12-26")},
			dec("1000"), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	flourLine := func(quantity string) []ShipmentLineDraft {
		return []ShipmentLineDraft{{ProductID: flour, Quantity: quantity, Unit: "g"}}
	}

	first, err := CreateShipment(ctx, pool, s, sender, ShipmentDraft{ToPointID: receiver, Comment: "Van",
		Lines: []ShipmentLineDraft{{ProductID: flour, Quantity: "0.6", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != ShipmentReady || first.Direction != ShipmentOut || first.CustomerPointName != "Soho" ||
		first.RequestID.Valid || first.NeededOn != nil || first.Comment != "Van" || len(first.Lines) != 1 ||
		first.Lines[0].Quantity != "600.0000" || first.Since.Format(time.DateOnly) != "2026-12-27" {
		t.Errorf("the shipment = %+v", first)
	}

	// The reserve: on hand stays, available is less, and the product says which shipment holds it.
	balances, err := PointStock(ctx, pool, reader, sender, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range balances.Products {
		if b.Card.ID == flour && (b.OnHand != "1000.0000" || b.Reserved != "600.0000" || b.Available != "400.0000") {
			t.Errorf("flour's balance = %+v", b)
		}
	}
	page, err := ProductAtPoint(ctx, pool, reader, sender, flour, now)
	if err != nil || page.Reserved != "600.0000" || len(page.Reserving) != 1 || page.Reserving[0].ShipmentID != first.ID ||
		page.Reserving[0].CustomerPointName != "Soho" || page.Reserving[0].Quantity != "600.0000" {
		t.Errorf("flour at Mira = %+v %v", page, err)
	}

	// Nothing above what is available.
	if _, err := CreateShipment(ctx, pool, s, sender, ShipmentDraft{ToPointID: receiver, Lines: flourLine("401")}, now); !errors.Is(err, ErrShipmentAvailable) {
		t.Errorf("above available: %v", err)
	}
	second, err := CreateShipment(ctx, pool, s, sender, ShipmentDraft{ToPointID: receiver, Lines: flourLine("400")}, now)
	if err != nil {
		t.Fatal(err)
	}
	// Its own reserve counts for it when its lines change.
	if _, err := ChangeShipmentLines(ctx, pool, s, sender, second.ID, flourLine("401"), now); !errors.Is(err, ErrShipmentAvailable) {
		t.Errorf("changed above available: %v", err)
	}
	changed, err := ChangeShipmentLines(ctx, pool, s, sender, second.ID, append(flourLine("300"),
		ShipmentLineDraft{ProductID: croissant, Quantity: "5", Unit: "pcs"}), now)
	if err != nil || len(changed.Lines) != 2 || changed.Lines[0].Name != "Croissant" || changed.Lines[1].Quantity != "300.0000" {
		t.Fatalf("changed = %+v %v", changed, err)
	}

	// What a shipment refuses.
	for name, c := range map[string]struct {
		d    ShipmentDraft
		want error
	}{
		"no line":    {ShipmentDraft{ToPointID: receiver}, ErrShipmentNoLines},
		"zero":       {ShipmentDraft{ToPointID: receiver, Lines: flourLine("0")}, ErrShipmentQuantity},
		"not kept":   {ShipmentDraft{ToPointID: receiver, Lines: []ShipmentLineDraft{{ProductID: productID(t, pool, "Cappuccino"), Quantity: "1", Unit: "pcs"}}}, ErrShipmentProduct},
		"twice":      {ShipmentDraft{ToPointID: receiver, Lines: append(flourLine("1"), flourLine("2")...)}, ErrShipmentProductTwice},
		"unit":       {ShipmentDraft{ToPointID: receiver, Lines: []ShipmentLineDraft{{ProductID: flour, Quantity: "1", Unit: "pcs"}}}, ErrSupplyUnit},
		"itself":     {ShipmentDraft{ToPointID: sender, Lines: flourLine("1")}, ErrShipmentPoint},
		"closed":     {ShipmentDraft{ToPointID: uuid(t, oldTown), Lines: flourLine("1")}, ErrShipmentPoint},
		"nowhere":    {ShipmentDraft{Lines: flourLine("1")}, ErrShipmentPoint},
		"no request": {ShipmentDraft{RequestID: first.ID, Lines: flourLine("1")}, ErrShipmentRequest},
	} {
		if _, err := CreateShipment(ctx, pool, s, sender, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, err := CreateShipment(ctx, pool, reader, sender, ShipmentDraft{ToPointID: receiver, Lines: flourLine("1")}, now); err == nil {
		t.Error("made with stock.view")
	}
	if _, err := SendShipment(ctx, pool, s, receiver, first.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("sent by the receiver: %v", err)
	}

	// Sent, it is on the way and its lines no longer change; cancelled, the reserve is gone.
	sent, err := SendShipment(ctx, pool, s, sender, first.ID, now)
	if err != nil || sent.Status != ShipmentOnTheWay {
		t.Fatalf("sent = %+v %v", sent, err)
	}
	if _, err := SendShipment(ctx, pool, s, sender, first.ID, now); !errors.Is(err, ErrShipmentNotReady) {
		t.Errorf("sent twice: %v", err)
	}
	if _, err := ChangeShipmentLines(ctx, pool, s, sender, first.ID, flourLine("1"), now); !errors.Is(err, ErrShipmentNotReady) {
		t.Errorf("changed on the way: %v", err)
	}

	// On the way more than a day: first in both points' lists, with the days waiting.
	later := now.Add(50 * time.Hour)
	in, err := Shipments(ctx, pool, reader, receiver, "", ShipmentIn, later)
	if err != nil || len(in) != 2 || in[0].ID != first.ID || in[0].DaysWaiting != 2 || in[0].Direction != ShipmentIn ||
		in[1].DaysWaiting != 0 {
		t.Errorf("Soho's shipments in = %+v %v", in, err)
	}
	if out, err := Shipments(ctx, pool, reader, receiver, "", ShipmentOut, later); err != nil || len(out) != 0 {
		t.Errorf("Soho's shipments out = %+v %v", out, err)
	}

	cancelled, err := CancelShipment(ctx, pool, s, sender, first.ID, now)
	if err != nil || cancelled.Status != ShipmentCancelled {
		t.Fatalf("cancelled = %+v %v", cancelled, err)
	}
	if _, err := CancelShipment(ctx, pool, s, sender, first.ID, now); !errors.Is(err, ErrShipmentNotOpen) {
		t.Errorf("cancelled twice: %v", err)
	}
	if page, err := ProductAtPoint(ctx, pool, reader, sender, flour, now); err != nil || page.Reserved != "300.0000" ||
		page.Available != "700.0000" || len(page.Reserving) != 1 {
		t.Errorf("flour after the cancellation = %+v %v", page, err)
	}
	if got, err := Shipments(ctx, pool, reader, sender, ShipmentCancelled, ShipmentBoth, now); err != nil || len(got) != 1 {
		t.Errorf("the cancelled ones = %+v %v", got, err)
	}
	if got, err := Shipments(ctx, pool, reader, sender, ShipmentOpen, ShipmentOut, now); err != nil || len(got) != 1 ||
		got[0].ID != second.ID {
		t.Errorf("the open ones = %+v %v", got, err)
	}

	// From an accepted request asked of the sender: to its point, filled from its lines.
	r, err := CreateRequest(ctx, pool, s, receiver, sender, RequestDraft{NeededOn: day("2026-12-28"),
		Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "10", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateShipment(ctx, pool, s, sender, ShipmentDraft{RequestID: r.ID}, now); !errors.Is(err, ErrShipmentRequest) {
		t.Errorf("from a new request: %v", err)
	}
	if _, err := AcceptRequest(ctx, pool, s, sender, r.ID, now); err != nil {
		t.Fatal(err)
	}
	byRequest, err := CreateShipment(ctx, pool, s, sender, ShipmentDraft{RequestID: r.ID}, now)
	if err != nil || byRequest.CustomerPointID != receiver || byRequest.RequestID != r.ID || byRequest.NeededOn == nil ||
		byRequest.NeededOn.Format(time.DateOnly) != "2026-12-28" || len(byRequest.Lines) != 1 ||
		byRequest.Lines[0].Quantity != "10.0000" {
		t.Fatalf("by the request = %+v %v", byRequest, err)
	}
	if _, err := CreateShipment(ctx, pool, s, sender, ShipmentDraft{RequestID: r.ID}, now); !errors.Is(err, ErrShipmentRequest) {
		t.Errorf("a second shipment of the request: %v", err)
	}
	// With a ready shipment the request is not declined.
	if _, err := DeclineRequest(ctx, pool, s, sender, r.ID, "", now); !errors.Is(err, ErrRequestNotDeclinable) {
		t.Errorf("declined with a ready shipment: %v", err)
	}
	// Its lines may differ from what was asked: cancelled and made again with other lines.
	if _, err := CancelShipment(ctx, pool, s, sender, byRequest.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateShipment(ctx, pool, s, sender, ShipmentDraft{RequestID: r.ID, ToPointID: uuid(t, oldTown)}, now); !errors.Is(err, ErrShipmentPoint) {
		t.Errorf("by the request to another point: %v", err)
	}
	other, err := CreateShipment(ctx, pool, s, sender, ShipmentDraft{RequestID: r.ID,
		Lines: []ShipmentLineDraft{{ProductID: croissant, Quantity: "8", Unit: "pcs"}, {ProductID: flour, Quantity: "100", Unit: "g"}}}, now)
	if err != nil || len(other.Lines) != 2 || other.Lines[0].Quantity != "8.0000" || other.RequestID != r.ID {
		t.Fatalf("by the request with other lines = %+v %v", other, err)
	}
	byRequest = other
	if got, err := ReadShipment(ctx, pool, reader, receiver, byRequest.ID, nil, now); err != nil || got.Direction != ShipmentIn {
		t.Errorf("read by the receiver = %+v %v", got, err)
	}
	if _, err := ReadShipment(ctx, pool, reader, uuid(t, oldTown), byRequest.ID, nil, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("read at a third point: %v", err)
	}

	// Every write is recorded.
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('createShipment',
		'changeShipmentLines', 'sendShipment', 'cancelShipment')`); n != 8 {
		t.Errorf("%d audit records, want 8", n)
	}
}
