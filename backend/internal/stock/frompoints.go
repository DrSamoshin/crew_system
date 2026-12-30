package stock

import (
	"context"

	"github.com/shopspring/decimal"
)

// Goods from own points (#1149, the sales feature): a batch and a movement remember that goods came from another
// point of the organisation, so the month report tells goods from own points from ingredients. A shipment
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
