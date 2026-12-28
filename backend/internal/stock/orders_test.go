package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Orders to stock (#796). See docs/operations/selling/order.md#an-order-to-stock.

// toStock makes Mira work to stock and gives the croissant a recipe: ten take a kilogram of flour.
func toStock(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, sql := range []string{
		`UPDATE points SET orders_to_stock = true WHERE id = '` + mira + `'`,
		`UPDATE products SET recipe_yield = 10 WHERE name = 'Croissant'`,
		`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
			SELECT gen_random_uuid(), c.id, f.id, 1000, now(), now()
			FROM products c, products f WHERE c.name = 'Croissant' AND f.name = 'flour'`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAnOrderToStockOpensAndIsRead(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.prices.view")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	point := uuid(t, mira)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("1000"), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	o, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "45", Unit: "pcs"}}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if o.Number != 1 || o.Status != OrderOpen || o.Day.Format(time.DateOnly) != "2026-12-27" || o.CreatedByName != "Tomas" {
		t.Errorf("the order = %+v", o)
	}
	// What leaves stock for the planned quantity, at the price of the flour; nothing left yet.
	if len(o.Lines) != 1 || o.Lines[0].Planned != "45.0000" || o.Lines[0].Made != "" || o.Lines[0].UnitCost != "0.20" ||
		o.Lines[0].Cost != "9.00" || o.Cost != "9.00" {
		t.Errorf("the lines = %+v cost %s", o.Lines, o.Cost)
	}
	if len(o.Ingredients) != 1 || o.Ingredients[0].Leaves != "4500.0000" || o.Ingredients[0].OnHand != "1000.0000" ||
		o.Ingredients[0].Stays != "-3500.0000" || !o.Ingredients[0].Short || o.Ingredients[0].Cost != "9.00" {
		t.Errorf("the ingredients = %+v", o.Ingredients)
	}
	if got := stockOf(t, pool, point, flour); got != "0.002000×1000.0000" {
		t.Errorf("flour = %s", got)
	}
	// Made quantities sent with the request count instead, and nothing is saved.
	got, err := ReadOrder(ctx, pool, s, point, o.ID, map[pgtype.UUID]string{croissant: "4"}, false, now)
	if err != nil || got.Lines[0].Made != "4.0000" || got.Ingredients[0].Leaves != "400.0000" ||
		got.Ingredients[0].Stays != "600.0000" || got.Ingredients[0].Short || got.Cost != "0.80" {
		t.Errorf("for 4 made = %+v %v", got, err)
	}
	if _, err := ReadOrder(ctx, pool, s, point, o.ID, map[pgtype.UUID]string{croissant: "-1"}, false, now); !errors.Is(err, ErrOrderQuantity) {
		t.Errorf("a made quantity below zero: %v", err)
	}
	// Without prices.view no cost.
	if got, err := ReadOrder(ctx, pool, reader, point, o.ID, nil, false, now); err != nil || got.Cost != "" ||
		got.Lines[0].Cost != "" || got.Ingredients[0].Cost != "" || got.Ingredients[0].Leaves != "4500.0000" {
		t.Errorf("without prices.view = %+v %v", got, err)
	}

	// The next order of the day takes the next number.
	second, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "10", Unit: "pcs"}}, nil, now)
	if err != nil || second.Number != 2 {
		t.Fatalf("the second order = %+v %v", second, err)
	}
	yesterday := day("2026-12-26")
	if earlier, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "10",
		Unit: "pcs"}}, &yesterday, now); err != nil || earlier.Number != 1 {
		t.Errorf("an order of yesterday = %+v %v", earlier, err)
	}

	// What an order refuses.
	tomorrow := day("2026-12-28")
	for name, c := range map[string]struct {
		lines []OrderLineDraft
		day   *time.Time
		want  error
	}{
		"no line":           {nil, nil, ErrOrderNoLines},
		"zero":              {[]OrderLineDraft{{ProductID: croissant, Quantity: "0", Unit: "pcs"}}, nil, ErrOrderQuantity},
		"five decimals":     {[]OrderLineDraft{{ProductID: croissant, Quantity: "1.00001", Unit: "pcs"}}, nil, ErrOrderQuantity},
		"no recipe":         {[]OrderLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}, nil, ErrOrderProduct},
		"not an ingredient": {[]OrderLineDraft{{ProductID: productID(t, pool, "Cappuccino"), Quantity: "1", Unit: "pcs"}}, nil, ErrOrderProduct},
		"another unit":      {[]OrderLineDraft{{ProductID: croissant, Quantity: "1", Unit: "kg"}}, nil, ErrSupplyUnit},
		"tomorrow":          {[]OrderLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}, &tomorrow, ErrOrderFuture},
	} {
		if _, err := OpenOrder(ctx, pool, s, point, c.lines, c.day, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, err := OpenOrder(ctx, pool, s, uuid(t, soho), []OrderLineDraft{{ProductID: croissant, Quantity: "1",
		Unit: "pcs"}}, nil, now); err == nil {
		t.Error("an order at a point where the reader holds no stock right")
	}
	if _, err := OpenOrder(ctx, pool, reader, point, []OrderLineDraft{{ProductID: croissant, Quantity: "1",
		Unit: "pcs"}}, nil, now); err == nil {
		t.Error("an order opened with stock.view")
	}

	// An open order's lines change; once cancelled it is not changed again.
	changed, err := ChangeOrderLines(ctx, pool, s, point, o.ID, []OrderLineDraft{{ProductID: croissant, Quantity: "2",
		Unit: "pcs"}}, now)
	if err != nil || len(changed.Lines) != 1 || changed.Lines[0].Planned != "2.0000" {
		t.Fatalf("changed = %+v %v", changed, err)
	}
	cancelled, err := CancelOrder(ctx, pool, s, point, o.ID, false, now)
	if err != nil || cancelled.Status != OrderCancelled || len(cancelled.Ingredients) != 0 || cancelled.Cost != "" {
		t.Fatalf("cancelled = %+v %v", cancelled, err)
	}
	if _, err := CancelOrder(ctx, pool, s, point, o.ID, false, now); !errors.Is(err, ErrOrderNotOpen) {
		t.Errorf("cancelled twice: %v", err)
	}
	if _, err := ChangeOrderLines(ctx, pool, s, point, o.ID, []OrderLineDraft{{ProductID: croissant, Quantity: "2",
		Unit: "pcs"}}, now); !errors.Is(err, ErrOrderNotOpen) {
		t.Errorf("a cancelled order changed: %v", err)
	}
	if got := stockOf(t, pool, point, flour); got != "0.002000×1000.0000" {
		t.Errorf("flour after a cancellation = %s", got)
	}

	// The list, newest first, and by status.
	list, err := Orders(ctx, pool, reader, point, "", "", false, now)
	if err != nil || len(list) != 3 || list[0].Number != 2 || list[1].Status != OrderCancelled ||
		list[1].Lines[0].Planned != "2.0000" || list[2].Day.Format(time.DateOnly) != "2026-12-26" {
		t.Errorf("the list = %+v %v", list, err)
	}
	if open, err := Orders(ctx, pool, reader, point, OrderOpen, "", false, now); err != nil || len(open) != 2 {
		t.Errorf("the open ones = %+v %v", open, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('openOrder', 'changeOrderLines',
		'cancelOrder')`); n != 5 {
		t.Errorf("audit records = %d, want 5", n)
	}
}

func TestAnOrderNotToStockOrWithoutPrices(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.prices.view")
	croissant := productID(t, pool, "Croissant")
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_to_stock = false WHERE id = $1`, mira); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenOrder(ctx, pool, s, uuid(t, mira), []OrderLineDraft{{ProductID: croissant, Quantity: "1",
		Unit: "pcs"}}, nil, now); !errors.Is(err, ErrOrderNotToStock) {
		t.Errorf("a point not to stock: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_to_stock = true WHERE id = $1`, mira); err != nil {
		t.Fatal(err)
	}
	// Flour the point never had, with no internal price: no cost, and it is named.
	o, err := OpenOrder(ctx, pool, s, uuid(t, mira), []OrderLineDraft{{ProductID: croissant, Quantity: "10",
		Unit: "pcs"}}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if o.Cost != "" || o.Lines[0].Cost != "" || o.Ingredients[0].Cost != "" || len(o.Unpriced) != 1 ||
		o.Unpriced[0].Name != "flour" || o.Ingredients[0].OnHand != "0.0000" {
		t.Errorf("without a price = %+v", o)
	}
	// Nothing is dated before the last count of what the order takes.
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-27', $3, $3, now(), now(), now())
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 1, now(), now(), now() FROM i`, mira, productID(t, pool, "flour"),
		keeper); err != nil {
		t.Fatal(err)
	}
	yesterday := day("2026-12-26")
	if _, err := OpenOrder(ctx, pool, s, uuid(t, mira), []OrderLineDraft{{ProductID: croissant, Quantity: "1",
		Unit: "pcs"}}, &yesterday, now); !errors.Is(err, ErrBeforeCount) {
		t.Errorf("before the count of flour: %v", err)
	}
}

func TestLinesAreWorkedThroughInTheirOrder(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	point := uuid(t, mira)
	// Dough is made of flour; a bun takes sugar, then dough.
	dough, bun, sugar := card(t, pool, "Dough", "g"), card(t, pool, "Bun", "pcs"), card(t, pool, "sugar", "g")
	flour := productID(t, pool, "flour")
	if _, err := pool.Exec(ctx, `UPDATE products SET recipe_yield = 1000 WHERE id = $1`, dough); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE products SET recipe_yield = 10 WHERE id = $1`, bun); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 1000, now(), now()), (gen_random_uuid(), $3, $4, 10, now(), now() + interval '1 second'),
		       (gen_random_uuid(), $3, $1, 1000, now() + interval '1 second', now() + interval '1 second')`,
		dough, flour, bun, sugar); err != nil {
		t.Fatal(err)
	}
	for product, quantity := range map[pgtype.UUID]string{flour: "5000", sugar: "5"} {
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: product, Type: MoveSupply, Day: day("2026-12-26")},
			dec(quantity), dec("0.001"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	o, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: dough, Quantity: "2", Unit: "kg"},
		{ProductID: bun, Quantity: "10", Unit: "pcs"}}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	// Sugar is short and stands first; the dough the first line makes is there for the bun.
	var names []string
	for _, i := range o.Ingredients {
		names = append(names, i.Name)
	}
	if len(o.Ingredients) != 3 || o.Ingredients[0].Name != "sugar" || !o.Ingredients[0].Short ||
		o.Ingredients[1].Name != "flour" || o.Ingredients[1].Leaves != "2000.0000" || o.Ingredients[1].Short ||
		o.Ingredients[2].Name != "Dough" || o.Ingredients[2].OnHand != "0.0000" || o.Ingredients[2].Stays != "1000.0000" ||
		o.Ingredients[2].Short {
		t.Errorf("the ingredients %v = %+v", names, o.Ingredients)
	}
	// A product is on one line.
	if _, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: bun, Quantity: "1", Unit: "pcs"},
		{ProductID: bun, Quantity: "2", Unit: "pcs"}}, nil, now); !errors.Is(err, ErrOrderProductTwice) {
		t.Errorf("a product twice: %v", err)
	}
	// The stock directory says which cards can be made.
	d, err := ReadDirectory(ctx, pool, s, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range d.Cards {
		if want := c.ID == dough || c.ID == bun || c.Name == "Croissant"; c.Recipe != want {
			t.Errorf("%s recipe = %v", c.Name, c.Recipe)
		}
	}
}

func TestACompletedOrderAnswersWhatItsMovementsMoved(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.prices.view")
	point := uuid(t, mira)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	o, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "45", Unit: "pcs"}}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	// As completing it (#797) would: 40 made, the flour of 40 taken.
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'completed', completed_at = now() WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE order_lines SET made_quantity = 40 WHERE order_id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, order_id,
		occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'used', -4000, -8, $4, '2026-12-27', now()),
		(gen_random_uuid(), $1, $3, 'made', 40, 8, $4, '2026-12-27', now())`, point, flour, croissant, o.ID); err != nil {
		t.Fatal(err)
	}
	list, err := Orders(ctx, pool, s, point, OrderCompleted, "", false, now)
	if err != nil || len(list) != 1 || list[0].MaterialCost != "8.00" || list[0].Lines[0].Made != "40.0000" {
		t.Errorf("the completed ones = %+v %v", list, err)
	}
	got, err := ReadOrder(ctx, pool, s, point, o.ID, nil, false, now)
	if err != nil || got.Status != OrderCompleted || got.CompletedAt == nil || got.Lines[0].Made != "40.0000" ||
		got.Lines[0].Cost != "8.00" || got.Lines[0].UnitCost != "0.20" || got.Cost != "8.00" ||
		len(got.Ingredients) != 1 || got.Ingredients[0].Leaves != "4000.0000" || got.Ingredients[0].Cost != "8.00" ||
		got.Ingredients[0].OnHand != "" {
		t.Errorf("the completed order = %+v %v", got, err)
	}
	// Nothing it made is in stock here: it cannot be cancelled.
	if got.Cancellable {
		t.Error("a completed order whose products are gone is cancellable")
	}
	if _, err := CancelOrder(ctx, pool, s, point, o.ID, false, now); !errors.Is(err, ErrOrderMadeGone) {
		t.Errorf("cancelling a completed order whose products are gone: %v", err)
	}
	// Cancelled after completion: what it made, and no cost.
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'cancelled' WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	list, err = Orders(ctx, pool, s, point, OrderCancelled, "", false, now)
	if err != nil || len(list) != 1 || list[0].MaterialCost != "" || list[0].Lines[0].Made != "40.0000" {
		t.Errorf("the cancelled ones = %+v %v", list, err)
	}
	got, err = ReadOrder(ctx, pool, s, point, o.ID, nil, false, now)
	if err != nil || got.Cost != "" || got.Lines[0].Cost != "" || got.Ingredients[0].Leaves != "4000.0000" ||
		got.Ingredients[0].Cost != "" {
		t.Errorf("the cancelled order = %+v %v", got, err)
	}
}
