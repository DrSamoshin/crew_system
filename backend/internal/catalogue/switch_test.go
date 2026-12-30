package catalogue

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

// An ingredient switched to a consumable and back (#1142), the consumables feature: whatever its balance,
// on a card that is not a product and stands in no recipe; its batches, movements and history stay, and
// its internal price ends from today. See docs/operations/catalog/product.md#changing-a-card.

func TestAnIngredientIsSwitchedToAConsumableAndBackKeepingItsStock(t *testing.T) {
	pool, s, cups := consumableFixture(t)
	ctx := context.Background()
	create := func(name string, ingredient, consumable bool) Product {
		t.Helper()
		p, err := CreateProduct(ctx, pool, s, Draft{Name: name, CategoryID: cups.ID, BaseUnit: UnitPiece,
			Ingredient: ingredient, Consumables: true, Consumable: consumable}, now)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	change := func(p Product, ingredient, sold, consumable bool) error {
		t.Helper()
		_, err := UpdateProduct(ctx, pool, s, p.ID, Draft{Name: p.Name, CategoryID: cups.ID, BaseUnit: UnitPiece,
			Ingredient: ingredient, Sold: sold, Consumables: true, Consumable: consumable}, now)
		return err
	}
	// carried puts the card on a shipment on the way from Vilnius to London.
	carried := func(p Product, number int) {
		t.Helper()
		exec(t, pool, `WITH o AS (INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
				customer_point_id, needed_on, created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, $5,
				'2026-12-27', 'shipment', 'point', 'completed', $2, '2026-12-28', $3, now(), now()) RETURNING id),
			sh AS (INSERT INTO shipments (id, point_id, order_id, status, dispatched_at, created_by, created_at,
				updated_at) SELECT gen_random_uuid(), $1, o.id, 'on_the_way', now(), $3, now(), now() FROM o RETURNING id)
			INSERT INTO shipment_lines (id, shipment_id, product_id, quantity, created_at, updated_at)
			SELECT gen_random_uuid(), sh.id, $4, 1, now(), now() FROM sh`, vilnius, london, owner, p.ID, number)
	}

	cup := create("Paper cup", true, false)
	exec(t, pool, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 0.05, 300, now(), now(), now())`, vilnius, cup.ID)
	exec(t, pool, `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id, occurred_on,
		created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 300, 15, $3, '2026-12-20', now())`, vilnius, cup.ID, owner)
	// An internal price left in force from before: the switch takes the Ingredient mark off, so it ends.
	exec(t, pool, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 'internal', 0.08, '2026-01-01', now(), now())`, cup.ID, vilnius)
	carried(cup, 1)
	stock := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT string_agg(quantity::text, ',') FROM stock_balances WHERE product_id = $1) || '|' ||
			(SELECT count(*) FROM stock_movements WHERE product_id = $1)::text`, cup.ID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := stock()

	if err := change(cup, false, false, true); err != nil {
		t.Fatalf("an ingredient with a balance and on a shipment becomes a consumable: %v", err)
	}
	if got := stock(); got != before {
		t.Errorf("the stock changed with the switch: %q, want %q", got, before)
	}
	var internal pgtype.Text
	if err := pool.QueryRow(ctx, `SELECT price::text FROM product_point_prices
		WHERE product_id = $1 AND point_id = $2 AND kind = 'internal' ORDER BY starts_on DESC LIMIT 1`,
		cup.ID, vilnius).Scan(&internal); err != nil {
		t.Fatal(err)
	}
	if internal.Valid {
		t.Errorf("the internal price is still %s after the Ingredient mark was taken off", internal.String)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2`,
		ActionUpdateProduct, cup.ID); n != 1 {
		t.Errorf("%d records of the switch, want 1", n)
	}
	if err := change(cup, true, false, false); err != nil {
		t.Errorf("the consumable becomes an ingredient again: %v", err)
	}
	if got := stock(); got != before {
		t.Errorf("the stock changed with the switch back: %q, want %q", got, before)
	}

	// Otherwise the marks stay while a point holds a balance or a shipment carries the card.
	if err := change(cup, false, true, false); !errors.Is(err, ErrIngredientInStock) {
		t.Errorf("the ingredient with a balance becomes a product: error %v, want %v", err, ErrIngredientInStock)
	}
	lid := create("Lid", false, true)
	carried(lid, 2)
	if err := change(lid, false, true, false); !errors.Is(err, ErrConsumableShipped) {
		t.Errorf("a consumable on a shipment becomes a product: error %v, want %v", err, ErrConsumableShipped)
	}
	if err := change(lid, true, false, false); err != nil {
		t.Errorf("a consumable on a shipment becomes an ingredient: %v", err)
	}
}

// With the feature off nothing of the switch runs: the Consumable mark is refused and an ingredient with a
// balance stays one.
func TestWithoutTheFeatureAnIngredientIsNotSwitched(t *testing.T) {
	pool, s, cups := consumableFixture(t)
	ctx := context.Background()
	cup, err := CreateProduct(ctx, pool, s, Draft{Name: "Paper cup", CategoryID: cups.ID, BaseUnit: UnitPiece,
		Ingredient: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 0.05, 300, now(), now(), now())`, vilnius, cup.ID)
	d := Draft{Name: cup.Name, CategoryID: cups.ID, BaseUnit: UnitPiece, Consumable: true}
	if _, err := UpdateProduct(ctx, pool, s, cup.ID, d, now); !errors.Is(err, ErrMarks) {
		t.Errorf("Consumable without the feature: error %v, want %v", err, ErrMarks)
	}
	d.Consumable, d.Sold = false, true
	if _, err := UpdateProduct(ctx, pool, s, cup.ID, d, now); !errors.Is(err, ErrIngredientInStock) {
		t.Errorf("without the feature the ingredient with a balance becomes a product: error %v, want %v", err,
			ErrIngredientInStock)
	}
}
