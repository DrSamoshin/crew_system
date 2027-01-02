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

// Ship again and refunds by hand (#927, the shipments feature). A completed order to ship whose shipment was
// cancelled or not accepted is shipped again with what was not refunded; one refunded whole is not. A completed
// order to ship is refunded by line and quantity, several times until nothing is left, once its shipment has
// ended, and never what another point received: each line a refund row dated the point's day, the goods back
// in stock at the last price (a refund movement) or lost; for a guest also the delivery price, whole and once.
// No reason is asked. Reading an order lists its refunds, the system's included, and says Refunded or Partly
// refunded from its rows. See docs/operations/selling/refunds.md and
// docs/operations/transfers/shipment-and-receipt.md#statuses.

// The operationIds of shipping an order again and refunding one, recorded as their actions.
const (
	ActionShipOrderAgain = "shipOrderAgain"
	// ActionShipSaleOrderAgain ships a guest's delivery again from Sales (#1154).
	ActionShipSaleOrderAgain = "shipSaleOrderAgain"
	ActionRefundOrder        = "refundOrder"
)

// MoveRefund is goods returned into stock with a refund (#927).
const MoveRefund = "refund"

// How far an order is refunded, read from its refund rows: in part, or every line whole.
const (
	RefundedPartly = "partly_refunded"
	RefundedWhole  = "refunded"
)

var (
	// ErrOrderNotShippedAgain is returned for shipping again an order that is not a completed order to ship
	// whose latest shipment was cancelled or not accepted.
	ErrOrderNotShippedAgain = errors.New("stock: only a completed order whose shipment was cancelled or not accepted is shipped again")
	// ErrOrderRefundedWhole is returned for shipping again an order refunded whole.
	ErrOrderRefundedWhole = errors.New("stock: the order is refunded whole; nothing is left to ship")
	// ErrOrderNotCompleted is returned for refunding an order that is not completed.
	ErrOrderNotCompleted = errors.New("stock: only a completed order is refunded")
	// ErrOrderShipmentOpen is returned for refunding an order while its shipment is ready or on the way.
	ErrOrderShipmentOpen = errors.New("stock: the order's shipment is open; it ends first")
	// ErrOrderReceived is returned for refunding an order whose shipment another point received.
	ErrOrderReceived = errors.New("stock: what another point received is not refunded by hand")
	// ErrRefund is returned for a refund that gives back nothing, a product not on the order or twice, a
	// quantity not above zero or above what is left of the line, or a delivery price that is not a guest's or
	// was already given back.
	ErrRefund = errors.New("stock: a refund gives back lines of the order, each once and never above what is left, or a guest's delivery price once")
	// ErrRefundReason is returned for a refund's reason over 300 characters (#1123).
	ErrRefundReason = errors.New("stock: a refund's reason has up to 300 characters")
	// ErrRefundMethod is returned for a guest's refund that does not say cash, card or transfer, and for one of an
	// order for a point that says any: nobody paid it (#1364).
	ErrRefundMethod = errors.New("stock: a guest's refund is given back in cash, by card or by transfer, a point's by none")
)

// RefundLineDraft is a line given back: the product, how many in its unit or in kg / l, and whether the goods
// came back into stock; lost by default.
type RefundLineDraft struct {
	ProductID   pgtype.UUID
	Quantity    string
	Unit        string
	BackInStock bool
}

// RefundDraft is a refund: the lines given back and, for a guest, whether the delivery price is.
type RefundDraft struct {
	Lines    []RefundLineDraft
	Delivery bool
	// Method is how a guest's money was given back: cash, card or transfer (#1364).
	Method string
	// Reason is optional, up to 300 characters, the same on every row of the refund (#1123).
	Reason string
}

// OrderRefund is a refund row of an order, in the base unit: what was given back, at what sum, whether the goods
// came back into stock, and the point's day it is dated.
type OrderRefund struct {
	ID          pgtype.UUID
	ProductID   pgtype.UUID
	Name        string
	BaseUnit    string
	Quantity    string
	Total       string
	BackInStock bool
	Day         time.Time
	// The reason, when it was made and by whom; nobody for the system's (#1367).
	Reason         string
	RefundedAt     time.Time
	RefundedByName string
}

