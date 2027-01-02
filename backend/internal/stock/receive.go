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

// Receiving a shipment (#809, the shipments feature): the receiving point confirms the quantity of every
// line, never above what was sent, with point.stock.edit there, and stock moves in that one act.
//
// The road of an order (#939): its goods left the sender when the order was completed. The accepted
// quantity enters the receiver's stock (transfer_in, on the receiver's day) at its share of the order
// line's total — the internal price of the batches it took, or their cost — as ordinary stock with no
// internal price of its own. For what is missing the system writes a refund row on the order: the missing
// quantity at its share of the line's sum, not returned, dated the sender's day of the receipt; nothing
// returns to the sender's stock. See docs/operations/transfers/shipment-and-receipt.md#what-a-receipt-does
// and docs/operations/selling/refunds.md#accepted-fewer-than-sent.

// ActionReceiveShipment is the operationId of receiving a shipment, recorded as its action.
const ActionReceiveShipment = "receiveShipment"

var (
	// ErrShipmentAccepted is returned for a receipt that does not give every line of the shipment once,
	// with a quantity of zero or more, up to four decimals and never above what was sent.
	ErrShipmentAccepted = errors.New("stock: a receipt confirms every line, never above what was sent")
	// ErrShipmentNothingAccepted is returned for a receipt that accepts nothing: the sender cancels the
	// shipment instead.
	ErrShipmentNothingAccepted = errors.New("stock: when nothing arrived, the sender cancels the shipment")
)

// acceptedOf checks a receipt's lines against the shipment's: each line given once, of zero or more with
// up to four decimals in its unit or in kg / l, never above what was sent. It answers the accepted
// quantities in base units.
func acceptedOf(lines []db.ShipmentLinesRow, given []ShipmentLineDraft) (map[pgtype.UUID]decimal.Decimal, error) {
	sent := map[pgtype.UUID]db.ShipmentLinesRow{}
	for _, l := range lines {
		sent[l.ProductID] = l
	}
	out := map[pgtype.UUID]decimal.Decimal{}
	for _, g := range given {
		l, ok := sent[g.ProductID]
		if _, twice := out[g.ProductID]; !ok || twice {
			return nil, ErrShipmentAccepted
		}
		n, ok := number(g.Quantity, 4, 10, false)
		if !ok {
			return nil, ErrShipmentAccepted
		}
		f, ok := factor(g.Unit, l.BaseUnit)
		if !ok {
			return nil, ErrSupplyUnit
		}
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return nil, err
		}
		base := n.Mul(f)
		if !base.Equal(base.Round(4)) || base.GreaterThan(quantity) {
			return nil, ErrShipmentAccepted
		}
		out[g.ProductID] = base
	}
	if len(out) != len(lines) {
		return nil, ErrShipmentAccepted
	}
	return out, nil
}

