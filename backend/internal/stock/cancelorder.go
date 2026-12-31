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
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Cancelling a completed order to stock (#798, the orders_to_stock feature): its products leave stock
// and its ingredients come back, at the figures and on the day the order moved them, as movements
// naming the ones they cancel. It is refused, the products named, when any of them was counted since,
// or when what it made is not all there any more. See
// docs/operations/selling/order.md#cancelling-a-completed-order-to-stock.

var (
	// ErrOrderCounted is returned for cancelling a completed order of which a product or an ingredient
	// was counted since; they are named (OrderProductsError).
	ErrOrderCounted = errors.New("stock: something of the order was counted since; the count has set the balance")
	// ErrOrderMadeGone is returned for cancelling a completed order whose products are not all
	// available any more: shipped, reserved or used; they are named (OrderProductsError).
	ErrOrderMadeGone = errors.New("stock: what the order made is not all available any more")
)

// OrderProductsError refuses cancelling a completed order, naming the products in the way. errors.Is
// sees its reason.
type OrderProductsError struct {
	Reason   error
	Products []NamedProduct
}

func (e *OrderProductsError) Error() string {
	names := make([]string, 0, len(e.Products))
	for _, p := range e.Products {
		names = append(names, p.Name)
	}
	return fmt.Sprintf("%s: %s", e.Reason, strings.Join(names, "; "))
}

func (e *OrderProductsError) Unwrap() error { return e.Reason }

// Params are the error's parameters for the answer with a code: the products in the way.
func (e *OrderProductsError) Params() map[string]any { return map[string]any{"products": e.Products} }

func namedProduct(id pgtype.UUID, name string) NamedProduct {
	b := id.Bytes
	return NamedProduct{ID: fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), Name: name}
}

// cancelBlock says why a completed order cannot be cancelled, or nil: a product or ingredient of it
// counted since it was completed, for its day or later; or a product it made of which less is
// available — on hand less what open shipments hold — once its ingredients come back, than it made.
func cancelBlock(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID, o db.LockOrderRow,
	rows []db.OrderMovementRowsRow) error {
	names := map[pgtype.UUID]string{}
	name := func(id pgtype.UUID) (string, error) {
		if n, ok := names[id]; ok {
			return n, nil
		}
		card, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: id})
		if err != nil {
			return "", fmt.Errorf("stock: read the card: %w", err)
		}
		names[id] = card.Name
		return card.Name, nil
	}
	net := map[pgtype.UUID]decimal.Decimal{}
	var ids []pgtype.UUID
	for _, r := range rows {
		qty, err := parseDec(r.Quantity)
		if err != nil {
			return err
		}
		if _, ok := net[r.ProductID]; !ok {
			ids = append(ids, r.ProductID)
		}
		// Cancelling moves the opposite way.
		net[r.ProductID] = net[r.ProductID].Sub(qty)
	}
	var counted []NamedProduct
	for _, id := range ids {
		since, err := q.CountedSince(ctx, db.CountedSinceParams{PointID: pointID, ProductID: id, Day: o.OccurredOn,
			Since: o.CompletedAt})
		if err != nil {
			return fmt.Errorf("stock: look for a count: %w", err)
		}
		if since {
			n, err := name(id)
			if err != nil {
				return err
			}
			counted = append(counted, namedProduct(id, n))
		}
	}
	if len(counted) > 0 {
		return &OrderProductsError{Reason: ErrOrderCounted, Products: sortedNamed(counted)}
	}
	onHand, err := q.OnHandOf(ctx, db.OnHandOfParams{PointID: pointID, Ids: ids})
	if err != nil {
		return fmt.Errorf("stock: read what is on hand: %w", err)
	}
	have := map[pgtype.UUID]decimal.Decimal{}
	for _, h := range onHand {
		if have[h.ProductID], err = parseDec(h.OnHand); err != nil {
			return err
		}
	}
	// What open shipments hold is not available (#812): an open shipment is cancelled first.
	reserved, err := reservedAt(ctx, q, pointID, pgtype.UUID{})
	if err != nil {
		return err
	}
	for id, r := range reserved {
		have[id] = have[id].Sub(r)
	}
	var gone []NamedProduct
	for _, r := range rows {
		if r.Type != MoveMade {
			continue
		}
		if have[r.ProductID].Add(net[r.ProductID]).IsNegative() {
			n, err := name(r.ProductID)
			if err != nil {
				return err
			}
			gone = append(gone, namedProduct(r.ProductID, n))
		}
	}
	if len(gone) > 0 {
		return &OrderProductsError{Reason: ErrOrderMadeGone, Products: sortedNamed(gone)}
	}
	return nil
}

