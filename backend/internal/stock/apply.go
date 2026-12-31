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
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Applying a count (#784, the stock feature): its differences are written as movements on its day, with
// point.inventory.edit. A shortage goes out by batches, oldest first; a surplus comes in at the last
// price; a product with no price at the point comes in at the price typed on its line, as an opening.
// See docs/operations/stock/inventory.md#what-the-difference-costs.

// ActionApplyCount is the operationId of applying a count, recorded as its action.
const ActionApplyCount = "applyCount"

// ErrCountPriceMissing is returned for applying a count in which a product with no price at the point
// has more than should be there and no price on its line; the products are named (CountPriceError).
var ErrCountPriceMissing = errors.New("stock: a product with no price at the point needs a price on its line")

// NamedProduct is a product named in a refusal: its id and name.
type NamedProduct struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CountPriceError refuses applying a count, naming the products that need a price. errors.Is sees
// ErrCountPriceMissing.
type CountPriceError struct {
	Products []NamedProduct
}

func (e *CountPriceError) Error() string {
	names := make([]string, 0, len(e.Products))
	for _, p := range e.Products {
		names = append(names, p.Name)
	}
	return fmt.Sprintf("%s: %s", ErrCountPriceMissing, strings.Join(names, "; "))
}

func (e *CountPriceError) Unwrap() error { return ErrCountPriceMissing }

// Params are the error's parameters for the answer with a code: the products without a price.
func (e *CountPriceError) Params() map[string]any { return map[string]any{"products": e.Products} }

// lastArrival is a product's last-price batch at a point: its price and internal price, and with the
// month_economics feature whether it holds goods from an own point and what those really cost, nil when not
// known (#1313).
type lastArrival struct {
	price     decimal.Decimal
	internal  *decimal.Decimal
	fromPoint bool
	made      *decimal.Decimal
	// vat and madeVAT are the VAT in price and in made (#1320).
	vat, madeVAT decimal.Decimal
}

// into marks a move that brings a quantity into that batch: goods from an own point stay such goods, at both
// their prices, and what comes brings the VAT in them (#1320).
func (l lastArrival) into(m Move, quantity decimal.Decimal) Move {
	quantity = quantity.Round(4)
	m.FromPoint = l.fromPoint
	m.UnitVAT, m.VATAmount = l.vat, quantity.Mul(l.vat)
	if l.made != nil {
		m.Made = &Made{Price: *l.made, Amount: quantity.Mul(*l.made), UnitVAT: l.madeVAT,
			VATAmount: quantity.Mul(l.madeVAT)}
	}
	return m
}

// lastBatch is a product's last-price batch at a point; ok is false when the point never had a price for it.
func lastBatch(ctx context.Context, q *db.Queries, point, product pgtype.UUID) (lastArrival, bool, error) {
	b, err := q.StockLastBatch(ctx, db.StockLastBatchParams{PointID: point, ProductID: product})
	if errors.Is(err, pgx.ErrNoRows) {
		return lastArrival{}, false, nil
	}
	if err != nil {
		return lastArrival{}, false, fmt.Errorf("stock: read the last price: %w", err)
	}
	var out lastArrival
	if out.price, err = parseDec(b.UnitPrice); err != nil {
		return lastArrival{}, false, err
	}
	if out.internal, err = optionalDec(b.InternalPrice); err != nil {
		return lastArrival{}, false, err
	}
	if out.vat, err = parseDec(b.UnitVat); err != nil {
		return lastArrival{}, false, err
	}
	// Without the feature what comes back is the point's own, as before.
	if economicsOn(ctx) {
		out.fromPoint = b.IsInternal
		if out.made, err = optionalDec(b.MadePrice); err != nil {
			return lastArrival{}, false, err
		}
		if out.madeVAT, err = parseDec(b.MadeVat); err != nil {
			return lastArrival{}, false, err
		}
	}
	return out, true, nil
}

// ApplyCount applies an open count: on each line with a quantity, what should be there is kept and the
// difference is written on the count's day — a shortage out by batches, oldest first, a surplus in at
// the last price into its batch, and for a product with no price at the point, in at the price typed
// on its line as an opening. A line that agrees writes nothing; a product left empty is not touched.
// A surplus of a product with no price and none typed refuses it, naming the products. It needs
// point.inventory.edit at the point, no right to prices, and is recorded. See
// docs/operations/stock/inventory.md.
func ApplyCount(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, countID pgtype.UUID,
	now time.Time) (Count, error) {
	g, err := s.Can(access.PointInventoryEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Count{}, err
	}
	op := audit.Operation{Action: ActionApplyCount, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "count_id": countID}}
	var out Count
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		c, err := lockOpenCount(ctx, q, pointID, countID)
		if err != nil {
			return err
		}
		p, err := q.GetPoint(ctx, db.GetPointParams{OrgID: s.OrgID, ID: pointID})
		if err != nil {
			return fmt.Errorf("stock: find the point: %w", err)
		}
		loc, err := time.LoadLocation(p.Timezone)
		if err != nil {
			return fmt.Errorf("stock: the point's timezone %q: %w", p.Timezone, err)
		}
		lines, err := q.CountLines(ctx, countID)
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		// Only the products of its scope are applied: a card hidden, no longer stored or moved to
		// another category since its line was saved is not touched, as the count no longer shows it.
		scope, err := q.CountScope(ctx, db.CountScopeParams{OrgID: s.OrgID, Consumables: consumablesOn(ctx),
			CategoryID: c.CategoryID})
		if err != nil {
			return fmt.Errorf("stock: read the count's ingredients: %w", err)
		}
		inScope := make(map[pgtype.UUID]bool, len(scope))
		for _, card := range scope {
			inScope[card.ID] = true
		}
		type plan struct {
			line   db.CountLinesRow
			exp    decimal.Decimal
			diff   decimal.Decimal
			priced bool
			price  decimal.Decimal
			last   lastArrival
		}
		plans := make([]plan, 0, len(lines))
		var missing []NamedProduct
		for _, l := range lines {
			if !inScope[l.ProductID] {
				continue
			}
			found, err := parseDec(l.Counted)
			if err != nil {
				return err
			}
			exp, _, err := expected(ctx, q, pointID, l.ProductID, c.CountedOn.Time, l.CountedAt.Time, loc)
			if err != nil {
				return err
			}
			last, priced, err := lastBatch(ctx, q, pointID, l.ProductID)
			if err != nil {
				return err
			}
			pl := plan{line: l, exp: exp, diff: found.Sub(exp), priced: priced, price: last.price, last: last}
			if !priced && pl.diff.IsPositive() {
				if l.UnitPrice == "" {
					card, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: l.ProductID})
					if err != nil {
						return fmt.Errorf("stock: read the card: %w", err)
					}
					b := l.ProductID.Bytes
					missing = append(missing, NamedProduct{ID: fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8],
						b[8:10], b[10:16]), Name: card.Name})
					continue
				}
				if pl.price, err = parseDec(l.UnitPrice); err != nil {
					return err
				}
			}
			plans = append(plans, pl)
		}
		if len(missing) > 0 {
			return &CountPriceError{Products: missing}
		}
		day := c.CountedOn.Time
		change.Target("inventories", countID)
		for _, pl := range plans {
			en, err := numeric(pl.exp, 4)
			if err != nil {
				return err
			}
			if err := q.SetCountLineExpected(ctx, db.SetCountLineExpectedParams{Expected: en, Now: ts(now),
				ID: pl.line.ID}); err != nil {
				return fmt.Errorf("stock: keep what should be there: %w", err)
			}
			if err := change.Updated("inventory_lines", pl.line.ID, audit.Fields{"expected": nil},
				audit.Fields{"expected": pl.exp.StringFixed(4)}); err != nil {
				return err
			}
			if pl.diff.IsZero() {
				continue
			}
			before, err := snapshot(ctx, q, pointID, pl.line.ProductID)
			if err != nil {
				return err
			}
			m := Move{PointID: pointID, ProductID: pl.line.ProductID, Type: MoveInventory, Day: day, UserID: s.UserID,
				InventoryID: countID}
			var id pgtype.UUID
			quantity, amount := pl.diff.Round(4), decimal.Zero
			switch {
			case pl.diff.IsNegative():
				var taken []Taken
				if taken, id, err = Take(ctx, q, m, pl.diff.Neg(), now); err != nil {
					return err
				}
				for _, t := range taken {
					amount = amount.Sub(t.Quantity.Mul(t.UnitPrice))
				}
			case pl.priced:
				if id, err = Put(ctx, q, pl.last.into(m, pl.diff), pl.diff, pl.price, pl.last.internal, now); err != nil {
					return err
				}
				amount = quantity.Mul(pl.price.Round(6))
			default:
				m.Type = MoveOpening
				if id, err = Put(ctx, q, m, pl.diff, pl.price, nil, now); err != nil {
					return err
				}
				amount = quantity.Mul(pl.price.Round(6))
			}
			if err := recordBatches(ctx, q, change, pointID, pl.line.ProductID, before); err != nil {
				return err
			}
			change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": pl.line.ProductID,
				"type": m.Type, "quantity": quantity.StringFixed(4), "amount": amount.Round(4).StringFixed(4),
				"occurred_on": day.Format(time.DateOnly), "user_id": s.UserID, "inventory_id": countID})
		}
		if err := q.MarkCountApplied(ctx, db.MarkCountAppliedParams{AppliedBy: s.UserID, Now: ts(now),
			ID: countID}); err != nil {
			return fmt.Errorf("stock: mark the count applied: %w", err)
		}
		if err := change.Updated("inventories", countID, audit.Fields{"applied_at": nil, "applied_by": nil},
			audit.Fields{"applied_at": now, "applied_by": s.UserID}); err != nil {
			return err
		}
		out, err = readCount(ctx, q, s, pointID, countID)
		return err
	})
	if err != nil {
		return Count{}, err
	}
	return out, nil
}

// walkCost is what taking a quantity would cost by batches, oldest first, as Take walks them, without
// taking it: each batch gives what it has, an empty one is passed over and the last gives what remains.
func walkCost(batches []db.ProductBatchesRow, quantity decimal.Decimal) (decimal.Decimal, error) {
	cost, remaining := decimal.Zero, quantity
	for i, b := range batches {
		if !remaining.IsPositive() {
			break
		}
		have, err := parseDec(b.Quantity)
		if err != nil {
			return decimal.Zero, err
		}
		price, err := parseDec(b.UnitPrice)
		if err != nil {
			return decimal.Zero, err
		}
		give := remaining
		if i < len(batches)-1 {
			if !have.IsPositive() {
				continue
			}
			if have.LessThan(give) {
				give = have
			}
		}
		cost = cost.Add(give.Mul(price))
		remaining = remaining.Sub(give)
	}
	return cost, nil
}
