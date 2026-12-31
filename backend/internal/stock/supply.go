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

// Supplies (#780, the stock feature): goods received at a point, one ingredient at a time, and their
// cancellation, with point.stock.edit there. A supply is its movement; there is no delivery document
// and no supplier. See docs/operations/supply/supply.md.

// The operationIds of entering and cancelling a supply, recorded as their actions.
const (
	ActionEnterSupply  = "enterSupply"
	ActionCancelSupply = "cancelSupply"
)

var (
	// ErrSupplyNotIngredient is returned for a supply of a card without the Ingredient mark.
	ErrSupplyNotIngredient = errors.New("stock: only an ingredient is supplied")
	// ErrSupplyQuantity is returned for a quantity that is not above zero with up to four decimals.
	ErrSupplyQuantity = errors.New("stock: a quantity is above zero with up to four decimals")
	// ErrSupplyUnit is returned for a unit that is neither the card's nor kg / l for grams / millilitres.
	ErrSupplyUnit = errors.New("stock: the quantity is in the card's unit, or in kg / l")
	// ErrSupplyPriceOne is returned for a supply with both a price and a total, or neither.
	ErrSupplyPriceOne = errors.New("stock: a supply has a price per kg, litre or piece, or a total, exactly one")
	// ErrSupplyPrice is returned for a price or total below zero or with more than two decimals.
	ErrSupplyPrice = errors.New("stock: a price or a total is zero or more with up to two decimals")
	// ErrSupplyFuture is returned for a supply dated after the point's today.
	ErrSupplyFuture = errors.New("stock: a supply is dated today or earlier")
	// ErrSupplyCancelled is returned for cancelling a supply already cancelled: it is cancelled once.
	ErrSupplyCancelled = errors.New("stock: the supply is already cancelled")
	// ErrSupplyCounted is returned for cancelling a supply of a product counted since: the count has set
	// the quantity.
	ErrSupplyCounted = errors.New("stock: the product was counted since the supply; it is not cancelled")
)

// SupplyDraft is a supply as it is entered: the ingredient, the quantity in the unit given, exactly
// one of a price per kilogram, litre or piece and a total, and the day, the point's today when nil.
type SupplyDraft struct {
	ProductID pgtype.UUID
	Quantity  string
	Unit      string
	Price     string
	Total     string
	Day       *time.Time
	// RestockLineID is an ordered restock line of the point and product the supply receives (#1030), with
	// the restocking feature; RestComing says, when less came than was ordered, that the rest is still coming.
	RestockLineID pgtype.UUID
	RestComing    bool
}

// Supply is a supply as it is answered: its quantity in the card's base unit, its price per kilogram,
// litre or piece and what it cost, its day and who entered it, and its cancellation.
type Supply struct {
	ID          pgtype.UUID
	PointID     pgtype.UUID
	ProductID   pgtype.UUID
	ProductName string
	BaseUnit    string
	Quantity    string
	Price       string
	Amount      string
	OccurredOn  time.Time
	EnteredAt   time.Time
	EnteredBy   pgtype.UUID
	CancelledAt *time.Time
	CancelledBy pgtype.UUID
}

// number reads an amount as typed: up to scale decimals and fewer than digits digits before the point,
// zero or more, or above zero when positive.
func number(s string, scale int32, digits int32, positive bool) (decimal.Decimal, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, "eE+") {
		return decimal.Decimal{}, false
	}
	d, err := decimal.NewFromString(s)
	if err != nil || d.IsNegative() || (positive && !d.IsPositive()) || !d.Equal(d.Round(scale)) ||
		d.GreaterThanOrEqual(decimal.New(1, digits)) {
		return decimal.Decimal{}, false
	}
	return d, true
}

// factor is a base unit per a unit of entry: 1000 for kg and l over grams and millilitres.
func factor(unit, base string) (decimal.Decimal, bool) {
	switch {
	case unit == base:
		return decimal.NewFromInt(1), true
	case unit == "kg" && base == "g", unit == "l" && base == "ml":
		return decimal.NewFromInt(1000), true
	}
	return decimal.Decimal{}, false
}

// perPriceUnit is a base unit per the unit a price is said in: 1000 for grams and millilitres.
func perPriceUnit(base string) decimal.Decimal {
	if base == "pcs" {
		return decimal.NewFromInt(1)
	}
	return decimal.NewFromInt(1000)
}

