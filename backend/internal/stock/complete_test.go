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

// Completing an order to stock (#797). See docs/operations/selling/order.md#an-order-to-stock.

// bakery gives Mira dough made of flour, and buns made of sugar and dough; a bun has an internal price
// of 0.50 there.
func bakery(t *testing.T, pool *pgxpool.Pool) (dough, bun, sugar pgtype.UUID) {
	t.Helper()
	ctx := context.Background()
	toStock(t, pool)
	dough, bun, sugar = card(t, pool, "Dough", "g"), card(t, pool, "Bun", "pcs"), card(t, pool, "sugar", "g")
	flour := productID(t, pool, "flour")
	for _, sql := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE products SET recipe_yield = 1000 WHERE id = $1`, []any{dough}},
		{`UPDATE products SET recipe_yield = 10 WHERE id = $1`, []any{bun}},
		{`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 1000, now(), now()),
			       (gen_random_uuid(), $3, $4, 10, now(), now()),
			       (gen_random_uuid(), $3, $1, 1000, now() + interval '1 second', now())`, []any{dough, flour, bun, sugar}},
		{`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'internal', 0.50, '2026-12-01', now(), now())`, []any{bun, mira}},
	} {
		if _, err := pool.Exec(ctx, sql.sql, sql.args...); err != nil {
			t.Fatal(err)
		}
	}
	return dough, bun, sugar
}

func TestCompletingAnOrderWritesWhatItTookAndMade(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	dough, bun, _ := bakery(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.prices.view")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	for i, price := range []string{"0.001", "0.002"} {
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
			dec("1000"), dec(price), nil, now.Add(time.Duration(i-3)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	o, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: dough, Quantity: "2", Unit: "kg"},
		{ProductID: bun, Quantity: "12", Unit: "pcs"}}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	// Made: 1.5 kg of dough, then 10 buns from it; the sugar was never there.
	done, err := CompleteOrder(ctx, pool, s, point, o.ID, []OrderLineDraft{{ProductID: dough, Quantity: "1.5", Unit: "kg"},
		{ProductID: bun, Quantity: "10", Unit: "pcs"}}, "", false, now)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != OrderCompleted || done.CompletedAt == nil || done.Lines[0].Made != "1500.0000" ||
		done.Lines[1].Made != "10.0000" || len(done.Short) != 1 || done.Short[0].Name != "sugar" {
		t.Errorf("completed = %+v", done)
	}
	// Flour oldest first: 1000 at 0.001 and 500 at 0.002 make 1.5 kg of dough worth 2.00; the buns take
	// 1 kg of that dough at its batch price, never an internal one, and carry their own internal price.
	if got := stockOf(t, pool, point, flour); got != "0.002000×500.0000" {
		t.Errorf("flour = %s", got)
	}
	if got := stockOf(t, pool, point, dough); got != "0.001333×500.0000" {
		t.Errorf("dough = %s", got)
	}
	var price, internal, quantity string
	if err := pool.QueryRow(ctx, `SELECT unit_price::text, internal_price::text, quantity::text FROM stock_balances
		WHERE point_id = $1 AND product_id = $2`, point, bun).Scan(&price, &internal, &quantity); err != nil ||
		price != "0.133300" || internal != "0.500000" || quantity != "10.0000" {
		t.Errorf("the buns' batch = %s %s %s %v", price, internal, quantity, err)
	}
	for _, c := range []struct {
		product          pgtype.UUID
		kind, qty, total string
	}{
		{flour, MoveUsed, "-1500.0000", "-2.0000"},
		{dough, MoveMade, "1500.0000", "2.0000"},
		{dough, MoveUsed, "-1000.0000", "-1.3330"},
		{bun, MoveMade, "10.0000", "1.3330"},
	} {
		if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE order_id = '`+uuidText(o.ID)+`'
			AND product_id = '`+uuidText(c.product)+`' AND type = '`+c.kind+`' AND quantity = `+c.qty+`
			AND amount = `+c.total+` AND occurred_on = '2026-12-27'`); n != 1 {
			t.Errorf("%s %s %s at %s: %d movements", uuidText(c.product), c.kind, c.qty, c.total, n)
		}
	}
	// The order answers what its movements moved.
	if done.Lines[1].Cost != "1.33" || done.Cost != "3.33" || len(done.Ingredients) != 3 {
		t.Errorf("costs = %+v %s %+v", done.Lines, done.Cost, done.Ingredients)
	}
	// Nobody pays for it (#1364).
	if got := transactionsOf(t, pool, o.ID); got != "" {
		t.Errorf("the money of an order to stock = %s", got)
	}
	// It stands on its own day (#936).
	if n := countRows(t, pool, `SELECT count(*) FROM orders WHERE id = '`+uuidText(o.ID)+`'
		AND completed_on = occurred_on`); n != 1 {
		t.Errorf("completed_on is not the order's day")
	}
	if _, err := CompleteOrder(ctx, pool, s, point, o.ID, []OrderLineDraft{{ProductID: dough, Quantity: "1", Unit: "kg"},
		{ProductID: bun, Quantity: "1", Unit: "pcs"}}, "", false, now); !errors.Is(err, ErrOrderNotOpen) {
		t.Errorf("completed twice: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'completeOrder'
		AND payload::text LIKE '%stock_movements/%'`); n != 1 {
		t.Errorf("audit records = %d, want 1", n)
	}
}

func uuidText(id pgtype.UUID) string {
	v, _ := id.Value()
	s, _ := v.(string)
	return s
}

func TestWhatCompletingAnOrderRefuses(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	dough, bun, _ := bakery(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	point := uuid(t, mira)
	yesterday := day("2026-12-26")
	o, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: dough, Quantity: "1", Unit: "kg"},
		{ProductID: bun, Quantity: "10", Unit: "pcs"}}, &yesterday, now)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		made []OrderLineDraft
		want error
	}{
		"a line without": {[]OrderLineDraft{{ProductID: dough, Quantity: "1", Unit: "kg"}}, ErrOrderQuantity},
		"below zero": {[]OrderLineDraft{{ProductID: dough, Quantity: "-1", Unit: "kg"},
			{ProductID: bun, Quantity: "1", Unit: "pcs"}}, ErrOrderQuantity},
		"not on the order": {[]OrderLineDraft{{ProductID: dough, Quantity: "1", Unit: "kg"},
			{ProductID: bun, Quantity: "1", Unit: "pcs"}, {ProductID: productID(t, pool, "Croissant"), Quantity: "1",
				Unit: "pcs"}}, ErrOrderProduct},
	} {
		if _, err := CompleteOrder(ctx, pool, s, point, o.ID, c.made, "", false, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	// Flour counted today: an order of yesterday no longer moves it.
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-27', $3, $3, now(), now(), now())
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 0, now(), now(), now() FROM i`, mira, productID(t, pool, "flour"),
		keeper); err != nil {
		t.Fatal(err)
	}
	_, err = CompleteOrder(ctx, pool, s, point, o.ID, []OrderLineDraft{{ProductID: dough, Quantity: "1", Unit: "kg"},
		{ProductID: bun, Quantity: "0", Unit: "pcs"}}, "", false, now)
	var counted *CountedError
	if !errors.As(err, &counted) || counted.CountedOn.Format(time.DateOnly) != "2026-12-27" {
		t.Errorf("after a count: %v", err)
	}
	// Made zero of everything completes it and moves nothing.
	done, err := CompleteOrder(ctx, pool, s, point, o.ID, []OrderLineDraft{{ProductID: dough, Quantity: "0", Unit: "kg"},
		{ProductID: bun, Quantity: "0", Unit: "pcs"}}, "", false, now)
	if err != nil || done.Status != OrderCompleted || done.Lines[0].Made != "0.0000" {
		t.Errorf("made nothing = %+v %v", done, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements`); n != 0 {
		t.Errorf("movements = %d, want none", n)
	}
}

func TestAnOrderIsOpenedAndCompletedInOneStep(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	point, croissant := uuid(t, mira), productID(t, pool, "Croissant")
	o, err := OpenCompletedOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "60", Unit: "pcs"}},
		[]OrderLineDraft{{ProductID: croissant, Quantity: "57", Unit: "pcs"}}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if o.Status != OrderCompleted || o.Lines[0].Planned != "60.0000" || o.Lines[0].Made != "57.0000" ||
		len(o.Short) != 1 || o.Short[0].Name != "flour" {
		t.Errorf("in one step = %+v", o)
	}
	// Ingredients go for what was made: 57 take 5.7 kg of flour.
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'used' AND quantity = -5700`); n != 1 {
		t.Errorf("flour used for 57: %d", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM orders WHERE id = '`+uuidText(o.ID)+`'
		AND completed_on = occurred_on`); n != 1 {
		t.Errorf("completed_on is not the order's day")
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'openOrder'
		AND payload::text LIKE '%"completed"%'`); n != 1 {
		t.Errorf("audit records of the completed opening = %d, want 1", n)
	}
}

// Cancelling a completed order (#798). See
// docs/operations/selling/order.md#cancelling-a-completed-order-to-stock.

func onHandOf(t *testing.T, pool *pgxpool.Pool, product pgtype.UUID) string {
	t.Helper()
	var v string
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(sum(quantity), 0)::text FROM stock_balances
		WHERE point_id = $1 AND product_id = $2`, mira, product).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestACompletedOrderIsCancelled(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	dough, bun, sugar := bakery(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	for i, price := range []string{"0.001", "0.002"} {
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
			dec("1000"), dec(price), nil, now.Add(time.Duration(i-3)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	yesterday := day("2026-12-26")
	o, err := OpenCompletedOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: dough, Quantity: "1.5", Unit: "kg"},
		{ProductID: bun, Quantity: "10", Unit: "pcs"}}, []OrderLineDraft{{ProductID: dough, Quantity: "1.5", Unit: "kg"},
		{ProductID: bun, Quantity: "10", Unit: "pcs"}}, &yesterday, now)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ReadOrder(ctx, pool, s, point, o.ID, nil, false, now); err != nil || !got.Cancellable {
		t.Fatalf("a completed order with everything here = %+v %v", got, err)
	}
	cancelled, err := CancelOrder(ctx, pool, s, point, o.ID, false, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != OrderCancelled || cancelled.CancelledAt == nil || cancelled.CancelledByName != "Tomas" ||
		cancelled.Cancellable {
		t.Errorf("cancelled = %+v", cancelled)
	}
	// The buns and the dough leave, the flour and the sugar come back, all on the order's day.
	for product, want := range map[pgtype.UUID]string{bun: "0.0000", dough: "0.0000", flour: "2000.0000", sugar: "0.0000"} {
		if got := onHandOf(t, pool, product); got != want {
			t.Errorf("%s on hand = %s, want %s", uuidText(product), got, want)
		}
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE order_id = '`+uuidText(o.ID)+`'
		AND cancels_id IS NOT NULL AND occurred_on = '2026-12-26'`); n != 5 {
		t.Errorf("cancelling movements on the order's day = %d, want 5", n)
	}
	// At the figures the order moved: each product's movements add up to nothing.
	if n := countRows(t, pool, `SELECT count(*) FROM (SELECT product_id FROM stock_movements
		WHERE order_id = '`+uuidText(o.ID)+`' GROUP BY product_id HAVING sum(quantity) <> 0 OR sum(amount) <> 0) x`); n != 0 {
		t.Errorf("products the cancellation does not balance = %d", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'cancelOrder'
		AND payload::text LIKE '%stock_movements/%'`); n != 1 {
		t.Errorf("audit records of the cancellation = %d, want 1", n)
	}
	// What it made is no longer an arrival.
	if _, ok, err := LastPrice(ctx, q, point, bun); err != nil || ok {
		t.Errorf("the buns' last price after the cancellation: %v %v", ok, err)
	}
	list, err := Orders(ctx, pool, s, point, OrderCancelled, "", false, now)
	if err != nil || len(list) != 1 || list[0].CancelledByName != "Tomas" || list[0].Lines[1].Made != "10.0000" {
		t.Errorf("the cancelled ones = %+v %v", list, err)
	}
	if _, err := CancelOrder(ctx, pool, s, point, o.ID, false, now); !errors.Is(err, ErrOrderNotOpen) {
		t.Errorf("cancelled twice: %v", err)
	}
}

func TestWhatCancellingACompletedOrderRefuses(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	point, croissant := uuid(t, mira), productID(t, pool, "Croissant")
	open := func() Order {
		t.Helper()
		o, err := OpenCompletedOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "10",
			Unit: "pcs"}}, []OrderLineDraft{{ProductID: croissant, Quantity: "10", Unit: "pcs"}}, nil, now)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	// Five croissants sold since: what it made is not all here.
	o := open()
	if _, _, err := Take(ctx, q, Move{PointID: point, ProductID: croissant, Type: MoveInventory, Day: day("2026-12-27")},
		dec("5"), now); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadOrder(ctx, pool, s, point, o.ID, nil, false, now); err != nil || got.Cancellable {
		t.Errorf("with croissants gone = %+v %v", got, err)
	}
	_, err := CancelOrder(ctx, pool, s, point, o.ID, false, now)
	var named *OrderProductsError
	if !errors.Is(err, ErrOrderMadeGone) || !errors.As(err, &named) || len(named.Products) != 1 ||
		named.Products[0].Name != "Croissant" {
		t.Errorf("croissants gone: %v", err)
	}
	// The flour counted after another order: the count has set the balance.
	second := open()
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-27', $3, $3,
			'2026-12-27 13:00:00+00', now(), now()) RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 0, now(), now(), now() FROM i`, mira, productID(t, pool, "flour"),
		keeper); err != nil {
		t.Fatal(err)
	}
	_, err = CancelOrder(ctx, pool, s, point, second.ID, false, now)
	if !errors.Is(err, ErrOrderCounted) || !errors.As(err, &named) || named.Products[0].Name != "flour" {
		t.Errorf("flour counted since: %v", err)
	}
}
