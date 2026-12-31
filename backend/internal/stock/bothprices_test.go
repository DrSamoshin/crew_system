package stock

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Goods from own points keep both prices with the month_economics feature (#1313): the one they were received at
// and what they really cost the point that made them. See
// docs/operations/economics/point-economics.md#two-blocks-with-the-same-lines.

// pricesOf answers a movement's amount, internal_amount and made_amount, "-" for none.
func pricesOf(t *testing.T, pool *pgxpool.Pool, id pgtype.UUID) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), `SELECT amount::text || '|' || internal_amount::text || '|' ||
		COALESCE(made_amount::text, '-') FROM stock_movements WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// madeBatches describes a product's batches at a point, oldest first: quantity, price and what they really cost.
func madeBatches(t *testing.T, pool *pgxpool.Pool, point, product pgtype.UUID) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(string_agg(quantity::text || '@' || unit_price::text ||
		CASE WHEN is_internal THEN '+' || COALESCE(made_price::text, '-') ELSE '' END, ',' ORDER BY created_at, id), '')
		FROM stock_balances WHERE point_id = $1 AND product_id = $2`, point, product).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Flour made at Mira for 0.002 with an internal price of 0.005 goes to Soho and a part of it on, back to Mira: both
// prices go with it, and leave the stock with it.
func TestBothPricesGoWithTheGoods(t *testing.T) {
	for _, on := range []bool{true, false} {
		name := "month_economics on"
		if !on {
			name = "month_economics off"
		}
		t.Run(name, func(t *testing.T) { bothPricesGo(t, on) })
	}
}