// pointToday finds the organisation's point and its today in its own timezone.
func pointToday(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID,
	now time.Time) (time.Time, error) {
	p, err := q.GetPoint(ctx, db.GetPointParams{OrgID: s.OrgID, ID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, access.ErrNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("stock: find the point: %w", err)
	}
	return today(p.Timezone, now)
}

// supplyOf answers a supply from its locked row and its card.
func supplyOf(r db.LockSupplyRow, pointID pgtype.UUID, p db.StockProductRow) (Supply, error) {
	q, err := decimal.NewFromString(r.Quantity)
	if err != nil {
		return Supply{}, fmt.Errorf("stock: the supply's quantity %q: %w", r.Quantity, err)
	}
	a, err := decimal.NewFromString(r.Amount)
	if err != nil {
		return Supply{}, fmt.Errorf("stock: the supply's amount %q: %w", r.Amount, err)
	}
	out := Supply{ID: r.ID, PointID: pointID, ProductID: r.ProductID, ProductName: p.Name, BaseUnit: p.BaseUnit,
		Quantity: q.StringFixed(4), Amount: a.StringFixed(4), OccurredOn: r.OccurredOn.Time,
		EnteredAt: r.CreatedAt.Time, EnteredBy: r.UserID}
	if q.IsPositive() {
		out.Price = a.Mul(perPriceUnit(p.BaseUnit)).DivRound(q, 4).StringFixed(4)
	}
	if r.CancelledAt.Valid {
		at := r.CancelledAt.Time
		out.CancelledAt, out.CancelledBy = &at, r.CancelledBy
	}
	return out, nil
}

// makes reports whether a price per base unit makes a movement's amount for its quantity, within what
// rounding the price to six decimals and the amount to four can move it.
func makes(quantity, price, amount decimal.Decimal) bool {
	slack := quantity.Mul(decimal.New(5, -7)).Add(decimal.New(5, -5))
	return quantity.Mul(price).Sub(amount).Abs().LessThanOrEqual(slack)
}

// snapshot is a product's batches at a point as the audit log records them, by id.
func snapshot(ctx context.Context, q *db.Queries, point, product pgtype.UUID) (map[pgtype.UUID]audit.Fields, error) {
	rows, err := q.BatchesOf(ctx, db.BatchesOfParams{PointID: point, ProductID: product})
	if err != nil {
		return nil, fmt.Errorf("stock: read the batches: %w", err)
	}
	out := make(map[pgtype.UUID]audit.Fields, len(rows))
	for _, r := range rows {
		f := audit.Fields{"point_id": point, "product_id": product, "unit_price": r.UnitPrice,
			"internal_price": nil, "quantity": r.Quantity, "last_in_at": r.LastInAt.Time}
		if r.InternalPrice != "" {
			f["internal_price"] = r.InternalPrice
		}
		out[r.ID] = f
	}
	return out, nil
}

// recordBatches records in the change every batch the operation created, changed or removed.
func recordBatches(ctx context.Context, q *db.Queries, change *audit.Change, point, product pgtype.UUID,
	before map[pgtype.UUID]audit.Fields) error {
	after, err := snapshot(ctx, q, point, product)
	if err != nil {
		return err
	}
	for id, a := range after {
		b, ok := before[id]
		if !ok {
			change.Created("stock_balances", id, a)
			continue
		}
		if err := change.Updated("stock_balances", id, b, a); err != nil {
			return err
		}
	}
	for id, b := range before {
		if _, ok := after[id]; !ok {
			change.Deleted("stock_balances", id, b)
		}
	}
	return nil
}

// unitPrice is the price per base unit a movement came in at, read from its amount.
func unitPrice(quantity, amount decimal.Decimal) decimal.Decimal {
	return amount.DivRound(quantity, 6)
}

// EnterSupply records goods received at a point: an ingredient, a quantity in its unit or in kg / l,
// exactly one of a price per kilogram, litre or piece and a total for the quantity — zero allowed —
// and a day, the point's today by default, not later and not before the product's last count. The
// goods go into the batch at the price per base unit, with a supply movement. It needs
// point.stock.edit at the point and is recorded. See docs/operations/supply/supply.md.
func EnterSupply(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID, d SupplyDraft,
	now time.Time) (Supply, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Supply{}, err
	}
	entered, ok := number(d.Quantity, 4, 10, true)
	if !ok {
		return Supply{}, ErrSupplyQuantity
	}
	byPrice, byTotal := strings.TrimSpace(d.Price) != "", strings.TrimSpace(d.Total) != ""
	if byPrice == byTotal {
		return Supply{}, ErrSupplyPriceOne
	}
	paid, ok := number(d.Price+d.Total, 2, 10, false)
	if !ok {
		return Supply{}, ErrSupplyPrice
	}
	op := audit.Operation{Action: ActionEnterSupply, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "product_id": d.ProductID,
			"quantity": d.Quantity, "unit": d.Unit, "price": d.Price, "total": d.Total, "day": d.Day}}
	var out Supply
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		p, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: d.ProductID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("stock: find the card: %w", err)
		}
		if !stocked(ctx, p.IsStored, p.IsConsumable) {
			return ErrSupplyNotIngredient
		}
		f, ok := factor(d.Unit, p.BaseUnit)
		if !ok {
			return ErrSupplyUnit
		}
		quantity := entered.Mul(f)
		if quantity.GreaterThanOrEqual(decimal.New(1, 10)) {
			return ErrSupplyQuantity
		}
		day := today
		if d.Day != nil {
			day = dateOf(*d.Day)
		}
		if day.After(today) {
			return ErrSupplyFuture
		}
		price := paid.Div(perPriceUnit(p.BaseUnit))
		if byTotal {
			price = paid.DivRound(quantity, 6)
		}
		m := Move{PointID: pointID, ProductID: d.ProductID, Type: MoveSupply, Day: day, UserID: s.UserID}
		// Receiving what was ordered (#1030): the line is an ordered one of this point and product.
		var line *db.RestockLineInOrgRow
		if d.RestockLineID.Valid && restockingOn(ctx) {
			if line, err = orderedLineFor(ctx, q, s, pointID, d.ProductID, d.RestockLineID); err != nil {
				return err
			}
			m.RestockLineID = line.ID
		}
		before, err := snapshot(ctx, q, pointID, d.ProductID)
		if err != nil {
			return err
		}
		// Entered by its total, the supply costs exactly that; by its price, the quantity times it.
		amount := quantity.Mul(price.Round(6)).Round(4)
		var id pgtype.UUID
		if byTotal {
			amount = paid
			id, err = PutPaid(ctx, q, m, quantity, price, paid, now)
		} else {
			id, err = Put(ctx, q, m, quantity, price, nil, now)
		}
		if err != nil {
			return err
		}
		if err := recordBatches(ctx, q, change, pointID, d.ProductID, before); err != nil {
			return err
		}
		change.Target("stock_movements", id)
		created := audit.Fields{"point_id": pointID, "product_id": d.ProductID,
			"type": MoveSupply, "quantity": quantity.StringFixed(4), "amount": amount.StringFixed(4),
			"occurred_on": day.Format(time.DateOnly), "user_id": s.UserID}
		if line != nil {
			created["restock_line_id"] = line.ID
		}
		change.Created("stock_movements", id, created)
		if line != nil {
			if err := receiveOrderedLine(ctx, q, change, *line, quantity, d.RestComing, now); err != nil {
				return err
			}
		}
		r, err := q.LockSupply(ctx, db.LockSupplyParams{ID: id, PointID: pointID})
		if err != nil {
			return fmt.Errorf("stock: read the supply: %w", err)
		}
		out, err = supplyOf(r, pointID, p)
		return err
	})
	if err != nil {
		return Supply{}, err
	}
	return out, nil
}

