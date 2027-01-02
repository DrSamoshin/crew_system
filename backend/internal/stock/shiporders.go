package stock

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Orders to ship (#938, the shipments feature): a point with the order type Shipment opens an order for
// another open point of the organisation or for a guest by delivery, with the day it is needed, a comment
// and products kept in stock. It says what is to be handed over and nothing more (#1365): what of it is ready
// and what is made the system counts (see shareOut), and of a product without a recipe the rest is missing
// (#954). A guest's line
// keeps the external price at the point on the day it is added. Nothing leaves stock until it is completed.
// See docs/operations/selling/order.md#an-open-order and #from-a-request-or-without-one.

// The order types and customers, as orders stores them.
const (
	OrderTypeToStock  = "to_stock"
	OrderTypeShipment = "shipment"
	CustomerPoint     = "point"
	CustomerGuest     = "guest"
)

var (
	// ErrOrderNotShipment is returned for an order to ship at a point without the order type Shipment.
	ErrOrderNotShipment = errors.New("stock: the point does not have the order type shipment")
	// ErrOrderCustomer is returned for an order to ship for a point that is not another open point of the
	// organisation, or for a guest without a name, telephone and address within their lengths.
	ErrOrderCustomer = errors.New("stock: an order ships to another open point of the organisation or to a guest with a name, telephone and address")
	// ErrOrderGuestInSales is returned for an order to ship to a guest written or changed as one for a point while
	// sales are on: a delivery is written paid (#1124).
	ErrOrderGuestInSales = errors.New("stock: with sales a delivery to a guest is written in Sales")
)

// ShipLineDraft is a line of an order to ship as it is entered: a product and a quantity in its unit or in
// kg / l.
type ShipLineDraft struct {
	ProductID pgtype.UUID
	Quantity  string
	Unit      string
}

// Guest is a guest an order ships to by delivery.
type Guest struct {
	Name          string
	Phone         string
	Address       string
	DeliveryPrice string
}

// ShipOrderDraft is an order to ship as it is opened: for another point or for a guest, exactly one.
type ShipOrderDraft struct {
	CustomerPointID pgtype.UUID
	Guest           *Guest
	NeededOn        time.Time
	Comment         string
	Lines           []ShipLineDraft
	// Complete opens and completes an order for a point in one act: Open and complete (#1367).
	Complete bool
}

// shipLine is a checked line: the quantity in the base unit, and for a guest the price and total.
type shipLine struct {
	card     db.MakeableCardRow
	quantity decimal.Decimal
	price    decimal.Decimal
	total    decimal.Decimal
}

// checkShipGuest refuses an empty or too long name, telephone or address, and a delivery price that is
// not zero or more with up to two decimals. It answers the delivery price.
func checkShipGuest(g Guest) (decimal.Decimal, error) {
	for _, f := range []struct {
		value string
		max   int
	}{{g.Name, 100}, {g.Phone, 30}, {g.Address, 300}} {
		if n := utf8.RuneCountInString(f.value); strings.TrimSpace(f.value) == "" || n > f.max {
			return decimal.Decimal{}, ErrOrderCustomer
		}
	}
	price, ok := number(g.DeliveryPrice, 2, 8, false)
	if !ok {
		return decimal.Decimal{}, ErrRequestDeliveryPrice
	}
	return price, nil
}

// checkShipPoint refuses a customer point that is not another point of the organisation open in its own
// today, as Stock reads it.
func checkShipPoint(ctx context.Context, q *db.Queries, s *access.Subject, pointID, customerID pgtype.UUID,
	now time.Time) error {
	if customerID == pointID {
		return ErrOrderCustomer
	}
	p, err := q.GetPoint(ctx, db.GetPointParams{OrgID: s.OrgID, ID: customerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrOrderCustomer
	}
	if err != nil {
		return fmt.Errorf("stock: find the customer point: %w", err)
	}
	day, err := today(p.Timezone, now)
	if err != nil {
		return err
	}
	if p.ClosesOn.Valid && !p.ClosesOn.Time.After(day) {
		return ErrOrderCustomer
	}
	return nil
}

// available answers what is available of each product at the point: on hand less the reserve, never
// below zero.
func available(ctx context.Context, q *db.Queries, pointID, exceptOrder pgtype.UUID, products []pgtype.UUID) (map[pgtype.UUID]decimal.Decimal, error) {
	rows, err := q.OnHandOf(ctx, db.OnHandOfParams{PointID: pointID, Ids: products})
	if err != nil {
		return nil, fmt.Errorf("stock: read what is on hand: %w", err)
	}
	reserved, err := reservedAt(ctx, q, pointID, exceptOrder)
	if err != nil {
		return nil, err
	}
	out := make(map[pgtype.UUID]decimal.Decimal, len(products))
	for _, r := range rows {
		on, err := parseDec(r.OnHand)
		if err != nil {
			return nil, err
		}
		out[r.ProductID] = on
	}
	for _, p := range products {
		a := out[p].Sub(reserved[p])
		if a.IsNegative() {
			a = decimal.Zero
		}
		out[p] = a
	}
	return out, nil
}

// shipChange is an order to ship being changed (#925): a guest's line of a product it already has keeps the price it
// was added at.
type shipChange struct {
	prices map[pgtype.UUID]decimal.Decimal
}

// shipLines checks the lines of an order to ship: each a shown product of the organisation kept in
// stock, on one line, its quantity above zero in its unit or in kg / l. More than is available is not refused.
// For a guest each takes the external price in force at the point on day.
func shipLines(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID, lines []ShipLineDraft,
	guest bool, day time.Time, change *shipChange) ([]shipLine, error) {
	if len(lines) == 0 {
		return nil, ErrOrderNoLines
	}
	out := make([]shipLine, 0, len(lines))
	seen := map[pgtype.UUID]bool{}
	products := make([]pgtype.UUID, 0, len(lines))
	for _, l := range lines {
		if seen[l.ProductID] {
			return nil, ErrOrderProductTwice
		}
		seen[l.ProductID] = true
		n, ok := number(l.Quantity, 4, 10, true)
		if !ok {
			return nil, ErrOrderQuantity
		}
		card, err := q.MakeableCard(ctx, db.MakeableCardParams{OrgID: s.OrgID, ID: l.ProductID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRequestProduct
		}
		if err != nil {
			return nil, fmt.Errorf("stock: read the card: %w", err)
		}
		if !stocked(ctx, card.IsStored, card.IsConsumable) || !card.IsActive {
			return nil, ErrRequestProduct
		}
		f, ok := factor(l.Unit, card.BaseUnit)
		if !ok {
			return nil, ErrSupplyUnit
		}
		base := n.Mul(f)
		if base.GreaterThanOrEqual(decimal.New(1, 10)) || !base.Round(4).IsPositive() {
			return nil, ErrOrderQuantity
		}
		out = append(out, shipLine{card: card, quantity: base.Round(4)})
		products = append(products, card.ID)
	}
	// The batches stay locked until the order is written, so nothing an order made is cancelled while this one reserves
	// it; locked in the order of the products' ids, as every other walk locks them.
	locking := append([]pgtype.UUID{}, products...)
	sort.Slice(locking, func(a, b int) bool { return bytes.Compare(locking[a].Bytes[:], locking[b].Bytes[:]) < 0 })
	for _, p := range locking {
		if _, err := q.LockProductBatches(ctx, db.LockProductBatchesParams{PointID: pointID, ProductID: p}); err != nil {
			return nil, fmt.Errorf("stock: lock the batches: %w", err)
		}
	}
	if guest {
		drafts := make([]RequestLineDraft, 0, len(out))
		for _, l := range out {
			drafts = append(drafts, RequestLineDraft{ProductID: l.card.ID})
		}
		var kept map[pgtype.UUID]decimal.Decimal
		if change != nil {
			kept = change.prices
		}
		prices, err := guestPrices(ctx, q, pointID, day, drafts, kept)
		if err != nil {
			return nil, err
		}
		for i := range out {
			out[i].price = prices[out[i].card.ID]
			out[i].total = lineWorth(out[i].price, out[i].quantity, out[i].card.BaseUnit)
		}
	}
	return out, nil
}

// pointShips refuses a point without the order type Shipment.
func pointShips(ctx context.Context, q *db.Queries, pointID pgtype.UUID) error {
	types, err := q.PointOrderTypes(ctx, []pgtype.UUID{pointID})
	if err != nil {
		return fmt.Errorf("stock: read the order types: %w", err)
	}
	if len(types) == 0 || !types[0].OrdersShipment {
		return ErrOrderNotShipment
	}
	return nil
}

// OpenShipmentOrder opens an order to ship at a point with the order type Shipment, on the point's today:
// for another open point of the organisation or for a guest with a name, telephone, address and delivery
// price (zero allowed), the day it is needed, a comment of up to 500 characters and its lines (see
// shipLines). The number is taken inside the insert, per point and day. Nothing leaves stock; an
// ingredient short is a warning in the answer, never a refusal. With Complete it is completed in the same act, and
// what refuses completing it refuses all of it (#1367). It needs point.sales.edit (shipEdit) and is recorded.
// See docs/operations/selling/order.md#from-a-request-or-without-one.
func OpenShipmentOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID,
	d ShipOrderDraft, now time.Time) (Order, error) {
	g, err := s.Can(shipEdit(ctx), access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Order{}, err
	}
	op := audit.Operation{Action: ActionOpenOrder, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: shipDraftOf(pointID, d)}
	var out Order
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		day, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		// With sales an order to ship written here is for another point only (#1124).
		if salesOn(ctx) && d.Guest != nil {
			return ErrOrderGuestInSales
		}
		id, err := openShipOrder(ctx, q, s, change, pointID, d, pgtype.UUID{}, day, now)
		if err != nil {
			return err
		}
		var short []catalogue.Named
		if d.Complete {
			if short, err = completeShipmentOrder(ctx, q, s, change, pointID, id, "", day, now); err != nil {
				return err
			}
		}
		if out, err = readShipmentOrder(ctx, q, s, pointID, id, day); err != nil {
			return err
		}
		out.Short = short
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// openShipOrder writes an order to ship inside a write, checked as OpenShipmentOrder describes, on day; from a
// request when requestID is set (#924). It answers the order's id.
func openShipOrder(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID pgtype.UUID,
	d ShipOrderDraft, requestID pgtype.UUID, day, now time.Time) (pgtype.UUID, error) {
	none := pgtype.UUID{}
	if err := pointShips(ctx, q, pointID); err != nil {
		return none, err
	}
	if err := checkComment(d.Comment); err != nil {
		return none, err
	}
	toGuest := d.Guest != nil
	if toGuest == d.CustomerPointID.Valid {
		return none, ErrOrderCustomer
	}
	var delivery decimal.Decimal
	var err error
	if toGuest {
		if delivery, err = checkShipGuest(*d.Guest); err != nil {
			return none, err
		}
	} else if err := checkShipPoint(ctx, q, s, pointID, d.CustomerPointID, now); err != nil {
		return none, err
	}
	if _, err := q.LockPointForOrder(ctx, pointID); err != nil {
		return none, fmt.Errorf("stock: lock the point: %w", err)
	}
	lines, err := shipLines(ctx, q, s, pointID, d.Lines, toGuest, day, nil)
	if err != nil {
		return none, err
	}
	neededOn := dateOf(d.NeededOn)
	params := db.InsertShipmentOrderParams{PointID: pointID, OccurredOn: pgtype.Date{Time: day, Valid: true},
		Customer: CustomerPoint, NeededOn: pgtype.Date{Time: neededOn, Valid: true}, Comment: textOf(d.Comment),
		RequestID: requestID, CreatedBy: s.UserID, Now: ts(now)}
	created := audit.Fields{"point_id": pointID, "occurred_on": day.Format(time.DateOnly),
		"type": OrderTypeShipment, "status": OrderOpen, "needed_on": neededOn.Format(time.DateOnly),
		"created_by": s.UserID}
	if requestID.Valid {
		created["request_id"] = requestID
	}
	if d.Comment != "" {
		created["comment"] = d.Comment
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
			return none, err
		}
		if params.Total, err = numeric(total, 2); err != nil {
			return none, err
		}
		created["guest_name"], created["guest_phone"], created["guest_address"] = d.Guest.Name, d.Guest.Phone,
			d.Guest.Address
		created["delivery_price"], created["total"] = delivery.StringFixed(2), total.StringFixed(2)
	} else {
		params.CustomerPointID = d.CustomerPointID
		created["customer_point_id"] = d.CustomerPointID
	}
	created["customer"] = params.Customer
	row, err := q.InsertShipmentOrder(ctx, params)
	if err != nil {
		return none, fmt.Errorf("stock: open the order: %w", err)
	}
	created["number"] = row.Number
	change.Target("orders", row.ID)
	change.Created("orders", row.ID, created)
	if err := writeShipLines(ctx, q, change, row.ID, lines, toGuest, now); err != nil {
		return none, err
	}
	return row.ID, nil
}

// shipDraftOf is the draft as the audit log records the request.
func shipDraftOf(pointID pgtype.UUID, d ShipOrderDraft) map[string]any {
	lines := make([]map[string]any, 0, len(d.Lines))
	for _, l := range d.Lines {
		lines = append(lines, map[string]any{"product_id": l.ProductID, "quantity": l.Quantity, "unit": l.Unit})
	}
	out := map[string]any{"point_id": pointID, "type": OrderTypeShipment,
		"needed_on": dateOf(d.NeededOn).Format(time.DateOnly), "lines": lines}
	if d.Comment != "" {
		out["comment"] = d.Comment
	}
	if d.Complete {
		out["complete"] = true
	}
	if d.CustomerPointID.Valid {
		out["customer_point_id"] = d.CustomerPointID
	}
	if d.Guest != nil {
		out["guest_name"], out["guest_phone"], out["guest_address"] = d.Guest.Name, d.Guest.Phone, d.Guest.Address
		out["delivery_price"] = d.Guest.DeliveryPrice
	}
	return out
}

// orderTypes are the types read: to stock, and with the shipments feature shipment too.
func orderTypes(shipments bool) []string {
	if shipments {
		return []string{OrderTypeToStock, OrderTypeShipment}
	}
	return []string{OrderTypeToStock}
}

// findOrder answers the head of an order of the point, to stock or to ship.
func findOrder(ctx context.Context, q *db.Queries, pointID, orderID pgtype.UUID) (db.GetOrdersRow, error) {
	rows, err := q.GetOrders(ctx, db.GetOrdersParams{Ids: []pgtype.UUID{orderID}, PointID: pointID, Types: orderTypes(true)})
	if err != nil {
		return db.GetOrdersRow{}, fmt.Errorf("stock: find the order: %w", err)
	}
	if len(rows) == 0 {
		return db.GetOrdersRow{}, access.ErrNotFound
	}
	return rows[0], nil
}

// shipOrdersRead is what orders to ship are put together from, read for all of them at once (#1395): by order its
// lines, latest shipment, refund rows and what its goods cost; by request what was asked; by shipment what it
// carries; and what the open orders of the point take ready. prices says whether the subject holds point.prices.view.
type shipOrdersRead struct {
	prices    bool
	lines     map[pgtype.UUID][]db.OrderLinesRow
	asked     map[pgtype.UUID]map[pgtype.UUID]decimal.Decimal
	shares    map[shareKey]decimal.Decimal
	shipments map[pgtype.UUID]db.ShipmentsOfOrdersRow
	shipped   map[pgtype.UUID][]ShippedLine
	costs     map[pgtype.UUID]string
	refunds   map[pgtype.UUID][]db.OrderRefundsRow
}

// readShipmentOrder answers an order to ship of the point: a list of one.
func readShipmentOrder(ctx context.Context, q *db.Queries, s *access.Subject, pointID, orderID pgtype.UUID,
	day time.Time) (Order, error) {
	out, err := readShipmentOrders(ctx, q, s, pointID, []pgtype.UUID{orderID}, day)
	if err != nil {
		return Order{}, err
	}
	return out[0], nil
}

// readShipmentOrders answers the orders to ship of the point given, in their order, each as shipmentOrder puts it
// together. What is stored of them is read for all at once (#1395); only what an open one is estimated to take and
// bring is counted order by order. One that is not there is not found.
func readShipmentOrders(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID, ids []pgtype.UUID,
	day time.Time) ([]Order, error) {
	out := make([]Order, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	heads, err := q.GetOrders(ctx, db.GetOrdersParams{Ids: ids, PointID: pointID, Types: []string{OrderTypeShipment}})
	if err != nil {
		return nil, fmt.Errorf("stock: find the orders: %w", err)
	}
	byID := make(map[pgtype.UUID]db.GetOrdersRow, len(heads))
	var requests, closed, completed []pgtype.UUID
	reserves := false
	for _, o := range heads {
		byID[o.ID] = o
		requests = append(requests, o.RequestID)
		switch {
		case o.Status != OrderOpen:
			closed = append(closed, o.ID)
			if o.Status == OrderCompleted {
				completed = append(completed, o.ID)
			}
		case o.Customer != CustomerGuest:
			reserves = true
		}
	}
	for _, id := range ids {
		if _, ok := byID[id]; !ok {
			return nil, access.ErrNotFound
		}
	}
	var read shipOrdersRead
	if read.prices, err = holds(s, access.PointPricesView, pointID); err != nil {
		return nil, err
	}
	lines, err := q.OrderLines(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("stock: read the lines: %w", err)
	}
	read.lines = byOrder(lines, func(r db.OrderLinesRow) pgtype.UUID { return r.OrderID })
	if read.asked, err = askedOf(ctx, q, requests); err != nil {
		return nil, err
	}
	if reserves {
		if _, read.shares, err = orderReservations(ctx, q, pointID, pgtype.UUID{}); err != nil {
			return nil, err
		}
	}
	if len(closed) > 0 {
		if read.shipments, err = latestShipments(ctx, q, closed); err != nil {
			return nil, err
		}
		carried := make([]pgtype.UUID, 0, len(read.shipments))
		for _, sh := range read.shipments {
			carried = append(carried, sh.ID)
		}
		if read.shipped, err = shippedOf(ctx, q, carried); err != nil {
			return nil, err
		}
		refunds, err := q.OrderRefunds(ctx, closed)
		if err != nil {
			return nil, fmt.Errorf("stock: read the refunds: %w", err)
		}
		read.refunds = byOrder(refunds, func(r db.OrderRefundsRow) pgtype.UUID { return r.OrderID })
	}
	if read.prices {
		if read.costs, err = leftStockOf(ctx, q, completed); err != nil {
			return nil, err
		}
	}
	for _, id := range ids {
		o, err := shipmentOrder(ctx, q, s, pointID, byID[id], read, day)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

// leftStockOf answers what the goods of each completed order cost as they left stock, zero when nothing left.
func leftStockOf(ctx context.Context, q *db.Queries, ids []pgtype.UUID) (map[pgtype.UUID]string, error) {
	out := make(map[pgtype.UUID]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	for _, id := range ids {
		out[id] = "0.00"
	}
	rows, err := q.OrdersLeftStock(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("stock: read what the orders' goods cost: %w", err)
	}
	for _, r := range rows {
		out[r.OrderID] = fixed2(r.Cost)
	}
	return out, nil
}

// shipmentOrder puts together an order to ship: for whom, the day needed, the comment and per line what was
// asked when it came from a request, the quantity and, while it is open, what is missing; what leaves stock to
// make what is not ready, short ones first, for an open one; and what it brings: a guest's sum to pay, and a
// point's sum at internal prices only with point.prices.view. What it cost is known once it is completed.
func shipmentOrder(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID, o db.GetOrdersRow,
	read shipOrdersRead, day time.Time) (Order, error) {
	prices, lines, asked := read.prices, read.lines[o.ID], read.asked[o.RequestID]
	out := orderHead(o)
	out.PointID = pointID
	missing := map[pgtype.UUID]decimal.Decimal{}
	var ready map[pgtype.UUID]decimal.Decimal
	if o.Status == OrderOpen {
		ids := make([]pgtype.UUID, 0, len(lines))
		for _, l := range lines {
			ids = append(ids, l.ProductID)
		}
		on := pgtype.Date{Time: day, Valid: true}
		making, err := catalogue.MakingAt(ctx, q, ids, pointID, on)
		if err != nil {
			return Order{}, err
		}
		if o.Customer != CustomerGuest {
			ready = readyIn(read.shares, o.ID)
		}
		toMake := map[pgtype.UUID]decimal.Decimal{}
		for _, l := range lines {
			toMake[l.ProductID] = decimal.Zero
			if o.Customer == CustomerGuest {
				// A guest's order takes the product itself.
				continue
			}
			quantity, err := parseDec(l.Quantity)
			if err != nil {
				return Order{}, err
			}
			// A product without a recipe is never made: what is not ready is missing (#954).
			if _, ok := making.Recipe(l.ProductID); ok {
				toMake[l.ProductID] = quantity.Sub(ready[l.ProductID])
			} else {
				missing[l.ProductID] = quantity.Sub(ready[l.ProductID])
			}
		}
		// What leaves stock to make the rest, worked through line by line.
		if out, err = estimateOrder(ctx, q, out, lines, pointID, on, toMake, ready, false); err != nil {
			return Order{}, err
		}
		// Sales shows no balances (#1367): which ingredients are short, and not what is on hand of them, unless the
		// subject reads Stock too.
		stocks, err := holds(s, access.PointStockView, pointID)
		if err != nil {
			return Order{}, err
		}
		if !stocks {
			for i := range out.Ingredients {
				out.Ingredients[i].OnHand, out.Ingredients[i].Stays = "", ""
			}
		}
	} else {
		for _, l := range lines {
			out.Lines = append(out.Lines, OrderLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit})
		}
	}
	// The lines of an order to ship: asked, quantity, missing, and a guest's price.
	for i, l := range lines {
		quantity, _ := parseDec(l.Quantity)
		line := &out.Lines[i]
		line.Planned, line.Made, line.CardDeleted = quantity.StringFixed(4), "", l.CardDeleted
		if o.Status == OrderOpen {
			line.Missing = missing[l.ProductID].StringFixed(4)
		}
		if a, ok := asked[l.ProductID]; ok {
			line.Asked = a.StringFixed(4)
		}
		if l.UnitPrice != "" {
			line.UnitPrice, line.Total = fixed2(l.UnitPrice), fixed2(l.Total)
		} else if l.Total != "" && prices {
			// Between points, once completed: the internal price of the batches it took (#926).
			line.Total = fixed2(l.Total)
		}
	}
	if o.Status != OrderOpen {
		// Completed (#926): its shipment and status, and with prices.view what its goods cost as they left.
		if sh, ok := read.shipments[o.ID]; ok {
			out.ShipmentID, out.ShipmentStatus, out.Shipped = sh.ID, sh.Status, read.shipped[sh.ID]
		}
		if prices && o.Status == OrderCompleted {
			out.Cost = read.costs[o.ID]
		}
		if o.Total != "" && (o.Customer == CustomerGuest || prices) {
			out.Brings = fixed2(o.Total)
		}
		// Its refunds (#927): both totals, and how far it is refunded.
		rows := read.refunds[o.ID]
		refunded, err := refundedBy(rows)
		if err != nil {
			return Order{}, err
		}
		out.Refunds = refundsToRead(rows, out.Brings != "")
		// Lists and responses net refunds out: a line less what was returned, gone when nothing is left.
		if out.Lines, err = netLines(lines, out.Lines, rows); err != nil {
			return Order{}, err
		}
		if o.DeliveryRefundedOn.Valid {
			d := o.DeliveryRefundedOn.Time
			out.DeliveryRefundedOn = &d
		}
		if out.Refunded, err = refundState(lines, refunded, len(rows), o.DeliveryRefundedOn.Valid); err != nil {
			return Order{}, err
		}
		if out.Brings != "" {
			stands, err := parseDec(o.Total)
			if err != nil {
				return Order{}, err
			}
			for _, r := range rows {
				if r.Total != "" {
					t, err := parseDec(r.Total)
					if err != nil {
						return Order{}, err
					}
					stands = stands.Sub(t)
				}
			}
			if o.DeliveryRefundedOn.Valid && o.DeliveryPrice != "" {
				d, err := parseDec(o.DeliveryPrice)
				if err != nil {
					return Order{}, err
				}
				stands = stands.Sub(d)
			}
			out.BringsNow = stands.StringFixed(2)
		}
		return out, nil
	}
	if o.Customer == CustomerGuest {
		var err error
		out.Brings, err = guestBrings(out.DeliveryPrice, lines)
		return out, err
	}
	if prices {
		ids := make([]pgtype.UUID, 0, len(lines))
		for _, l := range lines {
			ids = append(ids, l.ProductID)
		}
		at, err := worthAt(ctx, q, pointID, ids, day)
		if err != nil {
			return Order{}, err
		}
		if out.Brings, err = pointBrings(lines, ready, at); err != nil {
			return Order{}, err
		}
	}
	return out, nil
}

// orderHead is an order's head as GetOrders reads it.
func orderHead(o db.GetOrdersRow) Order {
	out := Order{ID: o.ID, Number: o.Number, Day: o.OccurredOn.Time, Status: o.Status, Type: o.Type,
		Customer: o.Customer, CreatedByName: o.CreatedByName, Lines: []OrderLine{}, Ingredients: []OrderIngredient{},
		Unpriced: []catalogue.Named{}, CustomerPointID: o.CustomerPointID, CustomerPointName: o.CustomerPointName,
		GuestName: o.GuestName, GuestPhone: o.GuestPhone, GuestAddress: o.GuestAddress, Comment: o.Comment,
		RequestID: o.RequestID, PaymentMethod: o.PaymentMethod, RequestedByName: o.RequestedByName}
	opened := o.CreatedAt.Time
	out.CreatedAt = &opened
	if o.DeliveryPrice != "" {
		out.DeliveryPrice = fixed2(o.DeliveryPrice)
	}
	if o.NeededOn.Valid {
		d := o.NeededOn.Time
		out.NeededOn = &d
	}
	if o.CompletedAt.Valid {
		at := o.CompletedAt.Time
		out.CompletedAt = &at
	}
	// Only an open order to ship is cancelled, and nothing changes it after that.
	if o.Status == OrderCancelled && o.Type == OrderTypeShipment {
		at := o.UpdatedAt.Time
		out.CancelledAt = &at
	}
	return out
}

// askedOf answers what each request asked for, by product; the ids of orders without a request are empty and ask for
// nothing.
func askedOf(ctx context.Context, q *db.Queries, requests []pgtype.UUID) (map[pgtype.UUID]map[pgtype.UUID]decimal.Decimal, error) {
	out := map[pgtype.UUID]map[pgtype.UUID]decimal.Decimal{}
	var ids []pgtype.UUID
	for _, id := range requests {
		if id.Valid {
			ids = append(ids, id)
			out[id] = map[pgtype.UUID]decimal.Decimal{}
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.RequestLineQuantities(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("stock: read what was asked: %w", err)
	}
	for _, r := range rows {
		if out[r.RequestID][r.ProductID], err = parseDec(r.Quantity); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// worthRead is what products are worth between points, at a point on a day: the internal prices in force, what making
// them costs, and the batches of each, oldest first.
type worthRead struct {
	internal map[pgtype.UUID]decimal.Decimal
	making   *catalogue.Making
	batches  map[pgtype.UUID][]db.BatchPricesOfRow
}

// worthAt reads what the products are worth at the point on day, for all of them at once (#1398).
func worthAt(ctx context.Context, q *db.Queries, pointID pgtype.UUID, products []pgtype.UUID, day time.Time) (worthRead, error) {
	on := pgtype.Date{Time: day, Valid: true}
	rows, err := q.InternalPricesInForce(ctx, db.InternalPricesInForceParams{PointID: pointID, Ids: products, Day: on})
	if err != nil {
		return worthRead{}, fmt.Errorf("stock: read the internal prices: %w", err)
	}
	out := worthRead{internal: map[pgtype.UUID]decimal.Decimal{}, batches: map[pgtype.UUID][]db.BatchPricesOfRow{}}
	for _, r := range rows {
		if r.Price == "" {
			continue
		}
		if out.internal[r.ProductID], err = parseDec(r.Price); err != nil {
			return worthRead{}, err
		}
	}
	if out.making, err = catalogue.MakingAt(ctx, q, products, pointID, on); err != nil {
		return worthRead{}, err
	}
	batches, err := q.BatchPricesOf(ctx, db.BatchPricesOfParams{PointID: pointID, Ids: products})
	if err != nil {
		return worthRead{}, fmt.Errorf("stock: read the batches: %w", err)
	}
	for _, b := range batches {
		out.batches[b.ProductID] = append(out.batches[b.ProductID], b)
	}
	return out, nil
}

// guestBrings is what an order to ship for a guest brings: the sum to pay, its lines and the delivery price.
func guestBrings(deliveryPrice string, lines []db.OrderLinesRow) (string, error) {
	total := decimal.Zero
	if deliveryPrice != "" {
		d, err := parseDec(deliveryPrice)
		if err != nil {
			return "", err
		}
		total = d
	}
	for _, l := range lines {
		if l.Total == "" {
			continue
		}
		t, err := parseDec(l.Total)
		if err != nil {
			return "", err
		}
		total = total.Add(t)
	}
	return total.StringFixed(2), nil
}

// pointBrings is what an open order for another point brings: each line at the internal price in force, or at its
// material cost when it has none, empty while one has neither. ready is how much of each product is ready goods.
func pointBrings(lines []db.OrderLinesRow, ready map[pgtype.UUID]decimal.Decimal, at worthRead) (string, error) {
	if len(lines) == 0 {
		return "", nil
	}
	total := decimal.Zero
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return "", err
		}
		// Ready goods go at the internal price their batches carry, or at their cost.
		taken, err := batchWorth(at.batches[l.ProductID], ready[l.ProductID])
		if err != nil {
			return "", err
		}
		total = total.Add(taken)
		// What is made comes in at the internal price of the moment, or at its material cost.
		toMake := quantity.Sub(ready[l.ProductID])
		if !toMake.IsPositive() {
			continue
		}
		if price, ok := at.internal[l.ProductID]; ok {
			total = total.Add(price.Mul(toMake).Div(perPriceUnit(l.BaseUnit)))
			continue
		}
		unit, missing := at.making.Material(l.ProductID)
		if _, hasRecipe := at.making.Recipe(l.ProductID); !hasRecipe || len(missing) > 0 {
			return "", nil
		}
		total = total.Add(unit.Mul(toMake))
	}
	return total.Round(2).StringFixed(2), nil
}

// batchWorth is what a quantity taken from a product's stock at the point is worth between points: its
// batches oldest first, each at the internal price it carries or else at its cost, the last batch's price
// for what they do not cover. See docs/operations/catalog/pricing.md#the-internal-price-travels-with-the-goods.
func batchWorth(batches []db.BatchPricesOfRow, quantity decimal.Decimal) (decimal.Decimal, error) {
	if !quantity.IsPositive() {
		return decimal.Zero, nil
	}
	worth, left, last := decimal.Zero, quantity, decimal.Zero
	for _, b := range batches {
		price := b.UnitPrice
		if b.InternalPrice != "" {
			price = b.InternalPrice
		}
		p, err := parseDec(price)
		if err != nil {
			return decimal.Zero, err
		}
		last = p
		have, err := parseDec(b.Quantity)
		if err != nil {
			return decimal.Zero, err
		}
		if !have.IsPositive() || !left.IsPositive() {
			continue
		}
		take := decimal.Min(have, left)
		worth, left = worth.Add(take.Mul(p)), left.Sub(take)
	}
	if left.IsPositive() {
		worth = worth.Add(left.Mul(last))
	}
	return worth, nil
}

// fixed2 is a stored sum with two decimals.
func fixed2(v string) string {
	d, err := parseDec(v)
	if err != nil {
		return v
	}
	return d.StringFixed(2)
}

// shipmentSummary fills an order to ship as the list shows it: for whom, the day needed, per line what was
// asked, the quantity, and what it brings, as readShipmentOrder answers them.
func shipmentSummary(o OrderSummary, r db.PointOrdersRow, read listedOrders) (OrderSummary, error) {
	lines, prices := read.lines[r.ID], read.prices
	o.Type, o.Customer, o.CustomerPointID, o.CustomerPointName = r.Type, r.Customer, r.CustomerPointID,
		r.CustomerPointName
	o.GuestName, o.RequestID = r.GuestName, r.RequestID
	if r.NeededOn.Valid {
		d := r.NeededOn.Time
		o.NeededOn = &d
	}
	asked := read.asked[r.RequestID]
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return OrderSummary{}, err
		}
		line := OrderLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit, Planned: quantity.StringFixed(4)}
		if a, ok := asked[l.ProductID]; ok {
			line.Asked = a.StringFixed(4)
		}
		if l.UnitPrice != "" {
			line.UnitPrice, line.Total = fixed2(l.UnitPrice), fixed2(l.Total)
		}
		o.Lines = append(o.Lines, line)
	}
	if r.Status != OrderOpen {
		// Completed (#926): what it brought is stored; between points seen with prices.view.
		if r.Total != "" && (r.Customer == CustomerGuest || prices) {
			o.Brings = fixed2(r.Total)
		}
		// With prices.view the material cost of a completed one: what its goods cost as they left.
		if prices && r.Status == OrderCompleted {
			o.MaterialCost = read.costs[r.ID]
		}
		// How far it is refunded, read from its refund rows (#927).
		if r.Status == OrderCompleted {
			rows := read.refunds[r.ID]
			refunded, err := refundedBy(rows)
			if err != nil {
				return OrderSummary{}, err
			}
			if o.Refunded, err = refundState(lines, refunded, len(rows), r.DeliveryRefundedOn.Valid); err != nil {
				return OrderSummary{}, err
			}
			if o.Lines, err = netLines(lines, o.Lines, rows); err != nil {
				return OrderSummary{}, err
			}
		}
		return o, nil
	}
	if r.Customer == CustomerGuest {
		// A guest's stored total already holds the delivery price.
		if r.Total != "" {
			o.Brings = fixed2(r.Total)
		}
		return o, nil
	}
	if prices {
		var err error
		if o.Brings, err = pointBrings(lines, readyIn(read.shares, r.ID), read.worth); err != nil {
			return OrderSummary{}, err
		}
	}
	return o, nil
}
