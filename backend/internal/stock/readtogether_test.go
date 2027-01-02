package stock

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The lists of Sales read their orders together (#1395): how many queries a list takes does not depend on how many
// orders it holds, and each order is answered as it is read alone. See docs/web/sales.md.

// countedDB counts the queries sent through it by the name sqlc gives each.
type countedDB struct {
	db.DBTX
	byName map[string]int
	total  int
}

func (c *countedDB) count(sql string) {
	c.total++
	if name, ok := strings.CutPrefix(sql, "-- name: "); ok {
		name, _, _ = strings.Cut(name, " ")
		c.byName[name]++
	}
}

func (c *countedDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.count(sql)
	return c.DBTX.Query(ctx, sql, args...)
}

func (c *countedDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.count(sql)
	return c.DBTX.QueryRow(ctx, sql, args...)
}

func TestGuestsOrdersAreReadTogether(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithOrderReserve(plain))
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_on_site = true, orders_shipment = true WHERE id = $1`, mira)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $1, 'external', CASE WHEN p.name = 'Croissant' THEN 4.10 ELSE 24.80 END,
			'2026-01-01', now(), now() FROM products p WHERE p.name IN ('Croissant', 'Cappuccino')`, mira)
	var tag pgtype.UUID
	if err := pool.QueryRow(plain, `INSERT INTO tags (id, org_id, name, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Regular', true, now(), now()) RETURNING id`, orgID).Scan(&tag); err != nil {
		t.Fatal(err)
	}
	point := uuid(t, mira)
	croissant, cappuccino := productID(t, pool, "Croissant"), productID(t, pool, "Cappuccino")
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	write := func(d SaleOrderDraft) SaleOrder {
		t.Helper()
		d.PaymentMethod = PaymentCard
		o, err := CreateSaleOrder(ctx, pool, seller, point, d, now)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	two := []SaleLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}, {ProductID: cappuccino, Quantity: "1", Unit: "pcs"}}
	one := []SaleLineDraft{{ProductID: cappuccino, Quantity: "3", Unit: "pcs"}}
	delivery := func() SaleOrder {
		t.Helper()
		o := write(SaleOrderDraft{Type: OrderTypeShipment, Lines: two, Delivery: &SaleDelivery{Name: "Mantas",
			Phone: "+370 600", Address: "Gedimino 1", NeededOn: day("2026-12-28"), DeliveryPrice: "3.50"}})
		if _, err := CompleteSaleOrder(ctx, pool, seller, point, o.ID, now); err != nil {
			t.Fatal(err)
		}
		var shipment pgtype.UUID
		if err := pool.QueryRow(plain, `SELECT id FROM shipments WHERE order_id = $1`, o.ID).Scan(&shipment); err != nil {
			t.Fatal(err)
		}
		if _, err := CancelShipment(ctx, pool, seller, point, shipment, now); err != nil {
			t.Fatal(err)
		}
		return o
	}

	// A day of a delivery, one with a tag and a line given back, one given back whole, one as it was sold, and another
	// delivery.
	sent := delivery()
	tagged := write(SaleOrderDraft{Type: OrderTypeOnSite, Lines: two, TagIDs: []pgtype.UUID{tag}, Comment: "warm", Complete: true})
	gone := write(SaleOrderDraft{Type: OrderTypeOnSite, Lines: one, Complete: true})
	sold := write(SaleOrderDraft{Type: OrderTypeOnSite, Lines: one, Complete: true})
	last := delivery()
	for id, l := range map[pgtype.UUID]SaleRefundLineDraft{
		tagged.ID: {LineID: tagged.Lines[0].ID, Quantity: "1", Unit: "pcs"},
		gone.ID:   {LineID: gone.Lines[0].ID, Quantity: "3", Unit: "pcs"},
	} {
		if _, err := RefundSaleOrder(ctx, pool, seller, point, id, SaleRefundDraft{Method: PaymentCash,
			Lines: []SaleRefundLineDraft{l}}, now); err != nil {
			t.Fatal(err)
		}
	}
	asAlone := func(list []SaleOrder, ids ...pgtype.UUID) {
		t.Helper()
		if len(list) != len(ids) {
			t.Fatalf("%d orders, want %d: %+v", len(list), len(ids), list)
		}
		for i, id := range ids {
			alone, err := ReadSaleOrder(ctx, pool, seller, point, id, now)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(list[i], alone) {
				t.Errorf("order %d in the list = %+v, alone %+v", i, list[i], alone)
			}
		}
	}
	readDay := func(f SaleDayFilter) (SaleDay, int) {
		t.Helper()
		c := &countedDB{DBTX: pool, byName: map[string]int{}}
		d, err := ReadSaleDay(ctx, c, seller, point, f, now)
		if err != nil {
			t.Fatal(err)
		}
		return d, c.total
	}
	single, few := readDay(SaleDayFilter{Number: &sent.Number})
	asAlone(single.Orders, sent.ID)
	all, many := readDay(SaleDayFilter{})
	asAlone(all.Orders, last.ID, sold.ID, gone.ID, tagged.ID, sent.ID)
	if few != many {
		t.Errorf("one order takes %d queries, five take %d", few, many)
	}
	if got := all.Orders[3]; len(got.Lines) != 2 || got.Lines[0].Quantity != "1.0000" || got.Lines[0].Total != "4.10" ||
		len(got.Tags) != 1 || got.Tags[0].Name != "Regular" || len(got.Refunds) != 1 ||
		got.Refunds[0].RefundedByName != "Tomas" || got.Refunded != RefundedPartly || got.BringsNow != "28.90" {
		t.Errorf("the one with a tag = %+v", got)
	}
	if got := all.Orders[2]; len(got.Lines) != 0 || got.Refunded != RefundedWhole || got.Refundable || len(got.Tags) != 0 {
		t.Errorf("the one given back whole = %+v", got)
	}
	if got := all.Orders[1]; len(got.Lines) != 1 || len(got.Refunds) != 0 || got.Refunded != "" || got.ShipmentStatus != "" {
		t.Errorf("the one as it was sold = %+v", got)
	}
	if got := all.Orders[4]; got.ShipmentStatus != ShipmentCancelled || !got.ShipsAgain || got.GuestName != "Mantas" {
		t.Errorf("the delivery = %+v", got)
	}

	// In progress the same.
	readOpen := func() ([]SaleOrder, int) {
		t.Helper()
		c := &countedDB{DBTX: pool, byName: map[string]int{}}
		list, err := SaleOrders(ctx, c, seller, point, now)
		if err != nil {
			t.Fatal(err)
		}
		return list, c.total
	}
	first := write(SaleOrderDraft{Type: OrderTypeOnSite, Lines: one})
	list, few := readOpen()
	asAlone(list, first.ID)
	second := write(SaleOrderDraft{Type: OrderTypeOnSite, Lines: two, TagIDs: []pgtype.UUID{tag}})
	third := write(SaleOrderDraft{Type: OrderTypeOnSite, Lines: one})
	list, many = readOpen()
	asAlone(list, first.ID, second.ID, third.ID)
	if few != many {
		t.Errorf("one order in progress takes %d queries, three take %d", few, many)
	}
}