func sortedNamed(list []NamedProduct) []NamedProduct {
	sort.Slice(list, func(a, b int) bool { return list[a].Name < list[b].Name })
	return list
}

// putBack returns what a used movement took into the batch at its price, without making it an
// arrival; with no batch at that price, one is created that holds no last price. The part it took from goods of
// own points (#1149) goes back into a batch of such goods, the rest into the point's own. That part is non-zero
// only for movements written while sales were on, so with the feature off everything goes back as before. made is
// what the movement took really cost, nil when not known: the part from own points goes back at both its prices
// (#1313).
func putBack(ctx context.Context, q *db.Queries, m Move, quantity, amount, fromPoints decimal.Decimal,
	made *decimal.Decimal, now time.Time) (pgtype.UUID, error) {
	batches, err := lockBatches(ctx, q, m.PointID, m.ProductID)
	if err != nil {
		return pgtype.UUID{}, err
	}
	ownQty, ownAmount, pointQty, pointAmount := splitBack(quantity, amount, fromPoints)
	var pointMade *decimal.Decimal
	if made != nil {
		d := made.Sub(ownAmount)
		pointMade = &d
	}
	for _, part := range []struct {
		quantity, amount decimal.Decimal
		fromPoint        bool
		made             *decimal.Decimal
	}{{ownQty, ownAmount, false, nil}, {pointQty, pointAmount, true, pointMade}} {
		if part.quantity.IsZero() {
			continue
		}
		qn, err := numeric(part.quantity, 4)
		if err != nil {
			return pgtype.UUID{}, err
		}
		var at *batch
		for i := range batches {
			if batches[i].fromPoint == part.fromPoint && makes(part.quantity, batches[i].price, part.amount) &&
				madeAt(part.quantity, batches[i].made, part.made) {
				at = &batches[i]
				break
			}
		}
		if at != nil {
			if err := q.ReturnToBatch(ctx, db.ReturnToBatchParams{ID: at.id, Quantity: qn, Now: ts(now)}); err != nil {
				return pgtype.UUID{}, fmt.Errorf("stock: put the goods back: %w", err)
			}
			continue
		}
		pn, err := numeric(unitPrice(part.quantity, part.amount), 6)
		if err != nil {
			return pgtype.UUID{}, err
		}
		var madePrice *decimal.Decimal
		if part.made != nil {
			d := unitPrice(part.quantity, *part.made)
			madePrice = &d
		}
		mn, err := optional(madePrice)
		if err != nil {
			return pgtype.UUID{}, err
		}
		id, err := q.InsertBatch(ctx, db.InsertBatchParams{PointID: m.PointID, ProductID: m.ProductID, UnitPrice: pn,
			IsInternal: part.fromPoint, MadePrice: mn, Quantity: qn, Now: ts(now)})
		if err != nil {
			return pgtype.UUID{}, fmt.Errorf("stock: put the goods back: %w", err)
		}
		if err := q.SetBatchLastIn(ctx, db.SetBatchLastInParams{ID: id, LastIn: ts(noArrival), Now: ts(now)}); err != nil {
			return pgtype.UUID{}, fmt.Errorf("stock: mark the batch as no arrival: %w", err)
		}
	}
	return record(ctx, q, m, quantity, amount, pointAmount, made, now)
}