// CancelSupply cancels a supply entered by mistake: the quantity leaves at the price it came in at, on
// the supply's own day, with a supply_cancelled movement naming it. What was used stays used, so the
// batch may go below zero. A supply is cancelled once, and not once the product was counted since. A
// cancelled supply is no longer an arrival: the batch's last arrival becomes the one before it. It
// needs point.stock.edit at the point and is recorded. See
// docs/operations/supply/supply.md#a-mistake-in-a-supply.
func CancelSupply(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, supplyID pgtype.UUID,
	now time.Time) (Supply, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Supply{}, err
	}
	op := audit.Operation{Action: ActionCancelSupply, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "supply_id": supplyID}}
	var out Supply
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		r, err := q.LockSupply(ctx, db.LockSupplyParams{ID: supplyID, PointID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("stock: find the supply: %w", err)
		}
		// Read again after the lock: a cancellation committed meanwhile is seen.
		cancelled, err := q.SupplyCancelled(ctx, supplyID)
		if err != nil {
			return fmt.Errorf("stock: look for a cancellation: %w", err)
		}
		if r.CancelledAt.Valid || cancelled {
			return ErrSupplyCancelled
		}
		// The point's restock requests are locked before the batches, as entering a supply locks them (#1030).
		if r.RestockLineID.Valid && restockingOn(ctx) {
			if err := q.LockPointRestocks(ctx, pointID); err != nil {
				return fmt.Errorf("stock: lock the restock requests: %w", err)
			}
		}
		p, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: r.ProductID})
		if err != nil {
			return fmt.Errorf("stock: find the card: %w", err)
		}
		counted, err := q.CountedSince(ctx, db.CountedSinceParams{PointID: pointID, ProductID: r.ProductID,
			Day: r.OccurredOn, Since: r.CreatedAt})
		if err != nil {
			return fmt.Errorf("stock: look for a count: %w", err)
		}
		if counted {
			return ErrSupplyCounted
		}
		quantity, err := decimal.NewFromString(r.Quantity)
		if err != nil {
			return fmt.Errorf("stock: the supply's quantity %q: %w", r.Quantity, err)
		}
		amount, err := decimal.NewFromString(r.Amount)
		if err != nil {
			return fmt.Errorf("stock: the supply's amount %q: %w", r.Amount, err)
		}
		m := Move{PointID: pointID, ProductID: r.ProductID, Type: MoveSupplyCancelled, Day: r.OccurredOn.Time,
			UserID: s.UserID, CancelsID: supplyID}
		before, err := snapshot(ctx, q, pointID, r.ProductID)
		if err != nil {
			return err
		}
		id, err := takeBack(ctx, q, m, quantity, amount, now)
		if err != nil {
			return err
		}
		if err := recordBatches(ctx, q, change, pointID, r.ProductID, before); err != nil {
			return err
		}
		change.Target("stock_movements", supplyID)
		change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": r.ProductID,
			"type": MoveSupplyCancelled, "quantity": quantity.Neg().StringFixed(4),
			"amount": amount.Neg().StringFixed(4), "cancels_id": supplyID,
			"occurred_on": r.OccurredOn.Time.Format(time.DateOnly), "user_id": s.UserID})
		// A supply that received an ordered line makes it ordered again (#1030).
		if r.RestockLineID.Valid && restockingOn(ctx) {
			if err := reorderLine(ctx, q, change, pointID, r.RestockLineID, now); err != nil {
				return err
			}
		}
		r, err = q.LockSupply(ctx, db.LockSupplyParams{ID: supplyID, PointID: pointID})
		if err != nil {
			return fmt.Errorf("stock: read the supply: %w", err)
		}
		out, err = supplyOf(r, pointID, p)
		return err
	})
	if err != nil {
		return Supply{}, err
	}
	return out, nil
}

