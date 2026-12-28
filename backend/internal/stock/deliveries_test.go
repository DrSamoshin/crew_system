package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Delivery to a guest (#810). See docs/operations/transfers/shipment-and-receipt.md#delivery-to-a-guest.

func TestADeliveryIsPaidBeforeItLeavesAndDeliveredWhole(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	point := uuid(t, mira)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	price := func(product, on, amount string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on,
			created_at, updated_at) SELECT gen_random_uuid(), p.id, $2, 'external', $3::numeric, $4, now(), now()
			FROM products p WHERE p.name = $1`, product, mira, amount, on); err != nil {
			t.Fatal(err)
		}
	}
	price("Croissant", "2026-01-01", "2.60")
	price("flour", "2026-01-01", "1.20")
	// Croissants at a cost of 1.20, flour at 2.00 a kilogram.
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-26")},
		dec("20"), dec("1.20"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("1000"), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	guest := GuestDraft{Name: "Anna", Phone: "+100", Address: "Main st 1", DeliveryPrice: "5"}
	lines := []ShipmentLineDraft{{ProductID: croissant, Quantity: "3", Unit: "pcs"},
		{ProductID: flour, Quantity: "0.125", Unit: "kg"}}

	// Made unpaid, without a request: each line at the external price here, kept on the line; 125 g at 1.20
	// a kilogram is 0.15.
	g := guest
	d, err := CreateShipment(ctx, pool, s, point, ShipmentDraft{Guest: &g, Comment: "Ring twice", Lines: lines}, now)
	if err != nil {
		t.Fatal(err)
	}
	if d.Customer != "guest" || d.Status != ShipmentReady || d.Direction != ShipmentOut || d.GuestName != "Anna" ||
		d.GuestPhone != "+100" || d.GuestAddress != "Main st 1" || d.DeliveryPrice != "5.00" || d.Paid ||
		d.PaymentMethod != "" || d.Comment != "Ring twice" || d.Sum != "12.95" || d.CustomerPointID.Valid {
		t.Errorf("the delivery = %+v", d)
	}
	if len(d.Lines) != 2 || d.Lines[0].UnitPrice != "2.60" || d.Lines[0].Amount != "7.80" ||
		d.Lines[1].UnitPrice != "1.20" || d.Lines[1].Amount != "0.15" {
		t.Errorf("its lines = %+v", d.Lines)
	}
	// It reserves the goods as any shipment.
	page, err := ProductAtPoint(ctx, pool, reader, point, croissant, now)
	if err != nil || page.Reserved != "3.0000" || len(page.Reserving) != 1 || page.Reserving[0].GuestName != "Anna" {
		t.Errorf("croissants at Mira = %+v %v", page, err)
	}

	// What a delivery refuses.
	for name, c := range map[string]struct {
		change func(*ShipmentDraft)
		want   error
	}{
		"no name":     {func(d *ShipmentDraft) { d.Guest.Name = " " }, ErrRequestGuest},
		"no address":  {func(d *ShipmentDraft) { d.Guest.Address = "" }, ErrRequestGuest},
		"below zero":  {func(d *ShipmentDraft) { d.Guest.DeliveryPrice = "-1" }, ErrRequestDeliveryPrice},
		"another way": {func(d *ShipmentDraft) { d.Guest.PaymentMethod = "cheque" }, ErrRequestPaymentMethod},
		"to a point":  {func(d *ShipmentDraft) { d.ToPointID = uuid(t, soho) }, ErrShipmentPoint},
		"above": {func(d *ShipmentDraft) {
			d.Lines = []ShipmentLineDraft{{ProductID: croissant, Quantity: "18", Unit: "pcs"}}
		}, ErrShipmentAvailable},
		"zero": {func(d *ShipmentDraft) { d.Guest.DeliveryPrice = "0" }, nil},
	} {
		g := guest
		draft := ShipmentDraft{Guest: &g, Lines: []ShipmentLineDraft{lines[0]}}
		c.change(&draft)
		got, err := CreateShipment(ctx, pool, s, point, draft, now)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
		if err == nil {
			if _, err := CancelShipment(ctx, pool, s, point, got.ID, now); err != nil {
				t.Fatal(err)
			}
		}
	}
	g = guest
	if _, err := CreateShipment(ctx, pool, s, uuid(t, soho), ShipmentDraft{Guest: &g, Lines: lines}, now); !errors.Is(err, ErrRequestNoPrice) {
		t.Errorf("a product with no external price at the point: %v", err)
	}

	// Unpaid it neither leaves nor is delivered.
	if _, err := SendShipment(ctx, pool, s, point, d.ID, now); !errors.Is(err, ErrDeliveryUnpaid) {
		t.Errorf("sent unpaid: %v", err)
	}
	if _, err := DeliverShipment(ctx, pool, s, point, d.ID, now); !errors.Is(err, ErrDeliveryUnpaid) {
		t.Errorf("delivered unpaid: %v", err)
	}

	// Unpaid, its lines change as on any ready shipment: a line already on it keeps its price, a line added
	// later is priced when it is added — 250 g at 1.40 is 0.35.
	if _, err := ChangeShipmentLines(ctx, pool, s, point, d.ID, lines[:1], now); err != nil {
		t.Fatal(err)
	}
	price("Croissant", "2026-12-27", "3.00")
	price("flour", "2026-12-27", "1.40")
	changed, err := ChangeShipmentLines(ctx, pool, s, point, d.ID, []ShipmentLineDraft{
		{ProductID: croissant, Quantity: "4", Unit: "pcs"}, {ProductID: flour, Quantity: "250", Unit: "g"}}, now)
	if err != nil || len(changed.Lines) != 2 || changed.Lines[0].Amount != "10.40" || changed.Lines[1].UnitPrice != "1.40" ||
		changed.Lines[1].Amount != "0.35" || changed.Sum != "15.75" {
		t.Fatalf("changed = %+v %v", changed, err)
	}
	// And so does its delivery price, with the guest and the comment.
	corrected, err := ChangeDeliveryGuest(ctx, pool, s, point, d.ID, GuestDraft{Name: "Anna K", Phone: "+101",
		Address: "Main st 2", DeliveryPrice: "4.50"}, now)
	if err != nil || corrected.GuestName != "Anna K" || corrected.GuestPhone != "+101" || corrected.GuestAddress != "Main st 2" ||
		corrected.DeliveryPrice != "4.50" || corrected.Comment != "" || corrected.Sum != "15.25" {
		t.Errorf("corrected = %+v %v", corrected, err)
	}
	if _, err := ChangeDeliveryGuest(ctx, pool, s, point, d.ID, GuestDraft{Phone: "+1", Address: "x", DeliveryPrice: "1"}, now); !errors.Is(err, ErrRequestGuest) {
		t.Errorf("corrected with no name: %v", err)
	}

	// Paid once; then its lines and its prices are kept, and only the guest and the comment change.
	if _, err := RecordDeliveryPayment(ctx, pool, s, point, d.ID, "cheque", now); !errors.Is(err, ErrRequestPaymentMethod) {
		t.Errorf("paid by cheque: %v", err)
	}
	paid, err := RecordDeliveryPayment(ctx, pool, s, point, d.ID, "card", now)
	if err != nil || !paid.Paid || paid.PaymentMethod != "card" {
		t.Fatalf("paid = %+v %v", paid, err)
	}
	if _, err := RecordDeliveryPayment(ctx, pool, s, point, d.ID, "cash", now); !errors.Is(err, ErrDeliveryPaid) {
		t.Errorf("paid again: %v", err)
	}
	if _, err := ChangeShipmentLines(ctx, pool, s, point, d.ID, lines, now); !errors.Is(err, ErrDeliveryPaid) {
		t.Errorf("lines changed once paid: %v", err)
	}
	if _, err := ChangeDeliveryGuest(ctx, pool, s, point, d.ID, GuestDraft{Name: "Anna", Phone: "+101",
		Address: "Main st 2", DeliveryPrice: "6"}, now); !errors.Is(err, ErrDeliveryPaid) {
		t.Errorf("delivery price changed once paid: %v", err)
	}
	if got, err := ChangeDeliveryGuest(ctx, pool, s, point, d.ID, GuestDraft{Name: "Anna", Phone: "+101",
		Address: "Main st 3", DeliveryPrice: "4.5", Comment: "Gate code 12"}, now); err != nil || got.GuestAddress != "Main st 3" ||
		got.Comment != "Gate code 12" || got.Sum != "15.25" {
		t.Errorf("the guest corrected once paid = %+v %v", got, err)
	}

	// In the point's list of shipments out, to the guest's name, with how it was paid; what a guest pays is
	// seen by whoever sees the delivery.
	out, err := Shipments(ctx, pool, reader, point, ShipmentOpen, ShipmentOut, now)
	if err != nil || len(out) != 1 || out[0].ID != d.ID || out[0].GuestName != "Anna" || out[0].PaymentMethod != "card" ||
		out[0].Sum != "15.25" {
		t.Errorf("Mira's shipments out = %+v %v", out, err)
	}
	if got, err := ReadShipment(ctx, pool, reader, point, d.ID, nil, now); err != nil || got.DeliveryPrice != "4.50" ||
		got.Sum != "15.25" || got.Lines[0].UnitPrice != "2.60" || got.Lines[0].Amount != "10.40" || got.Pays != "" {
		t.Errorf("the delivery with stock.view = %+v %v", got, err)
	}
	if _, err := RecordDeliveryPayment(ctx, pool, reader, point, d.ID, "cash", now); err == nil {
		t.Error("paid with stock.view")
	}
	if _, err := ChangeDeliveryGuest(ctx, pool, reader, point, d.ID, GuestDraft{Name: "Anna", Phone: "+101",
		Address: "Main st 3", DeliveryPrice: "4.50"}, now); err == nil {
		t.Error("corrected with stock.view")
	}

	// Sent, it is neither corrected nor cancelled, and no point receives it.
	if _, err := SendShipment(ctx, pool, reader, point, d.ID, now); err == nil {
		t.Error("sent with stock.view")
	}
	if sent, err := SendShipment(ctx, pool, s, point, d.ID, now); err != nil || sent.Status != ShipmentOnTheWay {
		t.Fatalf("sent = %+v %v", sent, err)
	}
	if _, err := ChangeDeliveryGuest(ctx, pool, s, point, d.ID, GuestDraft{Name: "Anna", Phone: "+101",
		Address: "Main st 3", DeliveryPrice: "4.50"}, now); !errors.Is(err, ErrShipmentNotReady) {
		t.Errorf("corrected on the way: %v", err)
	}
	if _, err := CancelShipment(ctx, pool, s, point, d.ID, now); !errors.Is(err, ErrDeliveryLeft) {
		t.Errorf("cancelled on the way: %v", err)
	}
	if _, err := ReceiveShipment(ctx, pool, s, uuid(t, soho), d.ID, lines, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("received by a point: %v", err)
	}

	// Delivered: whole, the goods leaving at cost as sales on the point's day.
	if _, err := DeliverShipment(ctx, pool, reader, point, d.ID, now); err == nil {
		t.Error("delivered with stock.view")
	}
	delivered, err := DeliverShipment(ctx, pool, s, point, d.ID, now)
	if err != nil || delivered.Status != ShipmentReceived || delivered.Since.Format(time.DateOnly) != "2026-12-27" ||
		delivered.Lines[0].Accepted != "4.0000" || delivered.Lines[1].Accepted != "250.0000" {
		t.Fatalf("delivered = %+v %v", delivered, err)
	}
	if _, err := DeliverShipment(ctx, pool, s, point, d.ID, now); !errors.Is(err, ErrShipmentNotOpen) {
		t.Errorf("delivered twice: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'sale' AND shipment_id = '`+
		uuidText(d.ID)+`' AND occurred_on = '2026-12-27' AND (product_id = '`+uuidText(croissant)+
		`' AND quantity = -4 AND amount = -4.80 OR product_id = '`+uuidText(flour)+`' AND quantity = -250 AND amount = -0.50)`); n != 2 {
		t.Errorf("%d sale movements, want 2", n)
	}
	balances, err := PointStock(ctx, pool, reader, point, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range balances.Products {
		if b.Card.ID == croissant && (b.OnHand != "16.0000" || b.Reserved != "0.0000") ||
			b.Card.ID == flour && b.OnHand != "750.0000" {
			t.Errorf("%s's balance = %+v", b.Card.Name, b)
		}
	}
	// The lines with the delivery price are the point's income on that day: 10.40 + 0.35 + 4.50.
	if got, err := DeliveryIncome(ctx, q, point, day("2026-12-27"), day("2026-12-27")); err != nil || got.StringFixed(2) != "15.25" {
		t.Errorf("the income = %s %v", got, err)
	}
	if got, err := DeliveryIncome(ctx, q, point, day("2026-12-28"), day("2026-12-31")); err != nil || !got.IsZero() {
		t.Errorf("the income of later days = %s %v", got, err)
	}
}

func TestADeliveryFromAGuestsRequestIsCopiedAsAsked(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	point := uuid(t, mira)
	croissant := productID(t, pool, "Croissant")
	if _, err := pool.Exec(ctx, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'external', 2.60, '2026-01-01', now(), now())`,
		croissant, mira); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-26")},
		dec("10"), dec("1.20"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	request := func(quantity string) Request {
		t.Helper()
		r, err := CreateGuestRequest(ctx, pool, s, point, GuestDraft{Name: "Anna", Phone: "+100", Address: "Main st 1",
			DeliveryPrice: "5", PaymentMethod: "cash", NeededOn: day("2026-12-28"), Comment: "Ring twice",
			Lines: []RequestLineDraft{{ProductID: croissant, Quantity: quantity, Unit: "pcs"}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		if r, err = AcceptRequest(ctx, pool, s, point, r.ID, now); err != nil {
			t.Fatal(err)
		}
		return r
	}

	// Made only when all of it is available.
	if _, err := CreateShipment(ctx, pool, s, point, ShipmentDraft{RequestID: request("11").ID}, now); !errors.Is(err, ErrShipmentAvailable) {
		t.Errorf("a request above what is available: %v", err)
	}
	r := request("4")
	// Its guest, lines, prices, delivery price and payment are copied as asked: nothing is given besides.
	g := GuestDraft{Name: "Bob", Phone: "+1", Address: "x", DeliveryPrice: "0"}
	for name, draft := range map[string]ShipmentDraft{
		"lines":     {RequestID: r.ID, Lines: []ShipmentLineDraft{{ProductID: croissant, Quantity: "3", Unit: "pcs"}}},
		"a point":   {RequestID: r.ID, ToPointID: uuid(t, soho)},
		"a guest":   {RequestID: r.ID, Guest: &g},
		"a comment": {RequestID: r.ID, Comment: "Leave at the door"},
	} {
		if _, err := CreateShipment(ctx, pool, s, point, draft, now); !errors.Is(err, ErrShipmentRequest) {
			t.Errorf("with %s: %v", name, err)
		}
	}
	// Whatever the external price is now.
	if _, err := pool.Exec(ctx, `UPDATE product_point_prices SET price = 3.50 WHERE product_id = $1`, croissant); err != nil {
		t.Fatal(err)
	}
	d, err := CreateShipment(ctx, pool, s, point, ShipmentDraft{RequestID: r.ID}, now)
	if err != nil {
		t.Fatal(err)
	}
	if d.Customer != "guest" || d.RequestID != r.ID || d.GuestName != "Anna" || d.GuestAddress != "Main st 1" ||
		d.DeliveryPrice != "5.00" || !d.Paid || d.PaymentMethod != "cash" || d.Comment != "Ring twice" ||
		len(d.Lines) != 1 || d.Lines[0].Quantity != "4.0000" || d.Lines[0].UnitPrice != "2.60" || d.Sum != "15.40" {
		t.Errorf("the delivery = %+v", d)
	}
	if _, err := CreateShipment(ctx, pool, s, point, ShipmentDraft{RequestID: r.ID}, now); !errors.Is(err, ErrShipmentRequest) {
		t.Errorf("a second delivery of the request: %v", err)
	}

	// Cancelled while ready, its request stays accepted and paid, and may get a new delivery.
	if got, err := CancelShipment(ctx, pool, s, point, d.ID, now); err != nil || got.Status != ShipmentCancelled {
		t.Fatalf("cancelled = %+v %v", got, err)
	}
	if got, err := readRequest(ctx, q, point, r.ID); err != nil || got.Status != RequestAccepted || !got.Paid {
		t.Errorf("the request once its delivery is cancelled = %+v %v", got, err)
	}
	again, err := CreateShipment(ctx, pool, s, point, ShipmentDraft{RequestID: r.ID}, now)
	if err != nil {
		t.Fatal(err)
	}
	// Delivered from ready, on the way skipped: its request is done.
	if got, err := DeliverShipment(ctx, pool, s, point, again.ID, now); err != nil || got.Status != ShipmentReceived {
		t.Fatalf("delivered = %+v %v", got, err)
	}
	if got, err := readRequest(ctx, q, point, r.ID); err != nil || got.Status != RequestDone {
		t.Errorf("the request once delivered = %+v %v", got, err)
	}
	// A cancelled delivery is never income: only the delivered one, 10.40 + 5.00.
	if got, err := DeliveryIncome(ctx, q, point, day("2026-12-01"), day("2026-12-31")); err != nil || got.StringFixed(2) != "15.40" {
		t.Errorf("the income = %s %v", got, err)
	}

	// Every write is recorded.
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('createShipment', 'cancelShipment',
		'deliverShipment')`); n != 4 {
		t.Errorf("%d audit records, want 4", n)
	}
}
