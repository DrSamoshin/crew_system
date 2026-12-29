package stock

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What is coming and what is offered (#1025). See docs/operations/supply/restocking.md#low.

func TestComingAndOffered(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	const user = "00000000-0000-0000-0000-0000000000fa"
	s := withRights(t, pool, user, "Ona", "point.stock.edit", "point.purchasing.edit")
	reader := subject(t, pool, buyer)
	point, flour, croissant := uuid(t, mira), productID(t, pool, "flour"), productID(t, pool, "Croissant")
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-27")},
		dec("8000"), dec("0.01"), nil, now); err != nil {
		t.Fatal(err)
	}
	for _, l := range []struct {
		product     pgtype.UUID
		minimum, up string
	}{{flour, "10000", "40000"}, {croissant, "10", "30.5"}} {
		if _, err := SetLimits(ctx, pool, s, point, l.product, strp(l.minimum), strp(l.up), now); err != nil {
			t.Fatal(err)
		}
	}

	// Nothing coming: both are offered, the croissants in whole pieces.
	offer, err := RestockOffer(ctx, pool, reader, point, now)
	if err != nil || len(offer) != 2 {
		t.Fatalf("offer = %+v %v", offer, err)
	}
	if o := offer[0]; o.Card.Name != "Croissant" || o.Quantity != "31.0000" || o.Available != "0.0000" ||
		o.Coming != "0.0000" {
		t.Errorf("croissant offered = %+v", o)
	}
	if o := offer[1]; o.Card.Name != "flour" || o.Quantity != "32000.0000" || o.Limits.Minimum != "10000.0000" {
		t.Errorf("flour offered = %+v", o)
	}

	got, err := AskToRestock(ctx, pool, s, point, RestockDraft{Lines: []RequestLineDraft{
		{ProductID: flour, Quantity: "6", Unit: "kg"}, {ProductID: croissant, Quantity: "8", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	flourLine, croissantLine := got[0], got[1]
	// Asked and not decided is coming: flour is no longer offered (8 + 6 kg is not below 10 kg).
	if offer, err = RestockOffer(ctx, pool, reader, point, now); err != nil || len(offer) != 1 ||
		offer[0].Card.Name != "Croissant" || offer[0].Coming != "8.0000" || offer[0].Quantity != "23.0000" {
		t.Errorf("offer after asking = %+v %v", offer, err)
	}

	// The flour ordered: 2 kg came by it, and a supply of 1 kg that was cancelled does not count. The
	// croissants are requested from Soho.
	const request = "00000000-0000-0000-0000-00000000fd01"
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE restock_lines SET status = 'ordered', decided_quantity = 6000 WHERE id = $1`, []any{flourLine.ID}},
		{`INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, status, created_by, created_at,
			updated_at) VALUES ($1, $2, 'point', $3, '2026-12-28', 'accepted', $4, now(), now())`,
			[]any{request, soho, mira, user}},
		{`UPDATE restock_lines SET status = 'requested', decided_quantity = 8, request_id = $1 WHERE id = $2`,
			[]any{request, croissantLine.ID}},
		{`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id, restock_line_id,
			occurred_on, created_at) VALUES ('00000000-0000-0000-0000-00000000fe01', $1, $2, 'supply', 2000, 20, $3, $4,
			'2026-12-27', now()), ('00000000-0000-0000-0000-00000000fe02', $1, $2, 'supply', 1000, 10, $3, $4,
			'2026-12-27', now())`, []any{point, flour, user, flourLine.ID}},
		{`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id, cancels_id,
			occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'supply_cancelled', -1000, -10, $3,
			'00000000-0000-0000-0000-00000000fe02', '2026-12-27', now())`, []any{point, flour, user}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("%s: %v", stmt.sql, err)
		}
	}
	balances, err := PointStock(WithComing(ctx), pool, reader, point, now)
	if err != nil {
		t.Fatal(err)
	}
	coming := map[string][]Coming{}
	for _, b := range balances.Products {
		coming[b.Card.Name] = b.Coming
	}
	if c := coming["flour"]; len(c) != 1 || c[0].Kind != ComingOrdered || c[0].Quantity != "4000.0000" {
		t.Errorf("flour coming = %+v, want 4 kg ordered", c)
	}
	// Without the feature the balances carry nothing of it.
	if before, err := PointStock(ctx, pool, reader, point, now); err != nil || before.Products[0].Coming != nil {
		t.Errorf("without the feature = %+v %v", before.Products, err)
	}
	if offer, err = RestockOffer(ctx, pool, reader, point, now); err != nil || len(offer) != 1 ||
		offer[0].Coming != "8.0000" || offer[0].Quantity != "23.0000" {
		t.Errorf("offer with the croissants from Soho = %+v %v", offer, err)
	}
	// The croissants, low and listed with the limits, carry what comes from Soho.
	balances, err = PointStock(WithComing(WithLimits(ctx)), pool, reader, point, now)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, b := range balances.Products {
		if b.Card.Name != "Croissant" {
			continue
		}
		found = true
		if c := b.Coming; len(c) != 1 || c[0].Kind != ComingPoint || c[0].PointName != "Soho" || c[0].Quantity != "8.0000" {
			t.Errorf("croissants coming = %+v", c)
		}
	}
	if !found {
		t.Error("the croissants are not listed")
	}
	if _, err := RestockOffer(ctx, pool, subject(t, pool, nobody), point, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without stock.view: %v", err)
	}
}
