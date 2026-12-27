package stock

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Supplies (#780). See docs/operations/supply/supply.md.

func TestASupplyIsEnteredByPriceOrTotal(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, keeper)
	flour := productID(t, pool, "flour")
	point := uuid(t, mira)
	// 10 kg for 85.00: 0.0085 a gram, 8.5000 a kilogram, on the point's today.
	got, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: flour, Quantity: "10", Unit: "kg",
		Total: "85"}, now)
	if err != nil || got.Quantity != "10000.0000" || got.Price != "8.5000" || got.Amount != "85.0000" ||
		got.OccurredOn.Format(time.DateOnly) != "2026-12-27" || got.BaseUnit != "g" || got.ProductName != "flour" {
		t.Fatalf("by total = %+v %v", got, err)
	}
	// 500 g at 9.00 a kilogram, a day earlier.
	yesterday := day("2026-12-26")
	got, err = EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: flour, Quantity: "500", Unit: "g",
		Price: "9.00", Day: &yesterday}, now.Add(time.Minute))
	if err != nil || got.Amount != "4.5000" || got.OccurredOn.Format(time.DateOnly) != "2026-12-26" {
		t.Fatalf("by price = %+v %v", got, err)
	}
	if got := stockOf(t, pool, point, flour); got != "0.008500×10000.0000,0.009000×500.0000" {
		t.Errorf("stock = %s", got)
	}
	// A gift: zero is a price.
	if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg",
		Price: "0"}, now.Add(2*time.Minute)); err != nil {
		t.Errorf("a gift: %v", err)
	}
	tomorrow := day("2026-12-28")
	for name, c := range map[string]struct {
		d    SupplyDraft
		want error
	}{
		"price and total": {SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg", Price: "1", Total: "1"}, ErrSupplyPriceOne},
		"neither":         {SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg"}, ErrSupplyPriceOne},
		"three decimals":  {SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg", Price: "1.005"}, ErrSupplyPrice},
		"no quantity":     {SupplyDraft{ProductID: flour, Quantity: "0", Unit: "kg", Price: "1"}, ErrSupplyQuantity},
		"litres of flour": {SupplyDraft{ProductID: flour, Quantity: "1", Unit: "l", Price: "1"}, ErrSupplyUnit},
		"tomorrow":        {SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg", Price: "1", Day: &tomorrow}, ErrSupplyFuture},
		"not an ingredient": {SupplyDraft{ProductID: productID(t, pool, "Cappuccino"), Quantity: "1", Unit: "pcs",
			Price: "1"}, ErrSupplyNotIngredient},
	} {
		if _, err := EnterSupply(ctx, pool, s, point, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	// stock.edit at the point is needed: inventory alone, or another point, is not enough.
	if _, err := EnterSupply(ctx, pool, subject(t, pool, counter), uuid(t, soho), SupplyDraft{ProductID: flour,
		Quantity: "1", Unit: "kg", Price: "1"}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with inventory only: %v", err)
	}
	if _, err := EnterSupply(ctx, pool, s, uuid(t, soho), SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg",
		Price: "1"}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("at another point: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'enterSupply'`); n != 3 {
		t.Errorf("audit records = %d, want 3", n)
	}
	// The record names the batch the goods went into.
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'enterSupply'
		AND payload::text LIKE '%stock_balances/%'`); n != 3 {
		t.Errorf("audit records with the batch = %d, want 3", n)
	}
	// Each wrote a supply movement with its quantity and amount.
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'supply' AND quantity > 0`); n != 3 {
		t.Errorf("supply movements = %d, want 3", n)
	}
}

func TestASupplyByItsTotalCostsWhatWasPaid(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, keeper)
	flour := productID(t, pool, "flour")
	// 3 kg for 10.00: the batch at 0.003333 a gram, the supply at exactly 10.0000.
	got, err := EnterSupply(ctx, pool, s, uuid(t, mira), SupplyDraft{ProductID: flour, Quantity: "3", Unit: "kg",
		Total: "10.00"}, now)
	if err != nil || got.Amount != "10.0000" || got.Price != "3.3333" {
		t.Fatalf("by total = %+v %v", got, err)
	}
	if got := stockOf(t, pool, uuid(t, mira), flour); got != "0.003333×3000.0000" {
		t.Errorf("stock = %s", got)
	}
	// Cancelled, it leaves from that batch with the same amount.
	if _, err := CancelSupply(ctx, pool, s, uuid(t, mira), got.ID, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := stockOf(t, pool, uuid(t, mira), flour); got != "0.003333×0.0000" {
		t.Errorf("stock after the cancellation = %s", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'cancelSupply'
		AND payload::text LIKE '%stock_balances/%'`); n != 1 {
		t.Errorf("cancellation records with the batch = %d, want 1", n)
	}
}

func TestASupplyAnswersOnlyItsOwnFigures(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	flour := productID(t, pool, "flour")
	// The keeper holds stock.edit and no prices.view; another batch is already in stock at 0.012.
	if _, err := Put(ctx, db.New(pool), Move{PointID: uuid(t, mira), ProductID: flour, Type: MoveSupply,
		Day: day("2026-12-27")}, dec("100"), dec("0.012"), nil, now); err != nil {
		t.Fatal(err)
	}
	got, err := EnterSupply(ctx, pool, subject(t, pool, keeper), uuid(t, mira), SupplyDraft{ProductID: flour,
		Quantity: "1", Unit: "kg", Price: "9.00"}, now.Add(time.Minute))
	if err != nil || got.Price != "9.0000" || got.Amount != "9.0000" {
		t.Fatalf("supply = %+v %v", got, err)
	}
	for _, v := range []string{got.Price, got.Amount, got.Quantity} {
		if strings.Contains(v, "12") {
			t.Errorf("the answer carries a price already in stock: %+v", got)
		}
	}
}

func TestACancelledSupplyLeavesAtItsPriceAndIsNoLongerTheLastArrival(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, keeper)
	q := db.New(pool)
	flour := productID(t, pool, "flour")
	point := uuid(t, mira)
	if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: flour, Quantity: "2", Unit: "kg",
		Price: "8.00"}, now); err != nil {
		t.Fatal(err)
	}
	// 100 kg typed for 10, at a new price.
	wrong, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: flour, Quantity: "100", Unit: "kg",
		Price: "9.00"}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if p, _, _ := LastPrice(ctx, q, point, flour); p.String() != "0.009" {
		t.Errorf("last price after the wrong supply = %s", p)
	}
	// Some of it was used meanwhile.
	if _, _, err := Take(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveInventory, Day: day("2026-12-27")},
		dec("3000"), now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	got, err := CancelSupply(ctx, pool, s, point, wrong.ID, now.Add(3*time.Minute))
	if err != nil || got.CancelledAt == nil || got.CancelledBy != s.UserID {
		t.Fatalf("cancelled = %+v %v", got, err)
	}
	// It left at 0.009 on its own day; what was used stays used. The batch of the supply before it,
	// emptied since, is back at zero and holds the last price.
	if got := stockOf(t, pool, point, flour); got != "0.009000×-1000.0000,0.008000×0.0000" {
		t.Errorf("stock = %s", got)
	}
	var kind, quantity, amount string
	if err := pool.QueryRow(ctx, `SELECT type, quantity::text, amount::text FROM stock_movements WHERE cancels_id = $1`,
		wrong.ID).Scan(&kind, &quantity, &amount); err != nil || kind != MoveSupplyCancelled || quantity != "-100000.0000" ||
		amount != "-900.0000" {
		t.Errorf("the cancelling movement = %s %s %s %v", kind, quantity, amount, err)
	}
	// No longer an arrival: the last price is that of the supply before it.
	if p, _, _ := LastPrice(ctx, q, point, flour); p.String() != "0.008" {
		t.Errorf("last price after the cancellation = %s", p)
	}
	if _, err := CancelSupply(ctx, pool, s, point, wrong.ID, now.Add(4*time.Minute)); !errors.Is(err, ErrSupplyCancelled) {
		t.Errorf("cancelled twice: %v", err)
	}
}

func TestASupplyCountedSinceIsNotCancelled(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, keeper)
	flour := productID(t, pool, "flour")
	point := uuid(t, mira)
	sup, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg",
		Price: "8"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-27', $3, $3, $4, now(), now())
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 1000, now(), now(), now() FROM i`, point, flour, keeper,
		now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := CancelSupply(ctx, pool, s, point, sup.ID, now.Add(2*time.Hour)); !errors.Is(err, ErrSupplyCounted) {
		t.Errorf("cancelling a supply counted since: %v", err)
	}
	// Nor is one entered before that day.
	before := day("2026-12-26")
	_, err = EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg", Price: "8",
		Day: &before}, now.Add(3*time.Hour))
	var counted *CountedError
	if !errors.As(err, &counted) || counted.CountedOn.Format(time.DateOnly) != "2026-12-27" {
		t.Errorf("a supply before the count: %v", err)
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
