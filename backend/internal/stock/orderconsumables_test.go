package stock

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A delivery takes its consumables (#1107), the consumables feature: per piece of a product in pieces, per
// line of one sold by weight, oldest batches first, below zero if need be, never stopping the order. See
// docs/operations/catalog/consumables.md#they-leave-stock-with-the-order.
func TestACompletedDeliveryTakesItsConsumables(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view")
	point := uuid(t, mira)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_shipment = true WHERE id = $1`, mira)
	card := func(name, unit string, stored, sold, consumable bool) pgtype.UUID {
		t.Helper()
		var id pgtype.UUID
		if err := pool.QueryRow(plain, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored,
			is_sold, is_consumable, created_at, updated_at)
			SELECT gen_random_uuid(), $1, c.id, $2, $3, $4, $5, $6, now(), now()
			FROM product_categories c WHERE c.org_id = $1 AND c.name = 'Bakery' RETURNING id`,
			orgID, name, unit, stored, sold, consumable).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	croissant := productID(t, pool, "Croissant")
	beans := card("Beans", "g", true, true, false)
	cup, lid, bag := card("Cup", "pcs", false, false, true), card("Lid", "pcs", false, false, true),
		card("Bag", "pcs", false, false, true)
	for _, p := range []struct {
		product pgtype.UUID
		price   string
	}{{croissant, "2.60"}, {beans, "0.03"}} {
		exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 'external', $3, '2026-01-01', now(), now())`,
			p.product, mira, p.price)
	}
	goesWith := func(product pgtype.UUID, orderType string, consumable pgtype.UUID, quantity string) {
		t.Helper()
		exec(`INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())`, product, orderType, consumable,
			quantity)
	}
	goesWith(croissant, catalogue.OrderDelivery, cup, "1")
	goesWith(croissant, catalogue.OrderTakeaway, lid, "1")
	goesWith(beans, catalogue.OrderDelivery, bag, "1")
	supply := func(product pgtype.UUID, qty, price string) {
		t.Helper()
		if _, err := Put(plain, q, Move{PointID: point, ProductID: product, Type: MoveSupply, Day: day("2026-12-26")},
			dec(qty), dec(price), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	supply(croissant, "10", "0.50")
	supply(beans, "1000", "0.01")
	supply(cup, "2", "0.05")
	balance := func(product pgtype.UUID) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(plain, `SELECT COALESCE(sum(quantity), 0)::text FROM stock_balances
			WHERE point_id = $1 AND product_id = $2`, point, product).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	consumed := func(orderID pgtype.UUID) map[string]string {
		t.Helper()
		rows, err := pool.Query(plain, `SELECT p.name, m.quantity::text FROM stock_movements m
			JOIN products p ON p.id = m.product_id WHERE m.order_id = $1 AND m.type = 'consumable'`, orderID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]string{}
		for rows.Next() {
			var name, qty string
			if err := rows.Scan(&name, &qty); err != nil {
				t.Fatal(err)
			}
			out[name] = qty
		}
		return out
	}
	deliver := func(ctx context.Context) pgtype.UUID {
		t.Helper()
		o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{Guest: &Guest{Name: "Ana", Phone: "+370600",
			Address: "Mira 1", DeliveryPrice: "1"}, NeededOn: day("2026-12-29"), Lines: []ShipLineDraft{
			{ProductID: croissant, Quantity: "3", Unit: "pcs"}, {ProductID: beans, Quantity: "250", Unit: "g"}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "cash", true, now); err != nil {
			t.Fatalf("completing the delivery: %v", err)
		}
		return o.ID
	}

	// Without the feature nothing of it runs.
	off := deliver(WithOrderReserve(plain))
	if got := consumed(off); len(got) != 0 {
		t.Errorf("without the feature the delivery took %v", got)
	}

	// Three croissants take a cup each, the line of beans one bag; the lid goes with takeaway only. Two cups
	// were there, so the balance goes below zero; the bag was never there, and is taken all the same.
	on := deliver(WithConsumables(WithOrderReserve(plain)))
	got := consumed(on)
	if len(got) != 2 || got["Cup"] != "-3.0000" || got["Bag"] != "-1.0000" {
		t.Errorf("the delivery took %v, want 3 cups and 1 bag", got)
	}
	if b := balance(cup); b != "-1.0000" {
		t.Errorf("cups left = %s, want -1", b)
	}
	if b := balance(bag); b != "-1.0000" {
		t.Errorf("bags left = %s, want -1", b)
	}
	if b := balance(lid); b != "0" {
		t.Errorf("lids left = %s, want none taken", b)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'completeOrder'
		AND payload::text LIKE '%"type": "consumable"%'`); n != 1 {
		t.Errorf("records of a completion with consumables = %d, want 1", n)
	}

	// An order for another point takes the To stock consumables of what it makes (#1144): of five croissants
	// two come from the shelf and take none, three are made and take a box each; the cup goes with deliveries.
	box := card("Box", "pcs", false, false, true)
	goesWith(croissant, catalogue.OrderToStock, box, "1")
	ctx := WithConsumables(WithOrderReserve(plain))
	p, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: uuid(t, soho),
		NeededOn: day("2026-12-29"), Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "5", Unit: "pcs",
			FromStock: "2"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompleteOrder(ctx, pool, s, point, p.ID, nil, "", true, now); err != nil {
		t.Fatalf("completing the order for another point: %v", err)
	}
	if got := consumed(p.ID); len(got) != 1 || got["Box"] != "-3.0000" {
		t.Errorf("the order for another point took %v, want 3 boxes", got)
	}
}

