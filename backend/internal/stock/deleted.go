package stock

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The stock of a deleted card is not moved again (#1392): a refund gives the money back and returns nothing to stock,
// and a supply, a conversion or an order to stock that holds such a card is not cancelled. See
// docs/operations/catalog/product.md#deleting-a-card.

var (
	// ErrRefundCardDeleted is the reason of an OrderProductsError: goods of a deleted card come back into stock.
	ErrRefundCardDeleted = errors.New("stock: a card of the refund is deleted; nothing of it comes back into stock")
	// ErrSupplyCardDeleted is returned for cancelling a supply of a deleted card.
	ErrSupplyCardDeleted = errors.New("stock: the card of the supply is deleted; the supply is not cancelled")
	// ErrConversionCardDeleted is the reason of an OrderProductsError: cancelling a conversion of a deleted card.
	ErrConversionCardDeleted = errors.New("stock: a card of the conversion is deleted; it is not cancelled")
	// ErrOrderCardDeleted is the reason of an OrderProductsError: cancelling a completed order to stock that made or
	// took a deleted card.
	ErrOrderCardDeleted = errors.New("stock: a card of the order is deleted; the order is not cancelled")
)

// holdRecipes keeps the recipes of the products, and what goes with them, as they are until the transaction ends: both
// are saved with the product's row locked. So nothing an order is about to take is taken out of them and deleted
// meanwhile, which would leave a balance of a deleted card.
func holdRecipes(ctx context.Context, q *db.Queries, products []pgtype.UUID) error {
	if _, err := q.CardsOfHistory(ctx, products); err != nil {
		return fmt.Errorf("stock: hold the recipes: %w", err)
	}
	return nil
}

// notDeleted refuses, by the reason given and naming them, when any of the cards is deleted. In a write those that are
// not stay so until it ends.
func notDeleted(ctx context.Context, q *db.Queries, ids []pgtype.UUID, reason error) error {
	if len(ids) == 0 {
		return nil
	}
	cards, err := q.CardsOfHistory(ctx, ids)
	if err != nil {
		return fmt.Errorf("stock: read the cards: %w", err)
	}
	var deleted []NamedProduct
	for _, c := range cards {
		if c.Deleted {
			deleted = append(deleted, namedProduct(c.ID, c.Name))
		}
	}
	if len(deleted) > 0 {
		return &OrderProductsError{Reason: reason, Products: sortedNamed(deleted)}
	}
	return nil
}
