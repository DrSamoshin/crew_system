package stock

import (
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

// Shipments (#808, the shipments feature), since #911 the road of a completed order of the type Shipment: a
// shipment appears only when its order is completed, with exactly its lines, and moves goods only — no
// shipment is made, changed or paid by hand. To whom, the guest, the payment and the comment are the order's.
// The sender sends it, and cancels it while it is not received, with point.sales.edit there: that moves no
// goods and leaves the order completed. What leaves a point is read there with point.sales.view, what comes to it
// with point.stock.view (#1368); without the sales feature the sender's rights are point.stock, as before (shipView,
// shipEdit). See docs/operations/transfers/shipment-and-receipt.md#rights.

// The operationIds of a shipment's writes, recorded as their actions.
const (
	ActionSendShipment   = "sendShipment"
	ActionCancelShipment = "cancelShipment"
)

// The statuses of a shipment.
const (
	ShipmentReady     = "ready"
	ShipmentOnTheWay  = "on_the_way"
	ShipmentReceived  = "received"
	ShipmentCancelled = "cancelled"
	// ShipmentNotAccepted closes a guest's delivery the guest did not take (#911).
	ShipmentNotAccepted = "not_accepted"
)

// The directions of a shipment as a point reads it, and both when one is read by its id.
const (
	ShipmentOut  = "out"
	ShipmentIn   = "in"
	ShipmentBoth = "both"
)

// ShipmentOpen filters the open shipments: ready or on the way.
const ShipmentOpen = "open"

var (
	// ErrShipmentNotReady is returned for sending a shipment, or correcting a delivery's guest, that is not ready.
	ErrShipmentNotReady = errors.New("stock: the shipment is not ready")
	// ErrShipmentNotOnTheWay is returned for marking not accepted a delivery that is not on the way (#911).
	ErrShipmentNotOnTheWay = errors.New("stock: only a delivery on the way is not accepted")
	// ErrShipmentNotOpen is returned for cancelling or delivering a shipment that is received, cancelled or not
	// accepted.
	ErrShipmentNotOpen = errors.New("stock: the shipment is received, cancelled or not accepted")
)

// ShipmentLineDraft is a line as it is entered, received: a product and a quantity in its unit or in kg / l.
type ShipmentLineDraft struct {
	ProductID pgtype.UUID
	Quantity  string
	Unit      string
}

// ShipmentLine is what a shipment carries of a product, in the base unit: sent, and accepted once
// received.
type ShipmentLine struct {
	ProductID pgtype.UUID
	Name      string
	BaseUnit  string
	Quantity  string
	Accepted  string
	// Pays is, before the receipt and with point.prices.view at the receiver reading it, what it would pay
	// for the line (#809).
	Pays string
	// Settled is, once received and with point.prices.view at the point reading it, the sum the receipt
	// settled for the line (#887): the same figure at both points.
	Settled string
	// UnitPrice is, on a delivery to a guest, the external price of a kilogram, litre or piece kept on the
	// line, and Amount what the line is worth (#810).
	UnitPrice string
	Amount    string
}

// Shipment is a shipment as a point reads it: out of it or into it, the sender, the receiving point or
// the guest, the request with the day it needs it, the comment, what, the status, since when — the day
// it was made, sent, received or cancelled — and for one on the way more than a day the days waiting.
type Shipment struct {
	ID                pgtype.UUID
	Direction         string
	PointID           pgtype.UUID
	PointName         string
	Customer          string
	CustomerPointID   pgtype.UUID
	CustomerPointName string
	GuestName         string
	// GuestPhone, GuestAddress, DeliveryPrice, PaymentMethod, Paid and Sum — the lines with the delivery
	// price — are a delivery to a guest's (#810).
	GuestPhone    string
	GuestAddress  string
	DeliveryPrice string
	PaymentMethod string
	Paid          bool
	Sum           string
	RequestID     pgtype.UUID
	// OrderID and OrderNumber are the order it is the road of (#911).
	OrderID     pgtype.UUID
	OrderNumber int32
	OrderDay    time.Time
	NeededOn    *time.Time
	Comment     string
	Lines       []ShipmentLine
	Status      string
	Since       time.Time
	// SinceAt is the moment of Since (#1368).
	SinceAt     time.Time
	DaysWaiting int
	// Pays is the total of the lines' Pays.
	Pays string
	// Settled is the total of the lines' Settled.
	Settled      string
	CreatedAt    time.Time
	dispatchedAt time.Time
}

// lockShipment finds and locks a shipment the point sends; any other is not found.
func lockShipment(ctx context.Context, q *db.Queries, s *access.Subject, pointID, shipmentID pgtype.UUID) (db.LockShipmentRow, error) {
	sh, err := q.LockShipment(ctx, db.LockShipmentParams{ID: shipmentID, OrgID: s.OrgID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockShipmentRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockShipmentRow{}, fmt.Errorf("stock: find the shipment: %w", err)
	}
	if sh.PointID != pointID {
		return db.LockShipmentRow{}, access.ErrNotFound
	}
	return sh, nil
}

// SendShipment sends a ready shipment the point sends: it is on the way. It needs point.sales.edit
// at the sender (shipEdit) and is recorded.
func SendShipment(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	now time.Time) (Shipment, error) {
	return moveShipment(ctx, conn, s, ActionSendShipment, pointID, shipmentID, now,
		func(q *db.Queries, change *audit.Change, sh db.LockShipmentRow) error {
			if sh.Status != ShipmentReady {
				return ErrShipmentNotReady
			}
			if err := q.SendShipment(ctx, db.SendShipmentParams{Now: ts(now), ID: shipmentID}); err != nil {
				return fmt.Errorf("stock: send the shipment: %w", err)
			}
			return change.Updated("shipments", shipmentID, audit.Fields{"status": sh.Status},
				audit.Fields{"status": ShipmentOnTheWay, "dispatched_at": now})
		})
}

// CancelShipment cancels a shipment the point sends while it is not received: it moves no goods and its
// order stays completed; it is shipped again or refunded (#927). It needs point.sales.edit at the sender
// (shipEdit) and is recorded.
func CancelShipment(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	now time.Time) (Shipment, error) {
	return moveShipment(ctx, conn, s, ActionCancelShipment, pointID, shipmentID, now,
		func(q *db.Queries, change *audit.Change, sh db.LockShipmentRow) error {
			if sh.Status != ShipmentReady && sh.Status != ShipmentOnTheWay {
				return ErrShipmentNotOpen
			}
			if err := q.CancelShipment(ctx, db.CancelShipmentParams{Now: ts(now), ID: shipmentID}); err != nil {
				return fmt.Errorf("stock: cancel the shipment: %w", err)
			}
			return change.Updated("shipments", shipmentID, audit.Fields{"status": sh.Status},
				audit.Fields{"status": ShipmentCancelled})
		})
}

// moveShipment changes the status of a shipment the point sends, as step does it, with shipEdit there.
func moveShipment(ctx context.Context, conn audit.Beginner, s *access.Subject, action string, pointID,
	shipmentID pgtype.UUID, now time.Time,
	step func(*db.Queries, *audit.Change, db.LockShipmentRow) error) (Shipment, error) {
	g, err := s.Can(shipEdit(ctx), access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Shipment{}, err
	}
	op := audit.Operation{Action: action, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g), PointID: pointID,
		Request: map[string]any{"point_id": pointID, "shipment_id": shipmentID}}
	var out Shipment
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		sh, err := lockShipment(ctx, q, s, pointID, shipmentID)
		if err != nil {
			return err
		}
		change.Target("shipments", shipmentID)
		if err := step(q, change, sh); err != nil {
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

// Shipments lists the shipments that come to a point, and of one status group when asked: open (ready or on the
// way), received or cancelled. One on the way for more than a day stands first, the longest waiting first; the rest
// newest first. It needs point.stock.view at the point. See docs/web/stock.md#shipments.
func Shipments(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, status string,
	now time.Time) (ShipmentList, error) {
	return listShipments(ctx, conn, s, access.PointStockView, pointID, status, ShipmentIn, now)
}

// SaleShipments lists what leaves a point for guests and for other points and has not ended, ready or on the way
// (#1368): one on the way for more than a day first, the longest waiting first; then those ready, by the day they are
// needed; then the rest on the way, the longest first. It needs point.sales.view at the point. See
// docs/web/sales.md#shipments.
func SaleShipments(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID,
	now time.Time) (ShipmentList, error) {
	out, err := listShipments(ctx, conn, s, access.PointSalesView, pointID, ShipmentOpen, ShipmentOut, now)
	if err != nil {
		return ShipmentList{}, err
	}
	place := func(sh Shipment) int {
		switch {
		case sh.DaysWaiting > 0:
			return 0
		case sh.Status == ShipmentReady:
			return 1
		}
		return 2
	}
	sort.SliceStable(out.Shipments, func(i, j int) bool {
		a, b := out.Shipments[i], out.Shipments[j]
		if pa, pb := place(a), place(b); pa != pb {
			return pa < pb
		} else if pa != 1 {
			return a.dispatchedAt.Before(b.dispatchedAt)
		}
		// Every order that is shipped says the day it is needed.
		if a.NeededOn != nil && b.NeededOn != nil && !a.NeededOn.Equal(*b.NeededOn) {
			return a.NeededOn.Before(*b.NeededOn)
		}
		return a.CreatedAt.Before(b.CreatedAt)
	})
	return out, nil
}

// ShipmentList is the shipments of a point, and its time zone, on whose clock their times are shown.
type ShipmentList struct {
	Shipments []Shipment
	Timezone  string
}

func listShipments(ctx context.Context, conn db.DBTX, s *access.Subject, right access.Right, pointID pgtype.UUID,
	status, direction string, now time.Time) (ShipmentList, error) {
	if _, err := s.Can(right, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return ShipmentList{}, err
	}
	q := db.New(conn)
	p, err := q.GetPoint(ctx, db.GetPointParams{OrgID: s.OrgID, ID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ShipmentList{}, access.ErrNotFound
	}
	if err != nil {
		return ShipmentList{}, fmt.Errorf("stock: find the point: %w", err)
	}
	list, err := shipmentsOf(ctx, q, pointID, status, direction, pgtype.UUID{}, now)
	if err != nil {
		return ShipmentList{}, err
	}
	return ShipmentList{Shipments: list, Timezone: p.Timezone}, nil
}

// settled answers a received shipment with the sum its receipt settled, per line and in total, from its
// transfer_in movements (#887): what the receiver paid, the same figure at both points, and never the
// sender's cost or profit.
func settled(ctx context.Context, q *db.Queries, sh Shipment) (Shipment, error) {
	rows, err := q.ShipmentSettled(ctx, sh.ID)
	if err != nil {
		return Shipment{}, fmt.Errorf("stock: read what the receipt settled: %w", err)
	}
	amounts := map[pgtype.UUID]decimal.Decimal{}
	for _, r := range rows {
		if amounts[r.ProductID], err = parseDec(r.Amount); err != nil {
			return Shipment{}, err
		}
	}
	total := decimal.Zero
	for i, l := range sh.Lines {
		line := amounts[l.ProductID].Round(2)
		sh.Lines[i].Settled, total = line.StringFixed(2), total.Add(line)
	}
	sh.Settled = total.StringFixed(2)
	return sh, nil
}

// ReadShipment answers one shipment of the point, out or in, with its lines; once received, with
// point.prices.view at the point, the sum its receipt settled (#887). Before the receipt, to the
// receiver with point.prices.view there, it answers what the receiver would pay per line and in total
// (#809): for the quantities in accepted — in the base unit — or else what was sent, its share of the
// order line's sum (#939). One that
// comes to the point needs point.stock.view there, one that leaves it point.sales.view (shipView).
func ReadShipment(ctx context.Context, conn db.DBTX, s *access.Subject, pointID, shipmentID pgtype.UUID,
	accepted map[pgtype.UUID]string, now time.Time) (Shipment, error) {
	// Whoever reads neither what comes nor what leaves is not found, before anything is read.
	if _, err := orderViews(ctx, s, pointID); err != nil {
		return Shipment{}, err
	}
	q := db.New(conn)
	if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
		return Shipment{}, err
	}
	sh, err := readShipment(ctx, q, pointID, shipmentID, now)
	if err != nil {
		return Shipment{}, err
	}
	right := access.PointStockView
	if sh.Direction == ShipmentOut {
		right = shipView(ctx)
	}
	if _, err := s.Can(right, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return Shipment{}, err
	}
	prices, err := holds(s, access.PointPricesView, pointID)
	if err != nil {
		return Shipment{}, err
	}
	if prices && sh.Status == ShipmentReceived && sh.Customer == "point" {
		return settled(ctx, q, sh)
	}
	if !prices || sh.Direction != ShipmentIn || (sh.Status != ShipmentReady && sh.Status != ShipmentOnTheWay) {
		return sh, nil
	}
	for product := range accepted {
		on := false
		for _, l := range sh.Lines {
			on = on || l.ProductID == product
		}
		if !on {
			return Shipment{}, ErrShipmentAccepted
		}
	}
	shares, err := orderSharesOf(ctx, q, sh.OrderID)
	if err != nil {
		return Shipment{}, err
	}
	total := decimal.Zero
	for i, l := range sh.Lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return Shipment{}, err
		}
		if given, ok := accepted[l.ProductID]; ok {
			n, ok := number(given, 4, 10, false)
			if !ok || n.GreaterThan(quantity) {
				return Shipment{}, ErrShipmentAccepted
			}
			quantity = n
		}
		// Its share of the order line's sum (#939).
		pays := shares[l.ProductID].of(quantity)
		sh.Lines[i].Pays, total = pays.StringFixed(2), total.Add(pays)
	}
	sh.Pays = total.StringFixed(2)
	return sh, nil
}

func readShipment(ctx context.Context, q *db.Queries, pointID, shipmentID pgtype.UUID, now time.Time) (Shipment, error) {
	list, err := shipmentsOf(ctx, q, pointID, "", ShipmentBoth, shipmentID, now)
	if err != nil {
		return Shipment{}, err
	}
	if len(list) == 0 {
		return Shipment{}, access.ErrNotFound
	}
	return list[0], nil
}

// shipmentsOf reads the shipments of a point with their lines, only one when only is valid.
func shipmentsOf(ctx context.Context, q *db.Queries, pointID pgtype.UUID, status, direction string,
	only pgtype.UUID, now time.Time) ([]Shipment, error) {
	rows, err := q.PointShipments(ctx, db.PointShipmentsParams{PointID: pointID,
		Outgoing: direction != ShipmentIn, Incoming: direction != ShipmentOut,
		Status: pgtype.Text{String: status, Valid: status != ""}, ID: only})
	if err != nil {
		return nil, fmt.Errorf("stock: read the shipments: %w", err)
	}
	out := make([]Shipment, 0, len(rows))
	ids := make([]pgtype.UUID, 0, len(rows))
	at := map[pgtype.UUID]int{}
	for _, r := range rows {
		sh := Shipment{ID: r.ID, Direction: ShipmentOut, PointID: r.PointID, PointName: r.PointName,
			Customer: r.Customer, CustomerPointID: r.CustomerPointID, CustomerPointName: r.CustomerPointName,
			GuestName: r.GuestName, RequestID: r.RequestID, OrderID: r.OrderID, OrderNumber: r.OrderNumber,
			OrderDay: r.OrderDate.Time, Comment: r.Comment, Lines: []ShipmentLine{},
			Status: r.Status, CreatedAt: r.CreatedAt.Time}
		if r.Customer == "guest" {
			sh.GuestPhone, sh.GuestAddress = r.GuestPhone, r.GuestAddress
			sh.PaymentMethod, sh.Paid = r.PaymentMethod, r.PaymentMethod != ""
			sh.DeliveryPrice = r.DeliveryPrice
		}
		if r.PointID != pointID {
			sh.Direction = ShipmentIn
		}
		if r.NeededOn.Valid {
			d := r.NeededOn.Time
			sh.NeededOn = &d
		}
		sh.dispatchedAt = r.DispatchedAt.Time
		since := r.CreatedAt.Time
		switch r.Status {
		case ShipmentOnTheWay:
			since = r.DispatchedAt.Time
			if waited := now.Sub(r.DispatchedAt.Time); waited > 24*time.Hour {
				sh.DaysWaiting = int(waited / (24 * time.Hour))
			}
		case ShipmentReceived, ShipmentCancelled, ShipmentNotAccepted:
			// Nothing changes a closed shipment, so its last change is its closing.
			since = r.UpdatedAt.Time
		}
		sh.SinceAt = since
		if sh.Since, err = today(r.PointTimezone, since); err != nil {
			return nil, err
		}
		if r.Status == ShipmentReceived && r.ReceivedOn.Valid {
			sh.Since = r.ReceivedOn.Time
		}
		at[r.ID] = len(out)
		ids = append(ids, r.ID)
		out = append(out, sh)
	}
	if len(ids) > 0 {
		lines, err := q.ShipmentLines(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("stock: read the lines: %w", err)
		}
		for _, l := range lines {
			quantity, err := parseDec(l.Quantity)
			if err != nil {
				return nil, err
			}
			line := ShipmentLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit,
				Quantity: quantity.StringFixed(4)}
			if l.AcceptedQuantity != "" {
				accepted, err := parseDec(l.AcceptedQuantity)
				if err != nil {
					return nil, err
				}
				line.Accepted = accepted.StringFixed(4)
			}
			if l.UnitPrice != "" {
				price, err := parseDec(l.UnitPrice)
				if err != nil {
					return nil, err
				}
				line.UnitPrice, line.Amount = price.StringFixed(2), lineWorth(price, quantity, l.BaseUnit).StringFixed(2)
			}
			i := at[l.ShipmentID]
			out[i].Lines = append(out[i].Lines, line)
		}
	}
	// What a guest pays: the lines with the delivery price, seen by whoever sees the delivery.
	for i := range out {
		if out[i].Customer != "guest" {
			continue
		}
		delivery, err := parseDec(out[i].DeliveryPrice)
		if err != nil {
			return nil, err
		}
		sum := delivery
		for _, l := range out[i].Lines {
			if l.Amount == "" {
				continue
			}
			a, err := parseDec(l.Amount)
			if err != nil {
				return nil, err
			}
			sum = sum.Add(a)
		}
		out[i].DeliveryPrice, out[i].Sum = delivery.StringFixed(2), sum.StringFixed(2)
	}
	// One on the way for more than a day stands first, the longest waiting first; the rest keep their order.
	sort.SliceStable(out, func(a, b int) bool {
		wa, wb := out[a].DaysWaiting > 0, out[b].DaysWaiting > 0
		if wa && wb {
			return out[a].dispatchedAt.Before(out[b].dispatchedAt)
		}
		return wa && !wb
	})
	return out, nil
}
