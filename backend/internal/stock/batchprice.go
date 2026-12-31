package stock

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Changing a batch's price (#782, the stock feature): a price entered wrongly is corrected on its
// batch with point.prices.edit, since a count values what it finds at the last price. No movement is
// written: what was already taken keeps the old price. See
// docs/operations/stock/balances.md#changing-a-batchs-price.

// ActionChangeBatchPrice is the operationId of changing a batch's price, recorded as its action.
const ActionChangeBatchPrice = "changeBatchPrice"

// ErrBatchPrice is returned for a price below zero or with more than two decimals.
var ErrBatchPrice = errors.New("stock: a batch's price is zero or more with up to two decimals")

// ChangeBatchPrice corrects a batch's price per kilogram, litre or piece. The same price leaves it
// untouched; a batch of the product already at the new price, with the same internal price, absorbs
// this one, which is removed, keeping the later arrival; otherwise the price is corrected in place.
// It answers the batch that now holds the goods. It needs point.prices.edit at the point and is
// recorded with the old and the new price.
func ChangeBatchPrice(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, batchID pgtype.UUID,
	price string, now time.Time) (BatchRow, error) {
	g, err := s.Can(access.PointPricesEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return BatchRow{}, err
	}
	entered, ok := number(price, 2, 10, false)
	if !ok {
		return BatchRow{}, ErrBatchPrice
	}
	op := audit.Operation{Action: ActionChangeBatchPrice, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "batch_id": batchID,
			"price": strings.TrimSpace(price)}}
	var out BatchRow
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		found, err := q.BatchAtPoint(ctx, db.BatchAtPointParams{ID: batchID, PointID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("stock: find the batch: %w", err)
		}
		p, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: found.ProductID})
		if err != nil {
			return fmt.Errorf("stock: find the card: %w", err)
		}
		batches, err := lockBatches(ctx, q, pointID, found.ProductID)
		if err != nil {
			return err
		}
		var this, other *batch
		unit := entered.DivRound(perPriceUnit(p.BaseUnit), 6)
		for i := range batches {
			if batches[i].id == batchID {
				this = &batches[i]
			}
		}
		if this == nil {
			return access.ErrNotFound
		}
		for i := range batches {
			b := &batches[i]
			if b.id != batchID && b.price.Equal(unit) && samePrice(b.internal, this.internal) &&
				b.fromPoint == this.fromPoint && samePrice(b.made, this.made) {
				other = b
			}
		}
		before, err := snapshot(ctx, q, pointID, found.ProductID)
		if err != nil {
			return err
		}
		held := this
		switch {
		case this.price.Equal(unit):
			// The same price: untouched.
		case other != nil:
			qn, err := numeric(this.quantity, 4)
			if err != nil {
				return err
			}
			if err := q.AbsorbBatch(ctx, db.AbsorbBatchParams{ID: other.id, Quantity: qn, LastIn: ts(this.lastIn),
				Now: ts(now)}); err != nil {
				return fmt.Errorf("stock: merge the batches: %w", err)
			}
			if err := q.DeleteBatch(ctx, this.id); err != nil {
				return fmt.Errorf("stock: remove the merged batch: %w", err)
			}
			held = other
		default:
			pn, err := numeric(unit, 6)
			if err != nil {
				return err
			}
			if err := q.SetBatchPrice(ctx, db.SetBatchPriceParams{ID: this.id, UnitPrice: pn, Now: ts(now)}); err != nil {
				return fmt.Errorf("stock: correct the price: %w", err)
			}
		}
		change.Target("stock_balances", held.id)
		if err := recordBatches(ctx, q, change, pointID, found.ProductID, before); err != nil {
			return err
		}
		rows, err := q.ProductBatches(ctx, db.ProductBatchesParams{PointID: pointID, ProductID: found.ProductID})
		if err != nil {
			return fmt.Errorf("stock: read the batches: %w", err)
		}
		found = db.BatchAtPointRow{}
		for _, r := range rows {
			if r.ID != held.id {
				continue
			}
			found.ID = r.ID
			price, err := parseDec(r.UnitPrice)
			if err != nil {
				return err
			}
			qty, err := parseDec(r.Quantity)
			if err != nil {
				return err
			}
			per := perPriceUnit(p.BaseUnit)
			out = BatchRow{ID: r.ID, UnitPrice: price.Mul(per).Round(4).StringFixed(4), Quantity: qty.StringFixed(4),
				Since: r.CreatedAt.Time, Sum: qty.Mul(price).Round(2).StringFixed(2)}
			if r.InternalPrice != "" {
				ip, err := parseDec(r.InternalPrice)
				if err != nil {
					return err
				}
				out.InternalPrice = ip.Mul(per).Round(4).StringFixed(4)
			}
		}
		if !found.ID.Valid {
			return fmt.Errorf("stock: the batch %v is not read back", held.id)
		}
		return nil
	})
	if err != nil {
		return BatchRow{}, err
	}
	return out, nil
}
