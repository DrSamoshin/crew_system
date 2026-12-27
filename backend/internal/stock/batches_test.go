package stock

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The batches of a point's stock (#779). See docs/operations/stock/balances.md.

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func productID(t *testing.T, pool *pgxpool.Pool, name string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM products WHERE name = $1`, name).Scan(&id); err != nil {
		t.Fatalf("product %s: %v", name, err)
	}
	return id
}

// stockOf is a product's batches at a point, oldest first, as "price×quantity".
func stockOf(t *testing.T, pool *pgxpool.Pool, point, product pgtype.UUID) string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT unit_price::text || '×' || quantity::text FROM stock_balances
		WHERE point_id = $1 AND product_id = $2 ORDER BY created_at, id`, point, product)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return strings.Join(out, ",")
}

func takenOf(list []Taken) string {
	var out []string
	for _, t := range list {
		out = append(out, t.UnitPrice.String()+"×"+t.Quantity.String())
	}
	return strings.Join(out, ",")
}

func TestGoodsComeInAndLeaveOldestFirst(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	at := func(minutes int) time.Time { return now.Add(time.Duration(minutes) * time.Minute) }
	m := Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-27"), UserID: uuid(t, keeper)}
	put := func(quantity, price string, when time.Time) {
		t.Helper()
		if _, err := Put(ctx, q, m, dec(quantity), dec(price), nil, when); err != nil {
			t.Fatalf("put %s at %s: %v", quantity, price, err)
		}
	}
	// A supply at a price creates its batch; another at the same price tops it up; a new price, a new batch.
	put("1000", "0.001", at(0))
	put("1000", "0.001", at(1))
	put("500", "0.0012", at(2))
	if got := stockOf(t, pool, point, flour); got != "0.001000×2000.0000,0.001200×500.0000" {
		t.Errorf("after the supplies: %s", got)
	}
	if p, ok, err := LastPrice(ctx, q, point, flour); err != nil || !ok || !p.Equal(dec("0.0012")) {
		t.Errorf("last price = %s %v %v", p, ok, err)
	}

	// Taking out walks oldest first; a batch given out exactly is removed.
	out := Move{PointID: point, ProductID: flour, Type: MoveInventory, Day: day("2026-12-27"), UserID: uuid(t, keeper)}
	taken, _, err := Take(ctx, q, out, dec("2200"), at(3))
	if err != nil || takenOf(taken) != "0.001×2000,0.0012×200" {
		t.Fatalf("take 2200 = %s %v", takenOf(taken), err)
	}
	if got := stockOf(t, pool, point, flour); got != "0.001200×300.0000" {
		t.Errorf("after taking 2200: %s", got)
	}
	// The last batch takes whatever remains and goes negative.
	if taken, _, err = Take(ctx, q, out, dec("500"), at(4)); err != nil || takenOf(taken) != "0.0012×500" {
		t.Fatalf("take 500 = %s %v", takenOf(taken), err)
	}
	if got := stockOf(t, pool, point, flour); got != "0.001200×-200.0000" {
		t.Errorf("after taking 500: %s", got)
	}
	// A supply into the negative batch pays the debt at its own price.
	put("300", "0.0015", at(5))
	if got := stockOf(t, pool, point, flour); got != "0.001500×100.0000" {
		t.Errorf("after a supply into the negative: %s", got)
	}
	if p, _, _ := LastPrice(ctx, q, point, flour); !p.Equal(dec("0.0015")) {
		t.Errorf("last price after paying the debt = %s", p)
	}

	// Every change wrote a movement: signed quantity, amount at four decimals, the point's day.
	rows, err := pool.Query(ctx, `SELECT type, quantity::text, amount::text, occurred_on::text FROM stock_movements
		WHERE product_id = $1 ORDER BY created_at`, flour)
	if err != nil {
		t.Fatal(err)
	}
	var moves []string
	for rows.Next() {
		var kind, quantity, amount, on string
		if err := rows.Scan(&kind, &quantity, &amount, &on); err != nil {
			t.Fatal(err)
		}
		moves = append(moves, kind+" "+quantity+" "+amount+" "+on)
	}
	rows.Close()
	want := []string{
		"supply 1000.0000 1.0000 2026-12-27",
		"supply 1000.0000 1.0000 2026-12-27",
		"supply 500.0000 0.6000 2026-12-27",
		"inventory -2200.0000 -2.2400 2026-12-27",
		"inventory -500.0000 -0.6000 2026-12-27",
		"supply 300.0000 0.4500 2026-12-27",
	}
	if strings.Join(moves, "\n") != strings.Join(want, "\n") {
		t.Errorf("movements =\n%s\nwant\n%s", strings.Join(moves, "\n"), strings.Join(want, "\n"))
	}
}

