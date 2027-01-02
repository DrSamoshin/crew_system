package stock

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Refunding a guest's order on site or to go (#1123, the sales feature): a completed one, with point.sales.edit,
// by line and quantity, several times until nothing is left. Each line given back is a refund row dated the
// point's day, copying the name, the price and the discount and pointing back at the line, at its share of the
// line's sum; a reason of up to 300 characters may be written, the same on every row. How the money was given back
// is said, and may differ from how it was paid: the refund is one transaction below zero by that method (#1364).
// For a product kept in stock the goods are lost, by default, or back in stock at the last price; consumables
// never come back, nor does anything of a deleted card (#1392). The refund says who made it through the audit log. See docs/operations/selling/refunds.md.

// ActionRefundSaleOrder is the operationId of refunding a guest's order, recorded as its action.
const ActionRefundSaleOrder = "refundSaleOrder"

// SaleRefundLineDraft is a line given back: the order's line, how many in its unit or in kg / l, and whether the
// goods came back into stock — only a product kept in stock; lost by default.
type SaleRefundLineDraft struct {
	LineID      pgtype.UUID
	Quantity    string
	Unit        string
	BackInStock bool
}

// SaleRefundDraft is a refund of a guest's order: the lines given back, the method the money was given back by —
// cash, card or transfer — and an optional reason.
type SaleRefundDraft struct {
	Lines  []SaleRefundLineDraft
	Method string
	Reason string
}

// RefundSaleOrder refunds a completed guest's order on site or to go: see the comment above. It needs
// point.sales.edit and is recorded.
func RefundSaleOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	d SaleRefundDraft, now time.Time) (SaleOrder, error) {
	g, err := s.Can(access.PointSalesEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return SaleOrder{}, err
	}
	if utf8.RuneCountInString(d.Reason) > 300 {
		return SaleOrder{}, ErrRefundReason
	}
	if !paymentMethods[d.Method] {
		return SaleOrder{}, ErrRefundMethod
	}
	drafts := make([]map[string]any, 0, len(d.Lines))
	for _, l := range d.Lines {
		drafts = append(drafts, map[string]any{"line_id": l.LineID, "quantity": l.Quantity, "unit": l.Unit,
			"back_in_stock": l.BackInStock})
	}
	op := audit.Operation{Action: ActionRefundSaleOrder, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "order_id": orderID, "lines": drafts,
			"method": d.Method, "reason": d.Reason}}
	var out SaleOrder
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		day, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		o, err := q.LockGuestOrder(ctx, db.LockGuestOrderParams{ID: orderID, PointID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("stock: find the order: %w", err)
		}
		if o.Status != OrderCompleted {
			return ErrOrderNotCompleted
		}
		lines, err := q.GuestOrderLines(ctx, []pgtype.UUID{orderID})
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		refunded, rows, err := refundedOf(ctx, q, orderID)
		if err != nil {
			return err
		}
		given, discountGiven, backAlready := map[pgtype.UUID]decimal.Decimal{}, map[pgtype.UUID]decimal.Decimal{},
			map[pgtype.UUID]decimal.Decimal{}
		for _, r := range rows {
			if r.Total != "" {
				t, err := parseDec(r.Total)
				if err != nil {
					return err
				}
				given[r.OriginalLineID] = given[r.OriginalLineID].Add(t)
			}
			if err := sumRefund(r, discountGiven, backAlready); err != nil {
				return err
			}
		}
		byID := make(map[pgtype.UUID]db.GuestOrderLinesRow, len(lines))
		for _, l := range lines {
			byID[l.ID] = l
		}
		type giving struct {
			line  db.GuestOrderLinesRow
			share refundShare
		}
		seen := map[pgtype.UUID]bool{}
		var gives []giving
		for _, l := range d.Lines {
			line, ok := byID[l.LineID]
			if !ok || seen[l.LineID] {
				return ErrRefund
			}
			seen[l.LineID] = true
			n, ok := number(l.Quantity, 4, 10, true)
			if !ok {
				return ErrRefund
			}
			f, ok := factor(l.Unit, line.BaseUnit)
			if !ok {
				return ErrSupplyUnit
			}
			quantity, err := parseDec(line.Quantity)
			if err != nil {
				return err
			}
			left := quantity.Sub(refunded[line.ID])
			base := n.Mul(f)
			// Back in stock only what the order took from stock, less what came back already.
			if l.BackInStock {
				if err := backFits(line.FromStock, backAlready[line.ID], base); err != nil {
					return err
				}
			}
			if !base.Equal(base.Round(4)) || !base.IsPositive() || base.GreaterThan(left) {
				return ErrRefund
			}
			gives = append(gives, giving{line: line, share: refundShare{quantity: base, back: l.BackInStock,
				last: base.Equal(left), given: given[line.ID], reason: d.Reason, discount: line.DiscountAmount,
				discountGiven: discountGiven[line.ID], notKept: !kept(line.FromStock)}})
		}
		if len(gives) == 0 {
			return ErrRefund
		}
		var into []pgtype.UUID
		for _, g := range gives {
			if g.share.back {
				into = append(into, g.line.ProductID)
			}
		}
		if err := notDeleted(ctx, q, into, ErrRefundCardDeleted); err != nil {
			return err
		}
		change.Target("orders", orderID)
		sum := decimal.Zero
		for _, g := range gives {
			row := db.OrderLinesRow{ID: g.line.ID, Position: g.line.Position, ProductID: g.line.ProductID,
				Name: g.line.Name, BaseUnit: g.line.BaseUnit, Quantity: g.line.Quantity, FromStock: g.line.FromStock,
				UnitPrice: g.line.UnitPrice, Total: g.line.Total, DiscountAmount: g.line.DiscountAmount}
			back, err := refundLine(ctx, q, s, change, pointID, orderID, row, g.share, day, now)
			if err != nil {
				return err
			}
			sum = sum.Add(back)
		}
		if err := writeRefund(ctx, q, s, change, pointID, orderID, sum, d.Method, day, now); err != nil {
			return err
		}
		out, err = readSaleOrder(ctx, q, pointID, orderID)
		return err
	})
	if err != nil {
		return SaleOrder{}, err
	}
	// Who made the refund is in the audit record, written as the transaction ends: read the order again.
	if read, ok := conn.(db.DBTX); ok {
		return readSaleOrder(ctx, db.New(read), pointID, orderID)
	}
	return out, nil
}