// What a workshop makes takes its To stock consumables (#1144): an order to stock for what it made, per piece
// or per line, on the order's day; cancelling it brings them back. Without the feature it moves what it did.
func TestAnOrderToStockTakesItsToStockConsumables(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	q := db.New(pool)
	dough, bun, _ := bakery(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	if _, err := Put(plain, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-25")},
		dec("5000"), dec("0.001"), nil, now.Add(-3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	consumable := func(name string) pgtype.UUID {
		t.Helper()
		var id pgtype.UUID
		if err := pool.QueryRow(plain, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_consumable,
			created_at, updated_at) SELECT gen_random_uuid(), $1, c.id, $2, 'pcs', true, now(), now()
			FROM product_categories c WHERE c.org_id = $1 AND c.name = 'Bakery' RETURNING id`, orgID, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	box, tub, bag := consumable("Box"), consumable("Tub"), consumable("Bag")
	for _, c := range []struct {
		product, consumable pgtype.UUID
		orderType, quantity string
	}{
		{bun, box, catalogue.OrderToStock, "0.5"},
		{dough, tub, catalogue.OrderToStock, "1"},
		{bun, bag, catalogue.OrderDelivery, "1"},
	} {
		if _, err := pool.Exec(plain, `INSERT INTO product_consumables (id, product_id, order_type, consumable_id,
			quantity, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())`,
			c.product, c.orderType, c.consumable, c.quantity); err != nil {
			t.Fatal(err)
		}
	}
	consumed := func(orderID pgtype.UUID, cancelled bool) map[pgtype.UUID]string {
		t.Helper()
		rows, err := pool.Query(plain, `SELECT product_id, quantity::text FROM stock_movements
			WHERE order_id = $1 AND type = 'consumable' AND (cancels_id IS NOT NULL) = $2 AND occurred_on = '2026-12-26'`,
			orderID, cancelled)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[pgtype.UUID]string{}
		for rows.Next() {
			var id pgtype.UUID
			var qty string
			if err := rows.Scan(&id, &qty); err != nil {
				t.Fatal(err)
			}
			out[id] = qty
		}
		return out
	}
	yesterday := day("2026-12-26")
	open := func(ctx context.Context) pgtype.UUID {
		t.Helper()
		lines := []OrderLineDraft{{ProductID: dough, Quantity: "1.5", Unit: "kg"},
			{ProductID: bun, Quantity: "10", Unit: "pcs"}}
		o, err := OpenCompletedOrder(ctx, pool, s, point, lines, lines, &yesterday, now)
		if err != nil {
			t.Fatal(err)
		}
		return o.ID
	}

	if got := consumed(open(plain), false); len(got) != 0 {
		t.Errorf("without the feature the order took %v", got)
	}
	ctx := WithConsumables(plain)
	o := open(ctx)
	// Ten buns take half a box each; the line of dough by weight takes one tub; the bag goes with deliveries.
	got := consumed(o, false)
	if len(got) != 2 || got[box] != "-5.0000" || got[tub] != "-1.0000" {
		t.Errorf("the order took %v, want 5 boxes and 1 tub", got)
	}
	if b := onHandOf(t, pool, box); b != "-5.0000" {
		t.Errorf("boxes on hand = %s, want -5", b)
	}
	if _, err := CancelOrder(ctx, pool, s, point, o, false, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	back := consumed(o, true)
	if len(back) != 2 || back[box] != "5.0000" || back[tub] != "1.0000" {
		t.Errorf("cancelling brought back %v, want 5 boxes and 1 tub on the order's day", back)
	}
	for _, c := range []pgtype.UUID{box, tub} {
		if b := onHandOf(t, pool, c); b != "0.0000" {
			t.Errorf("%s on hand after cancelling = %s, want 0", uuidText(c), b)
		}
	}
}
