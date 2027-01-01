package stock

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Goods from own points (#1149): batches of their own while sales are on, the part of each movement's amount kept
// in internal_amount, what is made or converted of them the point's own, and a cancellation putting them back as
// it took them. See docs/operations/economics/costs.md#between-own-points.

// batchesOf describes a product's batches at a point, oldest first: quantity, and "+" for goods from own points.
func batchesOf(t *testing.T, ctx context.Context, q *db.Queries, point, product pgtype.UUID) string {
	t.Helper()
	rows, err := q.LockBatches(ctx, db.LockBatchesParams{PointID: point, ProductID: product})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range rows {
		s := r.Quantity + "@" + r.UnitPrice
		if r.IsInternal {
			s += "+"
		}
		out = append(out, s)
	}
	return strings.Join(out, ",")
}

// internalOf answers a movement's amount and internal_amount.
func internalOf(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id pgtype.UUID) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(ctx, `SELECT amount::text || '|' || internal_amount::text FROM stock_movements WHERE id = $1`,
		id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestGoodsFromOwnPointsKeepToTheirBatches(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(plain)
	q := db.New(pool)
	toStock(t, pool)
	point := uuid(t, mira)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view")
	// Each arrival a minute after the one before, so the batches keep the order they came in: the walk takes the
	// oldest first, and batches created at the same moment would tie.
	arrival := now.Add(-time.Hour)
	put := func(ctx context.Context, fromPoint bool, qty string) pgtype.UUID {
		t.Helper()
		arrival = arrival.Add(time.Minute)
		kind := MoveSupply
		if fromPoint {
			kind = MoveTransferIn
		}
		id, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: kind, Day: day("2026-12-26"), FromPoint: fromPoint},
			dec(qty), dec("0.002"), nil, arrival)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	// Without the feature goods from a point top up the point's own batch, as in production.
	off := put(plain, true, "100")
	if got := internalOf(t, plain, pool, off); got != "0.2000|0.0000" {
		t.Errorf("a receipt with the flag off = %s", got)
	}
	put(ctx, false, "1000")
	// With it, goods from a point at the same price are a batch of their own, and the movement says so.
	in := put(ctx, true, "500")
	if got := internalOf(t, ctx, pool, in); got != "1.0000|1.0000" {
		t.Errorf("a receipt from a point = %s", got)
	}
	if got := batchesOf(t, ctx, q, point, flour); got != "1100.0000@0.002000,500.0000@0.002000+" {
		t.Fatalf("flour batches = %s", got)
	}

	// Taking walks oldest first: 1100 of the point's own and 100 from the point; the part from the point is kept.
	_, sold, err := Take(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSale, Day: day("2026-12-27")}, dec("1200"), now)
	if err != nil {
		t.Fatal(err)
	}
	if got := internalOf(t, ctx, pool, sold); got != "-2.4000|-0.2000" {
		t.Errorf("what was taken = %s", got)
	}

	// What is made of them is the point's own; the flour it took records its part from the point.
	o, err := OpenCompletedOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}},
		[]OrderLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := batchesOf(t, ctx, q, point, croissant); strings.Contains(got, "+") || got == "" {
		t.Errorf("made croissants = %s", got)
	}
	var used string
	if err := pool.QueryRow(plain, `SELECT amount::text || '|' || internal_amount::text FROM stock_movements
		WHERE order_id = $1 AND type = 'used'`, o.ID).Scan(&used); err != nil || used != "-0.4000|-0.4000" {
		t.Errorf("the flour used = %s %v", used, err)
	}
	if got := batchesOf(t, ctx, q, point, flour); got != "200.0000@0.002000+" {
		t.Errorf("flour after the order = %s", got)
	}
	// Cancelled, it puts the flour back as it took it: into the batch of goods from the point.
	if _, err := CancelOrder(ctx, pool, s, point, o.ID, false, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := batchesOf(t, ctx, q, point, flour); got != "400.0000@0.002000+" {
		t.Errorf("flour after the cancellation = %s", got)
	}
	var back string
	if err := pool.QueryRow(plain, `SELECT amount::text || '|' || internal_amount::text FROM stock_movements
		WHERE order_id = $1 AND type = 'used' AND cancels_id IS NOT NULL`, o.ID).Scan(&back); err != nil ||
		back != "0.4000|0.4000" {
		t.Errorf("the flour put back = %s %v", back, err)
	}
}

