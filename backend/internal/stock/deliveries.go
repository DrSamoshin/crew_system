package stock

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Delivery to a guest (#810, the shipments feature): a shipment whose recipient is a guest, made with
// point.stock.edit at the sending point from a paid guest's request — its guest, lines, prices, delivery
// price and payment copied as asked — or without one: the guest's name, telephone, address and comment,
// lines at the point's external price kept on the line when it is added, and a typed delivery price. It
// may be made unpaid; the way it was paid is recorded once, while it is ready, and until then it neither
// leaves nor is delivered. Unpaid it changes as any ready shipment; paid, it keeps its lines, their prices
// and the delivery price, and only the guest and the comment are corrected while it is ready. It is
// cancelled, as a whole, only while it is ready. The sending point marks it delivered, whole: its goods
// leave stock at cost as sale movements, and its lines with the delivery price are the point's income on
// that day. See docs/operations/transfers/shipment-and-receipt.md#delivery-to-a-guest.

// The operationIds of a delivery's own writes, recorded as their actions.
const (
	ActionChangeDeliveryGuest   = "changeDeliveryGuest"
	ActionRecordDeliveryPayment = "recordDeliveryPayment"
	ActionDeliverShipment       = "deliverShipment"
)

var (
	// ErrDeliveryPaid is returned for changing the lines, their prices or the delivery price of a paid
	// delivery, or paying it again: what is paid is always what is brought.
	ErrDeliveryPaid = errors.New("stock: a paid delivery keeps its lines and its prices")
	// ErrDeliveryUnpaid is returned for sending or delivering a delivery whose payment is not recorded.
	ErrDeliveryUnpaid = errors.New("stock: a delivery is paid before it leaves")
	// ErrDeliveryLeft is returned for cancelling a delivery that has left.
	ErrDeliveryLeft = errors.New("stock: a delivery is cancelled only before it leaves")
)

// guestFields are a delivery's guest as it is written: who, the delivery price, the way it was paid,
// empty while unpaid, and the comment.
type guestFields struct {
	name, phone, address string
	delivery             decimal.Decimal
	payment              string
	comment              string
}

// lockDelivery finds and locks a delivery to a guest the point sends; any other shipment is not found.
func lockDelivery(ctx context.Context, q *db.Queries, s *access.Subject, pointID, shipmentID pgtype.UUID) (db.LockShipmentRow, error) {
	sh, err := lockShipment(ctx, q, s, pointID, shipmentID)
	if err != nil {
		return db.LockShipmentRow{}, err
	}
	if sh.Customer != "guest" {
		return db.LockShipmentRow{}, access.ErrNotFound
	}
	return sh, nil
}

// ChangeDeliveryGuest corrects the guest's name, telephone and address, the comment and the delivery price
// of a ready delivery the point sends, checked as when it is made; once paid, a delivery price other than
// its own is refused. GuestDraft's PaymentMethod and NeededOn are not read. It needs point.stock.edit at
// the sender and is recorded.
func ChangeDeliveryGuest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	d GuestDraft, now time.Time) (Shipment, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Shipment{}, err
	}
	op := audit.Operation{Action: ActionChangeDeliveryGuest, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "shipment_id": shipmentID,
			"guest_name": d.Name, "guest_phone": d.Phone, "guest_address": d.Address,
			"delivery_price": d.DeliveryPrice, "comment": d.Comment}}
	var out Shipment
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		sh, err := lockDelivery(ctx, q, s, pointID, shipmentID)
		if err != nil {
			return err
		}
		if sh.Status != ShipmentReady {
			return ErrShipmentNotReady
		}
		delivery, err := checkGuest(d)
		if err != nil {
			return err
		}
		before, err := parseDec(sh.DeliveryPrice)
		if err != nil {
			return err
		}
		if sh.PaymentMethod != "" && !delivery.Equal(before) {
			return ErrDeliveryPaid
		}
		dp, err := numeric(delivery, 2)
		if err != nil {
			return err
		}
		if err := q.UpdateShipmentGuest(ctx, db.UpdateShipmentGuestParams{GuestName: textOf(d.Name),
			GuestPhone: textOf(d.Phone), GuestAddress: textOf(d.Address), DeliveryPrice: dp,
			Comment: textOf(d.Comment), Now: ts(now), ID: shipmentID}); err != nil {
			return fmt.Errorf("stock: correct the delivery: %w", err)
		}
		change.Target("shipments", shipmentID)
		if err := change.Updated("shipments", shipmentID,
			audit.Fields{"guest_name": sh.GuestName, "guest_phone": sh.GuestPhone, "guest_address": sh.GuestAddress,
				"delivery_price": before.StringFixed(2), "comment": sh.Comment},
			audit.Fields{"guest_name": d.Name, "guest_phone": d.Phone, "guest_address": d.Address,
				"delivery_price": delivery.StringFixed(2), "comment": d.Comment}); err != nil {
			return err
		}
		out, err = readShipment(ctx, q, pointID, shipmentID, now)
		return err
	})
	if err != nil {
		return Shipment{}, err
	}
	return out, nil
}

