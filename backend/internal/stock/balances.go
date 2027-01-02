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
	CategoryID   pgtype.UUID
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
	// Limits are the product's limits at the point, nil without them; Low is whether what is available
	// is below the minimum. Both only with the stock_limits feature (#1017).
	Limits *Limits
	Low    bool
	// Coming is what is coming, by kind; only with the restocking feature (#1025).
	Coming []Coming
}

// Balances are a point's balances, what is below zero first, the sum of the whole stock at cost, and
// what was paid for the supplies dated in Month, the point's current one ("2026-12", #1308); the sums
// and Month are empty without point.prices.view. With the stock_limits feature what is low follows what is below zero,
// and Low counts it (#1017).
type Balances struct {
	Products []Balance
	Sum      string
	Month    string
	Bought   string
	// PaysVAT says whether the organisation pays VAT in Month, so the sums are with it (#1357); nil without
	// point.prices.view and while the vat feature is off.
	PaysVAT *bool
	Low     int
}

// BatchRow is a batch as the page of a product shows it: its prices per kilogram, litre or piece
// (empty without point.prices.view, the internal one also without one), what is in it and since when.
type BatchRow struct {
	ID            pgtype.UUID
	UnitPrice     string
	InternalPrice string
	// VATRate is the rate a correction of the price starts from, two decimals, empty when the batch takes none (#1320).
	VATRate  string
	Quantity string
	Since    time.Time
	Sum      string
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
	// Conversion is, on a converted_out or converted_in that cancels nothing, the conversion it belongs to
	// (#998); nil on any other movement.
	Conversion *MovementConversion
}

// The reasons a conversion cannot be cancelled now (#998). See docs/operations/stock/conversion.md#a-mistake.
const (
	NotCancellableCancelled = "cancelled"
	NotCancellableCounted   = "counted"
	NotCancellableGone      = "gone"
	NotCancellableDeleted   = "card_deleted"
)

// MovementConversion is a conversion as one of its movements shows it: its id (the converted_out's), the
// product on its other side with that product's quantity in its base unit, four decimals, positive, and
// whether it can be cancelled now — when not, why: cancelled, card_deleted (of either product, #1392), counted or gone.
type MovementConversion struct {
	ID             pgtype.UUID
	ProductID      pgtype.UUID
	ProductName    string
	BaseUnit       string
	Quantity       string
	Cancellable    bool
	NotCancellable string
}

type conversionsKey struct{}

// WithConversions marks a request made while the conversion feature is on: a product's movements show the
// conversions they belong to (#998). Without it they are read as before.
func WithConversions(ctx context.Context) context.Context {
	return context.WithValue(ctx, conversionsKey{}, true)
}

type limitsKey struct{}

// WithLimits marks a request made while the stock_limits feature is on: the balances and a product at a
// point carry the limits and whether a product is low (#1017). Without it they are read as before.
// See docs/operations/supply/restocking.md#low.
func WithLimits(ctx context.Context) context.Context {
	return context.WithValue(ctx, limitsKey{}, true)
}

func limitsShown(ctx context.Context) bool {
	on, _ := ctx.Value(limitsKey{}).(bool)
	return on
}

// pointLimits reads the limits of every product at a point.
func pointLimits(ctx context.Context, q *db.Queries, pointID pgtype.UUID) (map[pgtype.UUID]Limits, error) {
	rows, err := q.PointStockLimits(ctx, pointID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the limits: %w", err)
	}
	out := make(map[pgtype.UUID]Limits, len(rows))
	for _, r := range rows {
		out[r.ProductID] = Limits{Minimum: fixed4(r.Minimum), UpTo: fixed4(r.UpTo)}
	}
	return out, nil
}

// withLimits gives a balance its limits and says whether it is low: what is available below the minimum.
// Low is calculated when read and stored nowhere.
func withLimits(b *Balance, limits map[pgtype.UUID]Limits) error {
	l, ok := limits[b.Card.ID]
	if !ok {
		return nil
	}
	available, err := parseDec(b.Available)
	if err != nil {
		return err
	}
	minimum, err := parseDec(l.Minimum)
	if err != nil {
		return err
	}
	b.Limits = &l
	b.Low = available.LessThan(minimum)
	return nil
}

func conversionsShown(ctx context.Context) bool {
	on, _ := ctx.Value(conversionsKey{}).(bool)
	return on
}