func TestAConversionOfGoodsFromAPointPutsThemBackAsTaken(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	plain := context.Background()
	ctx := WithSales(plain)
	q := db.New(pool)
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	s := subject(t, pool, keeper)
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: pack, Type: MoveTransferIn, Day: day("2026-12-26"), FromPoint: true},
		dec("1"), dec("28"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	c, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs",
		ToProductID: coffee, ToQuantity: "1000", ToUnit: "g"}, now)
	if err != nil {
		t.Fatal(err)
	}
	var out, came string
	if err := pool.QueryRow(plain, `SELECT o.amount::text || '|' || o.internal_amount::text,
		i.amount::text || '|' || i.internal_amount::text
		FROM stock_movements o JOIN stock_movements i ON i.converts_id = o.id WHERE o.id = $1`, c.ID).Scan(&out, &came); err != nil {
		t.Fatal(err)
	}
	// What is converted of them is the point's own.
	if out != "-28.0000|-28.0000" || came != "28.0000|0.0000" {
		t.Errorf("the conversion = %s and %s", out, came)
	}
	if got := batchesOf(t, ctx, q, point, coffee); strings.Contains(got, "+") {
		t.Errorf("coffee batches = %s", got)
	}
	if _, err := CancelConversion(ctx, pool, s, point, c.ID, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := batchesOf(t, ctx, q, point, pack); got != "1.0000@28.000000+" {
		t.Errorf("the pack after the cancellation = %s", got)
	}
	// The cancelling movements: the pack back with its part from the point, the coffee out of its own batch.
	var outBack, inBack string
	if err := pool.QueryRow(plain, `SELECT
		(SELECT amount::text || '|' || internal_amount::text FROM stock_movements WHERE cancels_id = $1),
		(SELECT amount::text || '|' || internal_amount::text FROM stock_movements c
		 WHERE c.cancels_id = (SELECT id FROM stock_movements WHERE converts_id = $1))`, c.ID).Scan(&outBack, &inBack); err != nil {
		t.Fatal(err)
	}
	if outBack != "28.0000|28.0000" || inBack != "-28.0000|0.0000" {
		t.Errorf("the cancellation = %s and %s", outBack, inBack)
	}
}

// A shipment accepted by a point puts its goods into batches of goods from own points, apart from the point's own
// at the same price.
func TestAReceiptPutsGoodsIntoBatchesOfTheirOwn(t *testing.T) {
	for _, sales := range []bool{true, false} {
		name := "sales on"
		if !sales {
			name = "sales off"
		}
		t.Run(name, func(t *testing.T) { receiptOfOwn(t, sales) })
	}
}

func receiptOfOwn(t *testing.T, sales bool) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	if sales {
		ctx = WithSales(ctx)
	}
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view", "point.sales.edit")
	sender, receiver := uuid(t, mira), uuid(t, soho)
	flour := productID(t, pool, "flour")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, sender); err != nil {
		t.Fatal(err)
	}
	for _, at := range []pgtype.UUID{sender, receiver} {
		if _, err := Put(plain, q, Move{PointID: at, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
			dec("500"), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	o, err := OpenShipmentOrder(ctx, pool, s, sender, ShipOrderDraft{CustomerPointID: receiver,
		NeededOn: day("2026-12-28"), Lines: []ShipLineDraft{{ProductID: flour, Quantity: "300", Unit: "g"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	done, err := CompleteOrder(ctx, pool, s, sender, o.ID, nil, "", true, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReceiveShipment(ctx, pool, s, receiver, done.ShipmentID,
		[]ShipmentLineDraft{{ProductID: flour, Quantity: "300", Unit: "g"}}, now); err != nil {
		t.Fatal(err)
	}
	// Without the feature the receipt tops up the point's own batch, as in production.
	wantBatches, wantIn := "500.0000@0.002000,300.0000@0.002000+", "0.6000|0.6000"
	if !sales {
		wantBatches, wantIn = "800.0000@0.002000", "0.6000|0.0000"
	}
	if got := batchesOf(t, ctx, q, receiver, flour); got != wantBatches {
		t.Errorf("flour at Soho = %s, want %s", got, wantBatches)
	}
	var in string
	if err := pool.QueryRow(plain, `SELECT amount::text || '|' || internal_amount::text FROM stock_movements
		WHERE point_id = $1 AND type = 'transfer_in'`, receiver).Scan(&in); err != nil || in != wantIn {
		t.Errorf("the receipt = %s %v, want %s", in, err, wantIn)
	}
}