// refundedOf answers what was given back of each line of an order, and its refund rows.
func refundedOf(ctx context.Context, q *db.Queries, orderID pgtype.UUID) (map[pgtype.UUID]decimal.Decimal,
	[]db.OrderRefundsRow, error) {
	rows, err := q.OrderRefunds(ctx, []pgtype.UUID{orderID})
	if err != nil {
		return nil, nil, fmt.Errorf("stock: read the refunds: %w", err)
	}
	out, err := refundedBy(rows)
	return out, rows, err
}

// refundedBy sums an order's refund rows by the line they give back.
func refundedBy(rows []db.OrderRefundsRow) (map[pgtype.UUID]decimal.Decimal, error) {
	out := map[pgtype.UUID]decimal.Decimal{}
	for _, r := range rows {
		quantity, err := parseDec(r.Quantity)
		if err != nil {
			return nil, err
		}
		out[r.OriginalLineID] = out[r.OriginalLineID].Add(quantity)
	}
	return out, nil
}

// refundState says how far an order is refunded: whole when every line was given back in full, in part when
// anything was — a line or the delivery price — and else nothing.
func refundState(lines []db.OrderLinesRow, refunded map[pgtype.UUID]decimal.Decimal, rows int,
	delivery bool) (string, error) {
	if rows == 0 && !delivery {
		return "", nil
	}
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return "", err
		}
		if refunded[l.ID].LessThan(quantity) {
			return RefundedPartly, nil
		}
	}
	if len(lines) == 0 {
		return RefundedPartly, nil
	}
	return RefundedWhole, nil
}

// lockOrderToShip finds and locks an order to ship of the point; any other is not found.
func lockOrderToShip(ctx context.Context, q *db.Queries, pointID, orderID pgtype.UUID) (db.LockOrderOfTypesRow, error) {
	o, err := q.LockOrderOfTypes(ctx, db.LockOrderOfTypesParams{ID: orderID, PointID: pointID,
		Types: []string{OrderTypeShipment}})
	if errors.Is(err, pgx.ErrNoRows) {
		return o, access.ErrNotFound
	}
	if err != nil {
		return o, fmt.Errorf("stock: find the order: %w", err)
	}
	return o, nil
}

// ShipOrderAgain makes a new ready shipment of a completed order to ship whose latest shipment was cancelled or
// not accepted, holding the order's lines less what was refunded. It needs point.sales.edit (shipEdit,
// #1367) and is recorded. With the sales feature a guest's delivery is shipped again by ShipSaleOrderAgain (#1154).
func ShipOrderAgain(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	now time.Time) (Order, error) {
	g, err := s.Can(shipEdit(ctx), access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Order{}, err
	}
	op := audit.Operation{Action: ActionShipOrderAgain, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "order_id": orderID}}
	var out Order
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		day, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		o, err := lockOrderToShip(ctx, q, pointID, orderID)
		if err != nil {
			return err
		}
		if salesOn(ctx) && o.Customer == CustomerGuest {
			return ErrOrderGuestInSales
		}
		if err := shipAgain(ctx, q, s, change, pointID, o, now); err != nil {
			return err
		}
		out, err = readShipmentOrder(ctx, q, s, pointID, orderID, day)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// ShipSaleOrderAgain ships again, from Sales, a guest's delivery that is completed and whose latest shipment was
// cancelled or not accepted: a new ready shipment with what was not refunded; one refunded whole is not shipped
// again. It needs point.sales.edit, the sales feature, and is recorded (#1154). See docs/web/sales.md#an-order.
func ShipSaleOrderAgain(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	now time.Time) (SaleOrder, error) {
	if !salesOn(ctx) {
		return SaleOrder{}, access.ErrNotFound
	}
	g, err := s.Can(access.PointSalesEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return SaleOrder{}, err
	}
	op := audit.Operation{Action: ActionShipSaleOrderAgain, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "order_id": orderID}}
	var out SaleOrder
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		o, err := lockOrderToShip(ctx, q, pointID, orderID)
		if err != nil {
			return err
		}
		// Only a guest's delivery; an order for another point is shipped again by ShipOrderAgain.
		if o.Customer != CustomerGuest {
			return access.ErrNotFound
		}
		if err := shipAgain(ctx, q, s, change, pointID, o, now); err != nil {
			return err
		}
		out, err = readSaleOrder(ctx, q, pointID, orderID)
		return err
	})
	if err != nil {
		return SaleOrder{}, err
	}
	return out, nil
}

