package stock

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// Requests between points (#806, #924). See docs/operations/transfers/requests.md.

func TestAPointAsksAnotherForGoods(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// Soho ships, and the croissant has a recipe, so an order makes what is not in stock.
	toStock(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_shipment = true WHERE id = $1`, soho); err != nil {
		t.Fatal(err)
	}
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	asking, asked := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	tomorrow := day("2026-12-28")

	r, err := CreateRequest(ctx, pool, s, asking, asked, RequestDraft{NeededOn: tomorrow, Comment: "For the morning",
		Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "30", Unit: "pcs"},
			{ProductID: flour, Quantity: "2.5", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != RequestNew || r.Direction != RequestFrom || r.PointID != asked || r.PointName != "Soho" ||
		r.Customer != "point" || r.CustomerPointID != asking || r.CustomerPointName != "Mira" ||
		r.NeededOn.Format(time.DateOnly) != "2026-12-28" || r.Comment != "For the morning" || r.OrderID.Valid {
		t.Errorf("the request = %+v", r)
	}
	// Lines by name, in the base unit.
	if len(r.Lines) != 2 || r.Lines[0].Name != "Croissant" || r.Lines[0].Quantity != "30.0000" ||
		r.Lines[1].Name != "flour" || r.Lines[1].Quantity != "2500.0000" || r.Lines[1].BaseUnit != "g" {
		t.Errorf("the lines = %+v", r.Lines)
	}

	// Each point lists it: from Mira, to Soho.
	from, err := Requests(ctx, pool, reader, asking, false, now)
	if err != nil || len(from) != 1 || from[0].Direction != RequestFrom {
		t.Errorf("Mira's requests = %+v %v", from, err)
	}
	to, err := Requests(ctx, pool, reader, asked, false, now)
	if err != nil || len(to) != 1 || to[0].Direction != RequestTo || to[0].CustomerPointName != "Mira" {
		t.Errorf("Soho's requests = %+v %v", to, err)
	}
	if _, err := Requests(ctx, pool, subject(t, pool, nobody), asking, false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("listed without a stock right: %v", err)
	}

	// What a request refuses.
	long := strings.Repeat("я", 501)
	for name, c := range map[string]struct {
		asked string
		d     RequestDraft
		want  error
	}{
		"no line":       {soho, RequestDraft{NeededOn: tomorrow}, ErrRequestNoLines},
		"zero":          {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "0", Unit: "pcs"}}}, ErrRequestQuantity},
		"five decimals": {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1.00001", Unit: "pcs"}}}, ErrRequestQuantity},
		"another unit":  {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "kg"}}}, ErrSupplyUnit},
		"not stored":    {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: productID(t, pool, "Cappuccino"), Quantity: "1", Unit: "pcs"}}}, ErrRequestProduct},
		"hidden":        {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: productID(t, pool, "Old cup"), Quantity: "1", Unit: "pcs"}}}, ErrRequestProduct},
		"twice": {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"},
			{ProductID: croissant, Quantity: "2", Unit: "pcs"}}}, ErrRequestProductTwice},
		"long comment": {soho, RequestDraft{NeededOn: tomorrow, Comment: long, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, ErrRequestComment},
		"itself":       {mira, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, ErrRequestPoint},
		"closed":       {oldTown, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, ErrRequestPoint},
		"unknown":      {"00000000-0000-0000-0000-00000000ffff", RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, ErrRequestPoint},
	} {
		if _, err := CreateRequest(ctx, pool, s, asking, uuid(t, c.asked), c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	one := []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}
	if _, err := CreateRequest(ctx, pool, reader, asking, asked, RequestDraft{NeededOn: tomorrow, Lines: one}, now); err == nil {
		t.Error("asked with stock.view")
	}
	// Only a point with the order type Shipment is asked.
	if _, err := CreateRequest(ctx, pool, s, asked, asking, RequestDraft{NeededOn: tomorrow, Lines: one}, now); !errors.Is(err,
		ErrOrderNotShipment) {
		t.Errorf("asked of a point that does not ship: %v", err)
	}

	// The asking point changes it while new; the asked point does not.
	changed, err := ChangeRequest(ctx, pool, s, asking, r.ID, RequestDraft{NeededOn: day("2026-12-29"),
		Comment: "By eight", Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "25", Unit: "pcs"}}}, now)
	if err != nil || len(changed.Lines) != 1 || changed.Lines[0].Quantity != "25.0000" || changed.Comment != "By eight" ||
		changed.NeededOn.Format(time.DateOnly) != "2026-12-29" {
		t.Fatalf("changed = %+v %v", changed, err)
	}
	if _, err := ChangeRequest(ctx, pool, s, asked, r.ID, RequestDraft{NeededOn: tomorrow, Lines: one}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("changed by the asked point: %v", err)
	}
	if _, err := AcceptRequest(ctx, pool, s, asking, r.ID, "", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("accepted by the asking point: %v", err)
	}

	// Accepted, it opens one order of the type Shipment at the asked point, for the asking one, with what was
	// asked; what was asked is never changed, and it is not cancelled.
	accepted, err := AcceptRequest(ctx, pool, s, asked, r.ID, "", now)
	if err != nil || accepted.Status != RequestAccepted || accepted.Direction != RequestTo || !accepted.OrderID.Valid ||
		accepted.OrderStatus != OrderOpen || accepted.OrderNumber != 1 {
		t.Fatalf("accepted = %+v %v", accepted, err)
	}
	order, err := ReadOrder(ctx, pool, s, asked, accepted.OrderID, nil, true, now)
	if err != nil || order.Type != OrderTypeShipment || order.CustomerPointName != "Mira" || order.RequestID != r.ID ||
		order.NeededOn.Format(time.DateOnly) != "2026-12-29" || order.Comment != "By eight" || len(order.Lines) != 1 || order.Lines[0].Planned != "25.0000" ||
		order.Lines[0].Asked != "25.0000" || order.Lines[0].Missing != "0.0000" {
		t.Errorf("the request's order = %+v %v", order, err)
	}
	if _, err := ChangeRequest(ctx, pool, s, asking, r.ID, RequestDraft{NeededOn: tomorrow, Lines: one}, now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("changed once accepted: %v", err)
	}
	if _, err := CancelRequest(ctx, pool, s, asking, r.ID, now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("cancelled once accepted: %v", err)
	}
	if _, err := AcceptRequest(ctx, pool, s, asked, r.ID, "", now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("accepted twice: %v", err)
	}

	// While its order is live it is not declined, nor given another order; once the order is cancelled the request
	// stays accepted with no live order, and may get a new order or be declined.
	if _, err := DeclineRequest(ctx, pool, s, asked, r.ID, "", now); !errors.Is(err, ErrRequestNotDeclinable) {
		t.Errorf("declined with a live order: %v", err)
	}
	if _, err := OpenRequestOrder(ctx, pool, s, asked, r.ID, now); !errors.Is(err, ErrRequestOrdered) {
		t.Errorf("a second order while one is live: %v", err)
	}
	if _, err := CancelOrder(ctx, pool, s, asked, accepted.OrderID, true, now); err != nil {
		t.Fatal(err)
	}
	if got, err := Requests(ctx, pool, reader, asking, false, now); err != nil || got[0].Status != RequestAccepted ||
		got[0].OrderStatus != OrderCancelled {
		t.Errorf("once its order is cancelled = %+v %v", got, err)
	}
	if _, err := OpenRequestOrder(ctx, pool, s, asking, r.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an order opened by the asking point: %v", err)
	}
	again, err := OpenRequestOrder(ctx, pool, s, asked, r.ID, now)
	if err != nil || again.OrderStatus != OrderOpen || again.OrderID == accepted.OrderID || again.Status != RequestAccepted {
		t.Fatalf("a new order = %+v %v", again, err)
	}
	if _, err := CancelOrder(ctx, pool, s, asked, again.OrderID, true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := DeclineRequest(ctx, pool, s, asked, r.ID, strings.Repeat("я", 301), now); !errors.Is(err, ErrRequestDeclineReason) {
		t.Errorf("a long reason: %v", err)
	}
	declined, err := DeclineRequest(ctx, pool, s, asked, r.ID, "No flour", now)
	if err != nil || declined.Status != RequestDeclined || declined.DeclineReason != "No flour" {
		t.Fatalf("declined = %+v %v", declined, err)
	}
	if _, err := DeclineRequest(ctx, pool, s, asked, r.ID, "", now); !errors.Is(err, ErrRequestNotDeclinable) {
		t.Errorf("declined twice: %v", err)
	}

	// A new one is cancelled by the asking point, or declined without a reason.
	second, err := CreateRequest(ctx, pool, s, asking, asked, RequestDraft{NeededOn: tomorrow, Lines: one}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := CancelRequest(ctx, pool, s, asking, second.ID, now); err != nil || got.Status != RequestCancelled {
		t.Errorf("cancelled = %+v %v", got, err)
	}
	if _, err := CancelRequest(ctx, pool, s, asking, second.ID, now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("cancelled twice: %v", err)
	}
	third, err := CreateRequest(ctx, pool, s, asking, asked, RequestDraft{NeededOn: day("2026-12-30"), Lines: one}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DeclineRequest(ctx, pool, s, asked, third.ID, "", now); err != nil || got.Status != RequestDeclined ||
		got.DeclineReason != "" {
		t.Errorf("declined without a reason = %+v %v", got, err)
	}
	fourth, err := CreateRequest(ctx, pool, s, asking, asked, RequestDraft{NeededOn: day("2026-12-31"), Lines: one}, now)
	if err != nil {
		t.Fatal(err)
	}

	fifth, err := CreateRequest(ctx, pool, s, asking, asked, RequestDraft{NeededOn: tomorrow, Lines: one}, now)
	if err != nil {
		t.Fatal(err)
	}
	// A guest's request, written down (#807 writes them; here by hand): by the guest's name.
	var guest string
	if err := pool.QueryRow(ctx, `INSERT INTO requests (id, point_id, customer, guest_name, guest_phone, guest_address,
		delivery_price, needed_on, status, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'guest', 'Anna', '+100', 'Main st 1', 5, '2026-12-29', 'new', $2, now(),
		now()) RETURNING id::text`, soho, "00000000-0000-0000-0000-0000000000fa").Scan(&guest); err != nil {
		t.Fatal(err)
	}

	// Open ones only, unless the closed ones are asked for: open first by the day they are needed, then the
	// latest day first.
	open, err := Requests(ctx, pool, reader, asked, false, now)
	if err != nil || len(open) != 3 || open[0].ID != fifth.ID || open[1].ID.String() != guest || open[2].ID != fourth.ID {
		t.Fatalf("the open ones = %+v %v", open, err)
	}
	if g := open[1]; g.Customer != "guest" || g.GuestName != "Anna" || g.Direction != RequestTo ||
		g.CustomerPointName != "" {
		t.Errorf("the guest's request = %+v", g)
	}
	if got, err := Requests(ctx, pool, reader, asking, false, now); err != nil || len(got) != 2 {
		t.Errorf("Mira does not see the guest's request: %+v %v", got, err)
	}
	all, err := Requests(ctx, pool, reader, asked, true, now)
	if err != nil || len(all) != 6 || all[0].ID != fifth.ID || all[2].ID != fourth.ID || all[3].ID != third.ID ||
		all[4].ID != r.ID || all[5].ID != second.ID {
		t.Errorf("all = %+v %v", all, err)
	}

	// Every write is recorded.
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('createRequest', 'changeRequest',
		'cancelRequest', 'acceptRequest', 'declineRequest', 'openRequestOrder')`); n != 11 {
		t.Errorf("%d audit records, want 11", n)
	}
	// The request itself was never changed by its orders: what was asked stays as asked.
	if got, err := Requests(ctx, pool, reader, asked, true, now); err != nil {
		t.Fatal(err)
	} else {
		for _, q := range got {
			if q.ID == r.ID && (len(q.Lines) != 1 || q.Lines[0].Quantity != "25.0000") {
				t.Errorf("what was asked = %+v", q.Lines)
			}
		}
	}
}