// takeBack takes a supply's quantity out of the batch at its price, without walking the others, and
// gives the batch back the arrival before the supply. The batch is the one whose price makes the
// supply's amount; when it is gone, a batch at that price goes negative.
func takeBack(ctx context.Context, q *db.Queries, m Move, quantity, amount decimal.Decimal,
	now time.Time) (pgtype.UUID, error) {
	return takeBackOf(ctx, q, m, quantity, amount, nil, false, now)
}

// takeBackOf is takeBack; with made it takes back goods an order made, whose batch may carry an
// internal price (#798). really is what the goods really cost, nil when not known: they leave the batch at both
// their costs (#1336).
func takeBackOf(ctx context.Context, q *db.Queries, m Move, quantity, amount decimal.Decimal,
	really *decimal.Decimal, made bool, now time.Time) (pgtype.UUID, error) {
	batches, err := lockBatches(ctx, q, m.PointID, m.ProductID)
	if err != nil {
		return pgtype.UUID{}, err
	}
	guess := unitPrice(quantity, amount)
	var madePrice *decimal.Decimal
	if really != nil {
		d := unitPrice(quantity, *really)
		madePrice = &d
	}
	var at *batch
	for i := range batches {
		b := &batches[i]
		// What is taken back came into the point's own batches, never one of goods from an own point (#1149).
		if b.fromPoint || (b.internal != nil && !made) || !makes(quantity, b.price, amount) ||
			!madeAt(quantity, b.made, really) {
			continue
		}
		if at == nil || b.away(guess, madePrice).LessThan(at.away(guess, madePrice)) {
			at = b
		}
	}
	qn, err := numeric(quantity, 4)
	if err != nil {
		return pgtype.UUID{}, err
	}
	var batchID pgtype.UUID
	price := guess
	if at != nil {
		price, madePrice, batchID = at.price, at.made, at.id
		if err := q.TakeFromBatch(ctx, db.TakeFromBatchParams{ID: at.id, Quantity: qn, Now: ts(now)}); err != nil {
			return pgtype.UUID{}, fmt.Errorf("stock: take the supply back: %w", err)
		}
	} else {
		pn, err := numeric(price, 6)
		if err != nil {
			return pgtype.UUID{}, err
		}
		mn, err := optional(madePrice)
		if err != nil {
			return pgtype.UUID{}, err
		}
		neg, err := numeric(quantity.Neg(), 4)
		if err != nil {
			return pgtype.UUID{}, err
		}
		if batchID, err = q.InsertBatch(ctx, db.InsertBatchParams{PointID: m.PointID, ProductID: m.ProductID,
			UnitPrice: pn, MadePrice: mn, Quantity: neg, Now: ts(now)}); err != nil {
			return pgtype.UUID{}, fmt.Errorf("stock: take the supply back: %w", err)
		}
	}
	// No longer an arrival: the batch keeps the arrival at its price before this one, or none.
	pn, err := numeric(price, 6)
	if err != nil {
		return pgtype.UUID{}, err
	}
	mn, err := optional(madePrice)
	if err != nil {
		return pgtype.UUID{}, err
	}
	prev, err := q.PreviousArrival(ctx, db.PreviousArrivalParams{PointID: m.PointID, ProductID: m.ProductID,
		Excluded: m.CancelsID, UnitPrice: pn, MadePrice: mn})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, fmt.Errorf("stock: find the arrival before: %w", err)
	}
	lastIn := noArrival
	if prev.Valid {
		lastIn = prev.Time
	}
	if err := q.SetBatchLastIn(ctx, db.SetBatchLastInParams{ID: batchID, LastIn: ts(lastIn), Now: ts(now)}); err != nil {
		return pgtype.UUID{}, fmt.Errorf("stock: set the batch's last arrival: %w", err)
	}
	if err := restoreLastArrival(ctx, q, m, batches, made, now); err != nil {
		return pgtype.UUID{}, err
	}
	if really != nil {
		d := really.Neg()
		really = &d
	}
	return record(ctx, q, m, quantity.Neg(), amount.Neg(), decimal.Zero, really, now)
}

