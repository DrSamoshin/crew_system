package stock

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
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
// When the organisation pays VAT on the day of the batch's goods its price is given with the rate, and the batch absorbs
// or is absorbed only at the same VAT; goods from an own point have none (#1320). What is not given a rate keeps the part
// of its price that is VAT. It answers the batch that now holds the goods. It needs point.prices.edit at the point and is
// recorded with the old and the new price.
func ChangeBatchPrice(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, batchID pgtype.UUID,
	price string, vat economics.Entry, now time.Time) (BatchRow, error) {
	g, err := s.Can(access.PointPricesEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return BatchRow{}, err
	}
	entered, ok := number(price, 2, 10, false)
	if !ok {
		return BatchRow{}, ErrBatchPrice
	}
	request := map[string]any{"point_id": pointID, "batch_id": batchID, "price": strings.TrimSpace(price)}
	if vat.On && vat.Rate != nil {
		request["vat_rate"] = *vat.Rate
	}
	op := audit.Operation{Action: ActionChangeBatchPrice, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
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
		if errors.Is(err, pgx.ErrNoRows) {
			// Its card is deleted (#1392).
			return access.ErrNotFound
		}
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
		to := this.prices
		to.price = unit
		if to.vat, err = correctedVAT(ctx, q, tx, s, this, unit, vat); err != nil {
			return err
		}
		for i := range batches {
			b := &batches[i]
			if b.id != batchID && b.same(to) && samePrice(b.internal, this.internal) && b.fromPoint == this.fromPoint {
				other = b
			}
		}
		before, err := snapshot(ctx, q, pointID, found.ProductID)
		if err != nil {
			return err
		}
		held := this
		switch {
		case this.same(to):
			// The same price, with the same VAT in it: untouched.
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
			pn, vn, _, _, err := to.stored()
			if err != nil {
				return err
			}
			if err := q.SetBatchPrice(ctx, db.SetBatchPriceParams{ID: this.id, UnitPrice: pn, UnitVat: vn, Now: ts(now)}); err != nil {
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
		rateOf, err := batchRates(ctx, tx, s)
		if err != nil {
			return err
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
			if out.VATRate, err = rateOf(r); err != nil {
				return err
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

// rateDay is the day a batch's rate goes by (#1320): that of the goods it was created with, so goods from before VAT was
// paid get none, whenever they were entered. One that has VAT all the same took the price of a later supply, which paid its
// debt: it goes by its last arrival.
func rateDay(offered func(time.Time) *decimal.Decimal, cameOn, lastIn time.Time, vat decimal.Decimal) time.Time {
	if vat.IsPositive() && offered(cameOn) == nil {
		return lastIn
	}
	return cameOn
}

// correctedVAT is the VAT in a batch's corrected price per base unit, by the rate given with it (#1320). A rate is given
// when the organisation pays VAT on the batch's day (rateDay) and only then, never for goods from an own point. Without one
// the batch keeps the part of its price that is VAT, which what was made of goods with VAT has on any day.
func correctedVAT(ctx context.Context, q *db.Queries, conn db.DBTX, s *access.Subject, b *batch, unit decimal.Decimal,
	e economics.Entry) (decimal.Decimal, error) {
	offered, err := offers(ctx, conn, s.OrgID)
	if err != nil {
		return decimal.Zero, err
	}
	if b.fromPoint {
		if e.On && e.Rate != nil {
			return decimal.Zero, economics.ErrVATNotTaken
		}
		return decimal.Zero, nil
	}
	day := rateDay(offered, b.cameOn, b.lastIn, b.vat)
	rate, err := economics.RateFor(ctx, q, s.OrgID, day, e, nil)
	if err != nil {
		return decimal.Zero, err
	}
	switch {
	case rate != nil:
		// The rate it has given again with the same price changes nothing: of what was made that rate is only near its VAT.
		if o := offered(day); o != nil && b.price.IsPositive() && b.price.Equal(unit) &&
			batchRate(b.price, b.vat, *o).Equal(*rate) {
			return b.vat, nil
		}
		return vatIn(unit, rate).Round(6), nil
	case !b.price.IsPositive():
		return decimal.Zero, nil
	}
	return b.vat.Mul(unit).DivRound(b.price, 6), nil
}

// batchRates answers the rate a correction of a batch's price starts from (#1320): the one that makes the VAT in it, empty
// for a batch that takes none — on a day without VAT (rateDay) or of goods from an own point — and while the feature is off.
func batchRates(ctx context.Context, conn db.DBTX, s *access.Subject) (func(db.ProductBatchesRow) (string, error), error) {
	if !vatOn(ctx) {
		return func(db.ProductBatchesRow) (string, error) { return "", nil }, nil
	}
	offered, err := offers(ctx, conn, s.OrgID)
	if err != nil {
		return nil, err
	}
	return func(r db.ProductBatchesRow) (string, error) {
		price, err := parseDec(r.UnitPrice)
		if err != nil {
			return "", err
		}
		vat, err := parseDec(r.UnitVat)
		if err != nil {
			return "", err
		}
		o := offered(rateDay(offered, r.CameOn.Time, r.LastInAt.Time, vat))
		if r.IsInternal || o == nil {
			return "", nil
		}
		return batchRate(price, vat, *o).StringFixed(2), nil
	}, nil
}
