package stock

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Completing an order to ship (#926, the shipments feature): one act on the point's day, its completed_on.
// The lines are worked through in their order: what is to make is made by recipe (used, made), then all its
// goods leave stock by batches at cost — transfer_out for a point, sale for a guest, with the order. A guest's
// order records how it was paid and its total, the sum of rounded lines with the delivery price; for another
// point nobody pays, and each line's total is the internal price of the batches it took, their cost where
// there is none, the order's total their sum. It creates the order's shipment, ready, with exactly its lines.
// It is refused while a product without a recipe is missing (#954) or what a line takes from stock is not
// on hand; an ingredient short only warns. See
// docs/operations/selling/order.md#completing-an-order and #between-points-nobody-pays.

// ErrOrderMissing is the reason of a MissingError.
var ErrOrderMissing = errors.New("stock: a product without a recipe is missing; the order is not completed")

// MissingError refuses completing an order to ship while a line of a product without a recipe is not all
// from stock (#954): the rest is missing and has to be bought; each line named with what is missing.
type MissingError struct {
	Products []MissingProduct
}

// MissingProduct is a line a MissingError names.
type MissingProduct struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Missing string `json:"missing"`
}

func (e *MissingError) Error() string {
	names := make([]string, 0, len(e.Products))
	for _, p := range e.Products {
		names = append(names, p.Name)
	}
	return fmt.Sprintf("%s: %s", ErrOrderMissing, strings.Join(names, "; "))
}

func (e *MissingError) Unwrap() error { return ErrOrderMissing }

// Params are the error's parameters for the answer with a code: the lines in the way.
func (e *MissingError) Params() map[string]any { return map[string]any{"products": e.Products} }

// ErrOrderNotOnHand is the reason of a NotOnHandError.
var ErrOrderNotOnHand = errors.New("stock: what a line takes from stock is not all on hand; the order is not completed")

// NotOnHandError refuses completing an order to ship while lines take from stock more than is on hand, each
// line's product named with what it takes and what is there.
type NotOnHandError struct {
	Products []NotOnHandProduct
}

// NotOnHandProduct is a line a NotOnHandError names.
type NotOnHandProduct struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	FromStock string `json:"from_stock"`
	OnHand    string `json:"on_hand"`
}

func (e *NotOnHandError) Error() string {
	names := make([]string, 0, len(e.Products))
	for _, p := range e.Products {
		names = append(names, p.Name)
	}
	return fmt.Sprintf("%s: %s", ErrOrderNotOnHand, strings.Join(names, "; "))
}

func (e *NotOnHandError) Unwrap() error { return ErrOrderNotOnHand }

// Params are the error's parameters for the answer with a code: the lines in the way.
func (e *NotOnHandError) Params() map[string]any { return map[string]any{"products": e.Products} }

