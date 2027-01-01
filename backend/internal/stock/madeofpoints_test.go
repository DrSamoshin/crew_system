package stock

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What a point makes or converts of goods from own points is its own and keeps what it really cost (#1336). See
// docs/operations/economics/point-economics.md#two-blocks-with-the-same-lines.

// Flour made for 1.20 and received at 2.00 becomes dough and then buns with 0.10 of the point's sugar: 2.10 at the
// point, 1.30 really. A cancellation puts everything back at both; sold, found over and sent on, the buns keep both.
func TestWhatIsMadeKeepsWhatItReallyCost(t *testing.T) {
	for _, on := range []bool{true, false} {
		name := "month_economics on"
		if !on {
			name = "month_economics off"
		}
		t.Run(name, func(t *testing.T) { madeKeepsItsCost(t, on) })
	}
}

func madeKeepsItsCost(t *testing.T, on bool) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithOrderReserve(plain))
	if on {
		ctx = WithEconomics(ctx)
	}
	pick := func(with, without string) string {
		if on {
			return with
		}
		return without
	}
	q := db.New(pool)
	dough, bun, sugar := bakery(t, pool)
	flour := productID(t, pool, "flour")
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view", "point.sales.edit")
	point, receiver := uuid(t, mira), uuid(t, soho)
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveTransferIn, Day: day("2026-12-26"),
		FromPoint: true, Made: &Made{Price: dec("0.0012"), Amount: dec("1.2")}}, dec("1000"), dec("0.002"), nil,
		now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: sugar, Type: MoveSupply, Day: day("2026-12-26")},
		dec("10"), dec("0.01"), nil, now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	check := func(when string, product pgtype.UUID, want string) {
		t.Helper()
		if got := madeBatches(t, pool, point, product); got != want {
			t.Errorf("%s: %s, want %s", when, got, want)
		}
	}
	bake := func(at time.Time) pgtype.UUID {
		t.Helper()
		lines := []OrderLineDraft{{ProductID: dough, Quantity: "1", Unit: "kg"},
			{ProductID: bun, Quantity: "10", Unit: "pcs"}}
		o, err := OpenOrder(ctx, pool, s, point, lines, nil, at)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompleteOrder(ctx, pool, s, point, o.ID, lines, "", false, at); err != nil {
			t.Fatal(err)
		}
		return o.ID
	}
	first := bake(now)
	check("dough made", dough, pick("0.0000@0.002000~0.001200", "0.0000@0.002000"))
	check("buns made", bun, pick("10.0000@0.210000~0.130000", "10.0000@0.210000"))

	if _, err := CancelOrder(ctx, pool, s, point, first, false, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	check("flour after the cancellation", flour, pick("1000.0000@0.002000+0.001200", "1000.0000@0.002000+-"))
	check("dough after the cancellation", dough, pick("0.0000@0.002000~0.001200", "0.0000@0.002000"))
	check("buns after the cancellation", bun, pick("0.0000@0.210000~0.130000", "0.0000@0.210000"))
	// What the cancellation wrote takes back what the order wrote, at both costs.
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements c JOIN stock_movements m ON m.id = c.cancels_id
		WHERE c.amount <> -m.amount OR c.made_amount IS DISTINCT FROM -m.made_amount`); n != 0 {
		t.Errorf("%d cancelling movements do not take back what they cancel", n)
	}

	bake(now.Add(2 * time.Minute))
	_, sold, err := Take(ctx, q, Move{PointID: point, ProductID: bun, Type: MoveSale, Day: day("2026-12-27")}, dec("2"),
		now.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pricesOf(t, pool, sold), pick("-0.4200|0.0000|-0.2600", "-0.4200|0.0000|-"); got != want {
		t.Errorf("sold = %s, want %s", got, want)
	}
	// A surplus comes into the batch of the last price at both, the way a count and a refund bring goods in.
	last, ok, err := lastBatch(ctx, q, point, bun)
	if err != nil || !ok {
		t.Fatalf("the last batch = %+v %v %v", last, ok, err)
	}
	over, err := Put(ctx, q, last.into(Move{PointID: point, ProductID: bun, Type: MoveInventory,
		Day: day("2026-12-27")}, dec("2")), dec("2"), last.price, last.internal, now.Add(4*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pricesOf(t, pool, over), pick("0.4200|0.0000|0.2600", "0.4200|0.0000|-"); got != want {
		t.Errorf("found over = %s, want %s", got, want)
	}
	check("buns after the return", bun, pick("10.0000@0.210000~0.130000", "10.0000@0.210000"))

	// Ten go to Soho at the internal 0.50 and eight are accepted.
	at := now.Add(5 * time.Minute)
	o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: receiver, NeededOn: day("2026-12-28"),
		Lines: []ShipLineDraft{{ProductID: bun, Quantity: "10", Unit: "pcs"}}}, at)
	if err != nil {
		t.Fatal(err)
	}
	done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReceiveShipment(ctx, pool, s, receiver, done.ShipmentID,
		[]ShipmentLineDraft{{ProductID: bun, Quantity: "8", Unit: "pcs"}}, at); err != nil {
		t.Fatal(err)
	}
	if got, want := madeBatches(t, pool, receiver, bun),
		pick("8.0000@0.500000+0.130000", "8.0000@0.500000+-"); got != want {
		t.Errorf("buns at Soho = %s, want %s", got, want)
	}
}

// Two conversions at one cost at the point and at different real costs are two batches; cancelling the later leaves
// the last price with the earlier.
func TestConvertedAtDifferentRealCostsAreTwoBatches(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := WithEconomics(WithSales(context.Background()))
	q := db.New(pool)
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	s := subject(t, pool, keeper)
	for i, made := range []string{"20", "24"} {
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: pack, Type: MoveTransferIn, Day: day("2026-12-26"),
			FromPoint: true, Made: &Made{Price: dec(made), Amount: dec(made)}}, dec("1"), dec("28"), nil,
			now.Add(time.Duration(i-3)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	// Coffee was taken before it ever came in: the first conversion pays the debt.
	if _, _, err := Take(ctx, q, Move{PointID: point, ProductID: coffee, Type: MoveInventory, Day: day("2026-12-26")},
		dec("100"), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	var later Conversion
	for i := range 2 {
		var err error
		if later, err = Convert(ctx, pool, s, point, ConversionDraft{FromProductID: pack, FromQuantity: "1",
			FromUnit: "pcs", ToProductID: coffee, ToQuantity: "1000", ToUnit: "g"},
			now.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := madeBatches(t, pool, point, coffee),
		"900.0000@0.028000~0.020000,1000.0000@0.028000~0.024000"; got != want {
		t.Fatalf("coffee = %s, want %s", got, want)
	}
	if _, err := CancelConversion(ctx, pool, s, point, later.ID, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, want := madeBatches(t, pool, point, coffee),
		"900.0000@0.028000~0.020000,0.0000@0.028000~0.024000"; got != want {
		t.Errorf("coffee after the cancellation = %s, want %s", got, want)
	}
	last, ok, err := lastBatch(ctx, q, point, coffee)
	if err != nil || !ok || last.fromPoint || last.made == nil || !last.made.Equal(dec("0.02")) {
		t.Errorf("the last batch = %+v %v %v, want the point's own made for 0.02", last, ok, err)
	}
	// Converted again, each batch leaves the stock at its own cost.
	if _, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs",
		ToProductID: coffee, ToQuantity: "1000", ToUnit: "g"}, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ quantity, want string }{
		{"900", "-25.2000|0.0000|-18.0000"},
		{"1000", "-28.0000|0.0000|-24.0000"},
	} {
		_, sold, err := Take(ctx, q, Move{PointID: point, ProductID: coffee, Type: MoveSale, Day: day("2026-12-27")},
			dec(c.quantity), now.Add(3*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if got := pricesOf(t, pool, sold); got != c.want {
			t.Errorf("%s sold = %s, want %s", c.quantity, got, c.want)
		}
	}
}

// What is made has a real cost of its own only when it is known and differs from its cost at the point.
func TestWhatIsMadeHasOneCostWithoutKnownGoods(t *testing.T) {
	made, same := dec("0.0012"), dec("0.002")
	for _, c := range []struct {
		name   string
		taken  Taken
		amount string
		want   string
	}{
		{"bought", Taken{Quantity: dec("1000"), UnitPrice: dec("0.002")}, "2", "-"},
		{"received before", Taken{Quantity: dec("1000"), UnitPrice: dec("0.002"), FromPoint: true}, "2", "-"},
		{"sent at its cost", Taken{Quantity: dec("1000"), UnitPrice: dec("0.002"), FromPoint: true, MadePrice: &same}, "2", "-"},
		{"both prices", Taken{Quantity: dec("1000"), UnitPrice: dec("0.002"), FromPoint: true, MadePrice: &made}, "2", "0.12 1.2"},
		{"made of them", Taken{Quantity: dec("1000"), UnitPrice: dec("0.002"), MadePrice: &made}, "2", "0.12 1.2"},
	} {
		got := "-"
		if m := madeInto([]Taken{c.taken}, dec("10"), dec(c.amount)); m != nil {
			got = m.Price.String() + " " + m.Amount.String()
		}
		if got != c.want {
			t.Errorf("%s = %s, want %s", c.name, got, c.want)
		}
	}
}

// A movement of both own goods and goods from own points, 10 of each at 2.00, is put back by the batches still there.
func TestSplittingWhatAMovementReallyCost(t *testing.T) {
	known := func(s string) *decimal.Decimal {
		if s == "" {
			return nil
		}
		d := dec(s)
		return &d
	}
	at := func(fromPoint bool, made string) batch {
		return batch{prices: prices{price: dec("2"), made: known(made)}, fromPoint: fromPoint}
	}
	text := func(d *decimal.Decimal) string {
		if d == nil {
			return "-"
		}
		return d.String()
	}
	for _, c := range []struct {
		name             string
		batches          []batch
		made, own, point string
	}{
		{"never made here, another batch there", []batch{at(true, "1.5")}, "32", "-", "12"},
		{"nothing known", nil, "", "-", "-"},
		{"no batch left", nil, "35", "-", "15"},
		{"less than the own goods' price", nil, "18", "9", "9"},
		{"own goods bought", []batch{at(true, ""), at(true, "1.5")}, "35", "-", "15"},
		{"own goods made, the others there", []batch{at(true, "1.5")}, "27", "12", "15"},
		{"own goods made and there", []batch{at(false, "1.2")}, "27", "12", "15"},
		{"own goods made, the others at one price", []batch{at(true, "")}, "32", "12", "-"},
	} {
		own, point := splitMade(c.batches, dec("10"), dec("20"), dec("10"), dec("20"), known(c.made),
			c.name != "never made here, another batch there")
		if text(own) != c.own || text(point) != c.point {
			t.Errorf("%s = %s and %s, want %s and %s", c.name, text(own), text(point), c.own, c.point)
		}
	}
}
