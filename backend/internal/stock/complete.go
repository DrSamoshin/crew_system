package stock

import (
	"context"
	"errors"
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
	if err := holdRecipes(ctx, q, products); err != nil {
		return nil, err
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
	var packed []orderLine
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
		if err := makeLine(ctx, q, s, change, pointID, o.ID, l.ProductID, l.BaseUnit, quantity, making, internalOf,
			day, now, usedNames); err != nil {
			return nil, err
		}
		packed = append(packed, orderLine{product: l.ProductID, baseUnit: l.BaseUnit, quantity: quantity})
	}
	// What is made takes the To stock consumables of its product, with the consumables feature (#1144).
	consumables, err := consumablesOf(ctx, q, catalogue.OrderToStock, packed)
	if err != nil {
		return nil, err
	}
	if err := takeConsumables(ctx, q, s, change, pointID, o.ID, consumables, day, now); err != nil {
		return nil, err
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
	return shortOf(ctx, q, pointID, usedNames)
}

// shortOf names the ingredients below zero once every line is made, by name.
func shortOf(ctx context.Context, q *db.Queries, pointID pgtype.UUID, usedNames map[pgtype.UUID]string) ([]catalogue.Named, error) {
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

// makeLine makes a quantity of a product by its current recipe on day: its ingredients leave stock as used,
// oldest batches first, at what those batches cost, and the product enters as made at that cost, with the
// internal price in force (internalOf, per kilogram, litre or piece), and beside it what it really cost when goods
// from own points are in it (#1336). usedNames gathers the ingredients.
func makeLine(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID, orderID,
	product pgtype.UUID, baseUnit string, quantity decimal.Decimal, making *catalogue.Making,
	internalOf map[pgtype.UUID]string, day, now time.Time, usedNames map[pgtype.UUID]string) error {
	// The ingredients of the made quantity, oldest batches first, at what those batches cost.
	recipe, ok := making.Recipe(product)
	if !ok {
		// Its recipe was removed since the order was opened: nothing can be made by it.
		return ErrOrderProduct
	}
	cost := decimal.Zero
	var used []Taken
	for _, r := range recipe {
		need := r.PerUnit.Mul(quantity).Round(4)
		if !need.IsPositive() {
			continue
		}
		before, err := snapshot(ctx, q, pointID, r.Input)
		if err != nil {
			return err
		}
		m := Move{PointID: pointID, ProductID: r.Input, Type: MoveUsed, Day: day, UserID: s.UserID, OrderID: orderID}
		taken, id, err := Take(ctx, q, m, need, now)
		if err != nil {
			return err
		}
		amount := decimal.Zero
		for _, t := range taken {
			amount = amount.Add(t.Quantity.Mul(t.UnitPrice))
		}
		cost = cost.Add(amount)
		used = append(used, taken...)
		if err := recordBatches(ctx, q, change, pointID, r.Input, before); err != nil {
			return err
		}
		change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": r.Input,
			"type": MoveUsed, "quantity": need.Neg().StringFixed(4), "amount": amount.Neg().Round(4).StringFixed(4),
			"occurred_on": day.Format(time.DateOnly), "user_id": s.UserID, "order_id": orderID})
		usedNames[r.Input] = r.Name
	}
	// The product enters at what its ingredients cost, with the internal price in force.
	var in *decimal.Decimal
	if p := internalOf[product]; p != "" {
		v, err := parseDec(p)
		if err != nil {
			return err
		}
		v = v.Div(perPriceUnit(baseUnit))
		in = &v
	}
	before, err := snapshot(ctx, q, pointID, product)
	if err != nil {
		return err
	}
	paid := cost.Round(4)
	m := Move{PointID: pointID, ProductID: product, Type: MoveMade, Day: day, UserID: s.UserID, OrderID: orderID,
		Made: madeInto(used, quantity, paid)}
	id, err := put(ctx, q, m.withVATOf(used, quantity), quantity, cost.Div(quantity), in, &paid, now)
	if err != nil {
		return err
	}
	if err := recordBatches(ctx, q, change, pointID, product, before); err != nil {
		return err
	}
	change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": product,
		"type": MoveMade, "quantity": quantity.StringFixed(4), "amount": paid.StringFixed(4),
		"occurred_on": day.Format(time.DateOnly), "user_id": s.UserID, "order_id": orderID})
	return nil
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
//
// With shipments (the shipments feature, #926) an order to ship is completed too (completeShipmentOrder): it
// takes no made quantities, and a guest's takes how it was paid, payment; it answers the order with its
// shipment. With the sales feature it needs point.sales.edit instead (#1367).
func CompleteOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	lines []OrderLineDraft, payment string, shipments bool, now time.Time) (Order, error) {
	rights, err := orderRights(ctx, s, pointID)
	if err != nil {
		return Order{}, err
	}
	op := audit.Operation{Action: ActionCompleteOrder, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(access.Grant{}),
		PointID: pointID}
	request := map[string]any{"point_id": pointID, "order_id": orderID, "made": draftsOf(lines)}
	if payment != "" {
		request["payment_method"] = payment
	}
	op.Request = request
	var out Order
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if shipments {
			head, err := q.GetOrder(ctx, db.GetOrderParams{ID: orderID, PointID: pointID, Types: orderTypes(true)})
			if errors.Is(err, pgx.ErrNoRows) {
				return access.ErrNotFound
			}
			if err != nil {
				return fmt.Errorf("stock: find the order: %w", err)
			}
			if err := rights.allowOrder(ctx, change, head.Type); err != nil {
				return err
			}
			if head.Type == OrderTypeShipment {
				day, err := pointToday(ctx, q, s, pointID, now)
				if err != nil {
					return err
				}
				short, err := completeShipmentOrder(ctx, q, s, change, pointID, orderID, payment, day, now)
				if err != nil {
					return err
				}
				if out, err = readShipmentOrder(ctx, q, s, pointID, orderID, day); err != nil {
					return err
				}
				out.Short = short
				return nil
			}
		}
		if err := rights.allowOrder(ctx, change, OrderTypeToStock); err != nil {
			return err
		}
		if payment != "" {
			return ErrRequestPaymentMethod
		}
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
