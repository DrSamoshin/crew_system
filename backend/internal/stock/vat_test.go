package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The VAT in what is in stock (#1320, the vat feature). See docs/operations/economics/point-economics.md#vat.

// paysVAT makes the organisation pay VAT from December 2026, 21% offered.
func paysVAT(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO org_vat (id, org_id, starts_on, pays, rate, created_at,
		updated_at) SELECT gen_random_uuid(), id, '2026-12-01', true, 21, now(), now() FROM organisations`); err != nil {
		t.Fatal(err)
	}
}

func at(rate string) economics.Entry { return economics.Entry{On: true, Rate: &rate} }

// vatBatches describes a product's batches at a point, oldest first: quantity, price and the VAT in it, and after "+" for
// goods from own points or "~" for the point's own made of them what they really cost and the VAT in that.
func vatBatches(t *testing.T, pool *pgxpool.Pool, point, product pgtype.UUID) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(string_agg(trim_scale(quantity)::text || '@' ||
		trim_scale(unit_price)::text || '(' || trim_scale(unit_vat)::text || ')' ||
		CASE WHEN made_price IS NULL THEN CASE WHEN is_internal THEN '+' ELSE '' END
			ELSE CASE WHEN is_internal THEN '+' ELSE '~' END || trim_scale(made_price)::text || '(' ||
				trim_scale(made_vat)::text || ')' END, ',' ORDER BY created_at, id), '')
		FROM stock_balances WHERE point_id = $1 AND product_id = $2`, point, product).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// vatMoved describes the movements of a query's id: the amount and the VAT in it, and what it really cost, "-" for none,
// with the VAT in that.
func vatMoved(t *testing.T, pool *pgxpool.Pool, where string, args ...any) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), `SELECT trim_scale(amount)::text || '(' || trim_scale(vat_amount)::text ||
		')|' || COALESCE(trim_scale(made_amount)::text, '-') || '(' || trim_scale(made_vat_amount)::text || ')'
		FROM stock_movements WHERE `+where, args...).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestASupplyKeepsItsVAT(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool)
	ctx := context.Background()
	q := db.New(pool)
	s := subject(t, pool, keeper)
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	minute := 0
	enter := func(total string, vat economics.Entry, on *time.Time) (Supply, error) {
		minute++
		return EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg", Total: total,
			Day: on, VAT: vat}, now.Add(time.Duration(minute)*time.Minute))
	}
	must := func(total string, vat economics.Entry, on *time.Time) Supply {
		t.Helper()
		got, err := enter(total, vat, on)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	check := func(when, want string) {
		t.Helper()
		if got := vatBatches(t, pool, point, flour); got != want {
			t.Errorf("%s: %s, want %s", when, got, want)
		}
	}
	// 12.10 with 2.10 of VAT in it; the same price from a seller who charged none is another batch.
	if got := must("12.10", at("21"), nil); got.VATRate != "21.00" ||
		vatMoved(t, pool, "id = $1", got.ID) != "12.1(2.1)|-(0)" {
		t.Errorf("a supply = %+v", got)
	}
	must("12.10", at("0"), nil)
	last := must("12.10", at("21.00"), nil)
	check("two rates at one price", "2000@0.0121(0.0021),1000@0.0121(0)")

	// The rate is asked for on a day when VAT is paid, and only then.
	november := day("2026-11-30")
	if _, err := enter("12.10", economics.Entry{On: true}, nil); !errors.Is(err, economics.ErrVATRateMissing) {
		t.Errorf("without a rate: %v", err)
	}
	if _, err := enter("12.10", at("21"), &november); !errors.Is(err, economics.ErrVATNotTaken) {
		t.Errorf("a rate before VAT is paid: %v", err)
	}
	if _, err := enter("12.10", at("101"), nil); !errors.Is(err, economics.ErrRate) {
		t.Errorf("a rate above 100: %v", err)
	}

	// What leaves takes the VAT of the batches walked.
	_, id, err := Take(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSale, Day: day("2026-12-27")},
		dec("2500"), now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got := vatMoved(t, pool, "id = $1", id); got != "-30.25(-4.2)|-(0)" {
		t.Errorf("what was sold = %s", got)
	}
	// A cancelled supply leaves its own batch with its VAT.
	if _, err := CancelSupply(ctx, pool, s, point, last.ID, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := vatMoved(t, pool, "cancels_id = $1", last.ID); got != "-12.1(-2.1)|-(0)" {
		t.Errorf("the cancellation = %s", got)
	}
	check("cancelled", "-1000@0.0121(0.0021),500@0.0121(0)")
	arrival, ok, err := lastBatch(ctx, q, point, flour)
	if err != nil || !ok || !arrival.vat.IsZero() {
		t.Errorf("the last arrival = %+v %v %v, want the supply without VAT", arrival, ok, err)
	}
}

// Goods entered for a day before VAT was paid have none, whenever they are used; and a price that does not divide evenly
// is one batch however often it is entered and cancelled.
func TestTheVATOfASupplyBeforeItWasPaidAndOfAnUnevenPrice(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool)
	ctx := context.Background()
	s := subject(t, pool, keeper)
	point, flour, milk := uuid(t, mira), productID(t, pool, "flour"), card(t, pool, "Milk", "g")
	november := day("2026-11-30")
	old, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: milk, Quantity: "1", Unit: "kg", Total: "12.10",
		Day: &november, VAT: economics.Entry{On: true}}, now)
	if err != nil || old.VATRate != "" {
		t.Fatalf("before VAT = %+v %v", old, err)
	}
	_, id, err := Take(ctx, db.New(pool), Move{PointID: point, ProductID: milk, Type: MoveSale, Day: day("2026-12-27")},
		dec("1000"), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got := vatMoved(t, pool, "id = $1", id); got != "-12.1(0)|-(0)" {
		t.Errorf("used in a month with VAT = %s", got)
	}

	draft := SupplyDraft{ProductID: flour, Quantity: "3", Unit: "kg", Total: "10.00", VAT: at("21")}
	for i := range 2 {
		when := now.Add(time.Duration(i) * time.Hour)
		got, err := EnterSupply(ctx, pool, s, point, draft, when)
		if err != nil {
			t.Fatal(err)
		}
		if b := vatBatches(t, pool, point, flour); b != "3000@0.003333(0.000578)" {
			t.Errorf("round %d: %s", i, b)
		}
		if m := vatMoved(t, pool, "id = $1", got.ID); m != "10(1.7355)|-(0)" {
			t.Errorf("round %d: the supply = %s", i, m)
		}
		if _, err := CancelSupply(ctx, pool, s, point, got.ID, when.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if b := vatBatches(t, pool, point, flour); b != "0@0.003333(0.000578)" {
			t.Errorf("round %d cancelled: %s", i, b)
		}
	}
}

// Flour made for 1.20 with 0.20 of VAT is received from an own point at 2.00: no VAT for the point, 0.20 for the
// organisation. With 0.10 of the point's sugar, 0.02 of it VAT, it becomes buns with 0.02 and 0.22 of VAT; a cancellation
// brings everything back; sold, found over and sent on, the buns keep both.
func TestWhatIsMadeCarriesTheVATOfWhatItWasMadeOf(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool)
	ctx := WithEconomics(WithSales(WithOrderReserve(context.Background())))
	q := db.New(pool)
	dough, bun, sugar := bakery(t, pool)
	flour := productID(t, pool, "flour")
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view", "point.sales.edit")
	point, receiver := uuid(t, mira), uuid(t, soho)
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveTransferIn, Day: day("2026-12-26"),
		FromPoint: true, Made: &Made{Price: dec("0.0012"), Amount: dec("1.2"), UnitVAT: dec("0.0002"),
			VATAmount: dec("0.2")}}, dec("1000"), dec("0.002"), nil, now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: sugar, Type: MoveSupply, Day: day("2026-12-26"),
		UnitVAT: dec("0.002"), VATAmount: dec("0.02")}, dec("10"), dec("0.01"), nil, now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	check := func(when string, product pgtype.UUID, want string) {
		t.Helper()
		if got := vatBatches(t, pool, point, product); got != want {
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
	check("dough made", dough, "0@0.002(0)~0.0012(0.0002)")
	check("buns made", bun, "10@0.21(0.002)~0.13(0.022)")
	if _, err := CancelOrder(ctx, pool, s, point, first, false, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	check("flour brought back", flour, "1000@0.002(0)+0.0012(0.0002)")
	check("sugar brought back", sugar, "10@0.01(0.002)")
	check("buns taken back", bun, "0@0.21(0.002)~0.13(0.022)")
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements c JOIN stock_movements m ON m.id = c.cancels_id
		WHERE c.vat_amount <> -m.vat_amount OR c.made_vat_amount <> -m.made_vat_amount`); n != 0 {
		t.Errorf("%d cancelling movements do not bring back the VAT of what they cancel", n)
	}

	bake(now.Add(2 * time.Minute))
	_, sold, err := Take(ctx, q, Move{PointID: point, ProductID: bun, Type: MoveSale, Day: day("2026-12-27")}, dec("2"),
		now.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got := vatMoved(t, pool, "id = $1", sold); got != "-0.42(-0.004)|-0.26(-0.044)" {
		t.Errorf("sold = %s", got)
	}
	// The way a count and a refund bring goods in.
	last, ok, err := lastBatch(ctx, q, point, bun)
	if err != nil || !ok {
		t.Fatalf("the last batch = %+v %v %v", last, ok, err)
	}
	back, err := Put(ctx, q, last.into(Move{PointID: point, ProductID: bun, Type: MoveRefund, Day: day("2026-12-27")},
		dec("2")), dec("2"), last.price, last.internal, now.Add(4*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got := vatMoved(t, pool, "id = $1", back); got != "0.42(0.004)|0.26(0.044)" {
		t.Errorf("brought back = %s", got)
	}
	check("buns after the return", bun, "10@0.21(0.002)~0.13(0.022)")

	when := now.Add(5 * time.Minute)
	o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: receiver, NeededOn: day("2026-12-28"),
		Lines: []ShipLineDraft{{ProductID: bun, Quantity: "10", Unit: "pcs"}}}, when)
	if err != nil {
		t.Fatal(err)
	}
	done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, when)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReceiveShipment(ctx, pool, s, receiver, done.ShipmentID,
		[]ShipmentLineDraft{{ProductID: bun, Quantity: "8", Unit: "pcs"}}, when); err != nil {
		t.Fatal(err)
	}
	if got := vatBatches(t, pool, receiver, bun); got != "8@0.5(0)+0.13(0.022)" {
		t.Errorf("buns at Soho = %s, want no VAT in the internal price", got)
	}
	if got := vatMoved(t, pool, "shipment_id = $1 AND type = 'transfer_in'", done.ShipmentID); got != "4(0)|1.04(0.176)" {
		t.Errorf("the receipt = %s", got)
	}
}

// A conversion carries the VAT over, and its cancellation brings it back.
func TestAConversionCarriesTheVAT(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool)
	coffeeCards(t, pool)
	ctx := context.Background()
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	s := subject(t, pool, keeper)
	if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: pack, Quantity: "1", Unit: "pcs", Total: "24.20",
		VAT: at("21")}, now); err != nil {
		t.Fatal(err)
	}
	c, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs",
		ToProductID: coffee, ToQuantity: "1000", ToUnit: "g"}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got := vatBatches(t, pool, point, coffee); got != "1000@0.0242(0.0042)" {
		t.Errorf("coffee = %s", got)
	}
	if _, err := CancelConversion(ctx, pool, s, point, c.ID, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := vatBatches(t, pool, point, pack); got != "1@24.2(4.2)" {
		t.Errorf("the pack after the cancellation = %s", got)
	}
	if got := vatBatches(t, pool, point, coffee); got != "0@0.0242(0.0042)" {
		t.Errorf("coffee after the cancellation = %s", got)
	}
}

func TestABatchsPriceIsCorrectedWithItsVAT(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool)
	ctx := WithVAT(WithEconomics(WithSales(context.Background())))
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view", "point.prices.edit")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	enter := func(total, rate string, minute int) {
		t.Helper()
		if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: flour, Quantity: "1", Unit: "kg", Total: total,
			VAT: at(rate)}, now.Add(time.Duration(minute)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// Goods from before VAT was paid, goods from an own point, and two supplies.
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-11-20")}, dec("1000"),
		dec("0.01"), nil, time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveTransferIn, Day: day("2026-12-20"),
		FromPoint: true}, dec("1000"), dec("0.02"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	enter("12.10", "21", 1)
	enter("24.20", "0", 2)
	read := func() []BatchRow {
		t.Helper()
		got, err := ProductAtPoint(ctx, pool, s, point, flour, now)
		if err != nil {
			t.Fatal(err)
		}
		return got.Batches
	}
	rows := read()
	rates := ""
	for _, b := range rows {
		rates += b.VATRate + ";"
	}
	if rates != ";;21.00;0.00;" {
		t.Fatalf("the rates of the batches = %s", rates)
	}
	change := func(b BatchRow, price string, vat economics.Entry) (BatchRow, error) {
		return ChangeBatchPrice(ctx, pool, s, point, b.ID, price, vat, now.Add(time.Hour))
	}
	for name, b := range map[string]BatchRow{"before VAT": rows[0], "from an own point": rows[1]} {
		if _, err := change(b, "30", at("21")); !errors.Is(err, economics.ErrVATNotTaken) {
			t.Errorf("%s with a rate: %v", name, err)
		}
	}
	if _, err := change(rows[2], "30", economics.Entry{On: true}); !errors.Is(err, economics.ErrVATRateMissing) {
		t.Errorf("without a rate: %v", err)
	}
	// At the price of the other batch with another VAT they stay two; with its VAT it absorbs this one.
	if got, err := change(rows[2], "24.20", at("21")); err != nil || got.VATRate != "21.00" || got.UnitPrice != "24.2000" {
		t.Errorf("a new price = %+v %v", got, err)
	}
	const others = "1000@0.01(0),1000@0.02(0)+,"
	if got := vatBatches(t, pool, point, flour); got != others+"1000@0.0242(0.0042),1000@0.0242(0)" {
		t.Errorf("one price, two rates: %s", got)
	}
	if got, err := change(rows[2], "24.20", at("0")); err != nil || got.ID != rows[3].ID {
		t.Errorf("the VAT alone = %+v %v", got, err)
	}
	if got := vatBatches(t, pool, point, flour); got != others+"2000@0.0242(0)" {
		t.Errorf("absorbed: %s", got)
	}
}

// Whoever enters supplies reads what the organisation offers; whoever only sees the stock does not.
func TestTheVATOfferedIsReadByWhoEntersSupplies(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool)
	ctx := context.Background()
	if all, err := economics.VATForEntry(ctx, pool, subject(t, pool, keeper)); err != nil || len(all) != 1 {
		t.Errorf("with stock.edit: %v %v", all, err)
	}
	if _, err := economics.VATForEntry(ctx, pool, subject(t, pool, buyer)); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with stock.view: %v", err)
	}
}

// Whoever sees the sums learns whether they are with VAT, by the month of the point (#1357).
func TestTheSumsOfStockSayWhetherVATIsPaid(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool)
	// Stopped from February 2027.
	if _, err := pool.Exec(context.Background(), `INSERT INTO org_vat (id, org_id, starts_on, pays, rate, created_at,
		updated_at) SELECT gen_random_uuid(), id, '2027-02-01', false, 0, now(), now() FROM organisations`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE points SET timezone = 'Europe/Vilnius' WHERE id = $1`,
		mira); err != nil {
		t.Fatal(err)
	}
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	check := func(ctx context.Context, s *access.Subject, when time.Time, want string) {
		t.Helper()
		say := func(pays *bool) string {
			if pays == nil {
				return "absent"
			}
			return map[bool]string{true: "paid", false: "not paid"}[*pays]
		}
		all, err := PointStock(ctx, pool, s, point, when)
		if err != nil || say(all.PaysVAT) != want {
			t.Errorf("the balances at %s: %s %v, want %s", when, say(all.PaysVAT), err, want)
		}
		one, err := ProductAtPoint(ctx, pool, s, point, flour, when)
		if err != nil || say(one.PaysVAT) != want {
			t.Errorf("the product at %s: %s %v, want %s", when, say(one.PaysVAT), err, want)
		}
	}
	on, p := WithVAT(context.Background()), pricer(t, pool)
	// The right to the sums is enough here and gives no right to the changes.
	if _, err := economics.VATForEntry(on, pool, p); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the changes with prices.view alone: %v", err)
	}
	// Vilnius is two hours ahead: its month begins at 22:00 UTC.
	check(on, p, time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC), "not paid")
	check(on, p, time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC), "paid")
	check(on, p, time.Date(2027, 1, 31, 21, 0, 0, 0, time.UTC), "paid")
	check(on, p, time.Date(2027, 1, 31, 23, 0, 0, 0, time.UTC), "not paid")
	check(on, subject(t, pool, buyer), now, "absent")
	check(context.Background(), p, now, "absent")
}

