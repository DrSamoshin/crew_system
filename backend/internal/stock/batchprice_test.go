package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Changing a batch's price (#782). See docs/operations/stock/balances.md#changing-a-batchs-price.

func batchAt(t *testing.T, ctx context.Context, q *db.Queries, point, product pgtype.UUID, price string) pgtype.UUID {
	t.Helper()
	batches, err := lockBatches(ctx, q, point, product)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range batches {
		if b.price.Equal(dec(price)) {
			return b.id
		}
	}
	t.Fatalf("no batch at %s", price)
	return pgtype.UUID{}
}

func TestABatchsPriceIsCorrected(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	pricer(t, pool)
	// Prices.edit: the pricer role is given it too.
	if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right")
		SELECT gen_random_uuid(), id, 'point.prices.edit' FROM roles WHERE name = 'Pricer'`); err != nil {
		t.Fatal(err)
	}
	s := subject(t, pool, "00000000-0000-0000-0000-0000000000f9")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	m := Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-27")}
	for _, p := range []struct {
		quantity, price string
		at              int
	}{{"1000", "0.0085", 0}, {"500", "0.0095", 1}} {
		if _, err := Put(ctx, q, m, dec(p.quantity), dec(p.price), nil, now.Add(time.Duration(p.at)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	moves := countRows(t, pool, `SELECT count(*) FROM stock_movements`)
	var sum string
	if err := pool.QueryRow(ctx, `SELECT sum(amount)::text FROM stock_movements`).Scan(&sum); err != nil {
		t.Fatal(err)
	}

	// The same price: untouched.
	b, err := ChangeBatchPrice(ctx, pool, s, point, batchAt(t, ctx, q, point, flour, "0.0085"), "8.50", economics.Entry{}, now)
	if err != nil || b.UnitPrice != "8.5000" || b.Quantity != "1000.0000" {
		t.Fatalf("the same price = %+v %v", b, err)
	}
	// Corrected in place.
	b, err = ChangeBatchPrice(ctx, pool, s, point, batchAt(t, ctx, q, point, flour, "0.0085"), "8.00", economics.Entry{}, now)
	if err != nil || b.UnitPrice != "8.0000" || stockOf(t, pool, point, flour) != "0.008000×1000.0000,0.009500×500.0000" {
		t.Fatalf("in place = %+v %v, stock %s", b, err, stockOf(t, pool, point, flour))
	}
	// To a price another batch has: that one absorbs it, keeping the later arrival.
	b, err = ChangeBatchPrice(ctx, pool, s, point, batchAt(t, ctx, q, point, flour, "0.0095"), "8", economics.Entry{}, now)
	if err != nil || b.Quantity != "1500.0000" || stockOf(t, pool, point, flour) != "0.008000×1500.0000" {
		t.Fatalf("merged = %+v %v, stock %s", b, err, stockOf(t, pool, point, flour))
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements`); n != moves {
		t.Errorf("movements = %d, want %d: none is written", n, moves)
	}
	var after string
	if err := pool.QueryRow(ctx, `SELECT sum(amount)::text FROM stock_movements`).Scan(&after); err != nil || after != sum {
		t.Errorf("movement amounts %s, want %s unchanged", after, sum)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'changeBatchPrice'
		AND payload::text LIKE '%"unit_price": "0.008500"%' AND payload::text LIKE '%"unit_price": "0.008000"%'`); n != 1 {
		t.Errorf("audit records with the old and the new price = %d, want 1", n)
	}
	if _, err := ChangeBatchPrice(ctx, pool, s, point, b.ID, "8.005", economics.Entry{}, now); !errors.Is(err, ErrBatchPrice) {
		t.Errorf("three decimals: %v", err)
	}
	// Without prices.edit it is refused.
	if _, err := ChangeBatchPrice(ctx, pool, subject(t, pool, keeper), point, b.ID, "7", economics.Entry{}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without prices.edit: %v", err)
	}
}
