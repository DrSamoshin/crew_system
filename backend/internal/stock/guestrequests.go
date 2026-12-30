package stock

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A guest's request (#807, the shipments feature): a member of staff writes it down at the asked point,
// with point.stock.edit there — the guest's name, telephone and address, a comment, the delivery price
// and lines priced at the point's external price when added. It is a wish and is never paid (#924): the
// payment is the order's, when it is completed. The point that wrote it down changes or cancels it while it
// is new. See docs/operations/transfers/requests.md#a-guests-request.
//
// With the sales feature (#1126) it is written down, changed, cancelled, accepted and declined with
// point.sales.edit instead, and it may be paid at once — a method, on the asked point's day — or when it is
// accepted, its order written paid in Sales. A paid one is not changed, declined or cancelled: it is accepted.

// The operationIds of a guest's request's writes, recorded as their actions.
const (
	ActionCreateGuestRequest = "createGuestRequest"
	ActionChangeGuestRequest = "changeGuestRequest"
)

// The ways a guest pays.
var paymentMethods = map[string]bool{"cash": true, "card": true, "transfer": true}

var (
	// ErrRequestGuest is returned for a guest's name, telephone or address that is empty or too long:
	// up to 100, 30 and 300 characters.
	ErrRequestGuest = errors.New("stock: a guest's request has a name, a telephone and an address")
	// ErrRequestDeliveryPrice is returned for a delivery price that is not zero or more with up to two
	// decimals.
	ErrRequestDeliveryPrice = errors.New("stock: a delivery price is zero or more with up to two decimals")
	// ErrRequestNoPrice is returned for a line of a product with no external price at the point.
	ErrRequestNoPrice = errors.New("stock: a product with no external price at the point is not offered")
	// ErrRequestPaymentMethod is returned for a way of paying that is not cash, card or transfer.
	ErrRequestPaymentMethod = errors.New("stock: a guest pays in cash, by card or by transfer")
	// ErrRequestPaid is returned for changing, declining or cancelling a guest's request that is paid (#1126).
	ErrRequestPaid = errors.New("stock: a paid request is not changed, declined or cancelled; it is accepted")
)

// GuestDraft is a guest's request as it is written down: the guest, the delivery price, the day, a
// comment and the lines; with the sales feature the method it is paid with at once, none when it is not.
type GuestDraft struct {
	PaymentMethod string
	Name          string
	Phone         string
	Address       string
	DeliveryPrice string
	NeededOn      time.Time
	Comment       string
	Lines         []RequestLineDraft
}

// GuestProduct is a product a guest is offered at a point: kept in stock, shown, with its external
// price of a kilogram, litre or piece in force there today.
type GuestProduct struct {
	ID       pgtype.UUID
	Name     string
	BaseUnit string
	Price    string
}

// lineWorth is what a guest's line is worth: the price of a kilogram, litre or piece times the quantity
// in them, rounded half up to cents.
func lineWorth(price, quantity decimal.Decimal, base string) decimal.Decimal {
	return price.Mul(quantity).Div(perPriceUnit(base)).Round(2)
}

