package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A product without a recipe that is missing (#954). See docs/operations/selling/order.md#an-open-order and
// docs/operations/transfers/requests.md#statuses.

func TestAProductWithoutARecipeIsMissing(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view")
	point, soho := uuid(t, mira), uuid(t, soho)
	flour := productID(t, pool, "flour")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	supply := func(qty string) {
		t.Helper()
		if _, err := Put(plain, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
			dec(qty), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	supply("1000")
	needed := day("2026-12-29")

	// Asked above what is available, it is not refused: the rest is missing, and only what is there is reserved.
	o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: flour, Quantity: "2", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if l := o.Lines[0]; l.Planned != "2000.0000" || l.Missing != "1000.0000" {
		t.Errorf("the line = %+v", l)
	}
	if page, err := ProductAtPoint(ctx, pool, s, point, flour, now); err != nil || page.Reserved != "1000.0000" ||
		page.Available != "0.0000" {
		t.Errorf("flour at Mira = %+v %v", page, err)
	}
	// Changing it is not refused either: asked for more, the rest is missing.
	ship := func(quantity string) OrderChangeDraft {
		return OrderChangeDraft{Type: OrderTypeShipment, Ship: ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
			Lines: []ShipLineDraft{{ProductID: flour, Quantity: quantity, Unit: "kg"}}}}
	}
	changed, err := ChangeOrder(ctx, pool, s, point, o.ID, ship("3"), now)
	if err != nil || changed.Lines[0].Missing != "2000.0000" {
		t.Fatalf("changed to more = %+v %v", changed, err)
	}
	// Lowered to what there is, it goes through.
	changed, err = ChangeOrder(ctx, pool, s, point, o.ID, ship("1"), now)
	if err != nil || changed.Lines[0].Missing != "0.0000" {
		t.Fatalf("changed to what there is = %+v %v", changed, err)
	}
	if done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now); err != nil ||
		done.Status != OrderCompleted {
		t.Errorf("completed when lowered = %+v %v", done, err)
	}
	// Or bought: nothing is missing any more, with no change of the order.
	supply("500")
	o, err = OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}}, now)
	if err != nil || o.Lines[0].Missing != "500.0000" {
		t.Fatalf("a second order = %+v %v", o, err)
	}
	supply("500")
	bought, err := ReadOrder(ctx, pool, s, point, o.ID, nil, true, now)
	if err != nil || bought.Lines[0].Missing != "0.0000" {
		t.Fatalf("once bought = %+v %v", bought, err)
	}
	if done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now); err != nil ||
		done.Status != OrderCompleted {
		t.Errorf("completed once bought = %+v %v", done, err)
	}

	// Accepting a request is not refused either: its order says what is missing.
	r, err := CreateRequest(ctx, pool, s, soho, point, RequestDraft{NeededOn: needed,
		Lines: []RequestLineDraft{{ProductID: flour, Quantity: "5", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	accepted := acceptAsAsked(ctx, t, pool, s, point, r.ID, now)
	order, err := ReadOrder(ctx, pool, s, point, accepted.OrderID, nil, true, now)
	if err != nil || order.Lines[0].Missing != "5000.0000" {
		t.Errorf("the request's order = %+v %v", order, err)
	}

	// An order to stock still takes only products with a recipe.
	if _, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}, nil,
		now); !errors.Is(err, ErrOrderProduct) {
		t.Errorf("flour made to stock: %v", err)
	}
}

// An order for a point is completed whatever the stock says (#1387): a product without a recipe leaves whole, what is
// missing of it too, and nothing is made of it. See docs/operations/selling/order.md#completing-an-order and
// docs/operations/stock/balances.md#a-shortage-warns-and-never-blocks-making-or-selling.
func TestAnOrderForAPointIsCompletedWhileMissing(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithConsumables(WithOrderReserve(plain))
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view")
	point, other, flour := uuid(t, mira), uuid(t, soho), productID(t, pool, "flour")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	// A bag goes with flour that is made to stock: none of it is.
	if _, err := pool.Exec(plain, `WITH b AS (INSERT INTO products (id, org_id, category_id, name, base_unit,
			is_consumable, created_at, updated_at) SELECT gen_random_uuid(), $1, c.id, 'Bag', 'pcs', true, now(), now()
			FROM product_categories c WHERE c.org_id = $1 AND c.name = 'Bakery' RETURNING id)
		INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at, updated_at)
		SELECT gen_random_uuid(), $2, $3, b.id, 1, now(), now() FROM b`, orgID, flour, catalogue.OrderToStock); err != nil {
		t.Fatal(err)
	}
	complete := func(kilograms, missing string) Order {
		t.Helper()
		o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: other, NeededOn: day("2026-12-29"),
			Lines: []ShipLineDraft{{ProductID: flour, Quantity: kilograms, Unit: "kg"}}}, now)
		if err != nil || o.Lines[0].Missing != missing {
			t.Fatalf("opened = %+v %v", o, err)
		}
		done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now)
		if err != nil || done.Status != OrderCompleted || done.ShipmentStatus != ShipmentReady || len(done.Shipped) != 1 {
			t.Fatalf("completed while missing = %+v %v", done, err)
		}
		return done
	}
	moved := func(orderID pgtype.UUID) string {
		t.Helper()
		var v string
		if err := pool.QueryRow(plain, `SELECT string_agg(type || ' ' || quantity::text || ' ' || amount::text, '; ')
			FROM stock_movements WHERE order_id = $1`, orderID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	// Mira never had any: all of it leaves at a price of zero, and the shipment holds it whole.
	first := complete("1", "1000.0000")
	if got := stockOf(t, pool, point, flour); got != "0.000000×-1000.0000" {
		t.Errorf("flour at Mira = %s", got)
	}
	if got := moved(first.ID); got != "transfer_out -1000.0000 0.0000" {
		t.Errorf("moved = %s", got)
	}
	if first.Shipped[0].Sent != "1000.0000" || first.Brings != "0.00" || first.Cost != "0.00" {
		t.Errorf("sent = %+v brings %s cost %s", first.Shipped, first.Brings, first.Cost)
	}
	// Soho accepts less of a line worth zero: the rest is refunded at zero.
	if _, err := ReceiveShipment(ctx, pool, s, other, first.ShipmentID,
		[]ShipmentLineDraft{{ProductID: flour, Quantity: "0.8", Unit: "kg"}}, now); err != nil {
		t.Fatalf("received: %v", err)
	}
	if got := stockOf(t, pool, other, flour); got != "0.000000×800.0000" {
		t.Errorf("flour at Soho = %s", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM order_lines WHERE order_id = '`+uuidText(first.ID)+
		`' AND is_refund AND quantity = 200 AND total = 0`); n != 1 {
		t.Errorf("%d refund rows of 200 g at zero", n)
	}

	// The first supply gives the batch its price.
	if _, err := Put(plain, db.New(pool), Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-27")},
		dec("3000"), dec("0.002"), nil, now); err != nil {
		t.Fatal(err)
	}
	if got := stockOf(t, pool, point, flour); got != "0.002000×2000.0000" {
		t.Errorf("flour at Mira after a supply = %s", got)
	}

	// A part of it is missing: what is there and what is not leave together.
	second := complete("2.5", "500.0000")
	if got := stockOf(t, pool, point, flour); got != "0.002000×-500.0000" {
		t.Errorf("flour at Mira = %s", got)
	}
	if got := moved(second.ID); got != "transfer_out -2500.0000 -5.0000" {
		t.Errorf("moved = %s", got)
	}
	if second.Shipped[0].Sent != "2500.0000" || second.Brings != "5.00" {
		t.Errorf("sent = %+v brings %s", second.Shipped, second.Brings)
	}

	// Beside it a product with a recipe is made as before: two croissants of 200 g of flour, and nothing for the flour.
	o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: other, NeededOn: day("2026-12-29"),
		Lines: []ShipLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"},
			{ProductID: productID(t, pool, "Croissant"), Quantity: "2", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now); err != nil {
		t.Fatalf("completed with one missing and one made: %v", err)
	}
	for _, want := range []string{"type = 'made' AND quantity = 2", "type = 'used' AND quantity = -200",
		"type = 'transfer_out' AND quantity = -2", "type = 'transfer_out' AND quantity = -1000"} {
		if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE order_id = '`+uuidText(o.ID)+
			`' AND `+want); n != 1 {
			t.Errorf("%d movements with %s", n, want)
		}
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE order_id = '`+uuidText(o.ID)+`'`); n != 4 {
		t.Errorf("%d movements, want 4", n)
	}
	if got := stockOf(t, pool, point, flour); got != "0.002000×-1700.0000" {
		t.Errorf("flour at Mira = %s", got)
	}
}
