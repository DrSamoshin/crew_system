package stock

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What the Sales screens read (#1121, the sales feature): the guests' orders in progress at a point, the oldest
// first, and an order with everything it carries — its lines with their discounts, the total and the payment,
// tags and comment, and its refunds with who made each, when and the reason; how far it is refunded and whether
// anything is left to refund. Read with point.sales.view; no cost is shown. See docs/web/sales.md#in-progress
// and #an-order, and docs/operations/selling/refunds.md#two-totals-both-correct.

// SaleRefund is a refund row of a guest's order: the line it gives back, how much in the base unit, at what sum,
// whether the goods came back into stock, the point's day it is dated, the reason, when and who made it.
type SaleRefund struct {
	ID             pgtype.UUID
	LineID         pgtype.UUID
	ProductID      pgtype.UUID
	Name           string
	BaseUnit       string
	Quantity       string
	Total          string
	BackInStock    bool
	Day            time.Time
	Reason         string
	RefundedAt     time.Time
	RefundedByName string
}

// SaleOrders answers the guests' orders of the point on site or to go that are in progress, the oldest first,
// each with its lines, tags and comment. It needs point.sales.view. See docs/web/sales.md#in-progress.
func SaleOrders(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, now time.Time) ([]SaleOrder, error) {
	q := db.New(conn)
	if _, err := salesAt(ctx, q, s, access.PointSalesView, pointID, now); err != nil {
		return nil, err
	}
	ids, err := q.SaleOrdersInProgress(ctx, pointID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the orders in progress: %w", err)
	}
	out := make([]SaleOrder, 0, len(ids))
	for _, id := range ids {
		o, err := readSaleOrder(ctx, q, pointID, id)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

// ReadSaleOrder answers a guest's order of the point on site or to go with everything it carries. It needs
// point.sales.view. See docs/web/sales.md#an-order.
func ReadSaleOrder(ctx context.Context, conn db.DBTX, s *access.Subject, pointID, orderID pgtype.UUID,
	now time.Time) (SaleOrder, error) {
	q := db.New(conn)
	if _, err := salesAt(ctx, q, s, access.PointSalesView, pointID, now); err != nil {
		return SaleOrder{}, err
	}
	return readSaleOrder(ctx, q, pointID, orderID)
}

// saleRefunds fills the order's refunds: its refund rows, what was given back of each line, how far it is
// refunded, whether anything is left to refund, and what it brings now — its total less what was given back.
// The lines are netted, as every response nets refunds out: a line's quantity and total less what was given
// back of it, a line given back whole left out; the stored total stays the original.
func saleRefunds(ctx context.Context, q *db.Queries, out *SaleOrder) error {
	rows, err := q.SaleOrderRefunds(ctx, out.ID)
	if err != nil {
		return fmt.Errorf("stock: read the refunds: %w", err)
	}
	back, sums := map[pgtype.UUID]decimal.Decimal{}, map[pgtype.UUID]decimal.Decimal{}
	given := decimal.Zero
	out.Refunds = make([]SaleRefund, 0, len(rows))
	for _, r := range rows {
		quantity, err := parseDec(r.Quantity)
		if err != nil {
			return err
		}
		back[r.OriginalLineID] = back[r.OriginalLineID].Add(quantity)
		if r.Total != "" {
			t, err := parseDec(r.Total)
			if err != nil {
				return err
			}
			given = given.Add(t)
			sums[r.OriginalLineID] = sums[r.OriginalLineID].Add(t)
		}
		out.Refunds = append(out.Refunds, SaleRefund{ID: r.ID, LineID: r.OriginalLineID, ProductID: r.ProductID,
			Name: r.Name, BaseUnit: r.BaseUnit, Quantity: quantity.StringFixed(4), Total: r.Total,
			BackInStock: r.ReturnedToStock, Day: r.RefundedOn.Time, Reason: r.Reason, RefundedAt: r.CreatedAt.Time,
			RefundedByName: r.RefundedByName})
	}
	left := false
	netted := make([]SaleLine, 0, len(out.Lines))
	for _, l := range out.Lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return err
		}
		l.Refunded = back[l.ID].StringFixed(4)
		rest := quantity.Sub(back[l.ID])
		if !rest.IsPositive() {
			continue
		}
		left = true
		l.Quantity = rest.StringFixed(4)
		if l.Total != "" && len(rows) > 0 {
			t, err := parseDec(l.Total)
			if err != nil {
				return err
			}
			l.Total = t.Sub(sums[l.ID]).StringFixed(2)
		}
		netted = append(netted, l)
	}
	out.Lines = netted
	switch {
	case len(rows) == 0:
		out.Refunded = ""
	case left:
		out.Refunded = RefundedPartly
	default:
		out.Refunded = RefundedWhole
	}
	out.Refundable = out.Status == OrderCompleted && left
	total := decimal.Zero
	if out.Total != "" {
		if total, err = parseDec(out.Total); err != nil {
			return err
		}
	}
	out.BringsNow = total.Sub(given).StringFixed(2)
	return nil
}

// SalePoint is a point the reader opens in Sales: its name, its closing date, the order types it works with
// that a guest's order takes, and whether the reader holds point.sales.edit there.
type SalePoint struct {
	ID       pgtype.UUID
	Name     string
	ClosesOn *time.Time
	OnSite   bool
	Takeaway bool
	Shipment bool
	Edit     bool
}

// SalePoints answers the points the subject opens in Sales, by name: those where they hold point.sales.view and
// that work with On site, Takeaway or Shipment, closed ones with their closing date. Whoever has none is not
// found. See docs/web/sales.md#sales.
func SalePoints(ctx context.Context, conn db.DBTX, s *access.Subject) ([]SalePoint, error) {
	rows, err := db.New(conn).SalePointsOf(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the points: %w", err)
	}
	out := []SalePoint{}
	for _, r := range rows {
		if !r.OrdersOnSite && !r.OrdersTakeaway && !r.OrdersShipment {
			continue
		}
		view, err := holds(s, access.PointSalesView, r.ID)
		if err != nil {
			return nil, err
		}
		if !view {
			continue
		}
		edit, err := holds(s, access.PointSalesEdit, r.ID)
		if err != nil {
			return nil, err
		}
		p := SalePoint{ID: r.ID, Name: r.Name, OnSite: r.OrdersOnSite, Takeaway: r.OrdersTakeaway,
			Shipment: r.OrdersShipment, Edit: edit}
		if r.ClosesOn.Valid {
			d := r.ClosesOn.Time
			p.ClosesOn = &d
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, access.ErrNotFound
	}
	return out, nil
}