// checkGuest refuses an empty or too long name, telephone or address, and a delivery price that is not
// zero or more with up to two decimals. It answers the delivery price.
func checkGuest(d GuestDraft) (decimal.Decimal, error) {
	for _, f := range []struct {
		value string
		max   int
	}{{d.Name, 100}, {d.Phone, 30}, {d.Address, 300}} {
		if n := utf8.RuneCountInString(f.value); strings.TrimSpace(f.value) == "" || n > f.max {
			return decimal.Decimal{}, ErrRequestGuest
		}
	}
	price, ok := number(d.DeliveryPrice, 2, 8, false)
	if !ok {
		return decimal.Decimal{}, ErrRequestDeliveryPrice
	}
	return price, checkComment(d.Comment)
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

// guestDraftOf is the draft as the audit log records the request.
func guestDraftOf(pointID pgtype.UUID, d GuestDraft) map[string]any {
	out := requestDraftOf(RequestDraft{NeededOn: d.NeededOn, Comment: d.Comment, Lines: d.Lines})
	out["point_id"], out["guest_name"], out["guest_phone"], out["guest_address"] = pointID, d.Name, d.Phone, d.Address
	out["delivery_price"] = d.DeliveryPrice
	if d.PaymentMethod != "" {
		out["payment_method"] = d.PaymentMethod
	}
	return out
}

// GuestProducts answers the products a guest is offered at the point, by name, to whoever holds
// point.stock.edit there — with the sales feature point.sales.edit instead — without catalog.view or
// prices.view: an external price is known to everybody.
func GuestProducts(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID,
	now time.Time) ([]GuestProduct, error) {
	if _, err := guestRequestRights(ctx, s, pointID); err != nil {
		return nil, err
	}
	q := db.New(conn)
	today, err := pointToday(ctx, q, s, pointID, now)
	if err != nil {
		return nil, err
	}
	rows, err := q.GuestProducts(ctx, db.GuestProductsParams{PointID: pointID, Day: pgtype.Date{Time: today, Valid: true},
		OrgID: s.OrgID})
	if err != nil {
		return nil, fmt.Errorf("stock: read the products offered: %w", err)
	}
	out := make([]GuestProduct, 0, len(rows))
	for _, r := range rows {
		price, err := parseDec(r.Price)
		if err != nil {
			return nil, err
		}
		out = append(out, GuestProduct{ID: r.ID, Name: r.Name, BaseUnit: r.BaseUnit, Price: price.StringFixed(2)})
	}
	return out, nil
}

// CreateGuestRequest writes down a guest's request at the point that is asked, which has the order type
// Shipment: new, its lines priced at the point's external price today. With the sales feature it is paid at
// once when a method is given, on the point's today; without it no method is kept. It needs point.stock.edit —
// with the sales feature point.sales.edit instead — at the point and is recorded.
func CreateGuestRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID,
	d GuestDraft, now time.Time) (Request, error) {
	g, err := guestRequestRights(ctx, s, pointID)
	if err != nil {
		return Request{}, err
	}
	if !salesOn(ctx) {
		d.PaymentMethod = ""
	}
	if d.PaymentMethod != "" && !paymentMethods[d.PaymentMethod] {
		return Request{}, ErrRequestPaymentMethod
	}
	op := audit.Operation{Action: ActionCreateGuestRequest, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: guestDraftOf(pointID, d)}
	var out Request
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		delivery, err := checkGuest(d)
		if err != nil {
			return err
		}
		if err := pointShips(ctx, q, pointID); err != nil {
			return err
		}
		quantities, err := requestLines(ctx, q, s, d.Lines)
		if err != nil {
			return err
		}
		prices, err := guestPrices(ctx, q, pointID, today, d.Lines, nil)
		if err != nil {
			return err
		}
		dp, err := numeric(delivery, 2)
		if err != nil {
			return err
		}
		neededOn := dateOf(d.NeededOn)
		params := db.InsertGuestRequestParams{PointID: pointID, GuestName: textOf(d.Name),
			GuestPhone: textOf(d.Phone), GuestAddress: textOf(d.Address), DeliveryPrice: dp,
			NeededOn: pgtype.Date{Time: neededOn, Valid: true},
			Comment:  textOf(d.Comment), CreatedBy: s.UserID, Now: ts(now)}
		if d.PaymentMethod != "" {
			params.PaymentMethod, params.PaidOn = textOf(d.PaymentMethod), pgtype.Date{Time: today, Valid: true}
		}
		id, err := q.InsertGuestRequest(ctx, params)
		if err != nil {
			return fmt.Errorf("stock: write the request: %w", err)
		}
		change.Target("requests", id)
		created := audit.Fields{"point_id": pointID, "customer": "guest", "guest_name": d.Name,
			"guest_phone": d.Phone, "guest_address": d.Address, "delivery_price": delivery.StringFixed(2),
			"needed_on": neededOn.Format(time.DateOnly), "status": RequestNew, "created_by": s.UserID}
		if d.Comment != "" {
			created["comment"] = d.Comment
		}
		if d.PaymentMethod != "" {
			created["payment_method"], created["paid_on"] = d.PaymentMethod, today.Format(time.DateOnly)
		}
		change.Created("requests", id, created)
		if err := writeRequestLines(ctx, q, change, id, d.Lines, quantities, prices, now); err != nil {
			return err
		}
		out, err = readRequest(ctx, q, pointID, id)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return out, nil
}