// movementConversion reads the conversion a movement belongs to, as the movement at the given side shows it:
// the other product and whether it can be cancelled now, for the same reasons CancelConversion refuses.
func movementConversion(ctx context.Context, q *db.Queries, s *access.Subject, pointID, conversionID pgtype.UUID,
	out bool) (*MovementConversion, error) {
	r, err := q.ConversionAt(ctx, db.ConversionAtParams{ID: conversionID, PointID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stock: read the conversion: %w", err)
	}
	other, quantity := r.ToProductID, r.ToQuantity
	if !out {
		other, quantity = r.FromProductID, r.FromQuantity
	}
	card, err := stockCard(ctx, q, s, other)
	if err != nil {
		return nil, err
	}
	qty, err := parseDec(quantity)
	if err != nil {
		return nil, err
	}
	c := &MovementConversion{ID: r.ID, ProductID: other, ProductName: card.Name, BaseUnit: card.BaseUnit,
		Quantity: qty.StringFixed(4)}
	if r.CancelledAt.Valid {
		c.NotCancellable = NotCancellableCancelled
		return c, nil
	}
	// Its own card is read, so it is there; the other one may be deleted.
	if card.Deleted {
		c.NotCancellable = NotCancellableDeleted
		return c, nil
	}
	for _, p := range []pgtype.UUID{r.FromProductID, r.ToProductID} {
		since, err := q.CountedSince(ctx, db.CountedSinceParams{PointID: pointID, ProductID: p, Day: r.OccurredOn,
			Since: r.CreatedAt})
		if err != nil {
			return nil, fmt.Errorf("stock: look for a count: %w", err)
		}
		if since {
			c.NotCancellable = NotCancellableCounted
			return c, nil
		}
	}
	came, err := parseDec(r.ToQuantity)
	if err != nil {
		return nil, err
	}
	avail, err := available(ctx, q, pointID, pgtype.UUID{}, []pgtype.UUID{r.ToProductID})
	if err != nil {
		return nil, err
	}
	if came.GreaterThan(avail[r.ToProductID]) {
		c.NotCancellable = NotCancellableGone
		return c, nil
	}
	c.Cancellable = true
	return c, nil
}

// ProductStock is the page of a product at a point.
type ProductStock struct {
	Balance
	// PaysVAT is as in Balances.
	PaysVAT *bool
	// ContentQuantity is what is inside one piece of the card, four decimals, in ContentUnit (g, ml or pcs);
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
// zero first, with its card, on hand, reserved, available, last price and sum at cost by batches; the
// sum of the whole stock at cost; and what was bought in the point's current month (#1308). It needs
// point.stock.view at the point; prices, costs and sums need point.prices.view there. With the
// stock_limits feature (WithLimits) each product carries its limits and whether it is low, a product
// with limits and nothing here is listed too, what is low follows what is below zero, and Low counts
// it. See docs/web/stock.md#balances.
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
		card := StockCard{ID: r.ID, Name: r.Name, CategoryID: r.CategoryID, CategoryName: r.CategoryName,
			BaseUnit: r.BaseUnit, Hidden: r.Hidden.Bool}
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
		card := StockCard{ID: c.ID, Name: c.Name, CategoryID: c.CategoryID, CategoryName: c.CategoryName,
			BaseUnit: c.BaseUnit, Hidden: c.Hidden.Bool}
		out.Products = append(out.Products, balanceOf(card, decimal.Zero, r, decimal.Zero, decimal.Zero, false, prices))
		listed[id] = true
		added = true
	}
	shown := limitsShown(ctx)
	var limits map[pgtype.UUID]Limits
	if shown {
		if limits, err = pointLimits(ctx, q, pointID); err != nil {
			return Balances{}, err
		}
		// A product with limits and nothing here yet: nothing is available, so it is low (#1017).
		for id := range limits {
			if listed[id] {
				continue
			}
			c, err := q.StockProductCard(ctx, db.StockProductCardParams{OrgID: s.OrgID, ID: id})
			if err != nil {
				return Balances{}, fmt.Errorf("stock: find the card: %w", err)
			}
			card := StockCard{ID: c.ID, Name: c.Name, CategoryID: c.CategoryID, CategoryName: c.CategoryName,
				BaseUnit: c.BaseUnit, Hidden: c.Hidden.Bool}
			out.Products = append(out.Products, balanceOf(card, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero,
				false, prices))
			added = true
		}
		for i := range out.Products {
			if err := withLimits(&out.Products[i], limits); err != nil {
				return Balances{}, err
			}
			if out.Products[i].Low {
				out.Low++
			}
		}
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
	// What is coming, by kind, with the restocking feature (#1025).
	if comingShown(ctx) {
		coming, _, err := comingAt(ctx, q, pointID)
		if err != nil {
			return Balances{}, err
		}
		for i := range out.Products {
			out.Products[i].Coming = coming[out.Products[i].Card.ID]
		}
	}
	// What is below zero stands first; the rest stays by name.
	// With the stock_limits feature what is low follows it.
	rank := func(i int) int {
		switch {
		case strings.HasPrefix(out.Products[i].OnHand, "-"):
			return 0
		case out.Products[i].Low:
			return 1
		}
		return 2
	}
	sort.SliceStable(out.Products, func(a, b int) bool { return rank(a) < rank(b) })
	if prices {
		out.Sum = total.Round(2).StringFixed(2)
		if out.Month, out.Bought, err = boughtThisMonth(ctx, q, s, pointID, now); err != nil {
			return Balances{}, err
		}
		if out.PaysVAT, err = paysVATNow(ctx, q, s, pointID, now); err != nil {
			return Balances{}, err
		}
	}
	return out, nil
}

// boughtThisMonth answers the point's current month and what was paid for the supplies dated in it,
// without cancelled ones and without what own points sent (#1308).
func boughtThisMonth(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID,
	now time.Time) (string, string, error) {
	day, err := pointToday(ctx, q, s, pointID, now)
	if err != nil {
		return "", "", err
	}
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	amount, err := q.BoughtBetween(ctx, db.BoughtBetweenParams{PointID: pointID,
		FromDay: pgtype.Date{Time: first, Valid: true},
		ToDay:   pgtype.Date{Time: first.AddDate(0, 1, -1), Valid: true}})
	if err != nil {
		return "", "", fmt.Errorf("stock: read what was bought: %w", err)
	}
	sum, err := parseDec(amount)
	if err != nil {
		return "", "", err
	}
	return first.Format("2006-01"), sum.Round(2).StringFixed(2), nil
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
	// A deleted card has no page (#1392).
	if c.Deleted {
		return ProductStock{}, access.ErrNotFound
	}
	card := StockCard{ID: c.ID, Name: c.Name, CategoryName: c.CategoryName, BaseUnit: c.BaseUnit, Hidden: c.Hidden.Bool}
	per := perPriceUnit(card.BaseUnit)
	rows, err := q.ProductBatches(ctx, db.ProductBatchesParams{PointID: pointID, ProductID: productID})
	if err != nil {
		return ProductStock{}, fmt.Errorf("stock: read the batches: %w", err)
	}
	out := ProductStock{ContentQuantity: c.ContentQuantity, ContentUnit: c.ContentUnit,
		Batches: make([]BatchRow, 0, len(rows)), Movements: []MovementRow{}}
	rateOf, err := batchRates(ctx, conn, s)
	if err != nil {
		return ProductStock{}, err
	}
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
			if b.VATRate, err = rateOf(r); err != nil {
				return ProductStock{}, err
			}
		}
		out.Batches = append(out.Batches, b)
	}
	reserved, err := reservedAt(ctx, q, pointID, pgtype.UUID{})
	if err != nil {
		return ProductStock{}, err
	}
	out.Balance = balanceOf(card, onHand, reserved[productID], cost, last, hasLast, prices)
	if prices {
		if out.PaysVAT, err = paysVATNow(ctx, q, s, pointID, now); err != nil {
			return ProductStock{}, err
		}
	}
	if limitsShown(ctx) {
		limits, err := pointLimits(ctx, q, pointID)
		if err != nil {
			return ProductStock{}, err
		}
		if err := withLimits(&out.Balance, limits); err != nil {
			return ProductStock{}, err
		}
	}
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
		if conversionsShown(ctx) && !r.CancelsID.Valid && (r.Type == MoveConvertedOut || r.Type == MoveConvertedIn) {
			id := r.ID
			if r.Type == MoveConvertedIn {
				id = r.ConvertsID
			}
			if m.Conversion, err = movementConversion(ctx, q, s, pointID, id, r.Type == MoveConvertedOut); err != nil {
				return ProductStock{}, err
			}
		}
		out.Movements = append(out.Movements, m)
		after = after.Sub(qty)
	}
	return out, nil
}