func TestTheRateOfABatch(t *testing.T) {
	for _, c := range []struct{ price, vat, want string }{
		{"0.0085", "0.001475", "21"},
		{"0.0085", "0.000737", "9.5"},
		{"0.0085", "0", "0"},
		{"0", "0", "21"},
		{"0.00001", "0.000002", "21"},
		{"0.21", "0.002", "0.96"}, // made of goods with and without VAT
	} {
		if got := batchRate(dec(c.price), dec(c.vat), dec("21")); got.String() != c.want {
			t.Errorf("%s with %s of VAT = %s, want %s", c.price, c.vat, got, c.want)
		}
	}
}

// The parts of what a movement of both own goods and goods from own points really cost keep the VAT in them.
func TestSplittingTheVATOfWhatAMovementReallyCost(t *testing.T) {
	known := func(s string) *decimal.Decimal {
		if s == "" {
			return nil
		}
		d := dec(s)
		return &d
	}
	made, vat := dec("1.5"), dec("0.25")
	there := []batch{{prices: prices{price: dec("2"), made: &made, madeVAT: vat}, fromPoint: true}}
	for _, c := range []struct {
		name                               string
		batches                            []batch
		ownVAT, own, point, madeVAT, wants string
	}{
		{"one cost", nil, "3", "", "", "0", "0 0"},
		{"own goods bought", nil, "3", "", "15", "5", "0 2"},
		{"the others at one price", nil, "1", "12", "", "4", "4 0"},
		{"both made, the others there", there, "1", "12", "15", "4", "1.5 2.5"},
		{"both made, none there", nil, "1", "12", "12", "4", "2 2"},
	} {
		own, point := splitMadeVAT(c.batches, worth{amount: dec("20"), vat: dec(c.ownVAT), made: known(c.own)},
			worth{amount: dec("20"), made: known(c.point)}, dec("10"), dec("10"), dec(c.madeVAT))
		if got := own.String() + " " + point.String(); got != c.wants {
			t.Errorf("%s = %s, want %s", c.name, got, c.wants)
		}
	}
}

