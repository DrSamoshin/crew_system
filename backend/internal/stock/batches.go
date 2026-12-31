package stock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The batches of a point's stock (#779, the stock feature): what every document that moves goods
// writes through. Goods come into the batch at their price, or a new one; they leave oldest first, the
// last batch going negative when there is too little; every change writes a movement with its signed
// quantity, its amount and the point's day. No public operation calls this directly. See
// docs/operations/stock/balances.md, stock-balances.md and stock-movements.md.

// The types of a movement this story writes. Orders to stock and shipments add theirs: a shipment's
// receipt moves goods out of the sender and into the receiver (#809).
const (
	MoveSupply          = "supply"
	MoveSupplyCancelled = "supply_cancelled"
	MoveInventory       = "inventory"
	MoveOpening         = "opening"
	MoveTransferOut     = "transfer_out"
	MoveTransferIn      = "transfer_in"
	// MoveSale is a delivery to a guest leaving the sender's stock at cost (#810).
	MoveSale = "sale"
	// MoveConvertedOut and MoveConvertedIn are the pair of a conversion (#994): what is taken and what it
	// becomes, joined by converts_id on the converted_in.
	MoveConvertedOut = "converted_out"
	MoveConvertedIn  = "converted_in"
)

// ErrBeforeCount is returned for a movement dated before the product's last applied count at the
// point; the count's day is named (CountedError).
var ErrBeforeCount = errors.New("stock: the day is before the product's last count at the point")

// CountedError refuses a movement dated before the product's last count, naming that count's day.
// errors.Is sees ErrBeforeCount.
type CountedError struct {
	CountedOn time.Time
}

func (e *CountedError) Error() string {
	return fmt.Sprintf("%s: counted on %s", ErrBeforeCount, e.CountedOn.Format(time.DateOnly))
}

func (e *CountedError) Unwrap() error { return ErrBeforeCount }

// Params are the error's parameters for the answer with a code: the day of the count.
func (e *CountedError) Params() map[string]any {
	return map[string]any{"date": e.CountedOn.Format(time.DateOnly)}
}

// Move is one change of a product's stock at a point: its type, the point's day it belongs to, who
// made it (none for a device) and the document it comes from.
type Move struct {
	PointID     pgtype.UUID
	ProductID   pgtype.UUID
	Type        string
	Day         time.Time
	UserID      pgtype.UUID
	InventoryID pgtype.UUID
	CancelsID   pgtype.UUID
	OrderID     pgtype.UUID
	// ShipmentID is the shipment of a transfer_out or transfer_in (#809), or of a sale delivered to a guest (#810).
	ShipmentID pgtype.UUID
	// ConvertsID is, on a converted_in, the converted_out it came from (#994).
	ConvertsID pgtype.UUID
	// RestockLineID is, on a supply entered by receiving an ordered line, that line (#1030).
	RestockLineID pgtype.UUID
	// FromPoint says the goods came from another point of the organisation: with the sales feature they come
	// into batches that are is_internal, apart from the point's own goods at the same price (#1149).
	FromPoint bool
	// Made is what goods from an own point really cost the point that made them, with the month_economics
	// feature; nil when not known (#1313). Goods the point made or converted of such goods have it too (#1336).
	Made *Made
	// UnitVAT is the VAT in the price of a base unit that comes in and VATAmount the one in the whole quantity, positive;
	// zero for goods from an own point (#1320).
	UnitVAT, VATAmount decimal.Decimal
	// VATRate is, on a supply, the rate it was entered with, nil without one (#1320).
	VATRate *decimal.Decimal
}

// Made is what goods from an own point, or made or converted of such goods (#1336), really cost: a base unit, and
// the whole quantity, positive (#1313). See
// docs/operations/economics/point-economics.md#two-blocks-with-the-same-lines.
type Made struct {
	Price, Amount decimal.Decimal
	// UnitVAT and VATAmount are the VAT in the two, which stays known between own points (#1320).
	UnitVAT, VATAmount decimal.Decimal
}

// Taken is a part of what left the stock: how much, from a batch at which price and internal price
// (nil without one). It is the basis of every cost figure.
type Taken struct {
	Quantity      decimal.Decimal
	UnitPrice     decimal.Decimal
	InternalPrice *decimal.Decimal
	// FromPoint says the batch holds goods from an own point (#1149).
	FromPoint bool
	// MadePrice is what a base unit of such goods, or of goods made of them (#1336), really cost, nil when not
	// known (#1313).
	MadePrice *decimal.Decimal
	// UnitVAT and MadeVAT are the VAT in the two prices (#1320).
	UnitVAT, MadeVAT decimal.Decimal
}