// RecordDeliveryPayment records how a ready, unpaid delivery the point sends was paid: cash, card or
// transfer; a payment is recorded once. It needs point.stock.edit at the sender and is recorded.
func RecordDeliveryPayment(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	method string, now time.Time) (Shipment, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Shipment{}, err
	}
	op := audit.Operation{Action: ActionRecordDeliveryPayment, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "shipment_id": shipmentID,
			"payment_method": method}}
	var out Shipment
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		sh, err := lockDelivery(ctx, q, s, pointID, shipmentID)
		if err != nil {
			return err
		}
		if sh.Status != ShipmentReady {
			return ErrShipmentNotReady
		}
		if sh.PaymentMethod != "" {
			return ErrDeliveryPaid
		}
		if !paymentMethods[method] {
			return ErrRequestPaymentMethod
		}
		if err := q.SetShipmentPayment(ctx, db.SetShipmentPaymentParams{PaymentMethod: textOf(method), Now: ts(now),
			ID: shipmentID}); err != nil {
			return fmt.Errorf("stock: record the payment: %w", err)
		}
		change.Target("shipments", shipmentID)
		if err := change.Updated("shipments", shipmentID, audit.Fields{"payment_method": nil},
			audit.Fields{"payment_method": method}); err != nil {
			return err
		}
		out, err = readShipment(ctx, q, pointID, shipmentID, now)
		return err
	})
	if err != nil {
		return Shipment{}, err
	}
	return out, nil
}

// DeliverShipment marks a paid delivery the point sends, ready or on the way, delivered — received, whole:
// every line accepted as sent. Its goods leave the point's batches oldest first at cost as sale movements
// on the point's day, received_on is that day, and its request, when there is one, is done. It needs
// point.stock.edit at the sender and is recorded.
func DeliverShipment(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	now time.Time) (Shipment, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Shipment{}, err
	}
	op := audit.Operation{Action: ActionDeliverShipment, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "shipment_id": shipmentID}}
	var out Shipment
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		day, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		sh, err := lockDelivery(ctx, q, s, pointID, shipmentID)
		if err != nil {
			return err
		}
		if sh.Status != ShipmentReady && sh.Status != ShipmentOnTheWay {
			return ErrShipmentNotOpen
		}
		if sh.PaymentMethod == "" {
			return ErrDeliveryUnpaid
		}
		lines, err := q.ShipmentLines(ctx, []pgtype.UUID{shipmentID})
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		change.Target("shipments", shipmentID)
		// In one order of products, so two deliveries never wait on each other.
		sort.Slice(lines, func(a, b int) bool {
			return bytes.Compare(lines[a].ProductID.Bytes[:], lines[b].ProductID.Bytes[:]) < 0
		})
		for _, l := range lines {
			quantity, err := parseDec(l.Quantity)
			if err != nil {
				return err
			}
			an, err := numeric(quantity, 4)
			if err != nil {
				return err
			}
			if err := q.SetShipmentLineAccepted(ctx, db.SetShipmentLineAcceptedParams{Accepted: an, Now: ts(now),
				ID: l.ID}); err != nil {
				return fmt.Errorf("stock: record the delivered quantity: %w", err)
			}
			if err := change.Updated("shipment_lines", l.ID, audit.Fields{"accepted_quantity": nil},
				audit.Fields{"accepted_quantity": quantity.StringFixed(4)}); err != nil {
				return err
			}
			if err := sell(ctx, q, s, change, pointID, shipmentID, l.ProductID, quantity, day, now); err != nil {
				return err
			}
		}
		if err := q.ReceiveShipment(ctx, db.ReceiveShipmentParams{ReceivedOn: pgtype.Date{Time: day, Valid: true},
			ReceivedBy: s.UserID, Now: ts(now), ID: shipmentID}); err != nil {
			return fmt.Errorf("stock: deliver the shipment: %w", err)
		}
		if err := change.Updated("shipments", shipmentID, audit.Fields{"status": sh.Status},
			audit.Fields{"status": ShipmentReceived, "received_on": day.Format(time.DateOnly),
				"received_by": s.UserID}); err != nil {
			return err
		}
		if sh.RequestID.Valid {
			if err := q.SetRequestStatus(ctx, db.SetRequestStatusParams{Status: RequestDone, Now: ts(now),
				ID: sh.RequestID}); err != nil {
				return fmt.Errorf("stock: mark the request done: %w", err)
			}
			if err := change.Updated("requests", sh.RequestID, audit.Fields{"status": RequestAccepted},
				audit.Fields{"status": RequestDone}); err != nil {
				return err
			}
		}
		out, err = readShipment(ctx, q, pointID, shipmentID, now)
		return err
	})
	if err != nil {
		return Shipment{}, err
	}
	return out, nil
}

