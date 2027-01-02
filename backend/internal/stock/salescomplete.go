package stock

import (
	"bytes"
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

// Completing a guest's order on site or to go (#1120, the sales feature): one act on the point's day, asking
// nothing and refused by nothing the stock says. Line by line, in their order, a product kept in stock leaves
// itself, one that is not runs its recipe — its ingredients leave — and one without a recipe takes nothing;
// each leaves as a sale with the order, oldest batches first, at cost, and the balance may go below zero. Then
// the consumables of the order's type at that moment leave stock. Its cost stands on the day of completion; no
// income is written then — it stands on the day of its payment. While it is in progress its type changes between on site and
// takeaway; of a completed order only its tags and comment change. A delivery (#1125) is completed the same way,
// takes the consumables of a delivery and gets its shipment, ready, with exactly what the order holds. See
// docs/operations/selling/order.md#completing-an-order, #four-types and
// docs/operations/catalog/consumables.md#they-leave-stock-with-the-order.

// The operationIds of completing a guest's order and changing its type, recorded as their actions.
const (
	ActionCompleteSaleOrder   = "completeSaleOrder"
	ActionChangeSaleOrderType = "changeSaleOrderType"
)

// ErrSaleOrderNotOpen is returned for completing a guest's order, or changing its type, once it is completed.
var ErrSaleOrderNotOpen = errors.New("stock: the guest's order is completed")

// consumableType is the type of order a consumable goes with a guest's order for.
func consumableType(orderType string) string {
	switch orderType {
	case OrderTypeTakeaway:
		return catalogue.OrderTakeaway
	case OrderTypeShipment:
		return catalogue.OrderDelivery
	}
	return catalogue.OrderOnSite
}

// completeSaleOrder completes a guest's order of the point that is in progress, on day. It records the order's
// change unless the caller records the order itself (written and completed in one act). A delivery (#1125)
// takes the consumables of a delivery and gets its shipment, ready, with exactly what the order holds.
func completeSaleOrder(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change,
	pointID, orderID pgtype.UUID, day, now time.Time, recordOrder bool) error {
	o, err := q.LockGuestOrderAny(ctx, db.LockGuestOrderAnyParams{ID: orderID, PointID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("stock: find the order: %w", err)
	}
	if o.Status != OrderOpen {
		return ErrSaleOrderNotOpen
	}
	lines, err := q.GuestOrderLines(ctx, []pgtype.UUID{orderID})
	if err != nil {
		return fmt.Errorf("stock: read the lines: %w", err)
	}
	on := pgtype.Date{Time: day, Valid: true}
	products := make([]pgtype.UUID, 0, len(lines))
	for _, l := range lines {
		products = append(products, l.ProductID)
	}
	if err := holdRecipes(ctx, q, products); err != nil {
		return err
	}
	making, err := catalogue.MakingAt(ctx, q, products, pointID, on)
	if err != nil {
		return err
	}
	type leaving struct {
		product  pgtype.UUID
		quantity decimal.Decimal
	}
	// What leaves, line by line: the product itself when the order took it from stock, else its recipe's
	// ingredients; nothing for a product without a recipe.
	var leaves []leaving
	ordered := make([]orderLine, 0, len(lines))
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return err
		}
		ordered = append(ordered, orderLine{product: l.ProductID, baseUnit: l.BaseUnit, quantity: quantity})
		fromStock := decimal.Zero
		if l.FromStock != "" {
			if fromStock, err = parseDec(l.FromStock); err != nil {
				return err
			}
		}
		if fromStock.IsPositive() {
			leaves = append(leaves, leaving{product: l.ProductID, quantity: quantity})
			continue
		}
		recipe, _ := making.Recipe(l.ProductID)
		for _, r := range recipe {
			if need := r.PerUnit.Mul(quantity).Round(4); need.IsPositive() {
				leaves = append(leaves, leaving{product: r.Input, quantity: need})
			}
		}
	}
	consumables, err := consumablesOf(ctx, q, consumableType(o.Type), ordered)
	if err != nil {
		return err
	}
	// Every batch the order moves locked up front, in the order of the ids, so two completions never wait on
	// each other.
	seen := map[pgtype.UUID]bool{}
	var locking []pgtype.UUID
	for _, l := range leaves {
		if !seen[l.product] {
			seen[l.product] = true
			locking = append(locking, l.product)
		}
	}
	for _, c := range consumables {
		if !seen[c.id] {
			seen[c.id] = true
			locking = append(locking, c.id)
		}
	}
	sort.Slice(locking, func(a, b int) bool { return bytes.Compare(locking[a].Bytes[:], locking[b].Bytes[:]) < 0 })
	for _, p := range locking {
		if _, err := q.LockProductBatches(ctx, db.LockProductBatchesParams{PointID: pointID, ProductID: p}); err != nil {
			return fmt.Errorf("stock: lock the batches: %w", err)
		}
	}
	change.Target("orders", orderID)
	for _, l := range leaves {
		before, err := snapshot(ctx, q, pointID, l.product)
		if err != nil {
			return err
		}
		m := Move{PointID: pointID, ProductID: l.product, Type: MoveSale, Day: day, UserID: s.UserID, OrderID: orderID}
		taken, id, err := Take(ctx, q, m, l.quantity, now)
		if err != nil {
			return err
		}
		cost := decimal.Zero
		for _, t := range taken {
			cost = cost.Add(t.Quantity.Mul(t.UnitPrice))
		}
		if err := recordBatches(ctx, q, change, pointID, l.product, before); err != nil {
			return err
		}
		change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": l.product,
			"type": MoveSale, "quantity": l.quantity.Neg().StringFixed(4), "amount": cost.Neg().Round(4).StringFixed(4),
			"occurred_on": day.Format(time.DateOnly), "user_id": s.UserID, "order_id": orderID})
	}
	if err := takeConsumables(ctx, q, s, change, pointID, orderID, consumables, day, now); err != nil {
		return err
	}
	if err := q.MarkGuestOrderCompleted(ctx, db.MarkGuestOrderCompletedParams{Now: ts(now), CompletedOn: on,
		ID: orderID}); err != nil {
		return fmt.Errorf("stock: complete the order: %w", err)
	}
	if o.Type == OrderTypeShipment {
		if err := shipDelivery(ctx, q, s, change, pointID, orderID, lines, now); err != nil {
			return err
		}
	}
	if !recordOrder {
		return nil
	}
	return change.Updated("orders", orderID, audit.Fields{"status": OrderOpen, "completed_at": nil, "completed_on": nil},
		audit.Fields{"status": OrderCompleted, "completed_at": now, "completed_on": day.Format(time.DateOnly)})
}