// completeShipmentOrder completes an open order to ship of the point with a guest's payment method; it
// answers the ingredients that went short.
func completeShipmentOrder(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change,
	pointID, orderID pgtype.UUID, payment string, day, now time.Time) ([]catalogue.Named, error) {
	o, err := q.LockOrderOfTypes(ctx, db.LockOrderOfTypesParams{ID: orderID, PointID: pointID,
		Types: []string{OrderTypeShipment}})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, access.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("stock: find the order: %w", err)
	}
	if o.Status != OrderOpen {
		return nil, ErrOrderNotOpen
	}
	toGuest := o.Customer == CustomerGuest
	// With sales a guest's order is completed in Sales, not in Stock (#1124, #1125).
	if toGuest && salesOn(ctx) {
		return nil, ErrOrderGuestInSales
	}
	if toGuest != (payment != "") || toGuest && !paymentMethods[payment] {
		return nil, ErrRequestPaymentMethod
	}
	lines, err := q.OrderLines(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the lines: %w", err)
	}
	fromStock := make([]decimal.Decimal, len(lines))
	products := make([]pgtype.UUID, 0, len(lines))
	for i, l := range lines {
		products = append(products, l.ProductID)
		if l.FromStock != "" {
			if fromStock[i], err = parseDec(l.FromStock); err != nil {
				return nil, err
			}
		}
	}
	on := pgtype.Date{Time: day, Valid: true}
	making, err := catalogue.MakingAt(ctx, q, products, pointID, on)
	if err != nil {
		return nil, err
	}
	// A product without a recipe is never made: while a line of one is not all from stock, the rest is
	// missing and the order is not completed (#954).
	absent := &MissingError{}
	for i, l := range lines {
		if _, ok := making.Recipe(l.ProductID); ok {
			continue
		}
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return nil, err
		}
		if rest := quantity.Sub(fromStock[i]); rest.IsPositive() {
			absent.Products = append(absent.Products, MissingProduct{ID: namedProduct(l.ProductID, "").ID,
				Name: l.Name, Missing: rest.StringFixed(4)})
		}
	}
	if len(absent.Products) > 0 {
		return nil, absent
	}
	// With the consumables feature a delivery takes what goes with its products under Delivery (#1107); an
	// order for another point takes the To stock consumables of what it makes, and none for what it takes
	// from the shelf (#1144).
	var consumables []orderConsumable
	ordered := make([]orderLine, 0, len(lines))
	for i, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return nil, err
		}
		if !toGuest {
			quantity = quantity.Sub(fromStock[i])
			if !quantity.IsPositive() {
				continue
			}
		}
		ordered = append(ordered, orderLine{product: l.ProductID, baseUnit: l.BaseUnit, quantity: quantity})
	}
	orderType := catalogue.OrderToStock
	if toGuest {
		orderType = catalogue.OrderDelivery
	}
	if consumables, err = consumablesOf(ctx, q, orderType, ordered); err != nil {
		return nil, err
	}
	// Every batch the order moves — its products, their ingredients and its consumables — locked up front,
	// in the order of the ids, so two completions never wait on each other.
	seen := map[pgtype.UUID]bool{}
	locking := []pgtype.UUID{}
	for _, c := range consumables {
		seen[c.id] = true
		locking = append(locking, c.id)
	}
	for _, p := range products {
		ids := []pgtype.UUID{p}
		recipe, _ := making.Recipe(p)
		for _, r := range recipe {
			ids = append(ids, r.Input)
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				locking = append(locking, id)
			}
		}
	}
	sort.Slice(locking, func(a, b int) bool { return bytes.Compare(locking[a].Bytes[:], locking[b].Bytes[:]) < 0 })
	have := map[pgtype.UUID]decimal.Decimal{}
	for _, p := range locking {
		batches, err := q.LockProductBatches(ctx, db.LockProductBatchesParams{PointID: pointID, ProductID: p})
		if err != nil {
			return nil, fmt.Errorf("stock: lock the batches: %w", err)
		}
		sum := decimal.Zero
		for _, b := range batches {
			d, err := parseDec(b.Quantity)
			if err != nil {
				return nil, err
			}
			sum = sum.Add(d)
		}
		have[p] = sum
	}
	// What each line takes from stock has to be there when its turn comes: worked through in their order, as
	// the completion moves them, so what an earlier line's recipe takes is no longer there for a later one.
	missing := &NotOnHandError{}
	for i, l := range lines {
		if fromStock[i].GreaterThan(have[l.ProductID]) {
			missing.Products = append(missing.Products, NotOnHandProduct{ID: namedProduct(l.ProductID, "").ID,
				Name: l.Name, FromStock: fromStock[i].StringFixed(4), OnHand: have[l.ProductID].StringFixed(4)})
		}
		have[l.ProductID] = have[l.ProductID].Sub(fromStock[i])
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return nil, err
		}
		recipe, _ := making.Recipe(l.ProductID)
		for _, r := range recipe {
			have[r.Input] = have[r.Input].Sub(r.PerUnit.Mul(quantity.Sub(fromStock[i])).Round(4))
		}
	}
	if len(missing.Products) > 0 {
		return nil, missing
	}

	internal, err := q.InternalPricesInForce(ctx, db.InternalPricesInForceParams{PointID: pointID, Ids: products,
		Day: on})
	if err != nil {
		return nil, fmt.Errorf("stock: read the internal prices: %w", err)
	}
	internalOf := map[pgtype.UUID]string{}
	for _, r := range internal {
		internalOf[r.ProductID] = r.Price
	}
	change.Target("orders", orderID)
	usedNames := map[pgtype.UUID]string{}
	leaves := MoveTransferOut
	if toGuest {
		leaves = MoveSale
	}
	total := decimal.Zero
	if toGuest && o.DeliveryPrice != "" {
		if total, err = parseDec(o.DeliveryPrice); err != nil {
			return nil, err
		}
	}
	for i, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return nil, err
		}
		// What is to make is made first, so it is there to leave.
		if toMake := quantity.Sub(fromStock[i]); toMake.IsPositive() {
			if err := makeLine(ctx, q, s, change, pointID, orderID, l.ProductID, l.BaseUnit, toMake, making,
				internalOf, day, now, usedNames); err != nil {
				return nil, err
			}
		}
		// Then all of it leaves stock, oldest batches first, at cost.
		before, err := snapshot(ctx, q, pointID, l.ProductID)
		if err != nil {
			return nil, err
		}
		m := Move{PointID: pointID, ProductID: l.ProductID, Type: leaves, Day: day, UserID: s.UserID, OrderID: orderID}
		taken, id, err := Take(ctx, q, m, quantity, now)
		if err != nil {
			return nil, err
		}
		cost, worth := decimal.Zero, decimal.Zero
		for _, t := range taken {
			cost = cost.Add(t.Quantity.Mul(t.UnitPrice))
			price := t.UnitPrice
			if t.InternalPrice != nil {
				price = *t.InternalPrice
			}
			worth = worth.Add(t.Quantity.Mul(price))
		}
		if err := recordBatches(ctx, q, change, pointID, l.ProductID, before); err != nil {
			return nil, err
		}
		change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": l.ProductID,
			"type": leaves, "quantity": quantity.Neg().StringFixed(4), "amount": cost.Neg().Round(4).StringFixed(4),
			"occurred_on": day.Format(time.DateOnly), "user_id": s.UserID, "order_id": orderID})
		if toGuest {
			t, err := parseDec(l.Total)
			if err != nil {
				return nil, err
			}
			total = total.Add(t)
			continue
		}
		// Between points the line is worth the internal price of the batches it took.
		lineTotal := worth.Round(2)
		n, err := numeric(lineTotal, 2)
		if err != nil {
			return nil, err
		}
		if err := q.SetOrderLineTotal(ctx, db.SetOrderLineTotalParams{Total: n, ID: l.ID}); err != nil {
			return nil, fmt.Errorf("stock: keep the line's total: %w", err)
		}
		if err := change.Updated("order_lines", l.ID, audit.Fields{"total": nil},
			audit.Fields{"total": lineTotal.StringFixed(2)}); err != nil {
			return nil, err
		}
		total = total.Add(lineTotal)
	}
	// Its consumables leave stock too; they never stop the order and may go below zero.
	if err := takeConsumables(ctx, q, s, change, pointID, orderID, consumables, day, now); err != nil {
		return nil, err
	}
	n, err := numeric(total, 2)
	if err != nil {
		return nil, err
	}
	if err := q.MarkShipmentOrderCompleted(ctx, db.MarkShipmentOrderCompletedParams{ID: orderID, Now: ts(now),
		CompletedOn: on, PaymentMethod: textOf(payment), Total: n}); err != nil {
		return nil, fmt.Errorf("stock: complete the order: %w", err)
	}
	wasTotal := any(nil)
	if o.Total != "" {
		wasTotal = fixed2(o.Total)
	}
	became := audit.Fields{"status": OrderCompleted, "completed_at": now, "completed_on": day.Format(time.DateOnly),
		"total": total.StringFixed(2)}
	if payment != "" {
		became["payment_method"] = payment
	}
	if err := change.Updated("orders", orderID, audit.Fields{"status": OrderOpen, "completed_at": nil,
		"completed_on": nil, "payment_method": nil, "total": wasTotal}, became); err != nil {
		return nil, err
	}
	// A guest's order without the sales feature is paid as it is completed (#1364).
	if toGuest {
		if err := writePayment(ctx, q, s, change, pointID, orderID, total, payment, day, now); err != nil {
			return nil, err
		}
	}
	// Its shipment, ready, with exactly what the order holds.
	shipmentID, err := q.InsertOrderShipment(ctx, db.InsertOrderShipmentParams{PointID: pointID, OrderID: orderID,
		CreatedBy: s.UserID, Now: ts(now)})
	if err != nil {
		return nil, fmt.Errorf("stock: write the shipment: %w", err)
	}
	change.Created("shipments", shipmentID, audit.Fields{"point_id": pointID, "order_id": orderID,
		"status": ShipmentReady, "created_by": s.UserID})
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return nil, err
		}
		qn, err := numeric(quantity, 4)
		if err != nil {
			return nil, err
		}
		id, err := q.InsertOrderShipmentLine(ctx, db.InsertOrderShipmentLineParams{ShipmentID: shipmentID,
			ProductID: l.ProductID, Quantity: qn, Now: ts(now)})
		if err != nil {
			return nil, fmt.Errorf("stock: write the shipment's line: %w", err)
		}
		change.Created("shipment_lines", id, audit.Fields{"shipment_id": shipmentID, "product_id": l.ProductID,
			"quantity": l.Quantity})
	}
	return shortOf(ctx, q, pointID, usedNames)
}