// ReceiveShipment receives a shipment to the point, ready or on the way, with the quantity accepted of
// every line. It needs point.stock.edit at the receiving point and is recorded.
func ReceiveShipment(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, shipmentID pgtype.UUID,
	lines []ShipmentLineDraft, now time.Time) (Shipment, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Shipment{}, err
	}
	op := audit.Operation{Action: ActionReceiveShipment, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "shipment_id": shipmentID,
			"lines": shipmentDraftsOf(lines)}}
	var out Shipment
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		receiverDay, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		sh, err := q.LockShipment(ctx, db.LockShipmentParams{ID: shipmentID, OrgID: s.OrgID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("stock: find the shipment: %w", err)
		}
		if sh.Customer != "point" || sh.CustomerPointID != pointID {
			return access.ErrNotFound
		}
		if sh.Status != ShipmentReady && sh.Status != ShipmentOnTheWay {
			return ErrShipmentNotOpen
		}
		senderDay, err := pointToday(ctx, q, s, sh.PointID, now)
		if err != nil {
			return err
		}
		sent, err := q.ShipmentLines(ctx, []pgtype.UUID{shipmentID})
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		accepted, err := acceptedOf(sent, lines)
		if err != nil {
			return err
		}
		some := false
		for _, a := range accepted {
			some = some || a.IsPositive()
		}
		if !some {
			return ErrShipmentNothingAccepted
		}
		change.Target("shipments", shipmentID)
		shares, err := orderSharesOf(ctx, q, sh.OrderID)
		if err != nil {
			return err
		}
		// In one order of products, so two receipts never wait on each other.
		sort.Slice(sent, func(a, b int) bool {
			return bytes.Compare(sent[a].ProductID.Bytes[:], sent[b].ProductID.Bytes[:]) < 0
		})
		for _, l := range sent {
			a := accepted[l.ProductID]
			an, err := numeric(a, 4)
			if err != nil {
				return err
			}
			if err := q.SetShipmentLineAccepted(ctx, db.SetShipmentLineAcceptedParams{Accepted: an, Now: ts(now),
				ID: l.ID}); err != nil {
				return fmt.Errorf("stock: record the accepted quantity: %w", err)
			}
			if err := change.Updated("shipment_lines", l.ID, audit.Fields{"accepted_quantity": nil},
				audit.Fields{"accepted_quantity": a.StringFixed(4)}); err != nil {
				return err
			}
			sentQty, err := parseDec(l.Quantity)
			if err != nil {
				return err
			}
			share, ok := shares[l.ProductID]
			if !ok {
				return fmt.Errorf("stock: the shipment's %s is not on its order", namedProduct(l.ProductID, "").ID)
			}
			if err := receiveOrderLine(ctx, q, s, change, pointID, shipmentID, sh.OrderID, l.ProductID, share,
				sentQty, a, senderDay, receiverDay, now); err != nil {
				return err
			}
		}
		if err := q.ReceiveShipment(ctx, db.ReceiveShipmentParams{ReceivedOn: pgtype.Date{Time: senderDay, Valid: true},
			ReceivedBy: s.UserID, Now: ts(now), ID: shipmentID}); err != nil {
			return fmt.Errorf("stock: receive the shipment: %w", err)
		}
		if err := change.Updated("shipments", shipmentID, audit.Fields{"status": sh.Status},
			audit.Fields{"status": ShipmentReceived, "received_on": senderDay.Format(time.DateOnly),
				"received_by": s.UserID}); err != nil {
			return err
		}
		// The restock lines its request was made from are received (#1029).
		if err := receiveRestockLines(ctx, q, change, sh.OrderID, now); err != nil {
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

// orderShare is an order line as its shipment is received: what it held and the sum it was completed at.
type orderShare struct {
	lineID   pgtype.UUID
	quantity decimal.Decimal
	total    decimal.Decimal
	// cost is what the goods sent of it really cost, with the month_economics feature; nil when not known (#1313).
	cost *sentCost
}

// sentCost is what a quantity sent to another point really cost, with the VAT in it (#1320).
type sentCost struct {
	quantity, amount, vat decimal.Decimal
}

// of is what a part of the quantity sent really cost, and a base unit of it.
func (c *sentCost) of(quantity decimal.Decimal) *Made {
	if c == nil || !c.quantity.IsPositive() || !quantity.IsPositive() {
		return nil
	}
	amount := c.amount.Mul(quantity).Div(c.quantity).Round(4)
	return &Made{Price: c.amount.DivRound(c.quantity, 6), Amount: amount, UnitVAT: c.vat.DivRound(c.quantity, 6),
		VATAmount: c.vat.Mul(quantity).Div(c.quantity).Round(4)}
}

// of is a quantity's share of the line's sum, two decimals.
func (o orderShare) of(quantity decimal.Decimal) decimal.Decimal {
	if !o.quantity.IsPositive() {
		return decimal.Zero
	}
	return o.total.Mul(quantity).Div(o.quantity).Round(2)
}

// orderSharesOf answers the lines of an order by product, refund rows left out, with what each really cost as it
// left the sender's stock while the month_economics feature is on.
func orderSharesOf(ctx context.Context, q *db.Queries, orderID pgtype.UUID) (map[pgtype.UUID]orderShare, error) {
	lines, err := q.OrderLines(ctx, []pgtype.UUID{orderID})
	if err != nil {
		return nil, fmt.Errorf("stock: read the order's lines: %w", err)
	}
	costs := map[pgtype.UUID]*sentCost{}
	if economicsOn(ctx) {
		rows, err := q.OrderSentCosts(ctx, orderID)
		if err != nil {
			return nil, fmt.Errorf("stock: read what the goods sent cost: %w", err)
		}
		for _, r := range rows {
			made, err := optionalDec(r.MadeAmount)
			if err != nil {
				return nil, err
			}
			if made == nil {
				continue
			}
			quantity, err := parseDec(r.Quantity)
			if err != nil {
				return nil, err
			}
			vat, err := parseDec(r.MadeVatAmount)
			if err != nil {
				return nil, err
			}
			costs[r.ProductID] = &sentCost{quantity: quantity, amount: *made, vat: vat}
		}
	}
	out := make(map[pgtype.UUID]orderShare, len(lines))
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return nil, err
		}
		total := decimal.Zero
		if l.Total != "" {
			if total, err = parseDec(l.Total); err != nil {
				return nil, err
			}
		}
		out[l.ProductID] = orderShare{lineID: l.ID, quantity: quantity, total: total,
			cost: costs[l.ProductID]}
	}
	return out, nil
}

