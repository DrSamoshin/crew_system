package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What the rest of stock does once shipments exist (#812). See
// docs/operations/stock/inventory.md#goods-in-open-shipments and
// docs/operations/selling/order.md#cancelling-a-completed-order-to-stock.

func TestACountAddsWhatIsOnTheWay(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.stock.edit", "point.inventory.edit")
	counter := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.inventory.view")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-27")},
		dec("1000"), dec("0.001"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	// A van leaves with 300 g; 200 g more stand ready on the shelf and are counted with the rest.
	van, err := handShipment(ctx, pool, s, point, handDraft{ToPointID: uuid(t, soho),
		Lines: []ShipmentLineDraft{{ProductID: flour, Quantity: "300", Unit: "g"}}}, now.Add(-40*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SendShipment(ctx, pool, s, point, van.ID, now.Add(-30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := handShipment(ctx, pool, s, point, handDraft{ToPointID: uuid(t, soho),
		Lines: []ShipmentLineDraft{{ProductID: flour, Quantity: "200", Unit: "g"}}}, now.Add(-20*time.Minute)); err != nil {
		t.Fatal(err)
	}

	c, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	// Named before anything is entered, to whoever counts, without stock.view.
	read, err := ReadCount(ctx, pool, counter, point, c.ID, now)
	if err != nil || lineOf(read, flour).OnTheWay != "300.0000" || lineOf(read, flour).Expected != "" {
		t.Errorf("flour before counting = %+v %v", lineOf(read, flour), err)
	}
	// 700 g found: with the van that is the 1000 g of the balance, so nothing is short.
	line, err := SaveCountLine(ctx, pool, s, point, c.ID, flour, LineDraft{Counted: "700", Unit: "g"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if line.OnTheWay != "300.0000" || line.Expected != "700.0000" || line.Difference != "0.0000" {
		t.Errorf("flour counted = %+v", line)
	}
	applied, err := ApplyCount(ctx, pool, s, point, c.ID, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if l := lineOf(applied, flour); l.Expected != "700.0000" || l.Difference != "0.0000" || l.OnTheWay != "300.0000" {
		t.Errorf("flour applied = %+v", l)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'inventory'`); n != 0 {
		t.Errorf("inventory movements = %d, want none", n)
	}
	if v := onHandOf(t, pool, flour); v != "1000.0000" {
		t.Errorf("flour on hand = %s, want 1000", v)
	}
}

func TestACompletedOrderIsNotCancelledWhileWhatItMadeIsReserved(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	point, flour, croissant := uuid(t, mira), productID(t, pool, "flour"), productID(t, pool, "Croissant")
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
		dec("10000"), dec("0.001"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	o, err := OpenCompletedOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "10", Unit: "pcs"}},
		[]OrderLineDraft{{ProductID: croissant, Quantity: "10", Unit: "pcs"}}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	sh, err := handShipment(ctx, pool, s, point, handDraft{ToPointID: uuid(t, soho),
		Lines: []ShipmentLineDraft{{ProductID: croissant, Quantity: "4", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = CancelOrder(ctx, pool, s, point, o.ID, false, now)
	var named *OrderProductsError
	if !errors.Is(err, ErrOrderMadeGone) || !errors.As(err, &named) || len(named.Products) != 1 ||
		named.Products[0].Name != "Croissant" {
		t.Fatalf("cancelled while reserved: %v", err)
	}
	// The open shipment is cancelled first.
	if _, err := CancelShipment(ctx, pool, s, point, sh.ID, now); err != nil {
		t.Fatal(err)
	}
	if c, err := CancelOrder(ctx, pool, s, point, o.ID, false, now); err != nil || c.Status != OrderCancelled {
		t.Errorf("cancelled once the shipment is: %+v %v", c, err)
	}
}

// With the shipments feature a count names what is ready to go, which already left the balance, and not what
// is on the way (#940). See docs/operations/stock/inventory.md#goods-in-open-shipments.
func TestACountNamesWhatIsReadyToGo(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.stock.edit", "point.inventory.edit")
	counter := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.inventory.view")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(plain, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-27")},
		dec("1000"), dec("0.001"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	ship := func(grams string, at time.Time) pgtype.UUID {
		t.Helper()
		o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: uuid(t, soho),
			NeededOn: day("2026-12-28"), Lines: []ShipLineDraft{{ProductID: flour, Quantity: grams, Unit: "g"}}}, at)
		if err != nil {
			t.Fatal(err)
		}
		done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, at)
		if err != nil {
			t.Fatal(err)
		}
		return done.ShipmentID
	}
	// A van leaves with 300 g; 200 g more stand ready on the shelf. Both left the balance at completion.
	van := ship("300", now.Add(-40*time.Minute))
	if _, err := SendShipment(ctx, pool, s, point, van, now.Add(-30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	ship("200", now.Add(-20*time.Minute))

	c, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	// Named before anything is entered, to whoever counts; what is on the way is not.
	read, err := ReadCount(ctx, pool, counter, point, c.ID, now)
	if l := lineOf(read, flour); err != nil || l.Ready != "200.0000" || l.OnTheWay != "" || l.Expected != "" {
		t.Errorf("flour before counting = %+v %v", l, err)
	}
	// 500 g found besides the box: what should be there is the balance, 500 g, so nothing is short.
	line, err := SaveCountLine(ctx, pool, s, point, c.ID, flour, LineDraft{Counted: "500", Unit: "g"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if line.Ready != "200.0000" || line.OnTheWay != "" || line.Expected != "500.0000" || line.Difference != "0.0000" {
		t.Errorf("flour counted = %+v", line)
	}
	applied, err := ApplyCount(ctx, pool, s, point, c.ID, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if l := lineOf(applied, flour); l.Expected != "500.0000" || l.Difference != "0.0000" || l.Ready != "200.0000" {
		t.Errorf("flour applied = %+v", l)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'inventory'`); n != 0 {
		t.Errorf("inventory movements = %d, want none", n)
	}
}