// away is how far a batch's price, and what its goods really cost where both are known, stand from those read
// from a movement (#1336).
func (b *batch) away(price decimal.Decimal, made *decimal.Decimal) decimal.Decimal {
	d := b.price.Sub(price).Abs()
	if b.made != nil && made != nil {
		d = d.Add(b.made.Sub(*made).Abs())
	}
	return d
}

// restoreLastArrival makes the arrival before a cancelled supply the last one again: its batch holds
// the last price. A batch emptied and removed since comes back at zero, as the walk would have kept it.
// See docs/operations/stock/balances.md#the-last-price.
func restoreLastArrival(ctx context.Context, q *db.Queries, m Move, batches []batch, made bool, now time.Time) error {
	a, err := q.LatestArrival(ctx, db.LatestArrivalParams{PointID: m.PointID, ProductID: m.ProductID,
		Excluded: m.CancelsID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stock: find the last arrival: %w", err)
	}
	quantity, err := decimal.NewFromString(a.Quantity)
	if err != nil {
		return fmt.Errorf("stock: an arrival's quantity %q: %w", a.Quantity, err)
	}
	amount, err := decimal.NewFromString(a.Amount)
	if err != nil {
		return fmt.Errorf("stock: an arrival's amount %q: %w", a.Amount, err)
	}
	really, err := optionalDec(a.MadeAmount)
	if err != nil {
		return err
	}
	guess := unitPrice(quantity, amount)
	var madePrice *decimal.Decimal
	if really != nil {
		d := unitPrice(quantity, *really)
		madePrice = &d
	}
	var at *batch
	for i := range batches {
		b := &batches[i]
		// An arrival of goods from an own point holds its batch of such goods, at both prices (#1313), any other the
		// point's own (#1149).
		if b.fromPoint != a.FromPoint || (b.internal != nil && !made) || !makes(quantity, b.price, amount) ||
			!madeAt(quantity, b.made, really) {
			continue
		}
		if at == nil || b.away(guess, madePrice).LessThan(at.away(guess, madePrice)) {
			at = b
		}
	}
	var id pgtype.UUID
	if at != nil {
		id = at.id
	} else {
		pn, err := numeric(guess, 6)
		if err != nil {
			return err
		}
		zero, err := numeric(decimal.Zero, 4)
		if err != nil {
			return err
		}
		mn, err := optional(madePrice)
		if err != nil {
			return err
		}
		if id, err = q.InsertBatch(ctx, db.InsertBatchParams{PointID: m.PointID, ProductID: m.ProductID,
			UnitPrice: pn, IsInternal: a.FromPoint, MadePrice: mn, Quantity: zero, Now: ts(now)}); err != nil {
			return fmt.Errorf("stock: bring the batch of the last arrival back: %w", err)
		}
	}
	if err := q.SetBatchLastIn(ctx, db.SetBatchLastInParams{ID: id, LastIn: a.CreatedAt, Now: ts(now)}); err != nil {
		return fmt.Errorf("stock: set the last arrival: %w", err)
	}
	return nil
}
