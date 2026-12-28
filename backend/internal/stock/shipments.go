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

// Shipments between points and the reserve (#808, the shipments feature): a point makes a shipment to
// another point of its organisation, from an accepted request asked of it — filled from it, changeable —
// or without one; changes its lines while it is ready, sends it and cancels it while it is not received,
// with point.stock.edit at the sender. No line is above what is available, and putting goods in locks
// the product's batches at the point, so two shipments never reserve the same goods. The open shipments
// — ready or on the way — are the reserve; nothing moves until the receiver accepts it (#809). Whoever
// holds point.stock.view at either point lists them. See
// docs/operations/transfers/shipment-and-receipt.md and docs/operations/stock/balances.md.

// The operationIds of a shipment's writes, recorded as their actions.
const (
	ActionCreateShipment      = "createShipment"
	ActionChangeShipmentLines = "changeShipmentLines"
	ActionSendShipment        = "sendShipment"
	ActionCancelShipment      = "cancelShipment"
)

// The statuses of a shipment.
const (
	ShipmentReady     = "ready"
	ShipmentOnTheWay  = "on_the_way"
	ShipmentReceived  = "received"
	ShipmentCancelled = "cancelled"
)

// The directions of a shipment as a point reads it, and the filter of both.
const (
	ShipmentOut  = "out"
	ShipmentIn   = "in"
	ShipmentBoth = "both"
)

// ShipmentOpen filters the open shipments: ready or on the way.
const ShipmentOpen = "open"

var (
	// ErrShipmentNoLines is returned for a shipment with no line.
	ErrShipmentNoLines = errors.New("stock: a shipment carries at least one product")
	// ErrShipmentQuantity is returned for a quantity that is not above zero with up to four decimals.
	ErrShipmentQuantity = errors.New("stock: a shipped quantity is above zero with up to four decimals")
	// ErrShipmentProduct is returned for a line of a card that is not a product kept in stock.
	ErrShipmentProduct = errors.New("stock: only a product kept in stock is shipped")
	// ErrShipmentProductTwice is returned for a product on two lines of one shipment.
	ErrShipmentProductTwice = errors.New("stock: a product is on one line of a shipment")
	// ErrShipmentAvailable is returned for a line above what is available at the sender.
	ErrShipmentAvailable = errors.New("stock: no line is above what is available")
	// ErrShipmentPoint is returned when the receiver is not another point of the organisation that is
	// not closed.
	ErrShipmentPoint = errors.New("stock: goods are shipped to another point of the organisation that is not closed")
	// ErrShipmentRequest is returned for a request that is not an accepted one asked of the sender, or a
	// guest's given with lines, a point, a guest or a comment (#810), or one with an open shipment.
	ErrShipmentRequest = errors.New("stock: a shipment is made from an accepted request asked of the point")
	// ErrShipmentNotReady is returned for changing or sending a shipment that is not ready.
	ErrShipmentNotReady = errors.New("stock: the shipment is not ready")
	// ErrShipmentNotOpen is returned for cancelling a shipment that is received or cancelled.
	ErrShipmentNotOpen = errors.New("stock: the shipment is received or cancelled")
)

// ShipmentLineDraft is a line as it is entered: a product and a quantity in its unit or in kg / l.
type ShipmentLineDraft struct {
	ProductID pgtype.UUID
	Quantity  string
	Unit      string
}

// ShipmentDraft is a new shipment: to a point, or by a request asked of the sender, whose receiver it
// takes and whose lines fill it when none are given; or to a guest (#810) — Guest's name, telephone,
// address, delivery price and the way it was paid, empty while unpaid; its Comment is not read — and a
// comment.
type ShipmentDraft struct {
	ToPointID pgtype.UUID
	RequestID pgtype.UUID
	Guest     *GuestDraft
	Comment   string
	Lines     []ShipmentLineDraft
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
	NeededOn      *time.Time
	Comment       string
	Lines         []ShipmentLine
	Status        string
	Since         time.Time
	DaysWaiting   int
	// Pays is the total of the lines' Pays.
	Pays string
	// Settled is the total of the lines' Settled.
	Settled      string
	CreatedAt    time.Time
	dispatchedAt time.Time
}

// Reserving is an open shipment that holds a product at a point: to whom, its status and how much.
type Reserving struct {
	ShipmentID        pgtype.UUID
	Status            string
	Customer          string
	CustomerPointName string
	GuestName         string
	Quantity          string
}

