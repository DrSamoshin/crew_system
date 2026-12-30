package stock

import "context"

// Consumables in stock, the consumables feature (#1105): a card with the mark Consumable — a cup, a lid, a
// napkin — lives in stock as an ingredient does: it is supplied, counted, kept within limits and asked
// for, requested and shipped between points. It is never converted, and an order to stock never makes it.
// See docs/operations/catalog/consumables.md#a-mark-of-its-own.

type consumablesKey struct{}

// WithConsumables marks a request made while the consumables feature is on. The server sets it on every
// request once the feature is on, so every place that asks whether a card is kept in stock answers alike.
func WithConsumables(ctx context.Context) context.Context {
	return context.WithValue(ctx, consumablesKey{}, true)
}

// consumablesOn reports whether consumables are kept in stock.
func consumablesOn(ctx context.Context) bool {
	on, _ := ctx.Value(consumablesKey{}).(bool)
	return on
}

// stocked says whether a card is kept in stock: an ingredient, or a consumable with the feature.
func stocked(ctx context.Context, ingredient, consumable bool) bool {
	return ingredient || (consumable && consumablesOn(ctx))
}