// shipAgain writes the new ready shipment of a completed order to ship whose latest shipment was cancelled or not
// accepted, holding its lines less what was refunded; it refuses any other, and one refunded whole.
func shipAgain(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID pgtype.UUID,
	o db.LockOrderOfTypesRow, now time.Time) error {
	orderID := o.ID
	if o.Status != OrderCompleted {
		return ErrOrderNotShippedAgain
	}
	statuses, err := q.OrderShipmentStatuses(ctx, orderID)
	if err != nil {
		return fmt.Errorf("stock: read the order's shipments: %w", err)
	}
	if len(statuses) == 0 || statuses[0] != ShipmentCancelled && statuses[0] != ShipmentNotAccepted {
		return ErrOrderNotShippedAgain
	}
	lines, err := q.OrderLines(ctx, []pgtype.UUID{orderID})
	if err != nil {
		return fmt.Errorf("stock: read the lines: %w", err)
	}
	refunded, _, err := refundedOf(ctx, q, orderID)
	if err != nil {
		return err
	}
	type left struct {
		product  pgtype.UUID
		quantity decimal.Decimal
	}
	var rest []left
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return err
		}
		if r := quantity.Sub(refunded[l.ID]); r.IsPositive() {
			rest = append(rest, left{product: l.ProductID, quantity: r})
		}
	}
	if len(rest) == 0 {
		return ErrOrderRefundedWhole
	}
	change.Target("orders", orderID)
	shipmentID, err := q.InsertOrderShipment(ctx, db.InsertOrderShipmentParams{PointID: pointID, OrderID: orderID,
		CreatedBy: s.UserID, Now: ts(now)})
	if err != nil {
		return fmt.Errorf("stock: write the shipment: %w", err)
	}
	change.Created("shipments", shipmentID, audit.Fields{"point_id": pointID, "order_id": orderID,
		"status": ShipmentReady, "created_by": s.UserID})
	for _, r := range rest {
		qn, err := numeric(r.quantity, 4)
		if err != nil {
			return err
		}
		id, err := q.InsertOrderShipmentLine(ctx, db.InsertOrderShipmentLineParams{ShipmentID: shipmentID,
			ProductID: r.product, Quantity: qn, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("stock: write the shipment's line: %w", err)
		}
		change.Created("shipment_lines", id, audit.Fields{"shipment_id": shipmentID, "product_id": r.product,
			"quantity": r.quantity.StringFixed(4)})
	}
	return nil
}