// Goods the point made of goods from own points at a real cost equal to their price are told from bought ones by the VAT
// alone when a movement of both kinds is cancelled.
func TestGoodsMadeAtTheirPriceGetTheirVATBack(t *testing.T) {
	two, half := dec("2"), dec("1.5")
	bought := batch{prices: prices{price: two}}
	made := batch{prices: prices{price: two, made: &two, madeVAT: dec("0.33")}}
	internal := batch{prices: prices{price: dec("3"), made: &half, madeVAT: dec("0.25")}, fromPoint: true}
	fifteen := dec("15")
	own, point := worth{amount: dec("20")}, worth{amount: dec("30"), made: &fifteen}
	for _, c := range []struct {
		name    string
		batches []batch
		madeVAT string
		want    string
		ok      bool
	}{
		{"made", []batch{internal, bought, made}, "5.8", "3.3", true},
		{"bought", []batch{internal, bought, made}, "2.5", "0", false},
		{"no such goods there", []batch{internal, bought}, "5.8", "0", false},
		{"the others gone", []batch{made}, "5.8", "0", false},
	} {
		got, ok := madeAtItsPrice(c.batches, own, point, dec("10"), dec("10"), dec(c.madeVAT))
		if got.String() != c.want || ok != c.ok {
			t.Errorf("%s = %s %v, want %s %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

// A debt from before VAT paid by a supply takes the supply's VAT, and its rate can be corrected; goods dated before VAT have
// none, though they were entered after it began.
func TestTheRateOfABatchGoesByItsGoods(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool)
	ctx := WithVAT(context.Background())
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view", "point.prices.edit")
	point, flour, milk := uuid(t, mira), productID(t, pool, "flour"), card(t, pool, "Milk", "g")
	november := day("2026-11-20")
	if _, _, err := Take(ctx, db.New(pool), Move{PointID: point, ProductID: flour, Type: MoveSale, Day: november},
		dec("200"), time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	for product, d := range map[pgtype.UUID]SupplyDraft{
		flour: {VAT: at("9.5")},
		milk:  {VAT: economics.Entry{On: true}, Day: &november},
	} {
		d.ProductID, d.Quantity, d.Unit, d.Total = product, "1", "kg", "10.95"
		if _, err := EnterSupply(ctx, pool, s, point, d, now); err != nil {
			t.Fatal(err)
		}
	}
	read := func(product pgtype.UUID) ProductStock {
		t.Helper()
		got, err := ProductAtPoint(ctx, pool, s, point, product, now)
		if err != nil || len(got.Batches) != 1 {
			t.Fatalf("the product = %+v %v", got, err)
		}
		return got
	}
	if got := vatBatches(t, pool, point, flour); got != "800@0.01095(0.00095)" {
		t.Errorf("the debt paid = %s", got)
	}
	// Prices and sums stay with VAT.
	paid := read(flour)
	if paid.Batches[0].VATRate != "9.50" || paid.LastPrice != "10.95" || paid.Sum != "8.76" {
		t.Errorf("flour = %+v", paid)
	}
	all, err := PointStock(ctx, pool, s, point, now)
	if err != nil || all.Bought != "10.95" {
		t.Errorf("bought this month = %s %v, want the supply of December with its VAT", all.Bought, err)
	}
	if got, err := ChangeBatchPrice(ctx, pool, s, point, paid.Batches[0].ID, "12.10", at("21"), now); err != nil ||
		got.VATRate != "21.00" {
		t.Errorf("its rate corrected = %+v %v", got, err)
	}
	old := read(milk).Batches[0]
	if old.VATRate != "" {
		t.Errorf("goods of November answer a rate of %s", old.VATRate)
	}
	if _, err := ChangeBatchPrice(ctx, pool, s, point, old.ID, "12", at("21"), now); !errors.Is(err, economics.ErrVATNotTaken) {
		t.Errorf("goods of November with a rate: %v", err)
	}
}

// A count's surplus and a refund bring goods in with the VAT of the last price.
func TestACountAndARefundBringTheVATIn(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool)
	toStock(t, pool)
	ctx := WithOrderReserve(context.Background())
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view",
		"point.prices.view", "point.inventory.edit")
	point := uuid(t, mira)
	flour, box := productID(t, pool, "flour"), card(t, pool, "Box", "pcs")
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	for product, unit := range map[pgtype.UUID]string{flour: "kg", box: "pcs"} {
		if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: product, Quantity: "1", Unit: unit,
			Total: "12.10", VAT: at("21")}, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	c, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, flour, LineDraft{Counted: "1200", Unit: "g"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyCount(ctx, pool, s, point, c.ID, now); err != nil {
		t.Fatal(err)
	}
	if got := vatMoved(t, pool, "inventory_id = $1", c.ID); got != "2.42(0.42)|-(0)" {
		t.Errorf("found over = %s", got)
	}

	one := []ShipLineDraft{{ProductID: box, Quantity: "1", Unit: "pcs"}}
	o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: uuid(t, soho),
		NeededOn: day("2026-12-28"), Lines: one}, now)
	if err != nil {
		t.Fatal(err)
	}
	done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CancelShipment(ctx, pool, s, point, done.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := RefundOrder(ctx, pool, s, point, o.ID, RefundDraft{Lines: []RefundLineDraft{{ProductID: box,
		Quantity: "1", Unit: "pcs", BackInStock: true}}}, now); err != nil {
		t.Fatal(err)
	}
	if got := vatMoved(t, pool, "order_id = $1 AND type = 'refund'", o.ID); got != "12.1(2.1)|-(0)" {
		t.Errorf("refunded = %s", got)
	}
	if got := vatBatches(t, pool, point, box); got != "1@12.1(2.1)" {
		t.Errorf("the box = %s", got)
	}
}

// What took both the point's own goods and goods from an own point brings each back with its own VAT.
func TestACancellationBringsBackTheVATOfBothKindsOfGoods(t *testing.T) {
	pool := fixture(t)
	paysVAT(t, pool)
	coffeeCards(t, pool)
	ctx := WithEconomics(WithSales(context.Background()))
	q := db.New(pool)
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	s := subject(t, pool, keeper)
	for i, m := range []Move{
		{Type: MoveSupply, UnitVAT: dec("4"), VATAmount: dec("4")},
		{Type: MoveTransferIn, FromPoint: true, Made: &Made{Price: dec("20"), Amount: dec("20"), UnitVAT: dec("3.5"),
			VATAmount: dec("3.5")}},
	} {
		m.PointID, m.ProductID, m.Day = point, pack, day("2026-12-26")
		if _, err := Put(ctx, q, m, dec("1"), dec("28"), nil, now.Add(time.Duration(i-3)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: pack, FromQuantity: "2", FromUnit: "pcs",
		ToProductID: coffee, ToQuantity: "1000", ToUnit: "g"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := vatBatches(t, pool, point, coffee); got != "1000@0.056(0.004)~0.048(0.0075)" {
		t.Errorf("coffee = %s", got)
	}
	if _, err := CancelConversion(ctx, pool, s, point, c.ID, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := vatBatches(t, pool, point, pack); got != "1@28(0)+20(3.5),1@28(4)" {
		t.Errorf("the packs = %s", got)
	}
}
