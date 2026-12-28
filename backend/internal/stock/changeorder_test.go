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

// Changing and cancelling an open order (#925). See docs/operations/selling/order.md#an-open-order.

func TestAnOpenOrderIsChangedAndCancelled(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	q := db.New(pool)
	toStock(t, pool)
	const tomas = "00000000-0000-0000-0000-0000000000fa"
	s := withRights(t, pool, tomas, "Tomas", "point.stock.edit", "point.stock.view")
	point, soho := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_shipment = true WHERE id = $1`, mira)
	price := func(product, on, amount string) {
		t.Helper()
		exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
			updated_at) SELECT gen_random_uuid(), p.id, $2, 'external', $3::numeric, $4, now(), now()
			FROM products p WHERE p.name = $1`, product, mira, amount, on)
	}
	price("Croissant", "2026-01-01", "2.60")
	price("flour", "2026-01-01", "1.20")
	for _, m := range []struct {
		product pgtype.UUID
		qty     string
	}{{flour, "1000"}, {croissant, "10"}} {
		if _, err := Put(plain, q, Move{PointID: point, ProductID: m.product, Type: MoveSupply, Day: day("2026-12-26")},
			dec(m.qty), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	reserved := func(product pgtype.UUID) string {
		t.Helper()
		page, err := ProductAtPoint(ctx, pool, s, point, product, now)
		if err != nil {
			t.Fatal(err)
		}
		return page.Reserved
	}
	needed := day("2026-12-29")
	o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "10", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	// From a request, which none of what follows changes.
	var request string
	if err := pool.QueryRow(plain, `INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, status,
		created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'point', $2, '2026-12-29', 'accepted', $3,
		now(), now()) RETURNING id::text`, mira, soho, tomas).Scan(&request); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE orders SET request_id = $1 WHERE id = $2`, request, o.ID)
	if r := reserved(croissant); r != "10.0000" {
		t.Fatalf("croissants reserved after opening: %s", r)
	}

	// For a guest instead, more croissants, all 10 ready ones still from stock: the order's own reserve does
	// not stand in its way; the reserve follows at once.
	ship := func(d ShipOrderDraft) (Order, error) {
		return ChangeOrder(ctx, pool, s, point, o.ID, OrderChangeDraft{Type: OrderTypeShipment, Ship: d}, now)
	}
	got, err := ship(ShipOrderDraft{Guest: &Guest{Name: "Ana", Phone: "+370600", Address: "Mira 1",
		DeliveryPrice: "2"}, NeededOn: day("2026-12-30"), Comment: "Ring twice", Lines: []ShipLineDraft{
		{ProductID: croissant, Quantity: "12", Unit: "pcs", FromStock: "10"}}})
	if err != nil {
		t.Fatalf("for a guest: %v", err)
	}
	if got.Customer != CustomerGuest || got.GuestName != "Ana" || got.Comment != "Ring twice" ||
		got.NeededOn.Format(time.DateOnly) != "2026-12-30" || got.CustomerPointName != "" ||
		got.Lines[0].FromStock != "10.0000" || got.Lines[0].ToMake != "2.0000" || got.Lines[0].UnitPrice != "2.60" ||
		got.Brings != "33.20" {
		t.Errorf("changed for a guest = %+v", got)
	}
	if r := reserved(flour); r != "200.0000" {
		t.Errorf("flour reserved for 2 to make: %s", r)
	}
	// A new price: the croissant keeps the price it was added at, flour takes today's.
	price("Croissant", "2026-12-27", "3.00")
	price("flour", "2026-12-27", "2.00")
	got, err = ship(ShipOrderDraft{Guest: &Guest{Name: "Ana", Phone: "+370600", Address: "Mira 1", DeliveryPrice: "2"},
		NeededOn: needed, Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "12", Unit: "pcs"},
			{ProductID: flour, Quantity: "500", Unit: "g"}}})
	if err != nil || got.Lines[0].UnitPrice != "2.60" || got.Lines[1].UnitPrice != "2.00" || got.Brings != "34.20" {
		t.Errorf("the prices kept = %+v %v", got, err)
	}
	// Checked as a new one: more from stock than there is.
	if _, err := ship(ShipOrderDraft{CustomerPointID: soho, NeededOn: needed, Lines: []ShipLineDraft{
		{ProductID: croissant, Quantity: "12", Unit: "pcs", FromStock: "11"}}}); !errors.Is(err, ErrOrderFromStock) {
		t.Errorf("more from stock than there is: %v", err)
	}

	// To stock: from stock is dropped, the order is the point's own and makes all of it.
	got, err = ChangeOrder(ctx, pool, s, point, o.ID, OrderChangeDraft{Type: OrderTypeToStock, Ship: ShipOrderDraft{
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "5", Unit: "pcs"}}}}, now)
	if err != nil {
		t.Fatalf("to stock: %v", err)
	}
	if got.Type != OrderTypeToStock || got.Customer != CustomerPoint || got.Lines[0].Planned != "5.0000" {
		t.Errorf("changed to stock = %+v", got)
	}
	var customer string
	var guest, needs, total pgtype.Text
	if err := pool.QueryRow(plain, `SELECT customer, guest_name, needed_on::text, total::text FROM orders WHERE id = $1`,
		o.ID).Scan(&customer, &guest, &needs, &total); err != nil || customer != CustomerPoint || guest.Valid ||
		needs.Valid || total.Valid {
		t.Errorf("the order to stock keeps %s %v %v %v %v", customer, guest, needs, total, err)
	}
	if r, f := reserved(croissant), reserved(flour); r != "0.0000" || f != "500.0000" {
		t.Errorf("reserved to stock: croissants %s flour %s", r, f)
	}
	// And back to ship, for a point.
	if got, err = ship(ShipOrderDraft{CustomerPointID: soho, NeededOn: needed, Lines: []ShipLineDraft{
		{ProductID: croissant, Quantity: "3", Unit: "pcs"}}}); err != nil || got.CustomerPointName != "Soho" ||
		got.Lines[0].FromStock != "3.0000" {
		t.Errorf("back to ship = %+v %v", got, err)
	}

	// To a type the point does not work with, or to ship for nobody: refused.
	exec(`UPDATE points SET orders_to_stock = false WHERE id = $1`, mira)
	if _, err := ChangeOrder(ctx, pool, s, point, o.ID, OrderChangeDraft{Type: OrderTypeToStock, Ship: ShipOrderDraft{
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "5", Unit: "pcs"}}}}, now); !errors.Is(err,
		ErrOrderNotToStock) {
		t.Errorf("to stock at a point that does not work to stock: %v", err)
	}
	exec(`UPDATE points SET orders_to_stock = true WHERE id = $1`, mira)
	if _, err := ship(ShipOrderDraft{NeededOn: needed, Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "1",
		Unit: "pcs"}}}); !errors.Is(err, ErrOrderCustomer) {
		t.Errorf("to ship for nobody: %v", err)
	}
	exec(`UPDATE points SET orders_shipment = false WHERE id = $1`, mira)
	if _, err := ship(ShipOrderDraft{CustomerPointID: soho, NeededOn: needed, Lines: []ShipLineDraft{
		{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}); !errors.Is(err, ErrOrderNotShipment) {
		t.Errorf("to ship at a point that does not ship: %v", err)
	}
	exec(`UPDATE points SET orders_shipment = true WHERE id = $1`, mira)

	// Cancelled it frees its reserve and moves nothing; without the feature it is not found.
	if _, err := CancelOrder(ctx, pool, s, point, o.ID, false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("cancelled without the feature: %v", err)
	}
	cancelled, err := CancelOrder(ctx, pool, s, point, o.ID, true, now)
	if err != nil || cancelled.Status != OrderCancelled {
		t.Fatalf("cancelled = %+v %v", cancelled, err)
	}
	if r := reserved(croissant); r != "0.0000" {
		t.Errorf("croissants reserved after the cancellation: %s", r)
	}
	if got := stockOf(t, pool, point, croissant); got != "0.002000×10.0000" {
		t.Errorf("croissants after the cancellation = %s", got)
	}
	if _, err := CancelOrder(ctx, pool, s, point, o.ID, true, now); !errors.Is(err, ErrOrderNotOpen) {
		t.Errorf("cancelled twice: %v", err)
	}
	if _, err := ship(ShipOrderDraft{CustomerPointID: soho, NeededOn: needed, Lines: []ShipLineDraft{
		{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}); !errors.Is(err, ErrOrderNotOpen) {
		t.Errorf("a cancelled order changed: %v", err)
	}
	// The request stays as it was: accepted, now with no live order.
	var status string
	if err := pool.QueryRow(plain, `SELECT status FROM requests WHERE id = $1`, request).Scan(&status); err != nil ||
		status != "accepted" {
		t.Errorf("the request = %s %v", status, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'changeOrder'`); n != 4 {
		t.Errorf("audit records of changes = %d, want 4", n)
	}
	// The change of the prices records the old price of the line it replaced, and the change to stock the
	// prices of the guest's lines it dropped; the cancellation is recorded.
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'changeOrder'
		AND payload::text LIKE '%"unit_price": "2.60"%' AND payload::text LIKE '%"unit_price": "2.00"%'`); n != 2 {
		t.Errorf("audit records with the old and the new price = %d, want 2", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'cancelOrder'
		AND payload::text LIKE '%"cancelled"%'`); n != 1 {
		t.Errorf("audit records of the cancellation = %d, want 1", n)
	}

	// A completed order to ship is not cancelled: what went wrong after it is a refund.
	done, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE orders SET status = 'completed', completed_at = now(), completed_on = occurred_on WHERE id = $1`,
		done.ID)
	if _, err := CancelOrder(ctx, pool, s, point, done.ID, true, now); !errors.Is(err, ErrOrderNotOpen) {
		t.Errorf("a completed order to ship cancelled: %v", err)
	}
}