// batch is a batch as the walk reads it.
type batch struct {
	id pgtype.UUID
	prices
	internal *decimal.Decimal
	quantity decimal.Decimal
	// cameOn is the day of the goods it was created with (#1320).
	cameOn time.Time
	lastIn time.Time
	// fromPoint is is_internal: goods from an own point (#1149).
	fromPoint bool
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// noArrival is the last arrival of a batch nothing came into: one a deduction created, or one whose
// only arrival was cancelled. Such a batch holds no last price.
var noArrival = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)

// dateOf is the calendar day of t as the database's dates are read: midnight UTC.
func dateOf(t time.Time) time.Time {
	y, mo, d := t.Date()
	return time.Date(y, mo, d, 0, 0, 0, 0, time.UTC)
}

// numeric is a decimal as the database takes it, rounded half up to the places.
func numeric(d decimal.Decimal, places int32) (pgtype.Numeric, error) {
	var n pgtype.Numeric
	if err := n.Scan(d.Round(places).StringFixed(places)); err != nil {
		return n, fmt.Errorf("stock: the number %s: %w", d, err)
	}
	return n, nil
}

// optional is a nullable price as the database takes it.
func optional(d *decimal.Decimal) (pgtype.Numeric, error) {
	if d == nil {
		return pgtype.Numeric{}, nil
	}
	return numeric(*d, 6)
}

// samePrice says two nullable prices are the same: two absent ones, or two equal.
func samePrice(a, b *decimal.Decimal) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

