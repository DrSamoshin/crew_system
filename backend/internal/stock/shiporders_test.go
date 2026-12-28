package stock

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Orders to ship (#938). See docs/operations/selling/order.md#from-a-request-or-without-one and
// #an-open-order.

func TestAnOrderToShipOpensAndIsReadAndListed(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	toStock(t, pool)
	const tomas = "00000000-0000-0000-0000-0000000000fa"
	s := withRights(t, pool, tomas, "Tomas", "point.stock.edit", "point.prices.view")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	point := uuid(t, mira)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_shipment = true WHERE id = $1`, mira)
	price := func(product, kind, amount string) {
		t.Helper()
		exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
			updated_at) SELECT gen_random_uuid(), p.id, $2, $3, $4::numeric, '2026-01-01', now(), now()
			FROM products p WHERE p.name = $1`, product, mira, kind, amount)
	}
	price("Croissant", "external", "2.60")
	price("flour", "external", "1.20")
	price("Croissant", "internal", "0.50")
	price("flour", "internal", "3.00")
	for _, m := range []struct {
		product pgtype.UUID
		qty     string
	}{{flour, "1000"}, {croissant, "10"}} {
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: m.product, Type: MoveSupply, Day: day("2026-12-26")},
			dec(m.qty), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	needed := day("2026-12-29")

	// For a point: what is available is proposed from stock, the rest is made; a short ingredient warns.
	o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: uuid(t, soho), NeededOn: needed,
		Comment: "Back door", Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "30", Unit: "pcs"},
			{ProductID: flour, Quantity: "0.5", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatalf("for a point: %v", err)
	}
	if o.Number != 1 || o.Type != OrderTypeShipment || o.Customer != CustomerPoint || o.CustomerPointName != "Soho" ||
		o.Status != OrderOpen || o.NeededOn == nil || o.NeededOn.Format(time.DateOnly) != "2026-12-29" ||
		o.Comment != "Back door" || o.Day.Format(time.DateOnly) != "2026-12-27" {
		t.Errorf("the order = %+v", o)
	}
	if len(o.Lines) != 2 || o.Lines[0].Planned != "30.0000" || o.Lines[0].FromStock != "10.0000" ||
		o.Lines[0].ToMake != "20.0000" || o.Lines[1].Planned != "500.0000" || o.Lines[1].FromStock != "500.0000" ||
		o.Lines[1].ToMake != "0.0000" || o.Lines[0].Made != "" || o.Lines[0].Asked != "" {
		t.Errorf("the lines = %+v", o.Lines)
	}
	if len(o.Ingredients) != 1 || o.Ingredients[0].Leaves != "2000.0000" || !o.Ingredients[0].Short {
		t.Errorf("the ingredients = %+v", o.Ingredients)
	}
	// What it brings: from stock at the cost of its batches, which carry no internal price — 10 croissants and
	// 500 g of flour at 0.002 — and what is made at the internal price, 20 × 0.50; flour's internal price
	// counts for nothing, it is all from stock.
	if o.Brings != "11.02" {
		t.Errorf("a point's order brings %q, want 11.02", o.Brings)
	}
	if o.Lines[0].UnitCost == "" || o.Lines[1].Cost != "" || o.Lines[1].UnitCost != "" {
		t.Errorf("the costs of the lines = %+v", o.Lines)
	}
	// Nothing left stock.
	if got := stockOf(t, pool, point, croissant); got != "0.002000×10.0000" {
		t.Errorf("croissants = %s", got)
	}

	// For a guest: the external prices kept on the lines, the sum to pay with the delivery price.
	g, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{Guest: &Guest{Name: "Ana", Phone: "+370600",
		Address: "Mira 1", DeliveryPrice: "3.5"}, NeededOn: needed, Lines: []ShipLineDraft{
		{ProductID: croissant, Quantity: "5", Unit: "pcs", FromStock: "0"},
		{ProductID: flour, Quantity: "500", Unit: "g"}}}, now)
	if err != nil {
		t.Fatalf("for a guest: %v", err)
	}
	if g.Number != 2 || g.Customer != CustomerGuest || g.GuestName != "Ana" || g.GuestPhone != "+370600" ||
		g.GuestAddress != "Mira 1" || g.DeliveryPrice != "3.50" || g.Brings != "17.10" {
		t.Errorf("the guest's order = %+v", g)
	}
	if g.Lines[0].UnitPrice != "2.60" || g.Lines[0].Total != "13.00" || g.Lines[0].FromStock != "0.0000" ||
		g.Lines[0].ToMake != "5.0000" || g.Lines[1].UnitPrice != "1.20" || g.Lines[1].Total != "0.60" {
		t.Errorf("the guest's lines = %+v", g.Lines)
	}

	// What an order to ship refuses.
	soho := uuid(t, soho)
	line := []ShipLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}
	for name, c := range map[string]struct {
		point pgtype.UUID
		d     ShipOrderDraft
		want  error
	}{
		"a point without Shipment": {soho, ShipOrderDraft{CustomerPointID: point, NeededOn: needed, Lines: line},
			ErrOrderNotShipment},
		"for nobody": {point, ShipOrderDraft{NeededOn: needed, Lines: line}, ErrOrderCustomer},
		"for both": {point, ShipOrderDraft{CustomerPointID: soho, Guest: &Guest{Name: "Ana", Phone: "1", Address: "A",
			DeliveryPrice: "0"}, NeededOn: needed, Lines: line}, ErrOrderCustomer},
		"for itself": {point, ShipOrderDraft{CustomerPointID: point, NeededOn: needed, Lines: line}, ErrOrderCustomer},
		"for a closed point": {point, ShipOrderDraft{CustomerPointID: uuid(t, oldTown), NeededOn: needed,
			Lines: line}, ErrOrderCustomer},
		"a guest without a name": {point, ShipOrderDraft{Guest: &Guest{Name: " ", Phone: "1", Address: "A",
			DeliveryPrice: "0"}, NeededOn: needed, Lines: line}, ErrOrderCustomer},
		"a delivery price below zero": {point, ShipOrderDraft{Guest: &Guest{Name: "Ana", Phone: "1", Address: "A",
			DeliveryPrice: "-1"}, NeededOn: needed, Lines: line}, ErrRequestDeliveryPrice},
		"a long comment": {point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed, Comment: strings.Repeat("a", 501),
			Lines: line}, ErrRequestComment},
		"no line": {point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed}, ErrOrderNoLines},
		"not kept in stock": {point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed, Lines: []ShipLineDraft{
			{ProductID: productID(t, pool, "Cappuccino"), Quantity: "1", Unit: "pcs"}}}, ErrRequestProduct},
		"more from stock than available": {point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
			Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "30", Unit: "pcs", FromStock: "11"}}},
			ErrOrderFromStock},
		"more from stock than the quantity": {point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
			Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "3", Unit: "pcs", FromStock: "4"}}},
			ErrOrderFromStock},
		"no recipe and not all in stock": {point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
			Lines: []ShipLineDraft{{ProductID: flour, Quantity: "2", Unit: "kg"}}}, ErrOrderFromStock},
		"a product twice": {point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
			Lines: []ShipLineDraft{line[0], line[0]}}, ErrOrderProductTwice},
	} {
		if _, err := OpenShipmentOrder(ctx, pool, s, c.point, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	_, err = OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: flour, Quantity: "2", Unit: "kg"}}}, now)
	var named *FromStockError
	if !errors.As(err, &named) || len(named.Products) != 1 || named.Products[0].Name != "flour" ||
		named.Products[0].Available != "1000.0000" {
		t.Errorf("the refusal names = %+v %v", named, err)
	}
	if _, err := OpenShipmentOrder(ctx, pool, reader, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: line}, now); err == nil {
		t.Error("an order to ship opened with stock.view")
	}

	// Read: without prices.view a point's order brings nothing seen, a guest's is seen by everybody.
	if got, err := ReadOrder(ctx, pool, reader, point, o.ID, nil, true, now); err != nil || got.Brings != "" ||
		got.Lines[0].FromStock != "10.0000" || got.Type != OrderTypeShipment {
		t.Errorf("read without prices.view = %+v %v", got, err)
	}
	if got, err := ReadOrder(ctx, pool, reader, point, g.ID, nil, true, now); err != nil || got.Brings != "17.10" {
		t.Errorf("a guest's order read = %+v %v", got, err)
	}
	// Without the shipments feature it is not found, and not written through the orders to stock.
	if _, err := ReadOrder(ctx, pool, reader, point, o.ID, nil, false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("read without the feature: %v", err)
	}
	if _, err := ChangeOrderLines(ctx, pool, s, point, o.ID, []OrderLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an order to ship changed as one to stock: %v", err)
	}

	// From a request: what was asked shows on its line.
	var request string
	if err := pool.QueryRow(ctx, `INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, status,
		created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'point', $2, '2026-12-29', 'accepted', $3,
		now(), now()) RETURNING id::text`, mira, soho, tomas).Scan(&request); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO request_lines (id, request_id, product_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 25, now(), now())`, request, croissant)
	exec(`UPDATE orders SET request_id = $1 WHERE id = $2`, request, o.ID)
	if got, err := ReadOrder(ctx, pool, s, point, o.ID, nil, true, now); err != nil || got.Lines[0].Asked != "25.0000" ||
		got.Lines[1].Asked != "" || !got.RequestID.Valid {
		t.Errorf("from a request = %+v %v", got, err)
	}

	// The list: both types with the feature, by type, and orders to stock only without it.
	if _, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "10", Unit: "pcs"}},
		nil, now); err != nil {
		t.Fatal(err)
	}
	list, err := Orders(ctx, pool, s, point, "", "", true, now)
	if err != nil || len(list) != 3 || list[0].Type != OrderTypeToStock || list[1].Type != OrderTypeShipment ||
		list[1].Brings != "17.10" || list[1].GuestName != "Ana" || list[2].CustomerPointName != "Soho" ||
		list[2].Brings != "11.02" || list[2].Lines[0].Asked != "25.0000" || list[2].Lines[0].ToMake != "20.0000" ||
		list[2].NeededOn == nil {
		t.Errorf("the list = %+v %v", list, err)
	}
	if ship, err := Orders(ctx, pool, reader, point, "", OrderTypeShipment, true, now); err != nil || len(ship) != 2 ||
		ship[1].Brings != "" {
		t.Errorf("orders to ship = %+v %v", ship, err)
	}
	if only, err := Orders(ctx, pool, reader, point, "", OrderTypeToStock, true, now); err != nil || len(only) != 1 {
		t.Errorf("orders to stock = %+v %v", only, err)
	}
	if off, err := Orders(ctx, pool, reader, point, "", "", false, now); err != nil || len(off) != 1 || off[0].Type != "" {
		t.Errorf("without the feature = %+v %v", off, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'openOrder'
		AND payload::text LIKE '%"shipment"%'`); n != 2 {
		t.Errorf("audit records of orders to ship = %d, want 2", n)
	}
}
