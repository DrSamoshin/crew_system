package stock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What a conversion would give and cost (#996, the conversion feature): before converting, how much comes
// out, what is available of what is taken and, with point.prices.view, the sum that would move and the
// price it comes to, so the form can fill them in. Nothing is written. See
// docs/operations/stock/conversion.md#how-it-works and docs/web/stock.md#balances.

// PreviewDraft is a conversion being typed: what is taken, and optionally how much (in its card's unit or
// kg / l), what it becomes, and how much comes out when corrected by hand.
type PreviewDraft struct {
	FromProductID pgtype.UUID
	FromQuantity  string
	FromUnit      string
	ToProductID   pgtype.UUID
	ToQuantity    string
	ToUnit        string
}

// ConversionPreview answers a conversion being typed, every quantity in the card's base unit with four
// decimals and empty when not known: what is available of what is taken; how much would come out — for
// a pack from what is inside one, else for two cards with one unit the same quantity, otherwise none; and, only
// with point.prices.view, the sum that would move by the batches walked and the price per kilogram, litre
// or piece of what comes out that it comes to, both four decimals.
type ConversionPreview struct {
	FromBaseUnit string
	Available    string
	ToBaseUnit   string
	ComesOut     string
	Amount       string
	Price        string
}

// suggested is how much comes out of a quantity taken: for a card in pieces that says what is inside one,
// converted into a card in that unit, the quantity times what is inside — 2 boxes of 20 tea bags are 40
// bags; else, for two cards with one unit, the same quantity; otherwise none (false).
func suggested(from, to db.StockProductCardRow, taken decimal.Decimal) (decimal.Decimal, bool, error) {
	if from.BaseUnit == "pcs" && from.ContentQuantity != "" && from.ContentUnit == to.BaseUnit {
		inside, err := parseDec(from.ContentQuantity)
		if err != nil {
			return decimal.Zero, false, err
		}
		return taken.Mul(inside), true, nil
	}
	if from.BaseUnit == to.BaseUnit {
		return taken, true, nil
	}
	return decimal.Zero, false, nil
}

// previewCard finds a card of the organisation with what is inside one: another organisation's is not
// found, and one that is not a shown ingredient is refused, as Convert refuses it.
func previewCard(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (db.StockProductCardRow, error) {
	if _, err := conversionCard(ctx, q, s, id); err != nil {
		return db.StockProductCardRow{}, err
	}
	c, err := q.StockProductCard(ctx, db.StockProductCardParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return c, access.ErrNotFound
	}
	if err != nil {
		return c, fmt.Errorf("stock: find the card: %w", err)
	}
	return c, nil
}

// PreviewConversion says what a conversion would give and cost, writing nothing: what is available of
// what is taken; given how much is taken and what it becomes, how much comes out; and with
// point.prices.view the sum that would move by the batches walked, oldest first, and the price per
// kilogram, litre or piece it comes to for what comes out — as corrected when given, else as suggested.
// It needs point.stock.view at the point. See docs/operations/stock/conversion.md#how-it-works.
func PreviewConversion(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, d PreviewDraft,
	now time.Time) (ConversionPreview, error) {
	q := db.New(conn)
	prices, err := readable(ctx, q, s, pointID, now)
	if err != nil {
		return ConversionPreview{}, err
	}
	from, err := previewCard(ctx, q, s, d.FromProductID)
	if err != nil {
		return ConversionPreview{}, err
	}
	out := ConversionPreview{FromBaseUnit: from.BaseUnit}
	avail, err := available(ctx, q, pointID, pgtype.UUID{}, []pgtype.UUID{d.FromProductID})
	if err != nil {
		return ConversionPreview{}, err
	}
	out.Available = avail[d.FromProductID].StringFixed(4)
	var taken decimal.Decimal
	hasTaken := d.FromQuantity != ""
	if hasTaken {
		entered, ok := number(d.FromQuantity, 4, 10, true)
		if !ok {
			return ConversionPreview{}, ErrConversionQuantity
		}
		if taken, err = conversionQuantity(entered, d.FromUnit, from.BaseUnit); err != nil {
			return ConversionPreview{}, err
		}
		taken = taken.Round(4)
	}
	var comes decimal.Decimal
	hasComes := false
	if d.ToProductID.Valid {
		if d.ToProductID == d.FromProductID {
			return ConversionPreview{}, ErrConversionSame
		}
		to, err := previewCard(ctx, q, s, d.ToProductID)
		if err != nil {
			return ConversionPreview{}, err
		}
		out.ToBaseUnit = to.BaseUnit
		if hasTaken {
			c, ok, err := suggested(from, to, taken)
			if err != nil {
				return ConversionPreview{}, err
			}
			if ok {
				out.ComesOut = c.Round(4).StringFixed(4)
				comes, hasComes = c.Round(4), true
			}
		}
		if d.ToQuantity != "" {
			entered, ok := number(d.ToQuantity, 4, 10, true)
			if !ok {
				return ConversionPreview{}, ErrConversionQuantity
			}
			if comes, err = conversionQuantity(entered, d.ToUnit, to.BaseUnit); err != nil {
				return ConversionPreview{}, err
			}
			comes, hasComes = comes.Round(4), true
		}
	}
	if prices && hasTaken {
		batches, err := q.ProductBatches(ctx, db.ProductBatchesParams{PointID: pointID, ProductID: d.FromProductID})
		if err != nil {
			return ConversionPreview{}, fmt.Errorf("stock: read the batches: %w", err)
		}
		amount, err := walkCost(batches, taken)
		if err != nil {
			return ConversionPreview{}, err
		}
		amount = amount.Round(4)
		out.Amount = amount.StringFixed(4)
		if hasComes && comes.IsPositive() {
			out.Price = amount.Mul(perPriceUnit(out.ToBaseUnit)).DivRound(comes, 4).StringFixed(4)
		}
	}
	return out, nil
}