// reservedAt answers what the open shipments of a point hold of each product, one left out when given.
func reservedAt(ctx context.Context, q *db.Queries, pointID, except pgtype.UUID) (map[pgtype.UUID]decimal.Decimal, error) {
	rows, err := q.ReservedAt(ctx, db.ReservedAtParams{PointID: pointID, ExceptID: except})
	if err != nil {
		return nil, fmt.Errorf("stock: read the reserve: %w", err)
	}
	out := make(map[pgtype.UUID]decimal.Decimal, len(rows))
	for _, r := range rows {
		d, err := parseDec(r.Reserved)
		if err != nil {
			return nil, err
		}
		out[r.ProductID] = d
	}
	return out, nil
}

// shipmentLines checks the lines of a shipment: each a product of the organisation kept in stock, on one
// line, its quantity above zero in its unit or in kg / l. It answers the quantities in base units.
func shipmentLines(ctx context.Context, q *db.Queries, s *access.Subject, lines []ShipmentLineDraft) ([]decimal.Decimal, error) {
	if len(lines) == 0 {
		return nil, ErrShipmentNoLines
	}
	out := make([]decimal.Decimal, 0, len(lines))
	seen := map[pgtype.UUID]bool{}
	for _, l := range lines {
		if seen[l.ProductID] {
			return nil, ErrShipmentProductTwice
		}
		seen[l.ProductID] = true
		n, ok := number(l.Quantity, 4, 10, true)
		if !ok {
			return nil, ErrShipmentQuantity
		}
		card, err := q.StoredCard(ctx, db.StoredCardParams{OrgID: s.OrgID, ID: l.ProductID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrShipmentProduct
		}
		if err != nil {
			return nil, fmt.Errorf("stock: read the card: %w", err)
		}
		if !card.IsStored {
			return nil, ErrShipmentProduct
		}
		f, ok := factor(l.Unit, card.BaseUnit)
		if !ok {
			return nil, ErrSupplyUnit
		}
		base := n.Mul(f)
		if base.GreaterThanOrEqual(decimal.New(1, 10)) || !base.Round(4).IsPositive() {
			return nil, ErrShipmentQuantity
		}
		out = append(out, base.Round(4))
	}
	return out, nil
}

// checkAvailable locks the batches of each product of the lines at the sender, in one order so two
// shipments never wait on each other, and refuses a line above what is available: on hand less what the
// other open shipments hold.
func checkAvailable(ctx context.Context, q *db.Queries, pointID, except pgtype.UUID, lines []ShipmentLineDraft,
	quantities []decimal.Decimal) error {
	order := make([]int, len(lines))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool {
		return bytes.Compare(lines[order[a]].ProductID.Bytes[:], lines[order[b]].ProductID.Bytes[:]) < 0
	})
	onHand := map[pgtype.UUID]decimal.Decimal{}
	for _, i := range order {
		batches, err := q.LockProductBatches(ctx, db.LockProductBatchesParams{PointID: pointID,
			ProductID: lines[i].ProductID})
		if err != nil {
			return fmt.Errorf("stock: lock the batches: %w", err)
		}
		sum := decimal.Zero
		for _, b := range batches {
			d, err := parseDec(b.Quantity)
			if err != nil {
				return err
			}
			sum = sum.Add(d)
		}
		onHand[lines[i].ProductID] = sum
	}
	reserved, err := reservedAt(ctx, q, pointID, except)
	if err != nil {
		return err
	}
	for i, l := range lines {
		if quantities[i].GreaterThan(onHand[l.ProductID].Sub(reserved[l.ProductID])) {
			return ErrShipmentAvailable
		}
	}
	return nil
}

