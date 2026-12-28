package stock

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Completing an order to stock (#797, the orders_to_stock feature): with the quantity really made of
// each line, its ingredients leave stock by the current recipe, oldest batches first, and its product
// enters at what the taken batches cost, with the internal price in force; the lines are worked through
// in their order, so what one makes goes into the next. A shortage never blocks: it is named. See
// docs/operations/selling/order.md#an-order-to-stock.

// ActionCompleteOrder is the operationId of completing an order, recorded as its action.
const ActionCompleteOrder = "completeOrder"

// completeOrder completes a locked open order with the made quantity of each of its lines, in base
// units, on its day; it answers the ingredients that went short. fresh says the order was opened in the
// same write: its rows are then recorded once, as created, by whoever opened it.
func completeOrder(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID pgtype.UUID,
	o db.LockOrderRow, made map[pgtype.UUID]decimal.Decimal, fresh bool, today time.Time,
	now time.Time) ([]catalogue.Named, error) {
	lines, err := q.OrderLines(ctx, o.ID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the lines: %w", err)
	}
	for id := range made {
		found := false
		for _, l := range lines {
			found = found || l.ProductID == id
		}
		if !found {
			return nil, ErrOrderProduct
		}
	}
	products := make([]pgtype.UUID, 0, len(lines))
	for _, l := range lines {
		if _, ok := made[l.ProductID]; !ok {
			return nil, ErrOrderQuantity
		}
		products = append(products, l.ProductID)
	}
	making, err := catalogue.MakingAt(ctx, q, products, pointID, o.OccurredOn)
	if err != nil {
		return nil, err
	}
	// The internal price of the moment the goods are made: in force at the point today.
	internal, err := q.InternalPricesInForce(ctx, db.InternalPricesInForceParams{PointID: pointID, Ids: products,
		Day: pgtype.Date{Time: today, Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("stock: read the internal prices: %w", err)
	}
	internalOf := map[pgtype.UUID]string{}
	for _, r := range internal {
		internalOf[r.ProductID] = r.Price
	}
	day := o.OccurredOn.Time
	usedNames := map[pgtype.UUID]string{}
	change.Target("orders", o.ID)
	for _, l := range lines {
		quantity := made[l.ProductID]
		qn, err := numeric(quantity, 4)
		if err != nil {
			return nil, err
		}
		if err := q.SetOrderLineMade(ctx, db.SetOrderLineMadeParams{Made: qn, ID: l.ID}); err != nil {
			return nil, fmt.Errorf("stock: keep what was made: %w", err)
		}
		if fresh {
			change.Created("order_lines", l.ID, audit.Fields{"order_id": o.ID, "position": l.Position,
				"product_id": l.ProductID, "quantity": l.Quantity, "made_quantity": quantity.StringFixed(4)})
		} else if err := change.Updated("order_lines", l.ID, audit.Fields{"made_quantity": nil},
			audit.Fields{"made_quantity": quantity.StringFixed(4)}); err != nil {
			return nil, err
		}
		if !quantity.IsPositive() {
			continue
		}
		// The ingredients of the made quantity, oldest batches first, at what those batches cost.
		recipe, ok := making.Recipe(l.ProductID)
		if !ok {
			// Its recipe was removed since the order was opened: nothing can be made by it.
			return nil, ErrOrderProduct
		}
		cost := decimal.Zero
		for _, r := range recipe {
			need := r.PerUnit.Mul(quantity).Round(4)
			if !need.IsPositive() {
				continue
			}
			before, err := snapshot(ctx, q, pointID, r.Input)
			if err != nil {
				return nil, err
			}
			m := Move{PointID: pointID, ProductID: r.Input, Type: MoveUsed, Day: day, UserID: s.UserID, OrderID: o.ID}
			taken, id, err := Take(ctx, q, m, need, now)
			if err != nil {
				return nil, err
			}
			amount := decimal.Zero
			for _, t := range taken {
				amount = amount.Add(t.Quantity.Mul(t.UnitPrice))
			}
			cost = cost.Add(amount)
			if err := recordBatches(ctx, q, change, pointID, r.Input, before); err != nil {
				return nil, err
			}
			change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": r.Input,
				"type": MoveUsed, "quantity": need.Neg().StringFixed(4), "amount": amount.Neg().Round(4).StringFixed(4),
				"occurred_on": day.Format(time.DateOnly), "user_id": s.UserID, "order_id": o.ID})
			usedNames[r.Input] = r.Name
		}
		// The product enters at what its ingredients cost, with the internal price in force.
		var in *decimal.Decimal
		if p := internalOf[l.ProductID]; p != "" {
			v, err := parseDec(p)
			if err != nil {
				return nil, err
			}
			v = v.Div(perPriceUnit(l.BaseUnit))
			in = &v
		}
		before, err := snapshot(ctx, q, pointID, l.ProductID)
		if err != nil {
			return nil, err
		}
		m := Move{PointID: pointID, ProductID: l.ProductID, Type: MoveMade, Day: day, UserID: s.UserID, OrderID: o.ID}
		paid := cost.Round(4)
		id, err := put(ctx, q, m, quantity, cost.Div(quantity), in, &paid, now)
		if err != nil {
			return nil, err
		}
		if err := recordBatches(ctx, q, change, pointID, l.ProductID, before); err != nil {
			return nil, err
		}
		change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": l.ProductID,
			"type": MoveMade, "quantity": quantity.StringFixed(4), "amount": paid.StringFixed(4),
			"occurred_on": day.Format(time.DateOnly), "user_id": s.UserID, "order_id": o.ID})
	}
	if err := q.MarkOrderCompleted(ctx, db.MarkOrderCompletedParams{Now: ts(now), ID: o.ID}); err != nil {
		return nil, fmt.Errorf("stock: complete the order: %w", err)
	}
	if !fresh {
		if err := change.Updated("orders", o.ID, audit.Fields{"status": OrderOpen, "completed_at": nil,
			"completed_on": nil}, audit.Fields{"status": OrderCompleted, "completed_at": now,
			"completed_on": o.OccurredOn.Time.Format(time.DateOnly)}); err != nil {
			return nil, err
		}
	}
	// What went short: an ingredient below zero once every line is made.
	ids := make([]pgtype.UUID, 0, len(usedNames))
	for id := range usedNames {
		ids = append(ids, id)
	}
	left, err := q.OnHandOf(ctx, db.OnHandOfParams{PointID: pointID, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("stock: read what is left: %w", err)
	}
	out := make([]catalogue.Named, 0)
	for _, h := range left {
		v, err := parseDec(h.OnHand)
		if err != nil {
			return nil, err
		}
		if v.IsNegative() {
			out = append(out, catalogue.Named{ID: h.ProductID, Name: usedNames[h.ProductID]})
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out, nil
}

// madeOf reads the made quantities as they are entered, by product, in each product's unit or in
// kg / l: zero or more with up to four decimals.
func madeOf(ctx context.Context, q *db.Queries, s *access.Subject, lines []OrderLineDraft) (map[pgtype.UUID]decimal.Decimal, error) {
	out := map[pgtype.UUID]decimal.Decimal{}
	for _, l := range lines {
		n, ok := number(l.Quantity, 4, 10, false)
		if !ok {
			return nil, ErrOrderQuantity
		}
		card, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: l.ProductID})
		if err != nil {
			return nil, ErrOrderProduct
		}
		f, ok := factor(l.Unit, card.BaseUnit)
		if !ok {
			return nil, ErrSupplyUnit
		}
		v := n.Mul(f)
		if v.GreaterThanOrEqual(decimal.New(1, 10)) {
			return nil, ErrOrderQuantity
		}
		if _, twice := out[l.ProductID]; twice {
			return nil, ErrOrderProductTwice
		}
		out[l.ProductID] = v.Round(4)
	}
	return out, nil
}

// CompleteOrder completes an open order with the quantity really made of each of its lines, zero
// allowed: the lines are worked through in their order, each taking its ingredients for the made
// quantity by the current recipe, oldest batches first, as used movements, and its product entering
// as made at what the taken batches cost, with the internal price in force at the point. The
// movements carry the order's day; a product or ingredient counted after it refuses it, the count's
// day named. A shortage never blocks: the answer names what went short. It needs point.stock.edit
// and is recorded. See docs/operations/selling/order.md#an-order-to-stock.
func CompleteOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	lines []OrderLineDraft, now time.Time) (Order, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Order{}, err
	}
	op := audit.Operation{Action: ActionCompleteOrder, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "order_id": orderID, "made": draftsOf(lines)}}
	var out Order
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := ordersAt(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		o, err := lockOpenOrder(ctx, q, pointID, orderID)
		if err != nil {
			return err
		}
		made, err := madeOf(ctx, q, s, lines)
		if err != nil {
			return err
		}
		short, err := completeOrder(ctx, q, s, change, pointID, o, made, false, today, now)
		if err != nil {
			return err
		}
		if out, err = readOrder(ctx, q, s, pointID, orderID, nil); err != nil {
			return err
		}
		out.Short = short
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}
