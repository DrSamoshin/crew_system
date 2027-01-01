package stock

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The reserve from open orders (#923). See docs/operations/stock/balances.md#on-hand-reserved-available.

func TestTheReserveIsReadFromOpenOrders(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view")
	point := uuid(t, mira)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_shipment = true WHERE id = $1`, mira)
	// Dough is made of flour, a bun of dough: 800 g of flour make a kilogram of dough, 500 g of dough ten buns.
	exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, recipe_yield, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.category_id, v.name, v.unit, true, v.yield, now(), now()
		FROM products c, (VALUES ('Dough', 'g', 1000), ('Bun', 'pcs', 10)) AS v (name, unit, yield)
		WHERE c.name = 'Croissant'`, orgID)
	exec(`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		SELECT gen_random_uuid(), d.id, f.id, 800, now(), now() FROM products d, products f
		WHERE d.name = 'Dough' AND f.name = 'flour'`)
	exec(`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		SELECT gen_random_uuid(), b.id, d.id, 500, now(), now() FROM products b, products d
		WHERE b.name = 'Bun' AND d.name = 'Dough'`)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	dough, bun := productID(t, pool, "Dough"), productID(t, pool, "Bun")
	for _, m := range []struct {
		product pgtype.UUID
		qty     string
	}{{flour, "1000"}, {croissant, "10"}} {
		if _, err := Put(plain, q, Move{PointID: point, ProductID: m.product, Type: MoveSupply, Day: day("2026-12-26")},
			dec(m.qty), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	balance := func(c context.Context, product pgtype.UUID) (string, string) {
		t.Helper()
		b, err := PointStock(c, pool, s, point, now)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range b.Products {
			if p.Card.ID == product {
				return p.Reserved, p.Available
			}
		}
		return "", ""
	}

	// An order to stock reserves the ingredients of all it makes: 5 croissants, 500 g of flour.
	first, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "5", Unit: "pcs"}},
		nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if r, a := balance(ctx, flour); r != "500.0000" || a != "500.0000" {
		t.Errorf("flour after an order to stock: reserved %s available %s", r, a)
	}
	// Without the shipments feature an order reserves nothing.
	if r, _ := balance(plain, flour); r != "0.0000" {
		t.Errorf("flour without the feature: reserved %s", r)
	}

	// An order to ship takes the ready croissants and reserves flour for the rest: available goes below zero.
	if _, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: uuid(t, soho),
		NeededOn: day("2026-12-29"), Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "30", Unit: "pcs"}}},
		now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if r, a := balance(ctx, croissant); r != "10.0000" || a != "0.0000" {
		t.Errorf("croissants: reserved %s available %s", r, a)
	}
	if r, a := balance(ctx, flour); r != "2500.0000" || a != "-1500.0000" {
		t.Errorf("flour: reserved %s available %s", r, a)
	}
	// Nothing ready is left: a second order takes none, all of it is to be made; cancelled, it frees its flour.
	second, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: uuid(t, soho),
		NeededOn: day("2026-12-29"), Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "5", Unit: "pcs"}}},
		now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := balance(ctx, croissant); r != "10.0000" {
		t.Errorf("croissants promised twice: reserved %s", r)
	}
	if r, _ := balance(ctx, flour); r != "3000.0000" {
		t.Errorf("flour of both orders: reserved %s", r)
	}
	if _, err := CancelOrder(ctx, pool, s, point, second.ID, true, now); err != nil {
		t.Fatal(err)
	}

	// Who reserves the flour, oldest first.
	page, err := ProductAtPoint(ctx, pool, s, point, flour, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Reserving) != 2 || page.Reserving[0].Number != 1 || page.Reserving[0].Type != OrderTypeToStock ||
		page.Reserving[0].Use != ReserveMakes || page.Reserving[0].Making != "Croissant" ||
		page.Reserving[0].Quantity != "500.0000" || page.Reserving[1].Type != OrderTypeShipment ||
		page.Reserving[1].CustomerPointName != "Soho" || page.Reserving[1].Quantity != "2000.0000" ||
		page.Reserving[0].Since.IsZero() || page.Reserving[1].Since.IsZero() {
		t.Errorf("who reserves the flour = %+v", page.Reserving)
	}
	if page, err := ProductAtPoint(ctx, pool, s, point, croissant, now); err != nil || len(page.Reserving) != 1 ||
		page.Reserving[0].Use != ReserveTakes || page.Reserving[0].Quantity != "10.0000" {
		t.Errorf("who reserves the croissants = %+v %v", page.Reserving, err)
	}

	// What an earlier line makes is not reserved for a later one: the dough of the first line goes into the buns.
	if _, err := CancelOrder(ctx, pool, s, point, first.ID, false, now); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: dough, Quantity: "1", Unit: "kg"},
		{ProductID: bun, Quantity: "10", Unit: "pcs"}}, nil, now); err != nil {
		t.Fatal(err)
	}
	if page, err := ProductAtPoint(ctx, pool, s, point, dough, now); err != nil || page.Reserved != "0.0000" ||
		len(page.Reserving) != 0 {
		t.Errorf("dough made by the first line is reserved: %+v %v", page, err)
	}
	// A cancelled order reserves nothing any more: flour is the order to ship's 2000 and the dough's 800.
	if r, _ := balance(ctx, flour); r != "2800.0000" {
		t.Errorf("flour after the cancellation: reserved %s", r)
	}
	// Buns alone take their dough from stock: it is reserved.
	if _, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: bun, Quantity: "10", Unit: "pcs"}}, nil,
		now); err != nil {
		t.Fatal(err)
	}
	if page, err := ProductAtPoint(ctx, pool, s, point, dough, now); err != nil || page.Reserved != "500.0000" ||
		len(page.Reserving) != 1 || page.Reserving[0].Making != "Bun" {
		t.Errorf("dough for buns alone = %+v %v", page, err)
	}
	// Never supplied here, the dough is still listed in Balances: nothing on hand, available below zero.
	if r, a := balance(ctx, dough); r != "500.0000" || a != "-500.0000" {
		t.Errorf("dough in Balances: reserved %s available %s", r, a)
	}
}
