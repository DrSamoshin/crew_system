package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A product without a recipe that is missing (#954). See docs/operations/selling/order.md#an-open-order and
// docs/operations/transfers/requests.md#statuses.

func TestAProductWithoutARecipeIsMissing(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	q := db.New(pool)
	toStock(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.stock.view")
	point, soho := uuid(t, mira), uuid(t, soho)
	flour := productID(t, pool, "flour")
	if _, err := pool.Exec(plain, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	supply := func(qty string) {
		t.Helper()
		if _, err := Put(plain, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-26")},
			dec(qty), dec("0.002"), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	supply("1000")
	needed := day("2026-12-29")

	// Asked above what is available, it is not refused: all that is available is from stock, the rest missing,
	// and only what is from stock is reserved.
	o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: flour, Quantity: "2", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if l := o.Lines[0]; l.FromStock != "1000.0000" || l.Missing != "1000.0000" || l.ToMake != "0.0000" {
		t.Errorf("the line = %+v", l)
	}
	if page, err := ProductAtPoint(ctx, pool, s, point, flour, now); err != nil || page.Reserved != "1000.0000" ||
		page.Available != "0.0000" {
		t.Errorf("flour at Mira = %+v %v", page, err)
	}
	// From stock is still never above what is available.
	if _, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: flour, Quantity: "2", Unit: "kg", FromStock: "0.5"}}}, now); !errors.Is(err,
		ErrOrderFromStock) {
		t.Errorf("more from stock than available: %v", err)
	}

	// Completing is refused while anything is missing, the line named.
	_, err = CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now)
	var named *MissingError
	if !errors.As(err, &named) || len(named.Products) != 1 || named.Products[0].Name != "flour" ||
		named.Products[0].Missing != "1000.0000" {
		t.Errorf("completed while missing: %+v %v", named, err)
	}
	// Changing it is not refused either: asked for more, the rest is missing.
	ship := func(quantity, fromStock string) OrderChangeDraft {
		return OrderChangeDraft{Type: OrderTypeShipment, Ship: ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
			Lines: []ShipLineDraft{{ProductID: flour, Quantity: quantity, Unit: "kg", FromStock: fromStock}}}}
	}
	changed, err := ChangeOrder(ctx, pool, s, point, o.ID, ship("3", ""), now)
	if err != nil || changed.Lines[0].FromStock != "1000.0000" || changed.Lines[0].Missing != "2000.0000" {
		t.Fatalf("changed to more = %+v %v", changed, err)
	}
	// Lowered to what is from stock, it goes through.
	changed, err = ChangeOrder(ctx, pool, s, point, o.ID, ship("1", ""), now)
	if err != nil || changed.Lines[0].Missing != "0.0000" {
		t.Fatalf("changed to what there is = %+v %v", changed, err)
	}
	if done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now); err != nil ||
		done.Status != OrderCompleted {
		t.Errorf("completed when lowered = %+v %v", done, err)
	}
	// Or bought and taken from stock.
	supply("500")
	o, err = OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: soho, NeededOn: needed,
		Lines: []ShipLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}}, now)
	if err != nil || o.Lines[0].Missing != "500.0000" {
		t.Fatalf("a second order = %+v %v", o, err)
	}
	supply("500")
	changed, err = ChangeOrder(ctx, pool, s, point, o.ID, ship("1", "1"), now)
	if err != nil || changed.Lines[0].Missing != "0.0000" || changed.Lines[0].FromStock != "1000.0000" {
		t.Fatalf("taken from stock = %+v %v", changed, err)
	}
	if done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now); err != nil ||
		done.Status != OrderCompleted {
		t.Errorf("completed once bought = %+v %v", done, err)
	}

	// Accepting a request is not refused either: its order says what is missing.
	r, err := CreateRequest(ctx, pool, s, soho, point, RequestDraft{NeededOn: needed,
		Lines: []RequestLineDraft{{ProductID: flour, Quantity: "5", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := AcceptRequest(ctx, pool, s, point, r.ID, "", now)
	if err != nil || !accepted.OrderID.Valid {
		t.Fatalf("accepted = %+v %v", accepted, err)
	}
	order, err := ReadOrder(ctx, pool, s, point, accepted.OrderID, nil, true, now)
	if err != nil || order.Lines[0].FromStock != "0.0000" || order.Lines[0].Missing != "5000.0000" {
		t.Errorf("the request's order = %+v %v", order, err)
	}

	// An order to stock still takes only products with a recipe.
	if _, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}, nil,
		now); !errors.Is(err, ErrOrderProduct) {
		t.Errorf("flour made to stock: %v", err)
	}
}