// lockGuestRequest finds and locks a guest's request the point wrote down, still new and not paid.
func lockGuestRequest(ctx context.Context, q *db.Queries, s *access.Subject, pointID, requestID pgtype.UUID) (db.LockRequestToOrderRow, error) {
	r, err := lockRequest(ctx, q, s, pointID, requestID, true)
	if err != nil {
		return db.LockRequestToOrderRow{}, err
	}
	if r.Customer != "guest" {
		return db.LockRequestToOrderRow{}, access.ErrNotFound
	}
	if r.Status != RequestNew {
		return db.LockRequestToOrderRow{}, ErrRequestNotNew
	}
	if r.PaymentMethod != "" {
		return db.LockRequestToOrderRow{}, ErrRequestPaid
	}
	return r, nil
}

// ChangeGuestRequest replaces the guest, the delivery price, the day, the comment and the lines of a new
// guest's request the point wrote down, checked as when it is written down. A line of a product already on it
// keeps the price it was added at; a line added now is priced now. A paid one is not changed; how it is paid
// is not changed here. It needs point.stock.edit — with the sales feature point.sales.edit instead — at the point
// and is recorded.
func ChangeGuestRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	d GuestDraft, now time.Time) (Request, error) {
	g, err := guestRequestRights(ctx, s, pointID)
	if err != nil {
		return Request{}, err
	}
	d.PaymentMethod = ""
	request := guestDraftOf(pointID, d)
	request["request_id"] = requestID
	op := audit.Operation{Action: ActionChangeGuestRequest, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
	var out Request
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		r, err := lockGuestRequest(ctx, q, s, pointID, requestID)
		if err != nil {
			return err
		}
		delivery, err := checkGuest(d)
		if err != nil {
			return err
		}
		quantities, err := requestLines(ctx, q, s, d.Lines)
		if err != nil {
			return err
		}
		before, err := q.RequestLines(ctx, []pgtype.UUID{requestID})
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		kept := map[pgtype.UUID]decimal.Decimal{}
		for _, l := range before {
			if l.UnitPrice == "" {
				continue
			}
			if kept[l.ProductID], err = parseDec(l.UnitPrice); err != nil {
				return err
			}
		}
		prices, err := guestPrices(ctx, q, pointID, today, d.Lines, kept)
		if err != nil {
			return err
		}
		dp, err := numeric(delivery, 2)
		if err != nil {
			return err
		}
		neededOn := dateOf(d.NeededOn)
		if err := q.UpdateGuestRequest(ctx, db.UpdateGuestRequestParams{GuestName: textOf(d.Name),
			GuestPhone: textOf(d.Phone), GuestAddress: textOf(d.Address), DeliveryPrice: dp,
			NeededOn: pgtype.Date{Time: neededOn, Valid: true}, Comment: textOf(d.Comment), Now: ts(now),
			ID: requestID}); err != nil {
			return fmt.Errorf("stock: change the request: %w", err)
		}
		change.Target("requests", requestID)
		oldDelivery, err := parseDec(r.DeliveryPrice)
		if err != nil {
			return err
		}
		if err := change.Updated("requests", requestID,
			audit.Fields{"guest_name": r.GuestName, "guest_phone": r.GuestPhone, "guest_address": r.GuestAddress,
				"delivery_price": oldDelivery.StringFixed(2), "needed_on": r.NeededOn.Time.Format(time.DateOnly),
				"comment": r.Comment},
			audit.Fields{"guest_name": d.Name, "guest_phone": d.Phone, "guest_address": d.Address,
				"delivery_price": delivery.StringFixed(2), "needed_on": neededOn.Format(time.DateOnly),
				"comment": d.Comment}); err != nil {
			return err
		}
		if err := q.DeleteRequestLines(ctx, requestID); err != nil {
			return fmt.Errorf("stock: remove the lines: %w", err)
		}
		for _, l := range before {
			change.Deleted("request_lines", l.ID, audit.Fields{"request_id": requestID, "product_id": l.ProductID,
				"quantity": l.Quantity, "unit_price": l.UnitPrice})
		}
		if err := writeRequestLines(ctx, q, change, requestID, d.Lines, quantities, prices, now); err != nil {
			return err
		}
		out, err = readRequest(ctx, q, pointID, requestID)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return out, nil
}
