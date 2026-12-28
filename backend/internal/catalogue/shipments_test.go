package catalogue

import (
	"context"
	"errors"
	"testing"
)

// A card in a request or a shipment (#812). See docs/operations/catalog/product.md#changing-a-card.

func TestACardInARequestOrAShipment(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	bakery, err := CreateCategory(ctx, pool, s, "Bakery", now)
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string) Product {
		t.Helper()
		p, err := CreateProduct(ctx, pool, s, Draft{Name: name, CategoryID: bakery.ID, BaseUnit: UnitPiece,
			Ingredient: true, Sold: true}, now)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	asked, shipped, delivered := add("Asked"), add("Shipped"), add("Delivered")
	draft := func(p Product) Draft {
		return Draft{Name: p.Name, CategoryID: p.CategoryID, BaseUnit: p.BaseUnit, Ingredient: p.Ingredient, Sold: p.Sold}
	}

	// Asked: only a line of a request.
	exec(t, pool, `WITH r AS (INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, status, created_by,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, 'point', $2, '2026-12-28', 'new', $3, now(), now())
			RETURNING id)
		INSERT INTO request_lines (id, request_id, product_id, quantity, created_at, updated_at)
		SELECT gen_random_uuid(), r.id, $4, 1, now(), now() FROM r`, vilnius, london, owner, asked.ID)
	// Shipped: on a shipment that is on the way. Delivered: on one received, so no shipment carries it any more.
	// Each the road of a completed order to London (#945).
	for i, c := range []struct {
		product Product
		status  string
	}{{shipped, "on_the_way"}, {delivered, "received"}} {
		exec(t, pool, `WITH o AS (INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
				customer_point_id, needed_on, created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, $6,
				'2026-12-27', 'shipment', 'point', 'completed', $2, '2026-12-28', $4, now(), now()) RETURNING id),
			sh AS (INSERT INTO shipments (id, point_id, order_id, status, dispatched_at, received_on, created_by, created_at,
				updated_at) SELECT gen_random_uuid(), $1, o.id, $3::text, now(),
				CASE WHEN $3::text = 'received' THEN DATE '2026-12-27' END, $4, now(), now() FROM o RETURNING id)
			INSERT INTO shipment_lines (id, shipment_id, product_id, quantity, accepted_quantity, created_at, updated_at)
			SELECT gen_random_uuid(), sh.id, $5, 1, CASE WHEN $3::text = 'received' THEN 1 END, now(), now() FROM sh`,
			vilnius, london, c.status, owner, c.product.ID, i+1)
	}

	// Asked is used, so it is hidden and not deleted. (A received shipment is used by its movements.)
	for _, p := range []Product{asked} {
		if err := DeleteProduct(ctx, pool, s, p.ID); !errors.Is(err, ErrUsed) {
			t.Errorf("deleting %s, used: error %v, want %v", p.Name, err, ErrUsed)
		}
		d := draft(p)
		d.Hidden = true
		if h, err := UpdateProduct(ctx, pool, s, p.ID, d, now); err != nil || !h.Hidden {
			t.Errorf("hiding %s: %+v %v", p.Name, h, err)
		}
	}
	d := draft(shipped)
	d.Ingredient = false
	if _, err := UpdateProduct(ctx, pool, s, shipped.ID, d, now); !errors.Is(err, ErrIngredientShipped) {
		t.Errorf("a card on a shipment on the way stops being an ingredient: error %v, want %v", err, ErrIngredientShipped)
	}
	for _, p := range []Product{asked, delivered} {
		d := draft(p)
		d.Ingredient, d.Hidden = false, true
		if u, err := UpdateProduct(ctx, pool, s, p.ID, d, now); err != nil || u.Ingredient {
			t.Errorf("%s stops being an ingredient: %+v %v", p.Name, u, err)
		}
	}
}
