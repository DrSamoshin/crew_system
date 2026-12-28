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
// and lines priced at the point's external price when added — and records how it was paid, when it is
// written down or later while it is new. It is accepted only once paid. Whoever wrote it down — the
// point, anyone with point.stock.edit there — changes or cancels it while it is unpaid; a paid one is
// neither changed nor cancelled, nor paid again, though the point may still decline it. See docs/operations/transfers/requests.md#a-guests-request
// and docs/operations/transfers/shipment-and-receipt.md#delivery-to-a-guest.

// The operationIds of a guest's request's writes, recorded as their actions.
const (
	ActionCreateGuestRequest   = "createGuestRequest"
	ActionChangeGuestRequest   = "changeGuestRequest"
	ActionRecordRequestPayment = "recordRequestPayment"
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
	// ErrRequestPaid is returned for changing, cancelling or paying again a guest's request that is paid:
	// what is paid is always what was asked; whatever the guest wants besides is a request of its own.
	ErrRequestPaid = errors.New("stock: a paid request of a guest is neither changed nor cancelled")
)

// GuestDraft is a guest's request as it is written down: the guest, the delivery price, the day, a
// comment and the lines; the way it was paid, empty while unpaid, only when it is written down.
type GuestDraft struct {
	Name          string
	Phone         string
	Address       string
	DeliveryPrice string
	PaymentMethod string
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
// point.stock.edit there, without catalog.view or prices.view: an external price is known to everybody.
func GuestProducts(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID,
	now time.Time) ([]GuestProduct, error) {
	if _, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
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

// CreateGuestRequest writes down a guest's request at the point that is asked: new, its lines priced at
// the point's external price today, paid when the way is given. It needs point.stock.edit at the point
// and is recorded.
func CreateGuestRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID,
	d GuestDraft, now time.Time) (Request, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Request{}, err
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
		if d.PaymentMethod != "" && !paymentMethods[d.PaymentMethod] {
			return ErrRequestPaymentMethod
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
		id, err := q.InsertGuestRequest(ctx, db.InsertGuestRequestParams{PointID: pointID, GuestName: textOf(d.Name),
			GuestPhone: textOf(d.Phone), GuestAddress: textOf(d.Address), DeliveryPrice: dp,
			PaymentMethod: textOf(d.PaymentMethod), NeededOn: pgtype.Date{Time: neededOn, Valid: true},
			Comment: textOf(d.Comment), CreatedBy: s.UserID, Now: ts(now)})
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
			created["payment_method"] = d.PaymentMethod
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

// lockGuestRequest finds and locks a guest's request the point wrote down, still new and unpaid.
func lockGuestRequest(ctx context.Context, q *db.Queries, s *access.Subject, pointID, requestID pgtype.UUID) (db.LockRequestRow, error) {
	r, err := lockRequest(ctx, q, s, pointID, requestID, true)
	if err != nil {
		return db.LockRequestRow{}, err
	}
	if r.Customer != "guest" {
		return db.LockRequestRow{}, access.ErrNotFound
	}
	if r.Status != RequestNew {
		return db.LockRequestRow{}, ErrRequestNotNew
	}
	if r.PaymentMethod != "" {
		return db.LockRequestRow{}, ErrRequestPaid
	}
	return r, nil
}

// ChangeGuestRequest replaces the guest, the delivery price, the day, the comment and the lines of a new,
// unpaid guest's request the point wrote down, checked as when it is written down. A line of a product already
// on it keeps the price it was added at; a line added now is priced now. The way it was paid is recorded
// apart. It needs point.stock.edit at the point and is recorded.
func ChangeGuestRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	d GuestDraft, now time.Time) (Request, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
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

// RecordRequestPayment records how a new, unpaid guest's request the point wrote down was paid: cash,
// card or transfer; a payment is recorded once. It needs point.stock.edit at the point and is recorded.
func RecordRequestPayment(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	method string, now time.Time) (Request, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Request{}, err
	}
	op := audit.Operation{Action: ActionRecordRequestPayment, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "request_id": requestID, "payment_method": method}}
	var out Request
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		if _, err := lockGuestRequest(ctx, q, s, pointID, requestID); err != nil {
			return err
		}
		if !paymentMethods[method] {
			return ErrRequestPaymentMethod
		}
		if err := q.SetRequestPayment(ctx, db.SetRequestPaymentParams{PaymentMethod: textOf(method), Now: ts(now),
			ID: requestID}); err != nil {
			return fmt.Errorf("stock: record the payment: %w", err)
		}
		change.Target("requests", requestID)
		if err := change.Updated("requests", requestID, audit.Fields{"payment_method": nil},
			audit.Fields{"payment_method": method}); err != nil {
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
