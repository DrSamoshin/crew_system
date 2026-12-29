package stock

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What Purchasing reads (#1026). See docs/web/stock.md#purchasing.

func TestWhatPurchasingReads(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	const user = "00000000-0000-0000-0000-0000000000fa"
	s := withRights(t, pool, user, "Ona", "point.stock.edit", "point.purchasing.edit")
	keeperOnly := subject(t, pool, keeper)
	m, so := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	// Old Town ships too, but it is closed from today: it cannot give anything.
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_shipment = true WHERE id IN ($1, $2)`, soho, oldTown); err != nil {
		t.Fatal(err)
	}
	for point, quantity := range map[pgtype.UUID]string{m: "8000", so: "3000"} {
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-27")},
			dec(quantity), dec("0.01"), nil, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := SetLimits(ctx, pool, s, m, flour, strp("10000"), strp("40000"), now); err != nil {
		t.Fatal(err)
	}
	atMira, err := AskToRestock(ctx, pool, s, m, RestockDraft{Lines: []RequestLineDraft{
		{ProductID: flour, Quantity: "32", Unit: "kg"}, {ProductID: croissant, Quantity: "30", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	atSoho, err := AskToRestock(ctx, pool, s, so, RestockDraft{Lines: []RequestLineDraft{
		{ProductID: flour, Quantity: "5", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}

	decide, err := PurchasingToDecide(ctx, pool, s, pgtype.UUID{}, now)
	if err != nil || len(decide) != 2 || decide[0].Name != "Croissant" || decide[1].Name != "flour" {
		t.Fatalf("to decide = %+v %v", decide, err)
	}
	f := decide[1]
	if f.Sum != "37000.0000" || len(f.Lines) != 2 {
		t.Fatalf("flour = %+v", f)
	}
	for _, l := range f.Lines {
		switch l.PointName {
		case "Mira":
			if l.Available != "8000.0000" || l.Limits == nil || l.Limits.Minimum != "10000.0000" ||
				l.Quantity != "32000.0000" || l.AskedByName != "Ona" {
				t.Errorf("flour at Mira = %+v", l)
			}
		case "Soho":
			if l.Available != "3000.0000" || l.Limits != nil || l.Quantity != "5000.0000" {
				t.Errorf("flour at Soho = %+v", l)
			}
		default:
			t.Errorf("a line of %s", l.PointName)
		}
	}
	// Beside the product, what the points that ship have.
	if len(f.Shipping) != 1 || f.Shipping[0].PointName != "Soho" || f.Shipping[0].Available != "3000.0000" {
		t.Errorf("flour at the points that ship = %+v", f.Shipping)
	}
	// A filter narrows to one point.
	if decide, err = PurchasingToDecide(ctx, pool, s, m, now); err != nil || len(decide) != 2 || decide[1].Sum != "32000.0000" {
		t.Errorf("Mira only = %+v %v", decide, err)
	}

	// The flour of Mira ordered, 10 kg came by it; its croissants requested from Soho; the flour of Soho
	// declined.
	const request = "00000000-0000-0000-0000-00000000fd01"
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE restock_lines SET status = 'ordered', decided_quantity = 30000, decided_at = now() WHERE id = $1`,
			[]any{atMira[0].ID}},
		{`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id, restock_line_id,
			occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 10000, 100, $3, $4, '2026-12-27', now())`,
			[]any{m, flour, user, atMira[0].ID}},
		{`INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, status, created_by, created_at,
			updated_at) VALUES ($1, $2, 'point', $3, '2026-12-28', 'new', $4, now(), now())`,
			[]any{request, soho, mira, user}},
		{`UPDATE restock_lines SET status = 'requested', decided_quantity = 30, request_id = $1, decided_at = now()
			WHERE id = $2`, []any{request, atMira[1].ID}},
		{`UPDATE restock_lines SET status = 'declined', reason = 'Not this week', decided_at = now(),
			updated_at = now() - interval '1 hour' WHERE id = $1`, []any{atSoho[0].ID}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("%s: %v", stmt.sql, err)
		}
	}
	if decide, err = PurchasingToDecide(ctx, pool, s, pgtype.UUID{}, now); err != nil || len(decide) != 0 {
		t.Errorf("to decide after deciding = %+v %v", decide, err)
	}
	// A second ask at Soho, ordered: Coming stands by point, Mira before Soho.
	again, err := AskToRestock(ctx, pool, s, so, RestockDraft{Lines: []RequestLineDraft{
		{ProductID: croissant, Quantity: "12", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE restock_lines SET status = 'ordered', decided_quantity = 12, decided_at = now()
		WHERE id = $1`, again[0].ID); err != nil {
		t.Fatal(err)
	}
	coming, err := PurchasingComing(ctx, pool, s, pgtype.UUID{})
	if err != nil || len(coming) != 3 || coming[0].PointName != "Mira" || coming[1].PointName != "Mira" ||
		coming[2].PointName != "Soho" {
		t.Fatalf("coming = %+v %v", coming, err)
	}
	for _, l := range coming {
		switch l.ProductName {
		case "flour":
			if l.Status != RestockOrdered || l.Quantity != "20000.0000" || l.DecidedAt == nil {
				t.Errorf("flour coming = %+v", l)
			}
		case "Croissant":
			if l.PointName == "Mira" && (l.Status != RestockRequested || l.Quantity != "30.0000" ||
				l.RequestPointName != "Soho" || l.RequestStatus != "new" || l.OrderStatus != "") {
				t.Errorf("croissants coming = %+v", l)
			}
		}
	}
	// The Soho order received now: Done has it first, before the line declined an hour ago.
	if _, err := pool.Exec(ctx, `UPDATE restock_lines SET status = 'received', updated_at = now() WHERE id = $1`,
		again[0].ID); err != nil {
		t.Fatal(err)
	}
	done, err := PurchasingDone(ctx, pool, s, pgtype.UUID{})
	if err != nil || len(done) != 2 || done[0].ID != again[0].ID || done[0].Status != RestockReceived ||
		done[1].Status != RestockDeclined || done[1].Reason != "Not this week" {
		t.Errorf("done = %+v %v", done, err)
	}
	if done, err = PurchasingDone(ctx, pool, s, m); err != nil || len(done) != 0 {
		t.Errorf("done at Mira = %+v %v", done, err)
	}

	// Without purchasing nothing is read, and a point given is not found.
	if decide, err = PurchasingToDecide(ctx, pool, keeperOnly, pgtype.UUID{}, now); err != nil || len(decide) != 0 {
		t.Errorf("without purchasing = %+v %v", decide, err)
	}
	if _, err := PurchasingComing(ctx, pool, keeperOnly, m); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a point without purchasing: %v", err)
	}
}