// RefundOrder refunds a completed order to ship whose shipment has ended, and that no other point received: the
// lines given back, each a refund row at its share of the line's sum dated the point's day, back in stock at
// the last price or lost — lost when its card is deleted (#1392); for a guest the delivery price, whole and once. It needs point.stock.edit, or
// with the sales feature point.sales.edit instead, and is recorded.
//
// With the sales feature (#1123, #1367) an order is refunded with point.sales.edit, not point.stock.edit, and a
// reason of up to 300 characters may be given, the same on every row. How a guest's money was given back is said, and
// the refund, its lines and the delivery price together, is one transaction below zero by that method (#1364); without
// the sales feature it is not asked, and the money goes back the way it came.
//
// With the restocking feature, once nothing is left of an order for another point, the restock lines its request was
// made from wait again with the reason of that refund (#1409). See docs/operations/supply/restocking.md#deciding.
func RefundOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	d RefundDraft, now time.Time) (Order, error) {
	g, err := s.Can(shipEdit(ctx), access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Order{}, err
	}
	// A reason comes with sales; without the feature none is kept.
	if !salesOn(ctx) {
		d.Reason = ""
	}
	if utf8.RuneCountInString(d.Reason) > 300 {
		return Order{}, ErrRefundReason
	}
	drafts := make([]map[string]any, 0, len(d.Lines))
	for _, l := range d.Lines {
		drafts = append(drafts, map[string]any{"product_id": l.ProductID, "quantity": l.Quantity, "unit": l.Unit,
			"back_in_stock": l.BackInStock})
	}
	op := audit.Operation{Action: ActionRefundOrder, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "order_id": orderID, "lines": drafts,
			"delivery": d.Delivery, "method": d.Method, "reason": d.Reason}}
	var out Order
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		day, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		o, err := lockOrderToShip(ctx, q, pointID, orderID)
		if err != nil {
			return err
		}
		if o.Status != OrderCompleted {
			return ErrOrderNotCompleted
		}
		method := d.Method
		if o.Customer == CustomerGuest && method == "" && !salesOn(ctx) {
			if method, err = q.OrderPaidBy(ctx, orderID); err != nil {
				return fmt.Errorf("stock: read how the order was paid: %w", err)
			}
		}
		if o.Customer == CustomerGuest && !paymentMethods[method] || o.Customer != CustomerGuest && method != "" {
			return ErrRefundMethod
		}
		statuses, err := q.OrderShipmentStatuses(ctx, orderID)
		if err != nil {
			return fmt.Errorf("stock: read the order's shipments: %w", err)
		}
		if len(statuses) > 0 && (statuses[0] == ShipmentReady || statuses[0] == ShipmentOnTheWay) {
			return ErrOrderShipmentOpen
		}
		if o.Customer == CustomerPoint {
			for _, st := range statuses {
				if st == ShipmentReceived {
					return ErrOrderReceived
				}
			}
		}
		lines, err := q.OrderLines(ctx, []pgtype.UUID{orderID})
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
		// With sales a guest's line comes back into stock only as far as the order took it from there.
		guestSales := salesOn(ctx) && o.Customer == CustomerGuest
		byProduct := make(map[pgtype.UUID]db.OrderLinesRow, len(lines))
		for _, l := range lines {
			byProduct[l.ProductID] = l
		}
		type giving struct {
			line     db.OrderLinesRow
			quantity decimal.Decimal
			back     bool
			last     bool
		}
		seen := map[pgtype.UUID]bool{}
		var gives []giving
		for _, l := range d.Lines {
			line, ok := byProduct[l.ProductID]
			if !ok || seen[l.ProductID] {
				return ErrRefund
			}
			seen[l.ProductID] = true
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
			base := n.Mul(f)
			if !base.Equal(base.Round(4)) || !base.IsPositive() || base.GreaterThan(quantity.Sub(refunded[line.ID])) {
				return ErrRefund
			}
			if guestSales && l.BackInStock {
				if err := backFits(line.FromStock, backAlready[line.ID], base); err != nil {
					return err
				}
			}
			gives = append(gives, giving{line: line, quantity: base, back: l.BackInStock,
				last: base.Equal(quantity.Sub(refunded[line.ID]))})
		}
		if d.Delivery && (o.Customer != CustomerGuest || o.DeliveryPrice == "" || o.DeliveryRefundedOn.Valid) {
			return ErrRefund
		}
		if len(gives) == 0 && !d.Delivery {
			return ErrRefund
		}
		var into []pgtype.UUID
		for _, g := range gives {
			if g.back {
				into = append(into, g.line.ProductID)
			}
		}
		if err := notDeleted(ctx, q, into, ErrRefundCardDeleted); err != nil {
			return err
		}
		change.Target("orders", orderID)
		sum := decimal.Zero
		for _, g := range gives {
			share := refundShare{quantity: g.quantity, back: g.back, last: g.last, given: given[g.line.ID],
				reason: d.Reason, discount: g.line.DiscountAmount, discountGiven: discountGiven[g.line.ID]}
			if guestSales {
				share.notKept = !kept(g.line.FromStock)
			}
			back, err := refundLine(ctx, q, s, change, pointID, orderID, g.line, share, day, now)
			if err != nil {
				return err
			}
			sum = sum.Add(back)
		}
		if d.Delivery {
			if err := q.SetDeliveryRefunded(ctx, db.SetDeliveryRefundedParams{Day: pgtype.Date{Time: day, Valid: true},
				Now: ts(now), ID: orderID}); err != nil {
				return fmt.Errorf("stock: give back the delivery price: %w", err)
			}
			if err := change.Updated("orders", orderID, audit.Fields{"delivery_refunded_on": nil},
				audit.Fields{"delivery_refunded_on": day.Format(time.DateOnly)}); err != nil {
				return err
			}
			price, err := parseDec(o.DeliveryPrice)
			if err != nil {
				return err
			}
			sum = sum.Add(price)
		}
		if o.Customer == CustomerGuest {
			if err := writeRefund(ctx, q, s, change, pointID, orderID, sum, method, day, now); err != nil {
				return err
			}
		}
		// Nothing left of an order for another point, and nothing received: the restock lines its request was made
		// from wait for another decision (#1409).
		if o.Customer == CustomerPoint {
			for _, g := range gives {
				refunded[g.line.ID] = refunded[g.line.ID].Add(g.quantity)
			}
			state, err := refundState(lines, refunded, len(rows)+len(gives), false)
			if err != nil {
				return err
			}
			if state == RefundedWhole {
				if err := giveBackRefundedLines(ctx, q, change, orderID, d.Reason, now); err != nil {
					return err
				}
			}
		}
		out, err = readShipmentOrder(ctx, q, s, pointID, orderID, day)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// refundShare is the part of an order line a refund gives back: how much, whether it is the last of the line,
