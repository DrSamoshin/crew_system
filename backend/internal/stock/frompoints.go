package stock

import (
	"context"

	"github.com/shopspring/decimal"
)

// Goods from own points (#1149, the sales feature): a batch and a movement remember that goods came from another
// point of the organisation, so the profit of a month tells goods from own points from ingredients. A shipment
// accepted by a point puts its goods into batches that are is_internal, apart from the point's own goods at the
// same price; every movement that takes from or puts into such batches keeps that part of its amount in
// internal_amount, with the same sign. What a point makes or converts of them comes into its own batches.
// Cancelling a completed order to stock or a conversion puts the goods back as it took them, the part from own
// points included. With the feature off batches and movements are written as before. See
// docs/operations/economics/costs.md#between-own-points and docs/operations/stock/stock-movements.md.

type salesKey struct{}

// WithSales marks a request made while the sales feature is on. The server sets it on every request once the
// feature is on, so every movement records goods from own points alike.
func WithSales(ctx context.Context) context.Context {
	return context.WithValue(ctx, salesKey{}, true)
}

// salesOn reports whether batches and movements remember goods from own points.
func salesOn(ctx context.Context) bool {
	on, _ := ctx.Value(salesKey{}).(bool)
	return on
}

type economicsKey struct{}

// WithEconomics marks a request made while the month_economics feature is on: goods from own points keep both
// prices, the one they were received at and what they really cost the point that made them (#1313). A batch has
// the second in made_price and a movement in made_amount; it goes with the goods when they are sent on to another
// own point and comes back with a refund or a cancellation. What a point makes or converts of such goods is its own
// and keeps, beside its cost at the point, what it really cost (#1336). It needs the sales feature (WithSales):
// without it goods from own points have no batches of their own. See
// docs/operations/economics/point-economics.md#two-blocks-with-the-same-lines.
func WithEconomics(ctx context.Context) context.Context {
	return context.WithValue(ctx, economicsKey{}, true)
}

// economicsOn reports whether goods from own points keep both prices.
func economicsOn(ctx context.Context) bool {
	on, _ := ctx.Value(economicsKey{}).(bool)
	return on
}

// optionalDec reads a nullable number as a query answers it, empty for none.
func optionalDec(s string) (*decimal.Decimal, error) {
	if s == "" {
		return nil, nil
	}
	d, err := parseDec(s)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// splitBack divides what a movement took between the point's own goods and goods from own points, by the part
// of its amount from own points: the quantity in the same proportion as the amount, both at its unit price.
// It answers the quantity and amount of each part; without that part the whole is own.
func splitBack(quantity, amount, fromPoints decimal.Decimal) (ownQty, ownAmount, pointQty, pointAmount decimal.Decimal) {
	if fromPoints.IsZero() || amount.IsZero() {
		return quantity, amount, decimal.Zero, decimal.Zero
	}
	pointQty = quantity.Mul(fromPoints).Div(amount).Round(4)
	if pointQty.Abs().GreaterThan(quantity.Abs()) {
		pointQty = quantity
	}
	return quantity.Sub(pointQty), amount.Sub(fromPoints), pointQty, fromPoints
}