// sell takes a delivered quantity of a product out of the point's batches oldest first at cost: one sale
// movement of the delivery.
func sell(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID, shipmentID,
	productID pgtype.UUID, quantity decimal.Decimal, day, now time.Time) error {
	if _, err := lockBatches(ctx, q, pointID, productID); err != nil {
		return err
	}
	before, err := snapshot(ctx, q, pointID, productID)
	if err != nil {
		return err
	}
	m := Move{PointID: pointID, ProductID: productID, Type: MoveSale, Day: day, UserID: s.UserID, ShipmentID: shipmentID}
	taken, id, err := Take(ctx, q, m, quantity, now)
	if err != nil {
		return err
	}
	cost := decimal.Zero
	for _, t := range taken {
		cost = cost.Add(t.Quantity.Mul(t.UnitPrice))
	}
	change.Created("stock_movements", id, audit.Fields{"point_id": pointID, "product_id": productID,
		"type": MoveSale, "quantity": quantity.Neg().StringFixed(4), "amount": cost.Neg().StringFixed(4),
		"occurred_on": day.Format(time.DateOnly), "user_id": s.UserID, "shipment_id": shipmentID})
	return recordBatches(ctx, q, change, pointID, productID, before)
}

// DeliveryIncome is what the delivered deliveries of a point brought it between two of its days, both
// included: each line unit_price × quantity in kilograms, litres or pieces, rounded half up to cents, and
// each delivery's price, on the day it was delivered. A cancelled delivery is never income. It is there
// for the month report. See docs/operations/transfers/shipment-and-receipt.md#delivery-to-a-guest.
func DeliveryIncome(ctx context.Context, q *db.Queries, pointID pgtype.UUID, from, to time.Time) (decimal.Decimal, error) {
	rows, err := q.DeliveryIncome(ctx, db.DeliveryIncomeParams{PointID: pointID,
		FromDay: pgtype.Date{Time: from, Valid: true}, ToDay: pgtype.Date{Time: to, Valid: true}})
	if err != nil {
		return decimal.Zero, fmt.Errorf("stock: read the deliveries' income: %w", err)
	}
	total := decimal.Zero
	counted := map[pgtype.UUID]bool{}
	for _, r := range rows {
		if !counted[r.ID] {
			counted[r.ID] = true
			delivery, err := parseDec(r.DeliveryPrice)
			if err != nil {
				return decimal.Zero, err
			}
			total = total.Add(delivery)
		}
		price, err := parseDec(r.UnitPrice)
		if err != nil {
			return decimal.Zero, err
		}
		quantity, err := parseDec(r.Quantity)
		if err != nil {
			return decimal.Zero, err
		}
		total = total.Add(lineWorth(price, quantity, r.BaseUnit))
	}
	return total, nil
}