// and the reason given, if any (#1123). Of a guest's line with a discount, the discount's money and what earlier
// refunds gave back of it.
type refundShare struct {
	quantity   decimal.Decimal
	back, last bool
	// notKept says the line's product was not taken from stock: its row's returned_to_stock is null.
	notKept       bool
	given         decimal.Decimal
	reason        string
	discount      string
	discountGiven decimal.Decimal
}

// refundLine writes the refund row of a quantity of an order line, at its share of the line's sum — the last
// part of a line takes what is left of the sum, given what earlier refunds took, so the parts add up to it —
// and when the goods came back a refund movement into stock at the last price. A guest's line's discount is
// shared out the same way, and the reason kept on the row (#1123). It answers the sum given back.
func refundLine(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID,
	orderID pgtype.UUID, line db.OrderLinesRow, r refundShare, day, now time.Time) (decimal.Decimal, error) {
	quantity, back, last, given := r.quantity, r.back, r.last, r.given
	sum := decimal.Zero
	original, err := parseDec(line.Quantity)
	if err != nil {
		return sum, err
	}
	var total, discount pgtype.Numeric
	fields := audit.Fields{"order_id": orderID, "product_id": line.ProductID, "quantity": quantity.StringFixed(4),
		"is_refund": true, "original_line_id": line.ID, "returned_to_stock": back,
		"refunded_on": day.Format(time.DateOnly)}
	if r.notKept {
		fields["returned_to_stock"] = nil
	}
	if r.reason != "" {
		fields["refund_reason"] = r.reason
	}
	if r.discount != "" && original.IsPositive() {
		off, err := parseDec(r.discount)
		if err != nil {
			return sum, err
		}
		share := off.Mul(quantity).Div(original).Round(2)
		if last {
			share = off.Sub(r.discountGiven)
		}
		if discount, err = numeric(share, 2); err != nil {
			return sum, err
		}
		fields["discount_amount"] = share.StringFixed(2)
	}
	if line.Total != "" && original.IsPositive() {
		of, err := parseDec(line.Total)
		if err != nil {
			return sum, err
		}
		sum = of.Mul(quantity).Div(original).Round(2)
		if last {
			sum = of.Sub(given)
		}
		if total, err = numeric(sum, 2); err != nil {
			return sum, err
		}
		fields["total"] = sum.StringFixed(2)
	}
	qn, err := numeric(quantity, 4)
	if err != nil {
		return sum, err
	}
	id, err := q.InsertRefundLine(ctx, db.InsertRefundLineParams{Quantity: qn, Total: total, DiscountAmount: discount,
		ReturnedToStock: pgtype.Bool{Bool: back, Valid: !r.notKept}, RefundedOn: pgtype.Date{Time: day, Valid: true},
		RefundReason: textOf(r.reason), Now: ts(now), OriginalID: line.ID})
	if err != nil {
		return sum, fmt.Errorf("stock: write the refund: %w", err)
	}
	change.Created("order_lines", id, fields)
	if !back {
		return sum, nil
	}
	// Back in stock at the last price and with that batch's internal price: it tops up the batch the goods
	// entered last.
	arrival, _, err := lastBatch(ctx, q, pointID, line.ProductID)
	if err != nil {
		return sum, err
	}
	before, err := snapshot(ctx, q, pointID, line.ProductID)
	if err != nil {
		return sum, err
	}
	m := Move{PointID: pointID, ProductID: line.ProductID, Type: MoveRefund, Day: day, UserID: s.UserID, OrderID: orderID}
	moveID, err := Put(ctx, q, arrival.into(m, quantity), quantity, arrival.price, arrival.internal, now)
	if err != nil {
		return sum, err
	}
	change.Created("stock_movements", moveID, audit.Fields{"point_id": pointID, "product_id": line.ProductID,
		"type": MoveRefund, "quantity": quantity.StringFixed(4), "amount": quantity.Mul(arrival.price.Round(6)).StringFixed(4),
		"occurred_on": day.Format(time.DateOnly), "user_id": s.UserID, "order_id": orderID})
	return sum, recordBatches(ctx, q, change, pointID, line.ProductID, before)
}

