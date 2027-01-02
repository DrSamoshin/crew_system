package stock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Changing an open order (#925, the shipments feature): until it is completed an order to ship changes for
// whom, the day needed, the comment and its lines, an order to stock its lines, each checked as when an order is
// opened; the reserve follows at once, as it is counted from open orders. An order for another point is not made
// one to stock, nor the other way (#1365). The request it came from is never changed.
// See docs/operations/selling/order.md#an-open-order and #four-types.

// ActionChangeOrder is the operationId of changing an open order, recorded as its action.
const ActionChangeOrder = "changeOrder"

// ErrOrderTypeFixed is returned for changing an order to ship into one to stock, or the other way.
var ErrOrderTypeFixed = errors.New("stock: an order to ship is not made one to stock, nor the other way")

// OrderChangeDraft is an open order as it is changed: its type, which stays as it is, and, for an order to ship, what
// ShipOrderDraft holds; for an order to stock only the lines, by their planned quantities.
type OrderChangeDraft struct {
	Type string
	Ship ShipOrderDraft
}

// ChangeOrder changes an open order of the point, of either type. An order to stock needs point.stock.edit, one to
// ship point.sales.edit (shipEdit, #1367). It is recorded: the order's row before and after, and its lines replaced.
func ChangeOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	d OrderChangeDraft, now time.Time) (Order, error) {
	right := access.PointStockEdit
	if d.Type == OrderTypeShipment {
		right = shipEdit(ctx)
	}
	g, err := s.Can(right, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Order{}, err
	}
	request := shipDraftOf(pointID, d.Ship)
	request["order_id"], request["type"] = orderID, d.Type
	if d.Ship.NeededOn.IsZero() {
		delete(request, "needed_on")
	}
	op := audit.Operation{Action: ActionChangeOrder, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
	var out Order
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		day, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		o, err := q.LockOrderOfTypes(ctx, db.LockOrderOfTypesParams{ID: orderID, PointID: pointID,
			Types: orderTypes(true)})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("stock: find the order: %w", err)
		}
		// The right was checked for the type sent: an order of the other one is not found without its own.
		if d.Type != o.Type {
			views, err := orderViews(ctx, s, pointID)
			if err != nil {
				return err
			}
			if !views.sees(o.Type) {
				return access.ErrNotFound
			}
		}
		if o.Status != OrderOpen {
			return ErrOrderNotOpen
		}
		// With sales a guest's order is Sales', not Stock's (#1124).
		if salesOn(ctx) && o.Customer == CustomerGuest {
			return ErrOrderGuestInSales
		}
		if d.Type != o.Type {
			return ErrOrderTypeFixed
		}
		before, err := q.OrderLines(ctx, []pgtype.UUID{orderID})
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		was := headFields(o)
		change.Target("orders", orderID)
		var became audit.Fields
		if o.Type == OrderTypeToStock {
			became, err = changeToStock(ctx, q, s, change, pointID, o, d.Ship.Lines, now)
		} else {
			became, err = changeToShip(ctx, q, s, change, pointID, o, before, d.Ship, day, now)
		}
		if err != nil {
			return err
		}
		for _, l := range before {
			fields := audit.Fields{"order_id": orderID, "position": l.Position, "product_id": l.ProductID,
				"quantity": l.Quantity}
			if l.UnitPrice != "" {
				fields["unit_price"], fields["total"] = fixed2(l.UnitPrice), fixed2(l.Total)
			}
			change.Deleted("order_lines", l.ID, fields)
		}
		if err := change.Updated("orders", orderID, was, became); err != nil {
			return err
		}
		if d.Type == OrderTypeShipment {
			out, err = readShipmentOrder(ctx, q, s, pointID, orderID, day)
			return err
		}
		if out, err = readOrder(ctx, q, s, pointID, orderID, nil); err != nil {
			return err
		}
		out.Type, out.Customer = OrderTypeToStock, CustomerPoint
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// headFields is an order's row as the audit log records it.
func headFields(o db.LockOrderOfTypesRow) audit.Fields {
	f := audit.Fields{"type": o.Type, "customer": o.Customer, "customer_point_id": nil, "guest_name": nil,
		"guest_phone": nil, "guest_address": nil, "delivery_price": nil, "needed_on": nil, "comment": nil,
		"total": nil}
	if o.CustomerPointID.Valid {
		f["customer_point_id"] = o.CustomerPointID
	}
	for k, v := range map[string]string{"guest_name": o.GuestName, "guest_phone": o.GuestPhone,
		"guest_address": o.GuestAddress, "delivery_price": o.DeliveryPrice, "comment": o.Comment, "total": o.Total} {
		if v != "" {
			f[k] = v
		}
	}
	if o.DeliveryPrice != "" {
		f["delivery_price"] = fixed2(o.DeliveryPrice)
	}
	if o.Total != "" {
		f["total"] = fixed2(o.Total)
	}
	if o.NeededOn.Valid {
		f["needed_on"] = o.NeededOn.Time.Format(time.DateOnly)
	}
	return f
}

// changeToStock changes an order to stock: the point works to stock, the lines are products kept in stock with a
// recipe, planned, made all of them.
func changeToStock(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID pgtype.UUID,
	o db.LockOrderOfTypesRow, drafts []ShipLineDraft, now time.Time) (audit.Fields, error) {
	types, err := q.PointOrderTypes(ctx, []pgtype.UUID{pointID})
	if err != nil {
		return nil, fmt.Errorf("stock: read the order types: %w", err)
	}
	if len(types) == 0 || !types[0].OrdersToStock {
		return nil, ErrOrderNotToStock
	}
	lines := make([]OrderLineDraft, 0, len(drafts))
	for _, l := range drafts {
		lines = append(lines, OrderLineDraft(l))
	}
	quantities, cards, err := orderLines(ctx, q, s, lines)
	if err != nil {
		return nil, err
	}
	products := make([]pgtype.UUID, 0, len(cards))
	for _, c := range cards {
		products = append(products, c.ID)
	}
	if err := checkCounted(ctx, q, pointID, o.OccurredOn.Time, products); err != nil {
		return nil, err
	}
	if err := q.SetOrderHead(ctx, db.SetOrderHeadParams{ID: o.ID, Type: OrderTypeToStock, Customer: CustomerPoint,
		Now: ts(now)}); err != nil {
		return nil, fmt.Errorf("stock: change the order: %w", err)
	}
	if err := q.DeleteOrderLines(ctx, o.ID); err != nil {
		return nil, fmt.Errorf("stock: remove the lines: %w", err)
	}
	if err := writeLines(ctx, q, change, o.ID, lines, quantities, now); err != nil {
		return nil, err
	}
	return audit.Fields{"type": OrderTypeToStock, "customer": CustomerPoint, "customer_point_id": nil,
		"guest_name": nil, "guest_phone": nil, "guest_address": nil, "delivery_price": nil, "needed_on": nil,
		"comment": nil, "total": nil}, nil
}

// changeToShip changes an order to ship, checked as OpenShipmentOrder checks a new one; a guest's line of a product
// the order already priced keeps its price.
func changeToShip(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID pgtype.UUID,
	o db.LockOrderOfTypesRow, before []db.OrderLinesRow, d ShipOrderDraft, day time.Time,
	now time.Time) (audit.Fields, error) {
	if err := pointShips(ctx, q, pointID); err != nil {
		return nil, err
	}
	if err := checkComment(d.Comment); err != nil {
		return nil, err
	}
	toGuest := d.Guest != nil
	if toGuest == d.CustomerPointID.Valid {
		return nil, ErrOrderCustomer
	}
	// With sales an order to ship changed here is for another point only (#1124).
	if salesOn(ctx) && toGuest {
		return nil, ErrOrderGuestInSales
	}
	var delivery decimal.Decimal
	var err error
	if toGuest {
		if delivery, err = checkShipGuest(*d.Guest); err != nil {
			return nil, err
		}
	} else if err := checkShipPoint(ctx, q, s, pointID, d.CustomerPointID, now); err != nil {
		return nil, err
	}
	kept := map[pgtype.UUID]decimal.Decimal{}
	if o.Customer == CustomerGuest {
		for _, l := range before {
			if l.UnitPrice == "" {
				continue
			}
			if kept[l.ProductID], err = parseDec(l.UnitPrice); err != nil {
				return nil, err
			}
		}
	}
	lines, err := shipLines(ctx, q, s, pointID, d.Lines, toGuest, day, &shipChange{prices: kept})
	if err != nil {
		return nil, err
	}
	neededOn := dateOf(d.NeededOn)
	params := db.SetOrderHeadParams{ID: o.ID, Type: OrderTypeShipment, Customer: CustomerPoint,
		NeededOn: pgtype.Date{Time: neededOn, Valid: true}, Comment: textOf(d.Comment), Now: ts(now)}
	became := audit.Fields{"type": OrderTypeShipment, "customer": CustomerPoint, "customer_point_id": nil,
		"guest_name": nil, "guest_phone": nil, "guest_address": nil, "delivery_price": nil,
		"needed_on": neededOn.Format(time.DateOnly), "comment": nil, "total": nil}
	if d.Comment != "" {
		became["comment"] = d.Comment
	}
	if toGuest {
		total := delivery
		for _, l := range lines {
			total = total.Add(l.total)
		}
		params.Customer = CustomerGuest
		params.GuestName, params.GuestPhone = textOf(d.Guest.Name), textOf(d.Guest.Phone)
		params.GuestAddress = textOf(d.Guest.Address)
		if params.DeliveryPrice, err = numeric(delivery, 2); err != nil {
			return nil, err
		}
		if params.Total, err = numeric(total, 2); err != nil {
			return nil, err
		}
		became["customer"], became["guest_name"], became["guest_phone"] = CustomerGuest, d.Guest.Name, d.Guest.Phone
		became["guest_address"], became["delivery_price"] = d.Guest.Address, delivery.StringFixed(2)
		became["total"] = total.StringFixed(2)
	} else {
		params.CustomerPointID = d.CustomerPointID
		became["customer_point_id"] = d.CustomerPointID
	}
	if err := q.SetOrderHead(ctx, params); err != nil {
		return nil, fmt.Errorf("stock: change the order: %w", err)
	}
	if err := q.DeleteOrderLines(ctx, o.ID); err != nil {
		return nil, fmt.Errorf("stock: remove the lines: %w", err)
	}
	if err := writeShipLines(ctx, q, change, o.ID, lines, toGuest, now); err != nil {
		return nil, err
	}
	return became, nil
}

// writeShipLines writes an order to ship's lines in their order and records them.
func writeShipLines(ctx context.Context, q *db.Queries, change *audit.Change, orderID pgtype.UUID, lines []shipLine,
	toGuest bool, now time.Time) error {
	for i, l := range lines {
		lp := db.InsertShipmentOrderLineParams{OrderID: orderID, Position: int32(i + 1), ProductID: l.card.ID,
			Now: ts(now)}
		var err error
		if lp.Quantity, err = numeric(l.quantity, 4); err != nil {
			return err
		}
		fields := audit.Fields{"order_id": orderID, "position": i + 1, "product_id": l.card.ID,
			"quantity": l.quantity.StringFixed(4)}
		if toGuest {
			if lp.UnitPrice, err = numeric(l.price, 2); err != nil {
				return err
			}
			if lp.Total, err = numeric(l.total, 2); err != nil {
				return err
			}
			fields["unit_price"], fields["total"] = l.price.StringFixed(2), l.total.StringFixed(2)
		}
		id, err := q.InsertShipmentOrderLine(ctx, lp)
		if err != nil {
			return fmt.Errorf("stock: write the line: %w", err)
		}
		change.Created("order_lines", id, fields)
	}
	return nil
}
