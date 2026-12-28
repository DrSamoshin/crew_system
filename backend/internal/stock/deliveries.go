package stock

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Delivery to a guest (#810, the shipments feature), since #911 the shipment of a completed order to ship for
// a guest: the order holds the guest, the prices, the delivery price and how it was paid, and its goods left
// stock when it was completed. While the delivery is ready the guest's name, telephone, address and the
// comment are corrected on the order. The sending point marks it, ready or on the way, delivered — received,
// whole — or, from on the way, not accepted; neither moves stock nor writes money. See
// docs/operations/transfers/shipment-and-receipt.md#delivery-to-a-guest.

// The operationIds of a delivery's own writes, recorded as their actions.
const (
	ActionChangeDeliveryGuest = "changeDeliveryGuest"
	ActionDeliverShipment     = "deliverShipment"
	ActionNotAcceptShipment   = "notAcceptShipment"
)

// lockDelivery finds and locks a delivery to a guest the point sends; any other shipment is not found.
func lockDelivery(ctx context.Context, q *db.Queries, s *access.Subject, pointID, shipmentID pgtype.UUID) (db.LockShipmentRow, error) {
	sh, err := lockShipment(ctx, q, s, pointID, shipmentID)
	if err != nil {
		return db.LockShipmentRow{}, err
	}
	if sh.Customer != CustomerGuest {
		return db.LockShipmentRow{}, access.ErrNotFound
	}
	return sh, nil
}

// ChangeDeliveryGuest corrects the guest's name, telephone and address and the comment of a ready delivery the
// point sends, on its order, checked as when the order was opened. GuestDraft's delivery price, payment, day
// and lines are not read: what was paid does not change. It needs point.stock.edit at the sender and is
// recorded.
func ChangeDeliveryGuest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	d GuestDraft, now time.Time) (Shipment, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Shipment{}, err
	}
	op := audit.Operation{Action: ActionChangeDeliveryGuest, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "shipment_id": shipmentID,
			"guest_name": d.Name, "guest_phone": d.Phone, "guest_address": d.Address, "comment": d.Comment}}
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
		if !sh.OrderID.Valid {
			// A delivery made by hand before #911 has no order to correct.
			return access.ErrNotFound
		}
		if _, err := checkShipGuest(Guest{Name: d.Name, Phone: d.Phone, Address: d.Address, DeliveryPrice: "0"}); err != nil {
			return err
		}
		if err := checkComment(d.Comment); err != nil {
			return err
		}
		if err := q.SetOrderGuest(ctx, db.SetOrderGuestParams{GuestName: textOf(d.Name), GuestPhone: textOf(d.Phone),
			GuestAddress: textOf(d.Address), Comment: textOf(d.Comment), Now: ts(now), ID: sh.OrderID}); err != nil {
			return fmt.Errorf("stock: correct the guest: %w", err)
		}
		change.Target("shipments", shipmentID)
		if err := change.Updated("orders", sh.OrderID,
			audit.Fields{"guest_name": sh.GuestName, "guest_phone": sh.GuestPhone, "guest_address": sh.GuestAddress,
				"comment": sh.Comment},
			audit.Fields{"guest_name": d.Name, "guest_phone": d.Phone, "guest_address": d.Address,
				"comment": d.Comment}); err != nil {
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

// DeliverShipment marks a delivery the point sends, ready or on the way, delivered — received, whole: every
// line accepted as sent, received_on the point's day. It moves no stock and writes no money: its goods left and
// its income was written when its order was completed. It needs point.stock.edit at the sender and is
// recorded.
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
		lines, err := q.ShipmentLines(ctx, []pgtype.UUID{shipmentID})
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		change.Target("shipments", shipmentID)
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
		out, err = readShipment(ctx, q, pointID, shipmentID, now)
		return err
	})
	if err != nil {
		return Shipment{}, err
	}
	return out, nil
}

// NotAcceptShipment marks a delivery the point sends that is on the way not accepted: the guest did not take
// it. It moves no stock and writes no money; its order stays completed, to be shipped again or refunded
// (#927). It needs point.stock.edit at the sender and is recorded.
func NotAcceptShipment(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	now time.Time) (Shipment, error) {
	return moveShipment(ctx, conn, s, ActionNotAcceptShipment, pointID, shipmentID, now,
		func(q *db.Queries, change *audit.Change, sh db.LockShipmentRow) error {
			if sh.Customer != CustomerGuest {
				return access.ErrNotFound
			}
			if sh.Status != ShipmentOnTheWay {
				return ErrShipmentNotOnTheWay
			}
			if err := q.NotAcceptShipment(ctx, db.NotAcceptShipmentParams{Now: ts(now), ID: shipmentID}); err != nil {
				return fmt.Errorf("stock: mark the delivery not accepted: %w", err)
			}
			return change.Updated("shipments", shipmentID, audit.Fields{"status": sh.Status},
				audit.Fields{"status": ShipmentNotAccepted})
		})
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