// lockBatches reads and locks a product's batches at a point, oldest first.
func lockBatches(ctx context.Context, q *db.Queries, point, product pgtype.UUID) ([]batch, error) {
	rows, err := q.LockBatches(ctx, db.LockBatchesParams{PointID: point, ProductID: product})
	if err != nil {
		return nil, fmt.Errorf("stock: read the batches: %w", err)
	}
	out := make([]batch, 0, len(rows))
	for _, r := range rows {
		b := batch{id: r.ID, cameOn: r.CameOn.Time, lastIn: r.LastInAt.Time, fromPoint: r.IsInternal}
		if b.price, err = decimal.NewFromString(r.UnitPrice); err != nil {
			return nil, fmt.Errorf("stock: a batch's price %q: %w", r.UnitPrice, err)
		}
		if b.quantity, err = decimal.NewFromString(r.Quantity); err != nil {
			return nil, fmt.Errorf("stock: a batch's quantity %q: %w", r.Quantity, err)
		}
		if r.InternalPrice != "" {
			ip, err := decimal.NewFromString(r.InternalPrice)
			if err != nil {
				return nil, fmt.Errorf("stock: a batch's internal price %q: %w", r.InternalPrice, err)
			}
			b.internal = &ip
		}
		if r.MadePrice != "" {
			mp, err := decimal.NewFromString(r.MadePrice)
			if err != nil {
				return nil, fmt.Errorf("stock: a batch's made price %q: %w", r.MadePrice, err)
			}
			b.made = &mp
		}
		if b.vat, err = parseDec(r.UnitVat); err != nil {
			return nil, err
		}
		if b.madeVAT, err = parseDec(r.MadeVat); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// checkDay refuses a day before the product's last applied count at the point. See
// docs/operations/stock/movements.md#the-day-of-a-movement.
func checkDay(ctx context.Context, q *db.Queries, m Move) error {
	counted, err := q.LastCountDay(ctx, db.LastCountDayParams{PointID: m.PointID, ProductID: m.ProductID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("stock: read the last count: %w", err)
	}
	if counted.Valid && m.Day.Before(counted.Time) {
		return &CountedError{CountedOn: counted.Time}
	}
	return nil
}

// record writes the movement of a change: its signed quantity and its amount with the same sign, at
// four decimals, the part of the amount from goods of own points (#1149) and what the quantity really cost,
// nil when it holds no such goods or it is not known (#1313), both with the same sign, as the VAT in the amount and in
// the real cost (#1320).
func record(ctx context.Context, q *db.Queries, m Move, quantity decimal.Decimal, w worth, fromPoints decimal.Decimal,
	now time.Time) (pgtype.UUID, error) {
	qn, err := numeric(quantity, 4)
	if err != nil {
		return pgtype.UUID{}, err
	}
	an, err := numeric(w.amount, 4)
	if err != nil {
		return pgtype.UUID{}, err
	}
	fn, err := numeric(fromPoints, 4)
	if err != nil {
		return pgtype.UUID{}, err
	}
	var mn pgtype.Numeric
	if w.made != nil {
		if mn, err = numeric(*w.made, 4); err != nil {
			return pgtype.UUID{}, err
		}
	}
	vn, err := numeric(w.vat, 4)
	if err != nil {
		return pgtype.UUID{}, err
	}
	mvn, err := numeric(w.madeVAT, 4)
	if err != nil {
		return pgtype.UUID{}, err
	}
	rate, err := economics.StoredRate(m.VATRate)
	if err != nil {
		return pgtype.UUID{}, err
	}
	id, err := q.InsertStockMovement(ctx, db.InsertStockMovementParams{PointID: m.PointID, ProductID: m.ProductID,
		Type: m.Type, Quantity: qn, Amount: an, InternalAmount: fn, MadeAmount: mn,
		VatAmount: vn, MadeVatAmount: mvn, VatRate: rate, UserID: m.UserID, InventoryID: m.InventoryID, CancelsID: m.CancelsID,
		OrderID: m.OrderID, ShipmentID: m.ShipmentID, ConvertsID: m.ConvertsID, RestockLineID: m.RestockLineID,
		OccurredOn: pgtype.Date{Time: m.Day, Valid: true}, Now: ts(now)})
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("stock: write the movement: %w", err)
	}
	return id, nil
}

// Put brings goods into a product's stock at a point at a price per base unit, and an internal price
// for goods made there that have one: they top up the batch at that price, or create one, and mark the
// arrival, which makes it the last price. A supply into a negative batch pays the debt at its own price:
// that batch takes the supply's price; so does an opening, the first arrival of a product taken before
// it had a price, and what a conversion brings in (#995). The quantity is above zero. It writes the movement and answers
// its id. See docs/operations/stock/balances.md#a-batch.
func Put(ctx context.Context, q *db.Queries, m Move, quantity, price decimal.Decimal, internal *decimal.Decimal,
	now time.Time) (pgtype.UUID, error) {
	return put(ctx, q, m, quantity, price, internal, nil, now)
}

// PutPaid is Put for goods whose amount is known as paid — a supply entered by its total: the movement
// carries that amount, and the batch the price it makes per base unit.
func PutPaid(ctx context.Context, q *db.Queries, m Move, quantity, price, paid decimal.Decimal,
	now time.Time) (pgtype.UUID, error) {
	return put(ctx, q, m, quantity, price, nil, &paid, now)
}

func put(ctx context.Context, q *db.Queries, m Move, quantity, price decimal.Decimal, internal, paid *decimal.Decimal,
	now time.Time) (pgtype.UUID, error) {
	quantity, m.Day = quantity.Round(4), dateOf(m.Day)
	if !quantity.IsPositive() {
		return pgtype.UUID{}, fmt.Errorf("stock: goods come in above zero, not %s", quantity)
	}
	if err := checkDay(ctx, q, m); err != nil {
		return pgtype.UUID{}, err
	}
	at := prices{price: price.Round(6), vat: m.UnitVAT.Round(6)}
	if internal != nil {
		r := internal.Round(6)
		internal = &r
	}
	batches, err := lockBatches(ctx, q, m.PointID, m.ProductID)
	if err != nil {
		return pgtype.UUID{}, err
	}
	qn, err := numeric(quantity, 4)
	if err != nil {
		return pgtype.UUID{}, err
	}
	in, err := optional(internal)
	if err != nil {
		return pgtype.UUID{}, err
	}
	// Goods from an own point keep to batches of their own while sales are on (#1149).
	fromPoint := m.FromPoint && salesOn(ctx)
	// What they really cost is part of the batch's identity too, with the month_economics feature (#1313), also of
	// what the point made or converted of them, which is its own (#1336).
	w := worth{amount: quantity.Mul(at.price), vat: m.VATAmount}
	if paid != nil {
		w.amount = *paid
	}
	if m.Made != nil && fromPoint == m.FromPoint && economicsOn(ctx) {
		p, a := m.Made.Price.Round(6), m.Made.Amount
		at.made, w.made = &p, &a
		at.madeVAT, w.madeVAT = m.Made.UnitVAT.Round(6), m.Made.VATAmount
	}
	pn, vn, mn, mvn, err := at.stored()
	if err != nil {
		return pgtype.UUID{}, err
	}
	var same, negative *batch
	for i := range batches {
		b := &batches[i]
		if b.same(at) && samePrice(b.internal, internal) && b.fromPoint == fromPoint {
			same = b
		}
		if b.quantity.IsNegative() && negative == nil {
			negative = b
		}
	}
	switch {
	case (m.Type == MoveSupply || m.Type == MoveOpening || m.Type == MoveConvertedIn) && negative != nil &&
		negative != same:
		if same != nil {
			// The batch at the price takes the debt and the goods; two batches never share a price.
			debt, err := numeric(negative.quantity, 4)
			if err != nil {
				return pgtype.UUID{}, err
			}
			if err := q.TopUpBatch(ctx, db.TopUpBatchParams{ID: same.id, Quantity: debt, Now: ts(now)}); err != nil {
				return pgtype.UUID{}, fmt.Errorf("stock: carry the debt over: %w", err)
			}
			if err := q.DeleteBatch(ctx, negative.id); err != nil {
				return pgtype.UUID{}, fmt.Errorf("stock: remove the paid batch: %w", err)
			}
			if err := q.TopUpBatch(ctx, db.TopUpBatchParams{ID: same.id, Quantity: qn, Now: ts(now)}); err != nil {
				return pgtype.UUID{}, fmt.Errorf("stock: top the batch up: %w", err)
			}
		} else if err := q.RepriceBatch(ctx, db.RepriceBatchParams{ID: negative.id, UnitPrice: pn, InternalPrice: in,
			MadePrice: mn, UnitVat: vn, MadeVat: mvn, Quantity: qn, Now: ts(now)}); err != nil {
			return pgtype.UUID{}, fmt.Errorf("stock: pay the debt: %w", err)
		}
	case same != nil:
		if err := q.TopUpBatch(ctx, db.TopUpBatchParams{ID: same.id, Quantity: qn, Now: ts(now)}); err != nil {
			return pgtype.UUID{}, fmt.Errorf("stock: top the batch up: %w", err)
		}
	default:
		if _, err := q.InsertBatch(ctx, db.InsertBatchParams{PointID: m.PointID, ProductID: m.ProductID, UnitPrice: pn,
			InternalPrice: in, IsInternal: fromPoint, MadePrice: mn, UnitVat: vn, MadeVat: mvn, Quantity: qn, Now: ts(now)}); err != nil {
			return pgtype.UUID{}, fmt.Errorf("stock: create the batch: %w", err)
		}
	}
	fromPoints := decimal.Zero
	if fromPoint {
		fromPoints = w.amount
	}
	return record(ctx, q, m, quantity, w, fromPoints, now)
}

// Take takes goods out of a product's stock at a point, oldest batch first by when it was created.
// Each batch gives what it has; one given out exactly or beyond is removed, except the batch with the
// latest arrival, which holds the last price and stays at zero, and an empty one is passed over. The
// last batch gives whatever remains and may go negative. A product the point never had is taken from
// a new batch at a price of zero. Each change of a batch is one statement on the locked rows. It
// writes the movement, with the quantity and amount negative, and answers what was taken, batch by
// batch, and the movement's id. See docs/operations/stock/balances.md#deduction-walks-batches-oldest-first.
func Take(ctx context.Context, q *db.Queries, m Move, quantity decimal.Decimal,
	now time.Time) ([]Taken, pgtype.UUID, error) {
	quantity, m.Day = quantity.Round(4), dateOf(m.Day)
	if !quantity.IsPositive() {
		return nil, pgtype.UUID{}, fmt.Errorf("stock: goods leave above zero, not %s", quantity)
	}
	if err := checkDay(ctx, q, m); err != nil {
		return nil, pgtype.UUID{}, err
	}
	batches, err := lockBatches(ctx, q, m.PointID, m.ProductID)
	if err != nil {
		return nil, pgtype.UUID{}, err
	}
	var taken []Taken
	if len(batches) == 0 {
		// Never had: a batch at a price of zero goes below zero; the first supply gives it its price.
		neg, err := numeric(quantity.Neg(), 4)
		if err != nil {
			return nil, pgtype.UUID{}, err
		}
		zero, err := numeric(decimal.Zero, 6)
		if err != nil {
			return nil, pgtype.UUID{}, err
		}
		id, err := q.InsertBatch(ctx, db.InsertBatchParams{PointID: m.PointID, ProductID: m.ProductID,
			UnitPrice: zero, Quantity: neg, Now: ts(now)})
		if err != nil {
			return nil, pgtype.UUID{}, fmt.Errorf("stock: create the batch: %w", err)
		}
		// Nothing came in: the batch holds no last price until the first arrival.
		if err := q.SetBatchLastIn(ctx, db.SetBatchLastInParams{ID: id, LastIn: ts(noArrival), Now: ts(now)}); err != nil {
			return nil, pgtype.UUID{}, fmt.Errorf("stock: mark the batch as no arrival: %w", err)
		}
		taken = append(taken, Taken{Quantity: quantity, UnitPrice: decimal.Zero})
	} else {
		// The batch of the last price: the latest arrival, a tie going to the batch created last, as
		// LastPrice reads it.
		holder := batches[0]
		for _, b := range batches[1:] {
			if !b.lastIn.Before(holder.lastIn) {
				holder = b
			}
		}
		remaining := quantity
		for i, b := range batches {
			if !remaining.IsPositive() {
				break
			}
			give := remaining
			last := i == len(batches)-1
			if !last {
				if !b.quantity.IsPositive() {
					continue
				}
				if b.quantity.LessThan(give) {
					give = b.quantity
				}
			}
			n, err := numeric(give, 4)
			if err != nil {
				return nil, pgtype.UUID{}, err
			}
			if !last && give.Equal(b.quantity) && b.id != holder.id {
				err = q.DeleteBatch(ctx, b.id)
			} else {
				err = q.TakeFromBatch(ctx, db.TakeFromBatchParams{ID: b.id, Quantity: n, Now: ts(now)})
			}
			if err != nil {
				return nil, pgtype.UUID{}, fmt.Errorf("stock: take from the batch: %w", err)
			}
			taken = append(taken, Taken{Quantity: give, UnitPrice: b.price, InternalPrice: b.internal,
				FromPoint: b.fromPoint, MadePrice: b.made, UnitVAT: b.vat, MadeVAT: b.madeVAT})
			remaining = remaining.Sub(give)
		}
	}
	fromPoints := decimal.Zero
	for _, t := range taken {
		if t.FromPoint {
			fromPoints = fromPoints.Add(t.Quantity.Mul(t.UnitPrice))
		}
	}
	// A batch of goods from an own point that goes below zero counts its deficit as such goods too: what was
	// taken is sold or used as goods from the point until a supply pays the debt into the point's own.
	id, err := record(ctx, q, m, quantity.Neg(), costOf(taken).neg(), fromPoints.Neg(), now)
	if err != nil {
		return nil, pgtype.UUID{}, err
	}
	return taken, id, nil
}

// madeOfTaken is what the goods taken really cost: those from own points, and those made or converted of them
// (#1336), at what they cost the points that made them, the rest at their price. Goods received before from an own
// point have one price and count at it beside the others: the profit in it is taken off with their own shipment. It
// is nil when nothing taken has both prices (#1313).
func madeOfTaken(taken []Taken) *decimal.Decimal {
	sum, known := decimal.Zero, false
	for _, t := range taken {
		price := t.UnitPrice
		if t.MadePrice != nil {
			known, price = true, *t.MadePrice
		}
		sum = sum.Add(t.Quantity.Mul(price))
	}
	if !known {
		return nil
	}
	return &sum
}

// madeInto is what a quantity made or converted of the goods taken really cost, beside the amount it comes in at:
// nil when that is not known, or is the amount itself with the same VAT in it, so goods with one cost stay one batch
// (#1336).
func madeInto(taken []Taken, quantity, amount decimal.Decimal) *Made {
	w := costOf(taken)
	if w.made == nil || !quantity.IsPositive() ||
		w.made.Round(4).Equal(amount.Round(4)) && w.madeVAT.Round(4).Equal(w.vat.Round(4)) {
		return nil
	}
	p := w.per(quantity)
	return &Made{Price: *p.made, Amount: w.made.Round(4), UnitVAT: p.madeVAT, VATAmount: w.madeVAT.Round(4)}
}

// withVATOf marks a move that brings in what a quantity was made or converted of: it carries the VAT of the goods taken
// (#1320).
func (m Move) withVATOf(taken []Taken, quantity decimal.Decimal) Move {
	m.VATAmount = costOf(taken).vat.Round(4)
	m.UnitVAT = unitPrice(quantity, m.VATAmount)
	return m
}

// LastPrice is the last price of a product at a point: the price of the batch goods last came into,
// which is never removed, so it stays when nothing is left. ok is false when the point never had it.
// See docs/operations/stock/balances.md#the-last-price.
func LastPrice(ctx context.Context, q *db.Queries, point, product pgtype.UUID) (decimal.Decimal, bool, error) {
	p, err := q.StockLastPrice(ctx, db.StockLastPriceParams{PointID: point, ProductID: product})
	if errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, false, nil
	}
	if err != nil {
		return decimal.Zero, false, fmt.Errorf("stock: read the last price: %w", err)
	}
	d, err := decimal.NewFromString(p)
	if err != nil {
		return decimal.Zero, false, fmt.Errorf("stock: the last price %q: %w", p, err)
	}
	return d, true, nil
}
