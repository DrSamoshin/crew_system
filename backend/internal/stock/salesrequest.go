package stock

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A guest's request accepted with the sales feature (#1126): its order is written paid, as every guest's order,
// and is in progress in Sales. A request paid when it was written down passes its method and its day on; one not
// yet paid is paid on accepting, with the method asked then, on the asked point's day, and the request is marked
// paid with it. The order carries the guest, the day needed, the delivery price, the comment and the lines at the
// prices they were added at. See docs/operations/transfers/requests.md#a-guests-request and
// docs/operations/selling/order.md#a-guest-pays-first.

// saleOrderFromRequest writes the order of a guest's request being accepted, on day, paid with the request's
// method or, when it has none, with method.
func saleOrderFromRequest(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change,
	r db.LockRequestToOrderRow, method string, day, now time.Time) error {
	if err := pointShips(ctx, q, r.PointID); err != nil {
		return err
	}
	paidOn := r.PaidOn.Time
	if r.PaymentMethod != "" {
		method = r.PaymentMethod
	} else {
		if !paymentMethods[method] {
			return ErrRequestPaymentMethod
		}
		paidOn = day
		if err := q.SetRequestPaid(ctx, db.SetRequestPaidParams{PaymentMethod: textOf(method),
			PaidOn: pgtype.Date{Time: day, Valid: true}, Now: ts(now), ID: r.ID}); err != nil {
			return fmt.Errorf("stock: mark the request paid: %w", err)
		}
		if err := change.Updated("requests", r.ID, audit.Fields{"payment_method": nil, "paid_on": nil},
			audit.Fields{"payment_method": method, "paid_on": day.Format(time.DateOnly)}); err != nil {
			return err
		}
	}
	rows, err := q.RequestLines(ctx, []pgtype.UUID{r.ID})
	if err != nil {
		return fmt.Errorf("stock: read the lines: %w", err)
	}
	lines := make([]saleLine, 0, len(rows))
	for _, l := range rows {
		card, err := q.SaleProduct(ctx, db.SaleProductParams{OrgID: s.OrgID, ID: l.ProductID})
		if err != nil {
			return fmt.Errorf("stock: read the card: %w", err)
		}
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return err
		}
		// A guest's line keeps the price it was added at; one without a price is never written as free.
		if l.UnitPrice == "" {
			return ErrRequestNoPrice
		}
		price, err := parseDec(l.UnitPrice)
		if err != nil {
			return err
		}
		lines = append(lines, saleLine{card: card, quantity: quantity, price: price,
			gross: price.Mul(quantity).Div(perPriceUnit(card.BaseUnit)),
			total: lineWorth(price, quantity, card.BaseUnit)})
	}
	delivery := decimal.Zero
	if r.DeliveryPrice != "" {
		if delivery, err = parseDec(r.DeliveryPrice); err != nil {
			return err
		}
	}
	w := saleWrite{kind: OrderTypeShipment, method: method, day: day, paidOn: paidOn,
		delivery: &SaleDelivery{Name: r.GuestName, Phone: r.GuestPhone, Address: r.GuestAddress,
			NeededOn: r.NeededOn.Time},
		deliveryPrice: delivery, lines: lines, comment: r.Comment, requestID: r.ID}
	_, _, err = writeSaleOrder(ctx, q, s, change, r.PointID, w, now)
	return err
}