func bothPricesGo(t *testing.T, on bool) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithOrderReserve(plain))
	if on {
		ctx = WithEconomics(ctx)
	}
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view")
	sender, receiver := uuid(t, mira), uuid(t, soho)
	flour := productID(t, pool, "flour")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id IN ($1, $2)`, sender,
		receiver); err != nil {
		t.Fatal(err)
	}
	internal := dec("0.005")
	if _, err := Put(ctx, q, Move{PointID: sender, ProductID: flour, Type: MoveMade, Day: day("2026-12-26")},
		dec("300"), dec("0.002"), &internal, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	// send ships a quantity and has some of it accepted; it answers the receipt.
	send := func(from, to pgtype.UUID, quantity, accepted string, at time.Time) string {
		t.Helper()
		o, err := OpenShipmentOrder(ctx, pool, s, from, ShipOrderDraft{CustomerPointID: to, NeededOn: day("2026-12-28"),
			Lines: []ShipLineDraft{{ProductID: flour, Quantity: quantity, Unit: "g"}}}, at)
		if err != nil {
			t.Fatal(err)
		}
		done, err := CompleteOrder(ctx, pool, s, from, o.ID, nil, "", true, at)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ReceiveShipment(ctx, pool, s, to, done.ShipmentID,
			[]ShipmentLineDraft{{ProductID: flour, Quantity: accepted, Unit: "g"}}, at); err != nil {
			t.Fatal(err)
		}
		var id pgtype.UUID
		if err := pool.QueryRow(plain, `SELECT id FROM stock_movements WHERE shipment_id = $1 AND type = 'transfer_in'`,
			done.ShipmentID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return pricesOf(t, pool, id)
	}
	pick := func(with, without string) string {
		if on {
			return with
		}
		return without
	}
	// 300 leave Mira at 1.50, made for 0.60; 200 of them are accepted.
	if got, want := send(sender, receiver, "300", "200", now), pick("1.0000|1.0000|0.4000", "1.0000|1.0000|-"); got != want {
		t.Errorf("the receipt at Soho = %s, want %s", got, want)
	}
	if got, want := madeBatches(t, pool, receiver, flour),
		pick("200.0000@0.005000+0.002000", "200.0000@0.005000+-"); got != want {
		t.Errorf("flour at Soho = %s, want %s", got, want)
	}
	// Soho sends 100 of them back: at the 0.50 they cost Soho, still made for 0.20.
	if got, want := send(receiver, sender, "100", "100", now.Add(time.Minute)),
		pick("0.5000|0.5000|0.2000", "0.5000|0.5000|-"); got != want {
		t.Errorf("the receipt at Mira = %s, want %s", got, want)
	}
	// Sold, they leave at both prices.
	_, sold, err := Take(ctx, q, Move{PointID: receiver, ProductID: flour, Type: MoveSale, Day: day("2026-12-27")},
		dec("50"), now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pricesOf(t, pool, sold), pick("-0.2500|-0.2500|-0.1000", "-0.2500|-0.2500|-"); got != want {
		t.Errorf("what was sold = %s, want %s", got, want)
	}
	// What a refund or a count brings back comes into the batch of the last price at both of them; without the
	// feature it is the point's own, as before.
	last, ok, err := lastBatch(ctx, q, receiver, flour)
	if err != nil || !ok {
		t.Fatalf("the last batch = %+v %v %v", last, ok, err)
	}
	back, err := Put(ctx, q, last.into(Move{PointID: receiver, ProductID: flour, Type: MoveRefund, Day: day("2026-12-27")},
		dec("10")), dec("10"), last.price, last.internal, now.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pricesOf(t, pool, back), pick("0.0500|0.0500|0.0200", "0.0500|0.0000|-"); got != want {
		t.Errorf("what came back = %s, want %s", got, want)
	}
	if got, want := madeBatches(t, pool, receiver, flour),
		pick("60.0000@0.005000+0.002000", "50.0000@0.005000+-,10.0000@0.005000"); got != want {
		t.Errorf("flour at Soho after the return = %s, want %s", got, want)
	}
}

// A cancelled conversion puts goods from an own point back at both prices.
func TestACancellationPutsBothPricesBack(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := WithEconomics(WithSales(context.Background()))
	q := db.New(pool)
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	s := subject(t, pool, keeper)
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: pack, Type: MoveTransferIn, Day: day("2026-12-26"),
		FromPoint: true, Made: &Made{Price: dec("20"), Amount: dec("20")}}, dec("1"), dec("28"), nil,
		now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	c, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs",
		ToProductID: coffee, ToQuantity: "1000", ToUnit: "g"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := pricesOf(t, pool, c.ID); got != "-28.0000|-28.0000|-20.0000" {
		t.Errorf("what was converted = %s", got)
	}
	// What it became is the point's own, at what it cost the point.
	if got := madeBatches(t, pool, point, coffee); got != "1000.0000@0.028000" {
		t.Errorf("coffee = %s", got)
	}
	if _, err := CancelConversion(ctx, pool, s, point, c.ID, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := madeBatches(t, pool, point, pack); got != "1.0000@28.000000+20.000000" {
		t.Errorf("the pack after the cancellation = %s", got)
	}
	var back pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM stock_movements WHERE cancels_id = $1`, c.ID).Scan(&back); err != nil {
		t.Fatal(err)
	}
	if got := pricesOf(t, pool, back); got != "28.0000|28.0000|20.0000" {
		t.Errorf("what came back = %s", got)
	}
}

// Goods received before the feature have one price: what takes them with others knows only that one.
func TestGoodsReceivedBeforeHaveOnePrice(t *testing.T) {
	own, before, known := dec("0.002"), dec("0.005"), dec("0.003")
	for _, c := range []struct {
		name  string
		taken []Taken
		want  string
	}{
		{"own goods", []Taken{{Quantity: dec("10"), UnitPrice: own}}, "-"},
		{"received before", []Taken{{Quantity: dec("10"), UnitPrice: before, FromPoint: true}}, "-"},
		{"both prices", []Taken{{Quantity: dec("10"), UnitPrice: before, FromPoint: true, MadePrice: &known}}, "0.03"},
		{"with own goods", []Taken{{Quantity: dec("10"), UnitPrice: own},
			{Quantity: dec("10"), UnitPrice: before, FromPoint: true, MadePrice: &known}}, "0.05"},
		{"with goods received before", []Taken{{Quantity: dec("10"), UnitPrice: before, FromPoint: true},
			{Quantity: dec("10"), UnitPrice: before, FromPoint: true, MadePrice: &known}}, "-"},
	} {
		got := "-"
		if d := madeOfTaken(c.taken); d != nil {
			got = d.String()
		}
		if got != c.want {
			t.Errorf("%s = %s, want %s", c.name, got, c.want)
		}
	}
}
