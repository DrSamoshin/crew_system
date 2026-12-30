package stock

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Consumables leave stock with the order (#1107), the consumables feature: when an order is completed,
// what goes with each of its products for the order's type leaves the point's stock as a consumable
// movement — per piece of a product in pieces, per line of one sold by weight or volume. It walks the
// batches oldest first, is not reserved, never stops the order, and the balance may go below zero; a
// refund returns none. They are in the price of nothing. See
// docs/operations/catalog/consumables.md#they-leave-stock-with-the-order.

// MoveConsumable is a consumable an order took (#1107).
const MoveConsumable = "consumable"

// orderLine is a line of an order as its consumables read it: its product, the product's unit and how
// much of it.
type orderLine struct {
	product  pgtype.UUID
	baseUnit string
	quantity decimal.Decimal
}

// orderConsumable is what an order takes of one consumable.
type orderConsumable struct {
	id       pgtype.UUID
	quantity decimal.Decimal
}

// consumablesOf adds up what goes with the lines for the type of order, by the consumables' ids: nothing
// while the feature is off.
func consumablesOf(ctx context.Context, q *db.Queries, orderType string, lines []orderLine) ([]orderConsumable, error) {
	if !consumablesOn(ctx) || len(lines) == 0 {
		return nil, nil
	}
	ids := make([]pgtype.UUID, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.product)
	}
	rows, err := q.ConsumablesOfProducts(ctx, db.ConsumablesOfProductsParams{Ids: ids, OrderType: orderType})
	if err != nil {
		return nil, fmt.Errorf("stock: read the consumables: %w", err)
	}
	byProduct := map[pgtype.UUID][]db.ConsumablesOfProductsRow{}
	for _, r := range rows {
		byProduct[r.ProductID] = append(byProduct[r.ProductID], r)
	}
	sum := map[pgtype.UUID]*orderConsumable{}
	for _, l := range lines {
		for _, r := range byProduct[l.product] {
			per, err := parseDec(r.Quantity)
			if err != nil {
				return nil, err
			}
			// Per piece of a product in pieces; per line of one sold by weight or volume.
			need := per
			if l.baseUnit == catalogue.UnitPiece {
				need = per.Mul(l.quantity)
			}
			c := sum[r.ConsumableID]
			if c == nil {
				c = &orderConsumable{id: r.ConsumableID}
				sum[r.ConsumableID] = c
			}
			c.quantity = c.quantity.Add(need)
		}
	}
	out := make([]orderConsumable, 0, len(sum))
	for _, c := range sum {
		if c.quantity.Round(4).IsPositive() {
			out = append(out, *c)
		}
	}
	sort.Slice(out, func(a, b int) bool { return bytes.Compare(out[a].id.Bytes[:], out[b].id.Bytes[:]) < 0 })
	return out, nil
}

// takeConsumables writes what the order took of each consumable, oldest batches first, at cost, on the
// order's day. The batches are locked by the caller with the order's others.
func takeConsumables(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID,
	orderID pgtype.UUID, taken []orderConsumable, day, now time.Time) error {
	for _, c := range taken {
		before, err := snapshot(ctx, q, pointID, c.id)
		if err != nil {
			return err
		}
		m := Move{PointID: pointID, ProductID: c.id, Type: MoveConsumable, Day: day, UserID: s.UserID, OrderID: orderID}
		batches, id, err := Take(ctx, q, m, c.quantity, now)
		if err != nil {
			return err
		}
		amount := decimal.Zero
		for _, t := range batches {
			amount = amount.Add(t.Quantity.Mul(t.UnitPrice))
		}
		if err := recordBatches(ctx, q, change, pointID, c.id, before); err != nil {
			return err
		}
		change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": c.id,
			"type": MoveConsumable, "quantity": c.quantity.Round(4).Neg().StringFixed(4),
			"amount": amount.Neg().Round(4).StringFixed(4), "occurred_on": day.Format(time.DateOnly),
			"user_id": s.UserID, "order_id": orderID})
	}
	return nil
}