// writeShipmentLines writes a shipment's lines and records them; a delivery's with the price of each
// product in prices (#810), nil between points.
func writeShipmentLines(ctx context.Context, q *db.Queries, change *audit.Change, shipmentID pgtype.UUID,
	lines []ShipmentLineDraft, quantities []decimal.Decimal, prices map[pgtype.UUID]decimal.Decimal, now time.Time) error {
	for i, l := range lines {
		qn, err := numeric(quantities[i], 4)
		if err != nil {
			return err
		}
		created := audit.Fields{"shipment_id": shipmentID, "product_id": l.ProductID,
			"quantity": quantities[i].StringFixed(4)}
		var up pgtype.Numeric
		if price, ok := prices[l.ProductID]; ok {
			if up, err = numeric(price, 2); err != nil {
				return err
			}
			created["unit_price"] = price.StringFixed(2)
		}
		id, err := q.InsertShipmentLine(ctx, db.InsertShipmentLineParams{ShipmentID: shipmentID, ProductID: l.ProductID,
			Quantity: qn, UnitPrice: up, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("stock: write the line: %w", err)
		}
		change.Created("shipment_lines", id, created)
	}
	return nil
}

// deliveryPrices answers the price of each product of a delivery's lines: kept for those in kept, else the
// external price in force at the point on the day, refusing a product with none (#810).
func deliveryPrices(ctx context.Context, q *db.Queries, pointID pgtype.UUID, day time.Time, lines []ShipmentLineDraft,
	kept map[pgtype.UUID]decimal.Decimal) (map[pgtype.UUID]decimal.Decimal, error) {
	asked := make([]RequestLineDraft, 0, len(lines))
	for _, l := range lines {
		asked = append(asked, RequestLineDraft{ProductID: l.ProductID})
	}
	return guestPrices(ctx, q, pointID, day, asked, kept)
}

// shipmentDraftsOf is the lines as the audit log records the request.
func shipmentDraftsOf(lines []ShipmentLineDraft) []map[string]any {
	out := make([]map[string]any, 0, len(lines))
	for _, l := range lines {
		out = append(out, map[string]any{"product_id": l.ProductID, "quantity": l.Quantity, "unit": l.Unit})
	}
	return out
}

// CreateShipment makes a ready shipment at the sending point: by an accepted request of a point asked of
// it with no open shipment, to that point and filled from its lines when none are given; or without one,
// to another point of the organisation that is not closed. No line is above what is available. It needs
// point.stock.edit at the sender and is recorded.
func CreateShipment(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID,
	d ShipmentDraft, now time.Time) (Shipment, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Shipment{}, err
	}
	request := map[string]any{"point_id": pointID, "comment": d.Comment}
	if d.RequestID.Valid {
		request["request_id"] = d.RequestID
	} else if d.Guest == nil {
		request["to_point_id"] = d.ToPointID
	}
	if d.Guest != nil {
		guest := map[string]any{"guest_name": d.Guest.Name, "guest_phone": d.Guest.Phone,
			"guest_address": d.Guest.Address, "delivery_price": d.Guest.DeliveryPrice}
		if d.Guest.PaymentMethod != "" {
			guest["payment_method"] = d.Guest.PaymentMethod
		}
		request["guest"] = guest
	}
	if d.Lines != nil {
		request["lines"] = shipmentDraftsOf(d.Lines)
	}
	op := audit.Operation{Action: ActionCreateShipment, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
	var out Shipment
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		if err := checkComment(d.Comment); err != nil {
			return err
		}
		to := d.ToPointID
		lines := d.Lines
		var guest *guestFields
		var prices map[pgtype.UUID]decimal.Decimal
		if d.RequestID.Valid {
			r, err := q.LockRequest(ctx, db.LockRequestParams{ID: d.RequestID, OrgID: s.OrgID})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrShipmentRequest
			}
			if err != nil {
				return fmt.Errorf("stock: find the request: %w", err)
			}
			// Read again now the request is locked: a shipment committed while waiting counts.
			if r.HasOpenShipment, err = q.RequestHasOpenShipment(ctx, d.RequestID); err != nil {
				return fmt.Errorf("stock: read the request's shipment: %w", err)
			}
			if r.PointID != pointID || r.Status != RequestAccepted || r.HasOpenShipment {
				return ErrShipmentRequest
			}
			if r.Customer == "guest" {
				// A paid request: its guest, lines and prices are copied as asked, nothing given besides.
				if d.ToPointID.Valid || d.Guest != nil || d.Lines != nil || d.Comment != "" || r.PaymentMethod == "" {
					return ErrShipmentRequest
				}
				comment := r.Comment
				delivery, err := parseDec(r.DeliveryPrice)
				if err != nil {
					return err
				}
				guest = &guestFields{name: r.GuestName, phone: r.GuestPhone, address: r.GuestAddress,
					delivery: delivery, payment: r.PaymentMethod, comment: comment}
				asked, err := q.RequestLines(ctx, []pgtype.UUID{d.RequestID})
				if err != nil {
					return fmt.Errorf("stock: read the request's lines: %w", err)
				}
				lines, prices = make([]ShipmentLineDraft, 0, len(asked)), map[pgtype.UUID]decimal.Decimal{}
				for _, l := range asked {
					quantity, err := parseDec(l.Quantity)
					if err != nil {
						return err
					}
					if prices[l.ProductID], err = parseDec(l.UnitPrice); err != nil {
						return err
					}
					lines = append(lines, ShipmentLineDraft{ProductID: l.ProductID, Quantity: quantity.StringFixed(4),
						Unit: l.BaseUnit})
				}
			} else if d.Guest != nil {
				return ErrShipmentRequest
			} else if d.ToPointID.Valid && d.ToPointID != r.CustomerPointID {
				return ErrShipmentPoint
			}
			to = r.CustomerPointID
			if guest == nil && lines == nil {
				asked, err := q.RequestLines(ctx, []pgtype.UUID{d.RequestID})
				if err != nil {
					return fmt.Errorf("stock: read the request's lines: %w", err)
				}
				lines = make([]ShipmentLineDraft, 0, len(asked))
				for _, l := range asked {
					quantity, err := parseDec(l.Quantity)
					if err != nil {
						return err
					}
					lines = append(lines, ShipmentLineDraft{ProductID: l.ProductID, Quantity: quantity.StringFixed(4),
						Unit: l.BaseUnit})
				}
			}
		} else if d.Guest != nil {
			if d.ToPointID.Valid {
				return ErrShipmentPoint
			}
			g := *d.Guest
			g.Comment = d.Comment
			delivery, err := checkGuest(g)
			if err != nil {
				return err
			}
			if g.PaymentMethod != "" && !paymentMethods[g.PaymentMethod] {
				return ErrRequestPaymentMethod
			}
			guest = &guestFields{name: g.Name, phone: g.Phone, address: g.Address, delivery: delivery,
				payment: g.PaymentMethod, comment: d.Comment}
		} else if err := checkReceiver(ctx, q, s, pointID, to, now); err != nil {
			return err
		}
		quantities, err := shipmentLines(ctx, q, s, lines)
		if err != nil {
			return err
		}
		if guest != nil && prices == nil {
			if prices, err = deliveryPrices(ctx, q, pointID, today, lines, nil); err != nil {
				return err
			}
		}
		if err := checkAvailable(ctx, q, pointID, pgtype.UUID{}, lines, quantities); err != nil {
			return err
		}
		var id pgtype.UUID
		var created audit.Fields
		if guest != nil {
			dp, err := numeric(guest.delivery, 2)
			if err != nil {
				return err
			}
			id, err = q.InsertGuestShipment(ctx, db.InsertGuestShipmentParams{PointID: pointID, RequestID: d.RequestID,
				GuestName: textOf(guest.name), GuestPhone: textOf(guest.phone), GuestAddress: textOf(guest.address),
				DeliveryPrice: dp, PaymentMethod: textOf(guest.payment), Comment: textOf(guest.comment),
				CreatedBy: s.UserID, Now: ts(now)})
			if err != nil {
				return fmt.Errorf("stock: write the delivery: %w", err)
			}
			created = audit.Fields{"point_id": pointID, "customer": "guest", "guest_name": guest.name,
				"guest_phone": guest.phone, "guest_address": guest.address,
				"delivery_price": guest.delivery.StringFixed(2), "status": ShipmentReady, "created_by": s.UserID}
			if guest.payment != "" {
				created["payment_method"] = guest.payment
			}
			if guest.comment != "" {
				created["comment"] = guest.comment
			}
		} else {
			id, err = q.InsertShipment(ctx, db.InsertShipmentParams{PointID: pointID, RequestID: d.RequestID,
				CustomerPointID: to, Comment: textOf(d.Comment), CreatedBy: s.UserID, Now: ts(now)})
			if err != nil {
				return fmt.Errorf("stock: write the shipment: %w", err)
			}
			created = audit.Fields{"point_id": pointID, "customer": "point", "customer_point_id": to,
				"status": ShipmentReady, "created_by": s.UserID}
			if d.Comment != "" {
				created["comment"] = d.Comment
			}
		}
		change.Target("shipments", id)
		if d.RequestID.Valid {
			created["request_id"] = d.RequestID
		}
		change.Created("shipments", id, created)
		if err := writeShipmentLines(ctx, q, change, id, lines, quantities, prices, now); err != nil {
			return err
		}
		out, err = readShipment(ctx, q, pointID, id, now)
		return err
	})
	if err != nil {
		return Shipment{}, err
	}
	return out, nil
}

