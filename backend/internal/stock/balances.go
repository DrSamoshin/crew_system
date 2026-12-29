package stock

import (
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
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The balances of a point and the page of one product there (#781, the stock feature), with
// point.stock.view; every price, cost and sum only with point.prices.view there. Reserved comes from
// open shipments (#808): no table holds it. See docs/web/stock.md#balances and
// docs/operations/stock/balances.md#on-hand-reserved-available.

// StockCard is a card as the stock of a point names it: hidden ones too, without catalog.view.
type StockCard struct {
	ID           pgtype.UUID
	Name         string
	CategoryName string
	BaseUnit     string
	Hidden       bool
}

// Balance is a product's balance at a point. Quantities are in the base unit with four decimals; the
// last price is per kilogram, litre or piece and the sum at cost is by batches, both with two decimals,
// and both empty without point.prices.view.
type Balance struct {
	Card      StockCard
	OnHand    string
	Reserved  string
	Available string
	LastPrice string
	Sum       string
}

// Balances are a point's balances, what is below zero first, and the sum of the whole stock at cost,
// empty without point.prices.view.
type Balances struct {
	Products []Balance
	Sum      string
}

// BatchRow is a batch as the page of a product shows it: its prices per kilogram, litre or piece
// (empty without point.prices.view, the internal one also without one), what is in it and since when.
type BatchRow struct {
	ID            pgtype.UUID
	UnitPrice     string
	InternalPrice string
	Quantity      string
	Since         time.Time
	Sum           string
}

// MovementRow is a movement as the page of a product shows it: its type, signed quantity, amount
// (empty without point.prices.view), day, who made it, its document, what was on hand after it, and
// for a supply its cancellation.
type MovementRow struct {
	ID              pgtype.UUID
	Type            string
	Quantity        string
	Amount          string
	OccurredOn      time.Time
	EnteredAt       time.Time
	UserID          pgtype.UUID
	UserName        string
	InventoryID     pgtype.UUID
	OrderID         pgtype.UUID
	CancelsID       pgtype.UUID
	OnHandAfter     string
	CancelledAt     *time.Time
	CancelledBy     pgtype.UUID
	CancelledByName string
}

// ProductStock is the page of a product at a point.
type ProductStock struct {
	Balance
	// ContentQuantity is what is inside one piece of the card, four decimals, in ContentUnit (g or ml);
	// both empty when not said (#989).
	ContentQuantity string
	ContentUnit     string
	CountedOn       *time.Time
	// Reserving is who reserves it: open orders with the shipments feature (#923), else open shipments (#808).
	Reserving []Reserving
	Batches   []BatchRow
	Movements []MovementRow
}

// readable checks point.stock.view at the point, finds the point in the organisation and answers
// whether the subject sees prices there.
func readable(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID,
	now time.Time) (bool, error) {
	if _, err := s.Can(access.PointStockView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return false, err
	}
	if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
		return false, err
	}
	prices, err := holds(s, access.PointPricesView, pointID)
	if err != nil {
		return false, err
	}
	return prices, nil
}

func parseDec(s string) (decimal.Decimal, error) {
	if s == "" {
		return decimal.Zero, nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return d, fmt.Errorf("stock: the number %q: %w", s, err)
	}
	return d, nil
}

// balanceOf builds a balance from what is on hand, its cost and its last price per base unit.
func balanceOf(card StockCard, onHand, reserved, cost, last decimal.Decimal, hasLast, prices bool) Balance {
	b := Balance{Card: card, OnHand: onHand.StringFixed(4), Reserved: reserved.StringFixed(4),
		Available: onHand.Sub(reserved).StringFixed(4)}
	if prices {
		b.Sum = cost.Round(2).StringFixed(2)
		if hasLast {
			b.LastPrice = last.Mul(perPriceUnit(card.BaseUnit)).Round(2).StringFixed(2)
		}
	}
	return b
}

// PointStock answers a point's balances: each product with a batch there, by name with what is below
// zero first, with its card, on hand, reserved, available, last price and sum at cost by batches, and
// the sum of the whole stock at cost. It needs point.stock.view at the point; prices, costs and sums
// need point.prices.view there. See docs/web/stock.md#balances.
func PointStock(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID,
	now time.Time) (Balances, error) {
	q := db.New(conn)
	prices, err := readable(ctx, q, s, pointID, now)
	if err != nil {
		return Balances{}, err
	}
	rows, err := q.PointBalances(ctx, pointID)
	if err != nil {
		return Balances{}, fmt.Errorf("stock: read the balances: %w", err)
	}
	reserved, err := reservedAt(ctx, q, pointID, pgtype.UUID{})
	if err != nil {
		return Balances{}, err
	}
	out := Balances{Products: make([]Balance, 0, len(rows))}
	total := decimal.Zero
	for _, r := range rows {
		onHand, err := parseDec(r.OnHand)
		if err != nil {
			return Balances{}, err
		}
		cost, err := parseDec(r.Cost)
		if err != nil {
			return Balances{}, err
		}
		last, err := parseDec(r.LastPrice)
		if err != nil {
			return Balances{}, err
		}
		card := StockCard{ID: r.ID, Name: r.Name, CategoryName: r.CategoryName, BaseUnit: r.BaseUnit,
			Hidden: r.Hidden.Bool}
		out.Products = append(out.Products, balanceOf(card, onHand, reserved[r.ID], cost, last, r.LastPrice != "",
			prices))
		total = total.Add(cost)
	}
	// A product reserved by open orders with no batch here yet (#923): nothing on hand, available below zero,
	// so it says what to buy.
	listed := map[pgtype.UUID]bool{}
	for _, r := range rows {
		listed[r.ID] = true
	}
	added := false
	for id, r := range reserved {
		if listed[id] || !r.IsPositive() {
			continue
		}
		c, err := q.StockProductCard(ctx, db.StockProductCardParams{OrgID: s.OrgID, ID: id})
		if err != nil {
			return Balances{}, fmt.Errorf("stock: find the card: %w", err)
		}
		card := StockCard{ID: c.ID, Name: c.Name, CategoryName: c.CategoryName, BaseUnit: c.BaseUnit,
			Hidden: c.Hidden.Bool}
		out.Products = append(out.Products, balanceOf(card, decimal.Zero, r, decimal.Zero, decimal.Zero, false, prices))
		added = true
	}
	if added {
		sort.SliceStable(out.Products, func(a, b int) bool {
			na, nb := strings.ToLower(out.Products[a].Card.Name), strings.ToLower(out.Products[b].Card.Name)
			if na != nb {
				return na < nb
			}
			return string(out.Products[a].Card.ID.Bytes[:]) < string(out.Products[b].Card.ID.Bytes[:])
		})
	}
	// What is below zero stands first; the rest stays by name.
	negative := func(i int) bool { return strings.HasPrefix(out.Products[i].OnHand, "-") }
	sort.SliceStable(out.Products, func(a, b int) bool { return negative(a) && !negative(b) })
	if prices {
		out.Sum = total.Round(2).StringFixed(2)
	}
	return out, nil
}

// ProductAtPoint answers the page of a product at a point: its balance, its batches with their
// prices and since when each is there, the day of its last applied count, and its movements newest
// first in the order they were entered, each with who made it, its document and what was on hand
// after it, counted back from today's balance; a cancelled supply says who cancelled it and when. It
// needs point.stock.view at the point; prices, costs and sums need point.prices.view there. See
// docs/web/stock.md#balances.
func ProductAtPoint(ctx context.Context, conn db.DBTX, s *access.Subject, pointID, productID pgtype.UUID,
	now time.Time) (ProductStock, error) {
	q := db.New(conn)
	prices, err := readable(ctx, q, s, pointID, now)
	if err != nil {
		return ProductStock{}, err
	}
	c, err := q.StockProductCard(ctx, db.StockProductCardParams{OrgID: s.OrgID, ID: productID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ProductStock{}, access.ErrNotFound
	}
	if err != nil {
		return ProductStock{}, fmt.Errorf("stock: find the card: %w", err)
	}
	card := StockCard{ID: c.ID, Name: c.Name, CategoryName: c.CategoryName, BaseUnit: c.BaseUnit, Hidden: c.Hidden.Bool}
	per := perPriceUnit(card.BaseUnit)
	rows, err := q.ProductBatches(ctx, db.ProductBatchesParams{PointID: pointID, ProductID: productID})
	if err != nil {
		return ProductStock{}, fmt.Errorf("stock: read the batches: %w", err)
	}
	out := ProductStock{ContentQuantity: c.ContentQuantity, ContentUnit: c.ContentUnit,
		Batches: make([]BatchRow, 0, len(rows)), Movements: []MovementRow{}}
	onHand, cost := decimal.Zero, decimal.Zero
	var last decimal.Decimal
	var lastIn time.Time
	hasLast := false
	for _, r := range rows {
		price, err := parseDec(r.UnitPrice)
		if err != nil {
			return ProductStock{}, err
		}
		qty, err := parseDec(r.Quantity)
		if err != nil {
			return ProductStock{}, err
		}
		onHand, cost = onHand.Add(qty), cost.Add(qty.Mul(price))
		// The batch of the latest arrival holds the last price; the rows come oldest first, so a tie
		// goes to the one created last.
		arrived := r.LastInAt.Time.After(noArrival)
		if arrived && (!hasLast || !r.LastInAt.Time.Before(lastIn)) {
			last, lastIn, hasLast = price, r.LastInAt.Time, true
		}
		b := BatchRow{ID: r.ID, Quantity: qty.StringFixed(4), Since: r.CreatedAt.Time}
		if prices {
			b.UnitPrice = price.Mul(per).Round(4).StringFixed(4)
			b.Sum = qty.Mul(price).Round(2).StringFixed(2)
			if r.InternalPrice != "" {
				ip, err := parseDec(r.InternalPrice)
				if err != nil {
					return ProductStock{}, err
				}
				b.InternalPrice = ip.Mul(per).Round(4).StringFixed(4)
			}
		}
		out.Batches = append(out.Batches, b)
	}
	reserved, err := reservedAt(ctx, q, pointID, pgtype.UUID{})
	if err != nil {
		return ProductStock{}, err
	}
	out.Balance = balanceOf(card, onHand, reserved[productID], cost, last, hasLast, prices)
	if out.Reserving, err = reservingAt(ctx, q, pointID, productID); err != nil {
		return ProductStock{}, err
	}
	counted, err := q.LastCountDay(ctx, db.LastCountDayParams{PointID: pointID, ProductID: productID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return ProductStock{}, fmt.Errorf("stock: read the last count: %w", err)
	}
	if counted.Valid {
		d := counted.Time
		out.CountedOn = &d
	}
	moves, err := q.ProductMovements(ctx, db.ProductMovementsParams{PointID: pointID, ProductID: productID})
	if err != nil {
		return ProductStock{}, fmt.Errorf("stock: read the movements: %w", err)
	}
	// Counted back from today's balance: after the newest is what is on hand now.
	after := onHand
	for _, r := range moves {
		qty, err := parseDec(r.Quantity)
		if err != nil {
			return ProductStock{}, err
		}
		m := MovementRow{ID: r.ID, Type: r.Type, Quantity: qty.StringFixed(4), OccurredOn: r.OccurredOn.Time,
			EnteredAt: r.CreatedAt.Time, UserID: r.UserID, UserName: r.UserName, InventoryID: r.InventoryID,
			OrderID: r.OrderID, CancelsID: r.CancelsID, OnHandAfter: after.StringFixed(4)}
		if prices {
			amount, err := parseDec(r.Amount)
			if err != nil {
				return ProductStock{}, err
			}
			m.Amount = amount.Round(2).StringFixed(2)
		}
		if r.CancelledAt.Valid {
			at := r.CancelledAt.Time
			m.CancelledAt, m.CancelledBy, m.CancelledByName = &at, r.CancelledBy, r.CancelledByName
		}
		out.Movements = append(out.Movements, m)
		after = after.Sub(qty)
	}
	return out, nil
}