func TestASupplyAtAPriceThatHasABatchTakesTheDebt(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	point, flour := uuid(t, soho), productID(t, pool, "flour")
	at := func(minutes int) time.Time { return now.Add(time.Duration(minutes) * time.Minute) }
	m := Move{PointID: point, ProductID: flour, Type: MoveInventory, Day: day("2026-12-27")}
	// An older batch goes negative; a count's surplus makes a newer batch at 0.002.
	if _, _, err := Take(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveInventory, Day: day("2026-12-27")},
		dec("100"), at(0)); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, m, dec("50"), dec("0.002"), nil, at(1)); err != nil {
		t.Fatal(err)
	}
	if got := stockOf(t, pool, point, flour); got != "0.000000×-100.0000,0.002000×50.0000" {
		t.Fatalf("before the supply: %s", got)
	}
	// A supply at 0.002: that batch takes the debt and the goods, and the negative one goes.
	m.Type = MoveSupply
	if _, err := Put(ctx, q, m, dec("300"), dec("0.002"), nil, at(2)); err != nil {
		t.Fatal(err)
	}
	if got := stockOf(t, pool, point, flour); got != "0.002000×250.0000" {
		t.Errorf("after the supply: %s", got)
	}
}

func TestTheBatchOfTheLastPriceStaysAtZero(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	point, croissant := uuid(t, mira), productID(t, pool, "Croissant")
	at := func(minutes int) time.Time { return now.Add(time.Duration(minutes) * time.Minute) }
	m := Move{PointID: point, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-27")}
	ip := dec("1.1")
	for _, p := range []struct {
		quantity, price string
		when            int
	}{{"50", "0.5", 0}, {"50", "0.6", 1}, {"10", "0.5", 2}} {
		if _, err := Put(ctx, q, m, dec(p.quantity), dec(p.price), &ip, at(p.when)); err != nil {
			t.Fatal(err)
		}
	}
	// The oldest batch came in last: given out exactly, it stays at zero and holds the last price.
	m.Type = MoveInventory
	taken, _, err := Take(ctx, q, m, dec("60"), at(3))
	if err != nil || takenOf(taken) != "0.5×60" || taken[0].InternalPrice == nil || !taken[0].InternalPrice.Equal(ip) {
		t.Fatalf("take 60 = %s %+v %v", takenOf(taken), taken, err)
	}
	if got := stockOf(t, pool, point, croissant); got != "0.500000×0.0000,0.600000×50.0000" {
		t.Errorf("after taking 60: %s", got)
	}
	if p, _, _ := LastPrice(ctx, q, point, croissant); !p.Equal(dec("0.5")) {
		t.Errorf("last price with nothing left = %s", p)
	}
	// The empty batch is passed over.
	if taken, _, err = Take(ctx, q, m, dec("10"), at(4)); err != nil || takenOf(taken) != "0.6×10" {
		t.Fatalf("take 10 = %s %v", takenOf(taken), err)
	}
	if got := stockOf(t, pool, point, croissant); got != "0.500000×0.0000,0.600000×40.0000" {
		t.Errorf("after taking 10: %s", got)
	}
}

func TestAProductNeverHadIsTakenAtNoPrice(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	point, cup := uuid(t, soho), productID(t, pool, "Old cup")
	if _, ok, _ := LastPrice(ctx, q, point, cup); ok {
		t.Error("a last price before any arrival")
	}
	taken, _, err := Take(ctx, q, Move{PointID: point, ProductID: cup, Type: MoveInventory, Day: day("2026-12-27")},
		dec("3"), now)
	if err != nil || takenOf(taken) != "0×3" {
		t.Fatalf("take = %s %v", takenOf(taken), err)
	}
	if got := stockOf(t, pool, point, cup); got != "0.000000×-3.0000" {
		t.Errorf("stock = %s", got)
	}
}

func TestNothingIsDatedBeforeTheLastCount(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-20', $3, $3, now(), now(), now())
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 1000, now(), now(), now() FROM i`, point, flour, keeper); err != nil {
		t.Fatal(err)
	}
	m := Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-19")}
	_, err := Put(ctx, q, m, dec("1"), dec("0.001"), nil, now)
	var counted *CountedError
	if !errors.As(err, &counted) || !errors.Is(err, ErrBeforeCount) || counted.CountedOn.Format(time.DateOnly) != "2026-12-20" {
		t.Fatalf("a supply before the count: %v", err)
	}
	m.Type = MoveInventory
	if _, _, err := Take(ctx, q, m, dec("1"), now); !errors.Is(err, ErrBeforeCount) {
		t.Errorf("taking out before the count: %v", err)
	}
	m.Type, m.Day = MoveSupply, day("2026-12-20")
	if _, err := Put(ctx, q, m, dec("1"), dec("0.001"), nil, now); err != nil {
		t.Errorf("a supply on the day of the count: %v", err)
	}
	// Another point's count is not this one's.
	m.PointID, m.Day = uuid(t, soho), day("2026-12-01")
	if _, err := Put(ctx, q, m, dec("1"), dec("0.001"), nil, now); err != nil {
		t.Errorf("a supply at another point: %v", err)
	}
}

func day(s string) time.Time {
	d, _ := time.Parse(time.DateOnly, s)
	return d
}
