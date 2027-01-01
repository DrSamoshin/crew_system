package stock

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The VAT in what is in stock (#1320, the vat feature): a supply is entered with the rate of its price, and a batch and
// a movement keep the VAT in their price, so two supplies at one price with different rates are two batches. What leaves
// takes the VAT of the batches walked, what a refund or a cancellation returns brings it back, and what is made or
// converted carries the VAT of what it was made of. Between own points there is no VAT: goods from an own point have none
// in their price there, while the VAT in what they really cost (Made) stays with that cost, for the organisation. No rate
// is entered while the feature is off, so every VAT is then zero and batches are told apart as before. See
// docs/operations/economics/point-economics.md#vat.

type vatKey struct{}

// WithVAT marks a request made while the vat feature is on: the batches of a product answer the rate a correction of
// their price starts from, a guest's line keeps the rate it was sold with (#1321), and the sums of Stock say whether VAT
// is paid (#1357).
func WithVAT(ctx context.Context) context.Context {
	return context.WithValue(ctx, vatKey{}, true)
}

func vatOn(ctx context.Context) bool {
	on, _ := ctx.Value(vatKey{}).(bool)
	return on
}

var hundred = decimal.NewFromInt(100)

// vatIn is the VAT within a sum entered with it, zero without a rate.
func vatIn(sum decimal.Decimal, rate *decimal.Decimal) decimal.Decimal {
	return economics.VATWithin(sum, rate)
}

// worth is what a quantity a movement moves cost: its amount with the VAT in it, and what it really cost, nil when not
// known, with the VAT in that.
type worth struct {
	amount, vat decimal.Decimal
	made        *decimal.Decimal
	madeVAT     decimal.Decimal
	// rate is the one a supply was entered with: the VAT in its batch's price is by it, not by the rounded amounts.
	rate *decimal.Decimal
}

// readWorth reads the figures of a movement as a query answers them.
func readWorth(amount, vat, made, madeVAT string) (worth, error) {
	var w worth
	var err error
	if w.amount, err = parseDec(amount); err != nil {
		return w, err
	}
	if w.vat, err = parseDec(vat); err != nil {
		return w, err
	}
	if w.made, err = optionalDec(made); err != nil || w.made == nil {
		return w, err
	}
	w.madeVAT, err = parseDec(madeVAT)
	return w, err
}

// neg is the same with the opposite sign.
func (w worth) neg() worth {
	out := worth{amount: w.amount.Neg(), vat: w.vat.Neg(), madeVAT: w.madeVAT.Neg()}
	if w.made != nil {
		d := w.made.Neg()
		out.made = &d
	}
	return out
}

// prices are what a base unit of a batch costs: the figures that tell the batches of a product apart beside the
// internal price and whose goods they are.
type prices struct {
	price, vat decimal.Decimal
	// made is made_price: what a base unit of goods from an own point, or of goods made of them (#1336), really cost,
	// nil when not known (#1313); madeVAT is the VAT in it.
	made    *decimal.Decimal
	madeVAT decimal.Decimal
}

// per is what a base unit of the quantity cost.
func (w worth) per(quantity decimal.Decimal) prices {
	p := prices{price: unitPrice(quantity, w.amount), vat: unitPrice(quantity, w.vat)}
	if w.rate != nil {
		p.vat = vatIn(p.price, w.rate).Round(6)
	}
	if w.made != nil {
		d := unitPrice(quantity, *w.made)
		p.made, p.madeVAT = &d, unitPrice(quantity, w.madeVAT)
	}
	return p
}

// same says the prices are equal, VAT included.
func (p prices) same(o prices) bool {
	return p.price.Equal(o.price) && p.vat.Equal(o.vat) && samePrice(p.made, o.made) && p.madeVAT.Equal(o.madeVAT)
}

// comeTo reports whether the prices make what a movement's quantity cost, within what rounding can move it.
func (p prices) comeTo(quantity decimal.Decimal, w worth) bool {
	return makes(quantity, p.price, w.amount) && makesVAT(quantity, p.vat, w.vat) && madeAt(quantity, p.made, w.made) &&
		makesVAT(quantity, p.madeVAT, w.madeVAT)
}

// away is how far the prices stand from others read from a movement (#1336).
func (p prices) away(o prices) decimal.Decimal {
	d := p.price.Sub(o.price).Abs().Add(p.vat.Sub(o.vat).Abs())
	if p.made != nil && o.made != nil {
		d = d.Add(p.made.Sub(*o.made).Abs()).Add(p.madeVAT.Sub(o.madeVAT).Abs())
	}
	return d
}

// stored are the prices as the database takes them.
func (p prices) stored() (price, vat, made, madeVAT pgtype.Numeric, err error) {
	if price, err = numeric(p.price, 6); err != nil {
		return
	}
	if vat, err = numeric(p.vat, 6); err != nil {
		return
	}
	if made, err = optional(p.made); err != nil {
		return
	}
	madeVAT, err = numeric(p.madeVAT, 6)
	return
}

// makesVAT is makes for the VAT in a price, which is rounded after the price is: twice the slack.
func makesVAT(quantity, unit, vat decimal.Decimal) bool {
	slack := quantity.Abs().Mul(decimal.New(1, -6)).Add(decimal.New(1, -4))
	return quantity.Mul(unit).Sub(vat).Abs().LessThanOrEqual(slack)
}

// costOf is what the goods taken cost, with the VAT in it, and what they really cost.
func costOf(taken []Taken) worth {
	w := worth{made: madeOfTaken(taken)}
	for _, t := range taken {
		w.amount = w.amount.Add(t.Quantity.Mul(t.UnitPrice))
		w.vat = w.vat.Add(t.Quantity.Mul(t.UnitVAT))
		if w.made == nil {
			continue
		}
		if t.MadePrice != nil {
			w.madeVAT = w.madeVAT.Add(t.Quantity.Mul(t.MadeVAT))
		} else {
			w.madeVAT = w.madeVAT.Add(t.Quantity.Mul(t.UnitVAT))
		}
	}
	return w
}

// splitMadeVAT divides the VAT in what a movement took really cost between the point's own goods and goods from own
// points, after splitMade divided that cost. A part at its price has the VAT of that price, none for goods from own
// points. When both parts have a cost of their own a batch still there at one of them says its VAT, else they share it by
// their costs. The parts make the sum, neither below zero.
func splitMadeVAT(batches []batch, own, point worth, ownQty, pointQty, madeVAT decimal.Decimal) (ownVAT,
	pointVAT decimal.Decimal) {
	switch {
	case own.made == nil && point.made == nil:
		return decimal.Zero, decimal.Zero
	case own.made == nil:
		return decimal.Zero, decimal.Max(madeVAT.Sub(own.vat), decimal.Zero)
	case point.made == nil:
		return madeVAT, decimal.Zero
	}
	for _, b := range batches {
		part, quantity := own, ownQty
		if b.fromPoint {
			part, quantity = point, pointQty
		}
		if b.made == nil || !makes(quantity, b.price, part.amount) || !madeAt(quantity, b.made, part.made) {
			continue
		}
		v := decimal.Min(quantity.Mul(b.madeVAT).Round(4), madeVAT)
		if b.fromPoint {
			return madeVAT.Sub(v), v
		}
		return v, madeVAT.Sub(v)
	}
	sum := own.made.Add(*point.made)
	if sum.IsZero() {
		return madeVAT, decimal.Zero
	}
	v := madeVAT.Mul(*point.made).Div(sum).Round(4)
	return madeVAT.Sub(v), v
}

// madeAtItsPrice answers the VAT in what the point's own part of a movement really cost, when that part was made of goods
// from own points and cost its price, so only the VAT tells it from goods bought, which splitMade takes it for. The
// batches still there say so: one of the point's own and one of goods from own points make the whole VAT between them,
// and no bought goods do.
func madeAtItsPrice(batches []batch, own, point worth, ownQty, pointQty, madeVAT decimal.Decimal) (decimal.Decimal, bool) {
	if own.made != nil || point.made == nil {
		return decimal.Zero, false
	}
	// left says goods from own points that are there have the rest of the VAT.
	left := func(ownVAT decimal.Decimal) bool {
		part := worth{amount: point.amount, made: point.made, madeVAT: madeVAT.Sub(ownVAT)}
		for i := range batches {
			if batches[i].fromPoint && batches[i].comeTo(pointQty, part) {
				return true
			}
		}
		return false
	}
	if left(own.vat) {
		return decimal.Zero, false
	}
	for i := range batches {
		b := &batches[i]
		if b.fromPoint || b.made == nil {
			continue
		}
		v := ownQty.Mul(b.madeVAT).Round(4)
		if b.comeTo(ownQty, worth{amount: own.amount, vat: own.vat, made: &own.amount, madeVAT: v}) && left(v) {
			return v, true
		}
	}
	return decimal.Zero, false
}

// offers reads the rate the organisation offers on a day, nil when it does not pay VAT then.
func offers(ctx context.Context, conn db.DBTX, orgID pgtype.UUID) (func(day time.Time) *decimal.Decimal, error) {
	changes, err := economics.VATChanges(ctx, conn, orgID)
	if err != nil {
		return nil, err
	}
	return func(day time.Time) *decimal.Decimal { return economics.OfferedOn(changes, day) }, nil
}

// paysVATNow says whether the organisation pays VAT in the point's current month, for whoever sees its sums (#1357); nil
// while the feature is off. The caller checks point.prices.view. See docs/web/stock.md#balances.
func paysVATNow(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID,
	now time.Time) (*bool, error) {
	if !vatOn(ctx) {
		return nil, nil
	}
	day, err := pointToday(ctx, q, s, pointID, now)
	if err != nil {
		return nil, err
	}
	rate, err := economics.RateOn(ctx, q, s.OrgID, day)
	if err != nil {
		return nil, err
	}
	pays := rate != nil
	return &pays, nil
}

// lineRate is the rate a guest's line is sold with: the product's own, or the organisation's while the product follows it;
// nil when the organisation pays no VAT on the day of the income, which has offered nil.
func lineRate(card db.SaleProductRow, offered *decimal.Decimal) (*decimal.Decimal, error) {
	if offered == nil {
		return nil, nil
	}
	own, err := economics.ReadRate(card.VatRate)
	if err != nil || own != nil {
		return own, err
	}
	return offered, nil
}

// batchRate is the rate of the VAT in a batch's price, which keeps the VAT and not the rate: the one offered when it makes
// that VAT, else the plainest that does. Of what was made it is what its ingredients' rates come to. A price of zero says
// nothing, so it is the one offered.
func batchRate(price, vat, offered decimal.Decimal) decimal.Decimal {
	made := func(rate decimal.Decimal) bool { return vatIn(price, &rate).Round(6).Equal(vat) }
	if made(offered) || !price.GreaterThan(vat) {
		return offered
	}
	rate := decimal.Min(vat.Mul(hundred).Div(price.Sub(vat)), hundred)
	for places := int32(0); places < 2; places++ {
		if r := rate.Round(places); made(r) {
			return r
		}
	}
	return rate.Round(2)
}
