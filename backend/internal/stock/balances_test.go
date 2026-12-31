package stock

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The balances of a point and a product at a point (#781). See docs/web/stock.md#balances.

// pricer is someone holding point.stock.view and point.prices.view in an organisation role.
func pricer(t *testing.T, pool *pgxpool.Pool) *access.Subject {
	t.Helper()
	const user = "00000000-0000-0000-0000-0000000000f9"
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + user + `', 'Rita', now(), now())`,
		`WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', '` + orgID + `', 'Pricer', now(), now()) RETURNING id),
		rr AS (INSERT INTO role_rights (id, role_id, "right")
			SELECT gen_random_uuid(), r.id, v.name FROM r, (VALUES ('point.stock.view'), ('point.prices.view')) AS v (name)),
		e AS (INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + orgID + `', '` + user + `', 'Rita', now(), now()) RETURNING id)
		INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), e.id, r.id, '2026-01-01', now(), now() FROM e, r`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return subject(t, pool, user)
}

func TestTheBalancesOfAPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	point := uuid(t, mira)
	flour, croissant, cup := productID(t, pool, "flour"), productID(t, pool, "Croissant"), productID(t, pool, "Old cup")
	move := func(product string) Move {
		return Move{PointID: point, ProductID: productID(t, pool, product), Type: MoveSupply, Day: day("2026-12-27")}
	}
	if _, err := Put(ctx, q, move("flour"), dec("1000"), dec("0.001"), nil, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, move("flour"), dec("500"), dec("0.0012"), nil, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, move("Croissant"), dec("10"), dec("0.5"), nil, now); err != nil {
		t.Fatal(err)
	}
	m := move("Old cup")
	m.Type = MoveInventory
	if _, _, err := Take(ctx, q, m, dec("2"), now); err != nil {
		t.Fatal(err)
	}

	// With prices: below zero first, then by name; last price per kg or piece, sums by batches.
	got, err := PointStock(ctx, pool, pricer(t, pool), point, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Products) != 3 || got.Products[0].Card.ID != cup || got.Products[1].Card.ID != croissant ||
		got.Products[2].Card.ID != flour {
		t.Fatalf("products = %+v", got.Products)
	}
	f := got.Products[2]
	if f.OnHand != "1500.0000" || f.Reserved != "0.0000" || f.Available != "1500.0000" || f.LastPrice != "1.20" ||
		f.Sum != "1.60" || f.Card.CategoryName != "Bakery" || f.Card.BaseUnit != "g" {
		t.Errorf("flour = %+v", f)
	}
	c := got.Products[0]
	// Nothing came in: no last price.
	if c.OnHand != "-2.0000" || !c.Card.Hidden || c.LastPrice != "" || c.Sum != "0.00" {
		t.Errorf("the hidden cup below zero = %+v", c)
	}
	if got.Sum != "6.60" {
		t.Errorf("the whole stock = %s, want 6.60", got.Sum)
	}

	// Without prices.view: quantities only.
	got, err = PointStock(ctx, pool, subject(t, pool, keeper), point, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range got.Products {
		if b.LastPrice != "" || b.Sum != "" {
			t.Errorf("a price without prices.view: %+v", b)
		}
	}
	if got.Sum != "" || got.Month != "" || got.Bought != "" {
		t.Errorf("sums without prices.view = %q, bought %q in %q", got.Sum, got.Bought, got.Month)
	}
	// Without stock.view at the point, nothing.
	if _, err := PointStock(ctx, pool, subject(t, pool, counter), uuid(t, soho), now); err == nil {
		t.Error("inventory alone reads the balances")
	}
}

// What was bought in the current month (#1308): by the day of the supply in the point's timezone, not by
// when it was entered, without cancelled supplies and without what own points sent.
func TestWhatWasBoughtThisMonth(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	point, flour, croissant := uuid(t, mira), productID(t, pool, "flour"), productID(t, pool, "Croissant")
	k, p := subject(t, pool, keeper), pricer(t, pool)
	bought := func(at time.Time) string {
		t.Helper()
		got, err := PointStock(ctx, pool, p, point, at)
		if err != nil {
			t.Fatal(err)
		}
		return got.Month + " " + got.Bought
	}
	if got := bought(now); got != "2026-12 0.00" {
		t.Errorf("nothing bought = %s", got)
	}
	supply := func(on, quantity, total string, at time.Time) Supply {
		t.Helper()
		d := day(on)
		sp, err := EnterSupply(ctx, pool, k, point, SupplyDraft{ProductID: flour, Quantity: quantity, Unit: "kg",
			Total: total, Day: &d}, at)
		if err != nil {
			t.Fatal(err)
		}
		return sp
	}
	supply("2026-11-30", "1", "7.00", now) // entered in December, dated in November
	supply("2026-12-01", "3", "10.00", now.Add(time.Minute))
	supply("2026-12-27", "2", "4.50", now.Add(2*time.Minute))
	wrong := supply("2026-12-27", "5", "99.00", now.Add(3*time.Minute))
	if _, err := CancelSupply(ctx, pool, k, point, wrong.ID, now.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{MoveTransferIn, MoveOpening} {
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: croissant, Type: kind, Day: day("2026-12-27")},
			dec("10"), dec("0.5"), nil, now.Add(5*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// Another point's supply.
	if _, err := Put(ctx, q, Move{PointID: uuid(t, soho), ProductID: croissant, Type: MoveSupply,
		Day: day("2026-12-27")}, dec("10"), dec("0.5"), nil, now); err != nil {
		t.Fatal(err)
	}
	if got := bought(now.Add(time.Hour)); got != "2026-12 14.50" {
		t.Errorf("bought in December = %s, want 14.50", got)
	}
	// The month is the point's own: at 23:00 UTC on 31 December it is already January in Vilnius.
	end := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	if got := bought(end); got != "2026-12 14.50" {
		t.Errorf("the last evening of December = %s", got)
	}
	if _, err := pool.Exec(ctx, `UPDATE points SET timezone = 'Europe/Vilnius' WHERE id = $1`, mira); err != nil {
		t.Fatal(err)
	}
	if got := bought(end); got != "2027-01 0.00" {
		t.Errorf("January in Vilnius = %s", got)
	}
}

func TestAProductAtAPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	k := subject(t, pool, keeper)
	first, err := EnterSupply(ctx, pool, k, point, SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg",
		Price: "1.00"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EnterSupply(ctx, pool, k, point, SupplyDraft{ProductID: flour, Quantity: "500", Unit: "g",
		Price: "1.20"}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Take(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveInventory, Day: day("2026-12-27")},
		dec("300"), now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := CancelSupply(ctx, pool, k, point, first.ID, now.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}

	got, err := ProductAtPoint(ctx, pool, pricer(t, pool), point, flour, now.Add(4*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	// 1000 in, 500 in, 300 out, 1000 back out: 200 on hand; the last price is the supply left, 1.20.
	if got.OnHand != "200.0000" || got.Reserved != "0.0000" || got.Available != "200.0000" ||
		got.LastPrice != "1.20" || got.CountedOn != nil || got.Card.CategoryName != "Bakery" || got.Card.BaseUnit != "g" {
		t.Errorf("balance = %+v", got.Balance)
	}
	if len(got.Batches) != 2 || got.Batches[0].UnitPrice != "1.0000" || !got.Batches[0].Since.Equal(now) ||
		got.Batches[1].Quantity != "500.0000" || !got.Batches[1].Since.Equal(now.Add(time.Minute)) {
		t.Errorf("batches = %+v", got.Batches)
	}
	var kinds, after []string
	for _, m := range got.Movements {
		kinds = append(kinds, m.Type)
		after = append(after, m.OnHandAfter)
	}
	wantKinds := []string{"supply_cancelled", "inventory", "supply", "supply"}
	wantAfter := []string{"200.0000", "1200.0000", "1500.0000", "1000.0000"}
	for i := range wantKinds {
		if i >= len(kinds) || kinds[i] != wantKinds[i] || after[i] != wantAfter[i] {
			t.Fatalf("movements = %v after %v, want %v after %v", kinds, after, wantKinds, wantAfter)
		}
	}
	cancelled := got.Movements[3]
	if cancelled.CancelledAt == nil || cancelled.CancelledBy != k.UserID || cancelled.CancelledByName != "U" ||
		cancelled.Amount != "1.00" || cancelled.UserName != "U" || cancelled.UserID != k.UserID ||
		got.Movements[0].CancelsID != first.ID {
		t.Errorf("the cancelled supply = %+v", cancelled)
	}

	// Without prices.view every price, amount and sum is absent.
	got, err = ProductAtPoint(ctx, pool, k, point, flour, now.Add(4*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got.LastPrice != "" || got.Sum != "" {
		t.Errorf("balance without prices = %+v", got.Balance)
	}
	for _, b := range got.Batches {
		if b.UnitPrice != "" || b.Sum != "" || b.InternalPrice != "" {
			t.Errorf("a batch without prices = %+v", b)
		}
	}
	for _, m := range got.Movements {
		if m.Amount != "" {
			t.Errorf("a movement without prices = %+v", m)
		}
	}
}

func TestAProductAtAPointNamesItsLastCountAndAHiddenCard(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	point, cup := uuid(t, mira), productID(t, pool, "Old cup")
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-20', $3, $3, now(), now(), now())
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 0, now(), now(), now() FROM i`, point, cup, keeper); err != nil {
		t.Fatal(err)
	}
	got, err := ProductAtPoint(ctx, pool, subject(t, pool, keeper), point, cup, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.CountedOn == nil || got.CountedOn.Format(time.DateOnly) != "2026-12-20" || !got.Card.Hidden ||
		got.Card.Name != "Old cup" || got.OnHand != "0.0000" {
		t.Errorf("the hidden cup = %+v counted %v", got.Balance, got.CountedOn)
	}
}

// A product at a point answers what is inside one piece of the card, or none (#989).
func TestAProductAtAPointSaysWhatIsInsideOne(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	point, cup := uuid(t, mira), productID(t, pool, "Old cup")
	got, err := ProductAtPoint(ctx, pool, subject(t, pool, keeper), point, cup, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.ContentQuantity != "" || got.ContentUnit != "" {
		t.Errorf("a card that says nothing: %q %q", got.ContentQuantity, got.ContentUnit)
	}
	if _, err := pool.Exec(ctx, `UPDATE products SET base_unit = 'pcs', content_quantity = 330, content_unit = 'ml'
		WHERE id = $1`, cup); err != nil {
		t.Fatal(err)
	}
	got, err = ProductAtPoint(ctx, pool, subject(t, pool, keeper), point, cup, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.ContentQuantity != "330.0000" || got.ContentUnit != "ml" {
		t.Errorf("a card of 330 ml: %q %q", got.ContentQuantity, got.ContentUnit)
	}
}
