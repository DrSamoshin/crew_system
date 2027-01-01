package stock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What a guest pays for an order to ship: the external prices of its lines, the delivery price and the ways of paying.
// See docs/operations/transfers/shipment-and-receipt.md#delivery-to-a-guest.

// The ways a guest pays.
var paymentMethods = map[string]bool{"cash": true, "card": true, "transfer": true}

var (
	// ErrRequestDeliveryPrice is returned for a delivery price that is not zero or more with up to two
	// decimals.
	ErrRequestDeliveryPrice = errors.New("stock: a delivery price is zero or more with up to two decimals")
	// ErrRequestNoPrice is returned for a line of a product with no external price at the point.
	ErrRequestNoPrice = errors.New("stock: a product with no external price at the point is not offered")
	// ErrRequestPaymentMethod is returned for a way of paying that is not cash, card or transfer.
	ErrRequestPaymentMethod = errors.New("stock: a guest pays in cash, by card or by transfer")
)

// lineWorth is what a guest's line is worth: the price of a kilogram, litre or piece times the quantity
// in them, rounded half up to cents.
func lineWorth(price, quantity decimal.Decimal, base string) decimal.Decimal {
	return price.Mul(quantity).Div(perPriceUnit(base)).Round(2)
}

// guestPrices answers the external price in force at the point on the day of each product of the lines
// not in kept, refusing one with none; those in kept keep the price they were added at.
func guestPrices(ctx context.Context, q *db.Queries, pointID pgtype.UUID, day time.Time, lines []RequestLineDraft,
	kept map[pgtype.UUID]decimal.Decimal) (map[pgtype.UUID]decimal.Decimal, error) {
	out := map[pgtype.UUID]decimal.Decimal{}
	for _, l := range lines {
		if price, ok := kept[l.ProductID]; ok {
			out[l.ProductID] = price
			continue
		}
		row, err := q.ProductPointPriceInForce(ctx, db.ProductPointPriceInForceParams{ProductID: l.ProductID,
			PointID: pointID, Kind: "external", Day: pgtype.Date{Time: day, Valid: true}})
		if errors.Is(err, pgx.ErrNoRows) || err == nil && row.Price == "" {
			return nil, ErrRequestNoPrice
		}
		if err != nil {
			return nil, fmt.Errorf("stock: read the external price: %w", err)
		}
		price, err := parseDec(row.Price)
		if err != nil {
			return nil, err
		}
		out[l.ProductID] = price
	}
	return out, nil
}
