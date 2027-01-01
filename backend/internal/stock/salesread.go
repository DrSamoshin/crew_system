package stock

import (
	"context"
	"errors"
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
// whether the goods came back into stock, the point's day it is dated, the reason, when and who made it, and the method
// the money was given back by, empty when nothing was (#1364).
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
	Method         string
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
			RefundedByName: r.RefundedByName, Method: r.Method})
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
	// A delivery is refunded once its shipment has ended (#1134): not while it is ready or on the way. It is shipped
	// again while its latest shipment was cancelled or not accepted and something is not refunded (#1155).
	if out.Status == OrderCompleted && out.Type == OrderTypeShipment {
		statuses, err := q.OrderShipmentStatuses(ctx, out.ID)
		if err != nil {
			return fmt.Errorf("stock: read the order's shipments: %w", err)
		}
		if len(statuses) > 0 {
			out.ShipmentStatus = statuses[0]
		}
		switch out.ShipmentStatus {
		case ShipmentReady, ShipmentOnTheWay:
			out.Refundable = false
		case ShipmentCancelled, ShipmentNotAccepted:
			// Refundable here already means completed with something left.
			out.ShipsAgain = out.Refundable
		}
	}
	total := decimal.Zero
	if out.Total != "" {
		if total, err = parseDec(out.Total); err != nil {
			return err
		}
	}
	out.BringsNow = total.Sub(given).StringFixed(2)
	return nil
}

// SaleDayFilter is what the Completed tab narrows a day to: the day — the point's today when nil — and, when
// given, an order's number, a type, a method of payment and a tag.
type SaleDayFilter struct {
	Day     *time.Time
	Number  *int32
	Type    string
	Payment string
	TagID   pgtype.UUID
}

// SaleDay is a point's day in Sales: the orders completed on it, the latest first, and what the day brought for
// what is shown — the sum less refunds, how many orders, and cash, card and transfer apart.
type SaleDay struct {
	Day    time.Time
	Orders []SaleOrder
	// PointOrders are those for other points, completed or cancelled while open on the day; in none of the figures (#1367).
	PointOrders []Order
	Sum         string
	Count       int
	Cash        string
	Card        string
	Transfer    string
}

// ErrSaleDayFilter is returned for a type other than on site, takeaway, a delivery or for a point, or a method other than
// cash, card or transfer, in the filters of a day.
var ErrSaleDayFilter = errors.New("stock: a day is filtered by on site, takeaway, delivery or for a point and by cash, card or transfer")

// ReadSaleDay answers a point's day in Sales (#1122): the guests' orders completed on the day, of the filters, the
// latest first, one whose shipment has not ended left out until it does (#1368); and what the day brought of the same filters. Money stands on the day it was paid
// and refunds on the day they were made: the sum is what orders paid that day came to, an order still in progress
// or on the way included, less what refunds made that day gave back, whatever day those orders were paid; each method apart, a
// refund under the method it was given back by, which may not be that of the order (#1364). It needs
// point.sales.view. See docs/web/sales.md#completed.
func ReadSaleDay(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, f SaleDayFilter,
	now time.Time) (SaleDay, error) {
	q := db.New(conn)
	today, err := salesAt(ctx, q, s, access.PointSalesView, pointID, now)
	if err != nil {
		return SaleDay{}, err
	}
	switch f.Type {
	case "", OrderTypeOnSite, OrderTypeTakeaway, OrderTypeShipment, SaleTypePoint:
	default:
		return SaleDay{}, ErrSaleDayFilter
	}
	switch f.Payment {
	case "", PaymentCash, PaymentCard, PaymentTransfer:
	default:
		return SaleDay{}, ErrSaleDayFilter
	}
	day := today
	if f.Day != nil {
		day = dateOf(*f.Day)
	}
	on := pgtype.Date{Time: day, Valid: true}
	var number pgtype.Int4
	if f.Number != nil {
		number = pgtype.Int4{Int32: *f.Number, Valid: true}
	}
	typ, payment := textOf(f.Type), textOf(f.Payment)
	ids, err := q.SaleOrdersOfDay(ctx, db.SaleOrdersOfDayParams{PointID: pointID, Day: on, Number: number, Type: typ,
		Payment: payment, TagID: f.TagID})
	if err != nil {
		return SaleDay{}, fmt.Errorf("stock: read the day's orders: %w", err)
	}
	out := SaleDay{Day: day, Orders: make([]SaleOrder, 0, len(ids)), PointOrders: []Order{}}
	for _, id := range ids {
		o, err := readSaleOrder(ctx, q, pointID, id)
		if err != nil {
			return SaleDay{}, err
		}
		out.Orders = append(out.Orders, o)
	}
	// Nobody pays for an order for another point and it has no tags, so either filter leaves them out (#1367).
	if (f.Type == "" || f.Type == SaleTypePoint) && f.Payment == "" && !f.TagID.Valid {
		if out.PointOrders, err = pointOrdersOfDay(ctx, q, s, pointID, day, number, today); err != nil {
			return SaleDay{}, err
		}
	}
	paid, err := q.SaleDayPaid(ctx, db.SaleDayPaidParams{PointID: pointID, Day: on, Number: number, Type: typ,
		Payment: payment, TagID: f.TagID})
	if err != nil {
		return SaleDay{}, fmt.Errorf("stock: read what the day was paid: %w", err)
	}
	refunded, err := q.SaleDayRefunded(ctx, db.SaleDayRefundedParams{PointID: pointID, Day: on, Number: number,
		Type: typ, Payment: payment, TagID: f.TagID})
	if err != nil {
		return SaleDay{}, fmt.Errorf("stock: read what the day gave back: %w", err)
	}
	by := map[string]decimal.Decimal{}
	for _, r := range paid {
		t, err := parseDec(r.Total)
		if err != nil {
			return SaleDay{}, err
		}
		by[r.PaymentMethod] = by[r.PaymentMethod].Add(t)
		out.Count += int(r.Orders)
	}
	for _, r := range refunded {
		t, err := parseDec(r.Total)
		if err != nil {
			return SaleDay{}, err
		}
		by[r.PaymentMethod] = by[r.PaymentMethod].Sub(t)
	}
	sum := decimal.Zero
	for _, v := range by {
		sum = sum.Add(v)
	}
	out.Sum, out.Cash = sum.StringFixed(2), by[PaymentCash].StringFixed(2)
	out.Card, out.Transfer = by[PaymentCard].StringFixed(2), by[PaymentTransfer].StringFixed(2)
	return out, nil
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
	// Timezone is the point's time zone, by which the screens show its times and days (#1210).
	Timezone string
}

// SalePoints answers the points the subject opens in Sales, by name: those where they hold point.sales.view and
// that work with On site, Takeaway or Shipment, or where anything is left: a shipment that has not ended (#1368) or a
// request that waits for an answer (#1369), which are dealt with nowhere else; closed ones with their closing date. Whoever has none is not found. See docs/web/sales.md#sales.
func SalePoints(ctx context.Context, conn db.DBTX, s *access.Subject) ([]SalePoint, error) {
	rows, err := db.New(conn).SalePointsOf(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the points: %w", err)
	}
	out := []SalePoint{}
	for _, r := range rows {
		if !r.OrdersOnSite && !r.OrdersTakeaway && !r.OrdersShipment && !r.AnythingLeft {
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
			Shipment: r.OrdersShipment, Edit: edit, Timezone: r.Timezone}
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