// madeAt says a batch's made price makes what a part of a movement really cost: both absent, or the price times
// the quantity within what rounding moves it (#1313).
func madeAt(quantity decimal.Decimal, price, made *decimal.Decimal) bool {
	if price == nil || made == nil {
		return price == nil && made == nil
	}
	return makes(quantity, *price, *made)
}

// cancelCompleted cancels a locked completed order: newest movement first, its products leave at what
// they came in at — no longer arrivals, so the last price is the arrival's before — and its ingredients
// come back at what they were taken at, on the order's day.
func cancelCompleted(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID pgtype.UUID,
	o db.LockOrderRow, now time.Time) error {
	rows, err := q.OrderMovementRows(ctx, o.ID)
	if err != nil {
		return fmt.Errorf("stock: read the order's movements: %w", err)
	}
	// Lock what it made, in the order a shipment locks it, so none reserves it while it is cancelled.
	var made []pgtype.UUID
	for _, r := range rows {
		if r.Type == MoveMade {
			made = append(made, r.ProductID)
		}
	}
	sort.Slice(made, func(a, b int) bool { return bytes.Compare(made[a].Bytes[:], made[b].Bytes[:]) < 0 })
	for _, id := range made {
		if _, err := q.LockProductBatches(ctx, db.LockProductBatchesParams{PointID: pointID, ProductID: id}); err != nil {
			return fmt.Errorf("stock: lock the batches: %w", err)
		}
	}
	if err := cancelBlock(ctx, q, s, pointID, o, rows); err != nil {
		return err
	}
	day := o.OccurredOn.Time
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		qty, err := parseDec(r.Quantity)
		if err != nil {
			return err
		}
		amount, err := parseDec(r.Amount)
		if err != nil {
			return err
		}
		fromPoints, err := parseDec(r.InternalAmount)
		if err != nil {
			return err
		}
		really, err := optionalDec(r.MadeAmount)
		if err != nil {
			return err
		}
		if really != nil {
			d := really.Neg()
			really = &d
		}
		before, err := snapshot(ctx, q, pointID, r.ProductID)
		if err != nil {
			return err
		}
		m := Move{PointID: pointID, ProductID: r.ProductID, Type: r.Type, Day: day, UserID: s.UserID,
			CancelsID: r.ID, OrderID: o.ID}
		var id pgtype.UUID
		if r.Type == MoveMade {
			id, err = takeBackOf(ctx, q, m, qty, amount, true, now)
		} else {
			id, err = putBack(ctx, q, m, qty.Neg(), amount.Neg(), fromPoints.Neg(), really, now)
		}
		if err != nil {
			return err
		}
		if err := recordBatches(ctx, q, change, pointID, r.ProductID, before); err != nil {
			return err
		}
		change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": r.ProductID,
			"type": r.Type, "quantity": qty.Neg().StringFixed(4), "amount": amount.Neg().StringFixed(4),
			"cancels_id": r.ID, "order_id": o.ID, "occurred_on": day.Format(time.DateOnly), "user_id": s.UserID})
	}
	if err := q.SetOrderStatus(ctx, db.SetOrderStatusParams{Status: OrderCancelled, Now: ts(now), ID: o.ID}); err != nil {
		return fmt.Errorf("stock: cancel the order: %w", err)
	}
	return change.Updated("orders", o.ID, audit.Fields{"status": OrderCompleted}, audit.Fields{"status": OrderCancelled})
}

// cancellation reads when a completed order was cancelled and by whom; ok is false for one cancelled
// while open, which moved nothing.
func cancellation(ctx context.Context, q *db.Queries, orderID pgtype.UUID) (time.Time, string, bool, error) {
	c, err := q.OrderCancellation(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, "", false, nil
	}
	if err != nil {
		return time.Time{}, "", false, fmt.Errorf("stock: read the cancellation: %w", err)
	}
	return c.CreatedAt.Time, c.CancelledByName, true, nil
}