// receiveOrderLine receives one line of an order's shipment: what was accepted enters the receiver's stock at
// its share of the order line's sum, and for what is missing a refund row is written on the order, not
// returned, at the rest of the sum of what was sent.
func receiveOrderLine(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, receiverID,
	shipmentID, orderID, productID pgtype.UUID, share orderShare, sent, accepted decimal.Decimal, senderDay, receiverDay,
	now time.Time) error {
	pays := share.of(accepted)
	if accepted.IsPositive() {
		if _, err := lockBatches(ctx, q, receiverID, productID); err != nil {
			return err
		}
		before, err := snapshot(ctx, q, receiverID, productID)
		if err != nil {
			return err
		}
		// Goods from an own point: with the sales feature they keep to batches of their own (#1149), and with
		// month_economics both prices (#1313). Their price has no VAT, what they really cost keeps its own (#1320).
		in := Move{PointID: receiverID, ProductID: productID, Type: MoveTransferIn, Day: receiverDay, UserID: s.UserID,
			ShipmentID: shipmentID, FromPoint: true, Made: share.cost.of(accepted)}
		id, err := PutPaid(ctx, q, in, accepted, pays.Div(accepted).Round(6), pays, now)
		if err != nil {
			return err
		}
		change.Created("stock_movements", id, audit.Fields{"point_id": receiverID, "product_id": productID,
			"type": MoveTransferIn, "quantity": accepted.StringFixed(4), "amount": pays.StringFixed(4),
			"occurred_on": receiverDay.Format(time.DateOnly), "user_id": s.UserID, "shipment_id": shipmentID})
		if err := recordBatches(ctx, q, change, receiverID, productID, before); err != nil {
			return err
		}
	}
	missing := sent.Sub(accepted)
	if !missing.IsPositive() {
		return nil
	}
	refund := share.of(sent).Sub(pays)
	mn, err := numeric(missing, 4)
	if err != nil {
		return err
	}
	tn, err := numeric(refund, 2)
	if err != nil {
		return err
	}
	id, err := q.InsertRefundLine(ctx, db.InsertRefundLineParams{Quantity: mn, Total: tn,
		ReturnedToStock: pgtype.Bool{Bool: false, Valid: true}, RefundedOn: pgtype.Date{Time: senderDay, Valid: true},
		Now: ts(now), OriginalID: share.lineID})
	if err != nil {
		return fmt.Errorf("stock: write the refund: %w", err)
	}
	change.Created("order_lines", id, audit.Fields{"order_id": orderID, "product_id": productID, "quantity": missing.StringFixed(4),
		"total": refund.StringFixed(2), "is_refund": true, "original_line_id": share.lineID, "returned_to_stock": false,
		"refunded_on": senderDay.Format(time.DateOnly)})
	return nil
}

// shipmentDraftsOf is the lines as the audit log records the request.
func shipmentDraftsOf(lines []ShipmentLineDraft) []map[string]any {
	out := make([]map[string]any, 0, len(lines))
	for _, l := range lines {
		out = append(out, map[string]any{"product_id": l.ProductID, "quantity": l.Quantity, "unit": l.Unit})
	}
	return out
}