// shipDelivery writes the shipment of a delivery being completed: ready, with exactly the order's lines.
func shipDelivery(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change,
	pointID, orderID pgtype.UUID, lines []db.GuestOrderLinesRow, now time.Time) error {
	shipmentID, err := q.InsertOrderShipment(ctx, db.InsertOrderShipmentParams{PointID: pointID, OrderID: orderID,
		CreatedBy: s.UserID, Now: ts(now)})
	if err != nil {
		return fmt.Errorf("stock: write the shipment: %w", err)
	}
	change.Created("shipments", shipmentID, audit.Fields{"point_id": pointID, "order_id": orderID,
		"status": ShipmentReady, "created_by": s.UserID})
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return err
		}
		qn, err := numeric(quantity, 4)
		if err != nil {
			return err
		}
		id, err := q.InsertOrderShipmentLine(ctx, db.InsertOrderShipmentLineParams{ShipmentID: shipmentID,
			ProductID: l.ProductID, Quantity: qn, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("stock: write the shipment's line: %w", err)
		}
		change.Created("shipment_lines", id, audit.Fields{"shipment_id": shipmentID, "product_id": l.ProductID,
			"quantity": l.Quantity})
	}
	return nil
}

// CompleteSaleOrder completes a guest's order in progress — on site, to go or delivered — on the point's
// today: see completeSaleOrder. It asks nothing and the stock refuses nothing. It needs point.sales.edit and is
// recorded.
func CompleteSaleOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	now time.Time) (SaleOrder, error) {
	g, err := s.Can(access.PointSalesEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return SaleOrder{}, err
	}
	op := audit.Operation{Action: ActionCompleteSaleOrder, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "order_id": orderID}}
	var out SaleOrder
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		if err := completeSaleOrder(ctx, q, s, change, pointID, orderID, today, now, true); err != nil {
			return err
		}
		out, err = readSaleOrder(ctx, q, pointID, orderID)
		return err
	})
	if err != nil {
		return SaleOrder{}, err
	}
	return out, nil
}

// ChangeSaleOrderType changes the type of a guest's order in progress between on site and takeaway, of those the
// point works with. What was paid does not change; the type decides which consumables leave at completion. A
// completed order keeps its type. It needs point.sales.edit and is recorded. See
// docs/operations/selling/order.md#four-types.
func ChangeSaleOrderType(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	kind string, now time.Time) (SaleOrder, error) {
	g, err := s.Can(access.PointSalesEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return SaleOrder{}, err
	}
	op := audit.Operation{Action: ActionChangeSaleOrderType, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "order_id": orderID, "type": kind}}
	var out SaleOrder
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		o, err := q.LockGuestOrderAny(ctx, db.LockGuestOrderAnyParams{ID: orderID, PointID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("stock: find the order: %w", err)
		}
		if o.Status != OrderOpen {
			return ErrSaleOrderNotOpen
		}
		// Only on site and takeaway change one into the other; a delivery stays one.
		if o.Type == OrderTypeShipment || (kind != OrderTypeOnSite && kind != OrderTypeTakeaway) {
			return ErrSaleOrderType
		}
		takes, err := saleTakes(ctx, q, pointID, kind)
		if err != nil {
			return err
		}
		if !takes {
			return ErrSaleOrderType
		}
		if kind != o.Type {
			if err := q.SetGuestOrderType(ctx, db.SetGuestOrderTypeParams{Type: kind, Now: ts(now), ID: orderID}); err != nil {
				return fmt.Errorf("stock: change the type: %w", err)
			}
			change.Target("orders", orderID)
			if err := change.Updated("orders", orderID, audit.Fields{"type": o.Type}, audit.Fields{"type": kind}); err != nil {
				return err
			}
		}
		out, err = readSaleOrder(ctx, q, pointID, orderID)
		return err
	})
	if err != nil {
		return SaleOrder{}, err
	}
	return out, nil
}