// checkReceiver refuses a receiver that is not another point of the organisation not closed in its own
// today, as Stock reads it: closed from its closing date.
func checkReceiver(ctx context.Context, q *db.Queries, s *access.Subject, pointID, to pgtype.UUID, now time.Time) error {
	if !to.Valid || to == pointID {
		return ErrShipmentPoint
	}
	p, err := q.GetPoint(ctx, db.GetPointParams{OrgID: s.OrgID, ID: to})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrShipmentPoint
	}
	if err != nil {
		return fmt.Errorf("stock: find the receiving point: %w", err)
	}
	t, err := today(p.Timezone, now)
	if err != nil {
		return err
	}
	if p.ClosesOn.Valid && !p.ClosesOn.Time.After(t) {
		return ErrShipmentPoint
	}
	return nil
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

// ChangeShipmentLines replaces the lines of a ready shipment the point sends: added, removed, less or more,
// none above what is available besides what it holds itself. It needs point.stock.edit at the sender and
// is recorded.
func ChangeShipmentLines(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	lines []ShipmentLineDraft, now time.Time) (Shipment, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Shipment{}, err
	}
	op := audit.Operation{Action: ActionChangeShipmentLines, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "shipment_id": shipmentID,
			"lines": shipmentDraftsOf(lines)}}
	var out Shipment
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		sh, err := lockShipment(ctx, q, s, pointID, shipmentID)
		if err != nil {
			return err
		}
		if sh.Status != ShipmentReady {
			return ErrShipmentNotReady
		}
		// What is paid is always what is brought: a paid delivery keeps its lines (#810).
		if sh.Customer == "guest" && sh.PaymentMethod != "" {
			return ErrDeliveryPaid
		}
		quantities, err := shipmentLines(ctx, q, s, lines)
		if err != nil {
			return err
		}
		before, err := q.ShipmentLines(ctx, []pgtype.UUID{shipmentID})
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		var prices map[pgtype.UUID]decimal.Decimal
		if sh.Customer == "guest" {
			// A line of a product already on it keeps its price; a line added now is priced now.
			kept := map[pgtype.UUID]decimal.Decimal{}
			for _, l := range before {
				if l.UnitPrice == "" {
					continue
				}
				if kept[l.ProductID], err = parseDec(l.UnitPrice); err != nil {
					return err
				}
			}
			if prices, err = deliveryPrices(ctx, q, pointID, today, lines, kept); err != nil {
				return err
			}
		}
		if err := checkAvailable(ctx, q, pointID, shipmentID, lines, quantities); err != nil {
			return err
		}
		if err := q.DeleteShipmentLines(ctx, shipmentID); err != nil {
			return fmt.Errorf("stock: remove the lines: %w", err)
		}
		change.Target("shipments", shipmentID)
		for _, l := range before {
			deleted := audit.Fields{"shipment_id": shipmentID, "product_id": l.ProductID, "quantity": l.Quantity}
			if l.UnitPrice != "" {
				deleted["unit_price"] = l.UnitPrice
			}
			change.Deleted("shipment_lines", l.ID, deleted)
		}
		if err := writeShipmentLines(ctx, q, change, shipmentID, lines, quantities, prices, now); err != nil {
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

// SendShipment sends a ready shipment the point sends: it is on the way, still the sender's and still
// reserved; a delivery to a guest only once paid. It needs point.stock.edit at the sender and is recorded.
func SendShipment(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	now time.Time) (Shipment, error) {
	return moveShipment(ctx, conn, s, ActionSendShipment, pointID, shipmentID, now,
		func(q *db.Queries, change *audit.Change, sh db.LockShipmentRow) error {
			if sh.Status != ShipmentReady {
				return ErrShipmentNotReady
			}
			// A delivery is paid before it leaves, always (#810).
			if sh.Customer == "guest" && sh.PaymentMethod == "" {
				return ErrDeliveryUnpaid
			}
			if err := q.SendShipment(ctx, db.SendShipmentParams{Now: ts(now), ID: shipmentID}); err != nil {
				return fmt.Errorf("stock: send the shipment: %w", err)
			}
			return change.Updated("shipments", shipmentID, audit.Fields{"status": sh.Status},
				audit.Fields{"status": ShipmentOnTheWay, "dispatched_at": now})
		})
}

// CancelShipment cancels a shipment the point sends while it is not received, a delivery to a guest only
// while it is ready: the goods stay with the sender and the reserve is gone; its request, when there is
// one, stays accepted — a guest's paid. It needs
// point.stock.edit at the sender and is recorded.
func CancelShipment(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	now time.Time) (Shipment, error) {
	return moveShipment(ctx, conn, s, ActionCancelShipment, pointID, shipmentID, now,
		func(q *db.Queries, change *audit.Change, sh db.LockShipmentRow) error {
			if sh.Status != ShipmentReady && sh.Status != ShipmentOnTheWay {
				return ErrShipmentNotOpen
			}
			// A delivery is cancelled, as a whole, only before it leaves (#810).
			if sh.Customer == "guest" && sh.Status != ShipmentReady {
				return ErrDeliveryLeft
			}
			if err := q.CancelShipment(ctx, db.CancelShipmentParams{Now: ts(now), ID: shipmentID}); err != nil {
				return fmt.Errorf("stock: cancel the shipment: %w", err)
			}
			return change.Updated("shipments", shipmentID, audit.Fields{"status": sh.Status},
				audit.Fields{"status": ShipmentCancelled})
		})
}

// moveShipment changes the status of a shipment the point sends, as step does it.
func moveShipment(ctx context.Context, conn audit.Beginner, s *access.Subject, action string, pointID,
	shipmentID pgtype.UUID, now time.Time, step func(*db.Queries, *audit.Change, db.LockShipmentRow) error) (Shipment, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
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

// Shipments lists the shipments of a point, out of it and into it as direction asks — out, in or both —
// and of one status group when asked: open (ready or on the way), received or cancelled. One on the way
// for more than a day stands first, the longest waiting first; the rest newest first. It needs
// point.stock.view at the point. See docs/web/stock.md#shipments.
func Shipments(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, status, direction string,
	now time.Time) ([]Shipment, error) {
	if _, err := s.Can(access.PointStockView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return nil, err
	}
	q := db.New(conn)
	if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
		return nil, err
	}
	return shipmentsOf(ctx, q, pointID, status, direction, pgtype.UUID{}, now)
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
// (#809): for the quantities in accepted — in the base unit — or else what was sent, by the sender's
// batches today, oldest first, each part at its internal price or its cost without one. It needs
// point.stock.view at the point.
func ReadShipment(ctx context.Context, conn db.DBTX, s *access.Subject, pointID, shipmentID pgtype.UUID,
	accepted map[pgtype.UUID]string, now time.Time) (Shipment, error) {
	if _, err := s.Can(access.PointStockView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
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
		pays, err := paysFor(ctx, q, sh.PointID, l.ProductID, quantity)
		if err != nil {
			return Shipment{}, err
		}
		pays = pays.Round(2)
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
			GuestName: r.GuestName, RequestID: r.RequestID, Comment: r.Comment, Lines: []ShipmentLine{},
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
		case ShipmentCancelled:
			// Nothing changes a cancelled shipment, so its last change is its cancellation.
			since = r.UpdatedAt.Time
		}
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

// reservingAt answers the open shipments of a point that hold a product.
func reservingAt(ctx context.Context, q *db.Queries, pointID, productID pgtype.UUID) ([]Reserving, error) {
	rows, err := q.ReservingShipments(ctx, db.ReservingShipmentsParams{PointID: pointID, ProductID: productID})
	if err != nil {
		return nil, fmt.Errorf("stock: read the reserving shipments: %w", err)
	}
	out := make([]Reserving, 0, len(rows))
	for _, r := range rows {
		quantity, err := parseDec(r.Quantity)
		if err != nil {
			return nil, err
		}
		out = append(out, Reserving{ShipmentID: r.ID, Status: r.Status, Customer: r.Customer,
			CustomerPointName: r.CustomerPointName, GuestName: r.GuestName, Quantity: quantity.StringFixed(4)})
	}
	return out, nil
}
