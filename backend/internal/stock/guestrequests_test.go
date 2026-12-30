package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A guest's request (#807, #924): a wish, never paid; accepting it opens a guest's order. See
// docs/operations/transfers/requests.md#a-guests-request.

func TestAGuestsRequestIsWrittenDownPricedAndAccepted(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	toStock(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_shipment = true WHERE id = $1`, soho); err != nil {
		t.Fatal(err)
	}
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	point := uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	price := func(product, on, amount string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on,
			created_at, updated_at) SELECT gen_random_uuid(), p.id, $2, 'external', $3::numeric, $4, now(), now()
			FROM products p WHERE p.name = $1`, product, soho, amount, on); err != nil {
			t.Fatal(err)
		}
	}
	price("Croissant", "2026-01-01", "2.60")
	price("flour", "2026-01-01", "1.20")

	// What a guest is offered: products kept in stock with an external price here, by name.
	offered, err := GuestProducts(ctx, pool, s, point, now)
	if err != nil || len(offered) != 2 || offered[0].Name != "Croissant" || offered[0].Price != "2.60" ||
		offered[1].Name != "flour" || offered[1].Price != "1.20" {
		t.Errorf("offered = %+v %v", offered, err)
	}
	if got, err := GuestProducts(ctx, pool, s, uuid(t, mira), now); err != nil || len(got) != 0 {
		t.Errorf("offered at a point with no prices = %+v %v", got, err)
	}
	if _, err := GuestProducts(ctx, pool, reader, point, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("offered with stock.view: %v", err)
	}

	d := GuestDraft{Name: "Anna", Phone: "+100", Address: "Main st 1", DeliveryPrice: "5", NeededOn: day("2026-12-28"),
		Comment: "Ring twice", Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "3", Unit: "pcs"}}}
	r, err := CreateGuestRequest(ctx, pool, s, point, d, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Customer != "guest" || r.Status != RequestNew || r.Direction != RequestTo || r.OrderID.Valid ||
		r.GuestName != "Anna" || r.GuestPhone != "+100" || r.GuestAddress != "Main st 1" || r.DeliveryPrice != "5.00" ||
		r.Comment != "Ring twice" || r.Sum != "12.80" {
		t.Errorf("the request = %+v", r)
	}
	if len(r.Lines) != 1 || r.Lines[0].UnitPrice != "2.60" || r.Lines[0].Amount != "7.80" {
		t.Errorf("the lines = %+v", r.Lines)
	}

	// What it refuses.
	for name, c := range map[string]struct {
		change func(*GuestDraft)
		want   error
	}{
		"no name":        {func(d *GuestDraft) { d.Name = " " }, ErrRequestGuest},
		"no telephone":   {func(d *GuestDraft) { d.Phone = "" }, ErrRequestGuest},
		"no address":     {func(d *GuestDraft) { d.Address = "" }, ErrRequestGuest},
		"below zero":     {func(d *GuestDraft) { d.DeliveryPrice = "-1" }, ErrRequestDeliveryPrice},
		"three decimals": {func(d *GuestDraft) { d.DeliveryPrice = "1.001" }, ErrRequestDeliveryPrice},
		"no line":        {func(d *GuestDraft) { d.Lines = nil }, ErrRequestNoLines},
		"not kept":       {func(d *GuestDraft) { d.Lines[0].ProductID = productID(t, pool, "Cappuccino") }, ErrRequestProduct},
		"hidden":         {func(d *GuestDraft) { d.Lines[0].ProductID = productID(t, pool, "Old cup") }, ErrRequestProduct},
		"zero delivery":  {func(d *GuestDraft) { d.DeliveryPrice = "0" }, nil},
	} {
		draft := d
		draft.Lines = append([]RequestLineDraft{}, d.Lines...)
		c.change(&draft)
		if _, err := CreateGuestRequest(ctx, pool, s, point, draft, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	// Only at a point with the order type Shipment, and only with prices there.
	if _, err := CreateGuestRequest(ctx, pool, s, uuid(t, mira), d, now); !errors.Is(err, ErrOrderNotShipment) {
		t.Errorf("written down at a point that does not ship: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_shipment = true WHERE id = $1`, mira); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateGuestRequest(ctx, pool, s, uuid(t, mira), d, now); !errors.Is(err, ErrRequestNoPrice) {
		t.Errorf("a product with no external price at the point: %v", err)
	}
	if _, err := CreateGuestRequest(ctx, pool, reader, point, d, now); err == nil {
		t.Error("written down with stock.view")
	}

	// Changed while new: a line already on it keeps its price, a line added now is priced now; 125 g at
	// 1.40 a kilogram is 0.175, rounded half up to 0.18.
	price("Croissant", "2026-12-27", "3.00")
	// A price emptied from a day is no price: the product is neither offered nor added.
	if _, err := pool.Exec(ctx, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'external', NULL, '2026-12-20', now(), now())`,
		flour, soho); err != nil {
		t.Fatal(err)
	}
	if got, err := GuestProducts(ctx, pool, s, point, now); err != nil || len(got) != 1 || got[0].Price != "3.00" {
		t.Errorf("offered with flour's price emptied = %+v %v", got, err)
	}
	d.Lines = []RequestLineDraft{{ProductID: croissant, Quantity: "4", Unit: "pcs"},
		{ProductID: flour, Quantity: "0.125", Unit: "kg"}}
	d.DeliveryPrice, d.Comment = "4.50", ""
	if _, err := ChangeGuestRequest(ctx, pool, s, point, r.ID, d, now); !errors.Is(err, ErrRequestNoPrice) {
		t.Errorf("a line added with no price: %v", err)
	}
	price("flour", "2026-12-27", "1.40")
	changed, err := ChangeGuestRequest(ctx, pool, s, point, r.ID, d, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed.Lines) != 2 || changed.Lines[0].UnitPrice != "2.60" || changed.Lines[0].Amount != "10.40" ||
		changed.Lines[1].UnitPrice != "1.40" || changed.Lines[1].Amount != "0.18" || changed.Sum != "15.08" ||
		changed.Comment != "" {
		t.Errorf("changed = %+v", changed)
	}
	if _, err := ChangeRequest(ctx, pool, s, point, r.ID, RequestDraft{NeededOn: d.NeededOn, Lines: d.Lines}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("changed as a point's request: %v", err)
	}
	if _, err := ChangeGuestRequest(ctx, pool, s, uuid(t, mira), r.ID, d, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("changed at another point: %v", err)
	}

	// Accepted, it opens the guest's order: the name, telephone, address, the lines at the prices of the request
	// and the delivery price; nothing about payment until the order is completed.
	if _, err := Put(ctx, db.New(pool), Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("1000"), dec("0.001"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	accepted, err := AcceptRequest(ctx, pool, s, point, r.ID, "", now)
	if err != nil || accepted.Status != RequestAccepted || !accepted.OrderID.Valid {
		t.Fatalf("accepted = %+v %v", accepted, err)
	}
	order, err := ReadOrder(ctx, pool, s, point, accepted.OrderID, nil, true, now)
	if err != nil || order.Customer != CustomerGuest || order.GuestName != "Anna" || order.GuestPhone != "+100" ||
		order.GuestAddress != "Main st 1" || order.DeliveryPrice != "4.50" || order.Brings != "15.08" ||
		len(order.Lines) != 2 || order.Lines[0].UnitPrice != "2.60" || order.Lines[1].UnitPrice != "1.40" ||
		order.Lines[1].FromStock != "125.0000" || order.PaymentMethod != "" {
		t.Errorf("the guest's order = %+v %v", order, err)
	}
	if _, err := ChangeGuestRequest(ctx, pool, s, point, r.ID, d, now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("changed once accepted: %v", err)
	}
	if _, err := CancelRequest(ctx, pool, s, point, r.ID, now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("cancelled once accepted: %v", err)
	}

	// A new one is declined by the point, or cancelled by anyone with stock.edit at the point that wrote it down.
	second, err := CreateGuestRequest(ctx, pool, s, point, d, now)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DeclineRequest(ctx, pool, s, point, second.ID, "No courier", now); err != nil || got.Status != RequestDeclined {
		t.Errorf("declined = %+v %v", got, err)
	}
	third, err := CreateGuestRequest(ctx, pool, s, point, d, now)
	if err != nil {
		t.Fatal(err)
	}
	other := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ona", "point.stock.edit")
	if got, err := CancelRequest(ctx, pool, other, point, third.ID, now); err != nil || got.Status != RequestCancelled {
		t.Errorf("cancelled by another = %+v %v", got, err)
	}

	// Every write is recorded.
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('createGuestRequest',
		'changeGuestRequest', 'acceptRequest', 'cancelRequest', 'declineRequest')`); n != 8 {
		t.Errorf("%d audit records, want 8", n)
	}
}