func TestOrdersForPointsAreReadTogether(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithOrderReserve(plain))
	toStock(t, pool)
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit", "point.prices.view")
	receiver := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Ona", "point.stock.edit")
	point, other := uuid(t, mira), uuid(t, soho)
	flour := productID(t, pool, "flour")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(plain, db.New(pool), Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("50000"), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	open := func(kg string, complete bool) Order {
		t.Helper()
		o, err := OpenShipmentOrder(ctx, pool, seller, point, ShipOrderDraft{CustomerPointID: other,
			NeededOn: day("2026-12-29"), Complete: complete,
			Lines: []ShipLineDraft{{ProductID: flour, Quantity: kg, Unit: "kg"}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	// received is one sent and received with less than was sent, the rest refunded by the system.
	received := func(kg, came string) Order {
		t.Helper()
		o := open(kg, true)
		if _, err := ReceiveShipment(ctx, pool, receiver, other, o.ShipmentID,
			[]ShipmentLineDraft{{ProductID: flour, Quantity: came, Unit: "kg"}}, now); err != nil {
			t.Fatal(err)
		}
		return o
	}
	// asked ties an order to a request for so much flour.
	asked := func(o Order, grams string) {
		t.Helper()
		if _, err := pool.Exec(plain, `WITH r AS (INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on,
				status, created_by, created_at, updated_at)
				VALUES (gen_random_uuid(), $1, 'point', $2, '2026-12-29', 'accepted', $3, now(), now()) RETURNING id),
			l AS (INSERT INTO request_lines (id, request_id, product_id, quantity, created_at, updated_at)
				SELECT gen_random_uuid(), r.id, $4, $5::text::numeric, now(), now() FROM r)
			UPDATE orders SET request_id = r.id FROM r WHERE orders.id = $6`, point, other, keeper, flour, grams, o.ID); err != nil {
			t.Fatal(err)
		}
	}
	asAlone := func(list []Order, ids ...pgtype.UUID) {
		t.Helper()
		if len(list) != len(ids) {
			t.Fatalf("%d orders, want %d: %+v", len(list), len(ids), list)
		}
		for i, id := range ids {
			alone, err := ReadOrder(ctx, pool, seller, point, id, nil, true, now)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(list[i], alone) {
				t.Errorf("order %d in the list = %+v, alone %+v", i, list[i], alone)
			}
		}
	}

	one := received("3", "2")
	asked(one, "4000")
	two := received("5", "1")
	asked(two, "6000")
	dropped := open("1", false)
	if _, err := CancelOrder(ctx, pool, seller, point, dropped.ID, true, now); err != nil {
		t.Fatal(err)
	}
	readDay := func(f SaleDayFilter) ([]Order, int) {
		t.Helper()
		c := &countedDB{DBTX: pool, byName: map[string]int{}}
		f.Type = SaleTypePoint
		d, err := ReadSaleDay(ctx, c, seller, point, f, now)
		if err != nil {
			t.Fatal(err)
		}
		return d.PointOrders, c.total
	}
	list, few := readDay(SaleDayFilter{Number: &one.Number})
	asAlone(list, one.ID)
	list, many := readDay(SaleDayFilter{})
	asAlone(list, dropped.ID, two.ID, one.ID)
	if few != many {
		t.Errorf("one order takes %d queries, three take %d", few, many)
	}
	for i, want := range map[int][4]string{1: {"6000.0000", "5000.0000", "1000.0000", "10.00"},
		2: {"4000.0000", "3000.0000", "2000.0000", "6.00"}} {
		got := list[i]
		if len(got.Lines) != 1 || len(got.Shipped) != 1 || len(got.Refunds) != 1 || got.ShipmentStatus != ShipmentReceived ||
			[4]string{got.Lines[0].Asked, got.Shipped[0].Sent, got.Shipped[0].Came, got.Cost} != want {
			t.Errorf("order %d = %+v, want %v", i, got, want)
		}
	}

	// In progress what is stored of them is read once; only the estimate of what an open one takes is its own.
	first, second := open("1", false), open("2", false)
	asked(first, "1500")
	asked(second, "2500")
	c := &countedDB{DBTX: pool, byName: map[string]int{}}
	list, err := PointOrdersInProgress(ctx, c, seller, point, now)
	if err != nil {
		t.Fatal(err)
	}
	asAlone(list, first.ID, second.ID)
	if list[0].Lines[0].Asked != "1500.0000" || list[1].Lines[0].Asked != "2500.0000" {
		t.Errorf("asked = %+v", list)
	}
	for _, name := range []string{"GetOrders", "OrderLines", "RequestLineQuantities"} {
		if c.byName[name] != 1 {
			t.Errorf("%s was asked %d times for two orders", name, c.byName[name])
		}
	}
	for _, name := range []string{"OrderRefunds", "ShipmentsOfOrders", "ShipmentLines"} {
		if c.byName[name] != 0 {
			t.Errorf("%s was asked %d times for open orders", name, c.byName[name])
		}
	}
}
