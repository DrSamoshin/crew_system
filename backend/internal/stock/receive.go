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
// line, never above what was sent, with point.stock.edit there, and stock moves in that one act. The
// accepted quantity leaves the sender's batches oldest first (transfer_out, on the sender's day) and
// enters the receiver's at the internal price of those batches, or at their cost when they have none
// (transfer_in, on the receiver's day), as ordinary stock with no internal price of its own: shipped on,
// it goes at what it cost. What was not accepted stays with the sender. The request, when there is one,
// is done. The difference between what entered and what left is the sender's profit on the day of the
// receipt: SenderProfit reads it for the month report, and a shipment never answers it. See
// docs/operations/transfers/shipment-and-receipt.md#what-a-receipt-does.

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

// valueOf is what a part taken from a batch is worth to the receiver: its internal price, or its cost
// when it has none, per base unit.
func valueOf(t Taken) decimal.Decimal {
	if t.InternalPrice != nil {
		return *t.InternalPrice
	}
	return t.UnitPrice
}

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
			if !a.IsPositive() {
				continue
			}
			if err := transfer(ctx, q, s, change, sh.PointID, pointID, shipmentID, l.ProductID, a, senderDay,
				receiverDay, now); err != nil {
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

// transfer moves an accepted quantity of a product: out of the sender's batches oldest first at cost, and
// into the receiver's at what each part is worth — its internal price, or its cost without one — one
// movement for each such price.
func transfer(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, senderID, receiverID,
	shipmentID, productID pgtype.UUID, quantity decimal.Decimal, senderDay, receiverDay, now time.Time) error {
	// Both points' batches locked in one order of points, so two receipts going opposite ways never wait
	// on each other.
	first, second := senderID, receiverID
	if bytes.Compare(second.Bytes[:], first.Bytes[:]) < 0 {
		first, second = second, first
	}
	for _, p := range []pgtype.UUID{first, second} {
		if _, err := lockBatches(ctx, q, p, productID); err != nil {
			return err
		}
	}
	senderBefore, err := snapshot(ctx, q, senderID, productID)
	if err != nil {
		return err
	}
	receiverBefore, err := snapshot(ctx, q, receiverID, productID)
	if err != nil {
		return err
	}
	out := Move{PointID: senderID, ProductID: productID, Type: MoveTransferOut, Day: senderDay, UserID: s.UserID,
		ShipmentID: shipmentID}
	taken, outID, err := Take(ctx, q, out, quantity, now)
	if err != nil {
		return err
	}
	cost := decimal.Zero
	var prices []decimal.Decimal
	byPrice := map[string]decimal.Decimal{}
	for _, t := range taken {
		cost = cost.Add(t.Quantity.Mul(t.UnitPrice))
		v := valueOf(t).Round(6)
		k := v.String()
		if _, ok := byPrice[k]; !ok {
			prices = append(prices, v)
		}
		byPrice[k] = byPrice[k].Add(t.Quantity)
	}
	change.Created("stock_movements", outID, audit.Fields{"point_id": senderID, "product_id": productID,
		"type": MoveTransferOut, "quantity": quantity.Neg().StringFixed(4), "amount": cost.Neg().StringFixed(4),
		"occurred_on": senderDay.Format(time.DateOnly), "user_id": s.UserID, "shipment_id": shipmentID})
	if err := recordBatches(ctx, q, change, senderID, productID, senderBefore); err != nil {
		return err
	}
	for i, price := range prices {
		part := byPrice[price.String()]
		if !part.Round(4).IsPositive() {
			continue
		}
		in := Move{PointID: receiverID, ProductID: productID, Type: MoveTransferIn, Day: receiverDay, UserID: s.UserID,
			ShipmentID: shipmentID}
		// The batches are in the FIFO order by when they were created: each part a moment after the one
		// before, so what left the sender first leaves the receiver first.
		id, err := Put(ctx, q, in, part, price, nil, now.Add(time.Duration(i)*time.Microsecond))
		if err != nil {
			return err
		}
		change.Created("stock_movements", id, audit.Fields{"point_id": receiverID, "product_id": productID,
			"type": MoveTransferIn, "quantity": part.StringFixed(4), "amount": part.Mul(price).StringFixed(4),
			"occurred_on": receiverDay.Format(time.DateOnly), "user_id": s.UserID, "shipment_id": shipmentID})
	}
	return recordBatches(ctx, q, change, receiverID, productID, receiverBefore)
}

// paysFor is what the receiver would pay for a quantity of a product by the sender's batches today,
// oldest first as Take walks them: each part at its internal price, or its cost without one. Nothing is
// taken.
func paysFor(ctx context.Context, q *db.Queries, senderID, productID pgtype.UUID, quantity decimal.Decimal) (decimal.Decimal, error) {
	rows, err := q.ProductBatches(ctx, db.ProductBatchesParams{PointID: senderID, ProductID: productID})
	if err != nil {
		return decimal.Zero, fmt.Errorf("stock: read the batches: %w", err)
	}
	total, remaining := decimal.Zero, quantity
	for i, r := range rows {
		if !remaining.IsPositive() {
			break
		}
		have, err := parseDec(r.Quantity)
		if err != nil {
			return decimal.Zero, err
		}
		give := remaining
		if i < len(rows)-1 {
			if !have.IsPositive() {
				continue
			}
			if have.LessThan(give) {
				give = have
			}
		}
		price, err := parseDec(r.UnitPrice)
		if err != nil {
			return decimal.Zero, err
		}
		if r.InternalPrice != "" {
			if price, err = parseDec(r.InternalPrice); err != nil {
				return decimal.Zero, err
			}
		}
		total, remaining = total.Add(give.Mul(price)), remaining.Sub(give)
	}
	return total, nil
}

// SenderProfit is what the received shipments of a point brought it between two of its days, both
// included: what entered the receivers less what left the point at cost. It is the sender's profit for
// the month report, never answered on a shipment. See
// docs/operations/transfers/shipment-and-receipt.md#what-a-receipt-does.
func SenderProfit(ctx context.Context, q *db.Queries, pointID pgtype.UUID, from, to time.Time) (decimal.Decimal, error) {
	rows, err := q.SenderProfit(ctx, db.SenderProfitParams{PointID: pointID,
		FromDay: pgtype.Date{Time: from, Valid: true}, ToDay: pgtype.Date{Time: to, Valid: true}})
	if err != nil {
		return decimal.Zero, fmt.Errorf("stock: read the shipments' profit: %w", err)
	}
	total := decimal.Zero
	for _, r := range rows {
		entered, err := parseDec(r.Entered)
		if err != nil {
			return decimal.Zero, err
		}
		left, err := parseDec(r.LeftAtCost)
		if err != nil {
			return decimal.Zero, err
		}
		total = total.Add(entered.Sub(left))
	}
	return total, nil
}

// shipmentDraftsOf is the lines as the audit log records the request.
func shipmentDraftsOf(lines []ShipmentLineDraft) []map[string]any {
	out := make([]map[string]any, 0, len(lines))
	for _, l := range lines {
		out = append(out, map[string]any{"product_id": l.ProductID, "quantity": l.Quantity, "unit": l.Unit})
	}
	return out
}