// refundsToRead answers an order's refund rows as it is read; the sums only when shown, as what the order brings:
// a guest's to everybody, a point's — at internal prices — with point.prices.view.
func refundsToRead(rows []db.OrderRefundsRow, sums bool) []OrderRefund {
	out := make([]OrderRefund, 0, len(rows))
	for _, r := range rows {
		quantity, _ := parseDec(r.Quantity)
		refund := OrderRefund{ID: r.ID, ProductID: r.ProductID, Name: r.Name, BaseUnit: r.BaseUnit,
			Quantity: quantity.StringFixed(4), BackInStock: r.ReturnedToStock, Day: r.RefundedOn.Time,
			Reason: r.Reason, RefundedAt: r.CreatedAt.Time, RefundedByName: r.RefundedByName}
		if r.Total != "" && sums {
			refund.Total = fixed2(r.Total)
		}
		out = append(out, refund)
	}
	return out
}

// netLines nets the refunds out of a completed order's lines as they are read, given in the order of its rows:
// each line's quantity less what was returned against it, and a guest's total less the refunds' sums; a line
// with nothing left is gone. See docs/operations/selling/refunds.md#two-totals-both-correct.
func netLines(rows []db.OrderLinesRow, lines []OrderLine, refunds []db.OrderRefundsRow) ([]OrderLine, error) {
	if len(refunds) == 0 || len(rows) != len(lines) {
		return lines, nil
	}
	back, sums := map[pgtype.UUID]decimal.Decimal{}, map[pgtype.UUID]decimal.Decimal{}
	for _, r := range refunds {
		quantity, err := parseDec(r.Quantity)
		if err != nil {
			return nil, err
		}
		back[r.OriginalLineID] = back[r.OriginalLineID].Add(quantity)
		if r.Total != "" {
			t, err := parseDec(r.Total)
			if err != nil {
				return nil, err
			}
			sums[r.OriginalLineID] = sums[r.OriginalLineID].Add(t)
		}
	}
	out := make([]OrderLine, 0, len(lines))
	for i, row := range rows {
		quantity, err := parseDec(row.Quantity)
		if err != nil {
			return nil, err
		}
		left := quantity.Sub(back[row.ID])
		if !left.IsPositive() {
			continue
		}
		line := lines[i]
		line.Planned = left.StringFixed(4)
		if line.Total != "" {
			total, err := parseDec(line.Total)
			if err != nil {
				return nil, err
			}
			line.Total = total.Sub(sums[row.ID]).StringFixed(2)
		}
		out = append(out, line)
	}
	return out, nil
}

// sumRefund adds a refund row's share of the discount, and what it put back into stock, to the sums by line.
func sumRefund(r db.OrderRefundsRow, discountGiven, backAlready map[pgtype.UUID]decimal.Decimal) error {
	if r.DiscountAmount != "" {
		t, err := parseDec(r.DiscountAmount)
		if err != nil {
			return err
		}
		discountGiven[r.OriginalLineID] = discountGiven[r.OriginalLineID].Add(t)
	}
	if r.ReturnedToStock {
		q, err := parseDec(r.Quantity)
		if err != nil {
			return err
		}
		backAlready[r.OriginalLineID] = backAlready[r.OriginalLineID].Add(q)
	}
	return nil
}

// kept says a line took its product from stock.
func kept(fromStock string) bool {
	d, err := parseDec(fromStock)
	return fromStock != "" && err == nil && d.IsPositive()
}

// backFits refuses putting back into stock more of a line than the order took from there, less what came back
// already (#1123).
func backFits(fromStock string, already, quantity decimal.Decimal) error {
	if !kept(fromStock) {
		return ErrRefund
	}
	took, err := parseDec(fromStock)
	if err != nil {
		return err
	}
	if quantity.GreaterThan(took.Sub(already)) {
		return ErrRefund
	}
	return nil
}
