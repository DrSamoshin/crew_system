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
// and products kept in stock. Each line takes from stock what is available, or what whoever opens it
// says, never more; the rest is made, or missing for a product without a recipe (#954). A guest's line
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
	// ErrOrderGuestInSales is returned for an order to ship to a guest written or changed in Stock while sales are
	// on: a delivery is written in Sales, paid (#1124).
	ErrOrderGuestInSales = errors.New("stock: with sales a delivery to a guest is written in Sales")
	// ErrOrderFromStock is the reason of a FromStockError.
	ErrOrderFromStock = errors.New("stock: a line takes from stock no more than is available and than its quantity")
)

// FromStockError refuses lines whose part from stock is above what is available or the quantity, each
// named with what is available.
type FromStockError struct {
	Products []FromStockProduct
}

// FromStockProduct is a product a FromStockError names: what is available of it.
type FromStockProduct struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Available string `json:"available"`
}

func (e *FromStockError) Error() string {
	names := make([]string, 0, len(e.Products))
	for _, p := range e.Products {
		names = append(names, p.Name)
	}
	return fmt.Sprintf("%s: %s", ErrOrderFromStock, strings.Join(names, "; "))
}

func (e *FromStockError) Unwrap() error { return ErrOrderFromStock }

// Params are the error's parameters for the answer with a code: the products in the way.
func (e *FromStockError) Params() map[string]any { return map[string]any{"products": e.Products} }

// ShipLineDraft is a line of an order to ship as it is entered: a product, a quantity in its unit or in
// kg / l, and how much of it is from stock in the same unit; all that is available when empty.
type ShipLineDraft struct {
	ProductID pgtype.UUID
	Quantity  string
	Unit      string
	FromStock string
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
}

// shipLine is a checked line: quantities in the base unit, and for a guest the price and total.
type shipLine struct {
	card      db.MakeableCardRow
	quantity  decimal.Decimal
	fromStock decimal.Decimal
	price     decimal.Decimal
	total     decimal.Decimal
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

// shipChange is an order to ship being changed (#925): it is left out of the reserve its own lines are
// checked against, and a guest's line of a product it already has keeps the price it was added at.
type shipChange struct {
	orderID pgtype.UUID
	prices  map[pgtype.UUID]decimal.Decimal
}

// shipLines checks the lines of an order to ship: each a shown product of the organisation kept in
// stock, on one line, its quantity above zero in its unit or in kg / l, and its part from stock — all
// that is available when not given — never above what is available or the quantity. Of a product without
// a recipe the rest is missing, not refused (#954). For a guest each takes the external price in force at
// the point on day.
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
		line := shipLine{card: card, quantity: base.Round(4), fromStock: decimal.NewFromInt(-1)}
		if strings.TrimSpace(l.FromStock) != "" {
			fs, ok := number(l.FromStock, 4, 10, false)
			if !ok {
				return nil, ErrOrderQuantity
			}
			line.fromStock = fs.Mul(f).Round(4)
		}
		out = append(out, line)
		products = append(products, card.ID)
	}
	// Ready goods are taken only while available: their batches stay locked until the order is written,
	// locked in the order of the products' ids, as every other walk locks them.
	locking := append([]pgtype.UUID{}, products...)
	sort.Slice(locking, func(a, b int) bool { return bytes.Compare(locking[a].Bytes[:], locking[b].Bytes[:]) < 0 })
	for _, p := range locking {
		if _, err := q.LockProductBatches(ctx, db.LockProductBatchesParams{PointID: pointID, ProductID: p}); err != nil {
			return nil, fmt.Errorf("stock: lock the batches: %w", err)
		}
	}
	except := pgtype.UUID{}
	if change != nil {
		except = change.orderID
	}
	avail, err := available(ctx, q, pointID, except, products)
	if err != nil {
		return nil, err
	}
	refused := &FromStockError{}
	for i := range out {
		l := &out[i]
		a := avail[l.card.ID]
		if l.fromStock.IsNegative() {
			// Proposed: all that is available, up to the quantity.
			l.fromStock = decimal.Min(a, l.quantity)
		}
		if l.fromStock.GreaterThan(a) || l.fromStock.GreaterThan(l.quantity) {
			refused.Products = append(refused.Products, FromStockProduct{ID: namedProduct(l.card.ID, "").ID,
				Name: l.card.Name, Available: a.StringFixed(4)})
		}
	}
	if len(refused.Products) > 0 {
		return nil, refused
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
// ingredient short is a warning in the answer, never a refusal. It needs point.stock.edit and is recorded.
// See docs/operations/selling/order.md#from-a-request-or-without-one.
func OpenShipmentOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID,
	d ShipOrderDraft, now time.Time) (Order, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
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
		// With sales an order to ship in Stock is for another point only (#1124).
		if salesOn(ctx) && d.Guest != nil {
			return ErrOrderGuestInSales
		}
		id, err := openShipOrder(ctx, q, s, change, pointID, d, pgtype.UUID{}, nil, day, now)
		if err != nil {
			return err
		}
		out, err = readShipmentOrder(ctx, q, s, pointID, id, day)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// openShipOrder writes an order to ship inside a write, checked as OpenShipmentOrder describes, on day; from a
// request when requestID is set (#924), its guest's lines keeping the prices in kept. It answers the order's id.
func openShipOrder(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID pgtype.UUID,
	d ShipOrderDraft, requestID pgtype.UUID, kept map[pgtype.UUID]decimal.Decimal, day, now time.Time) (pgtype.UUID, error) {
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
	var fromRequest *shipChange
	if kept != nil {
		fromRequest = &shipChange{prices: kept}
	}
	lines, err := shipLines(ctx, q, s, pointID, d.Lines, toGuest, day, fromRequest)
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
		line := map[string]any{"product_id": l.ProductID, "quantity": l.Quantity, "unit": l.Unit}
		if l.FromStock != "" {
			line["from_stock"] = l.FromStock
		}
		lines = append(lines, line)
	}
	out := map[string]any{"point_id": pointID, "type": OrderTypeShipment,
		"needed_on": dateOf(d.NeededOn).Format(time.DateOnly), "lines": lines}
	if d.Comment != "" {
		out["comment"] = d.Comment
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

// readShipmentOrder answers an order to ship: for whom, the day needed, the comment and per line what was
// asked when it came from a request, the quantity, from stock and to make; what leaves stock to make the
// rest, short ones first, for an open one; and what it brings: a guest's sum to pay, and a point's sum at
// internal prices only with point.prices.view. Costs as for an order to stock.
func readShipmentOrder(ctx context.Context, q *db.Queries, s *access.Subject, pointID, orderID pgtype.UUID,
	day time.Time) (Order, error) {
	o, err := q.GetOrder(ctx, db.GetOrderParams{ID: orderID, PointID: pointID, Types: []string{OrderTypeShipment}})
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, access.ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("stock: find the order: %w", err)
	}
	prices, err := holds(s, access.PointPricesView, pointID)
	if err != nil {
		return Order{}, err
	}
	out := orderHead(o)
	out.PointID = pointID
	lines, err := q.OrderLines(ctx, orderID)
	if err != nil {
		return Order{}, fmt.Errorf("stock: read the lines: %w", err)
	}
	asked, err := askedOf(ctx, q, o.RequestID)
	if err != nil {
		return Order{}, err
	}
	toMake := map[pgtype.UUID]decimal.Decimal{}
	missing := map[pgtype.UUID]decimal.Decimal{}
	fromStockOf := map[pgtype.UUID]decimal.Decimal{}
	hasRecipe := map[pgtype.UUID]bool{}
	ids := make([]pgtype.UUID, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.ProductID)
	}
	making, err := catalogue.MakingAt(ctx, q, ids, pointID, pgtype.Date{Time: day, Valid: true})
	if err != nil {
		return Order{}, err
	}
	for _, id := range ids {
		_, hasRecipe[id] = making.Recipe(id)
	}
	planned := make([]db.OrderLinesRow, 0, len(lines))
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return Order{}, err
		}
		fromStock := decimal.Zero
		if l.FromStock != "" {
			if fromStock, err = parseDec(l.FromStock); err != nil {
				return Order{}, err
			}
		}
		fromStockOf[l.ProductID] = fromStock
		// A product without a recipe is never made: what is not from stock is missing (#954).
		if hasRecipe[l.ProductID] {
			toMake[l.ProductID] = quantity.Sub(fromStock)
		} else {
			missing[l.ProductID] = quantity.Sub(fromStock)
		}
		planned = append(planned, l)
	}
	if o.Status == OrderOpen {
		// What leaves stock to make the rest, worked through line by line.
		est, err := estimateOrder(ctx, q, out, planned, pointID, pgtype.Date{Time: day, Valid: true}, toMake, prices)
		if err != nil {
			return Order{}, err
		}
		out = est
	} else {
		for _, l := range lines {
			out.Lines = append(out.Lines, OrderLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit})
		}
	}
	// The lines of an order to ship: asked, quantity, from stock, to make, missing, and a guest's price.
	for i, l := range lines {
		quantity, _ := parseDec(l.Quantity)
		line := &out.Lines[i]
		line.Planned, line.Made = quantity.StringFixed(4), ""
		if !hasRecipe[l.ProductID] {
			// Nothing of it is made: no cost of making.
			line.UnitCost, line.Cost = "", ""
		}
		line.FromStock = fromStockOf[l.ProductID].StringFixed(4)
		line.ToMake = toMake[l.ProductID].StringFixed(4)
		line.Missing = missing[l.ProductID].StringFixed(4)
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
		sh, err := q.ShipmentOfOrder(ctx, orderID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Order{}, fmt.Errorf("stock: read the order's shipment: %w", err)
		}
		if err == nil {
			out.ShipmentID, out.ShipmentStatus = sh.ID, sh.Status
		}
		if prices {
			cost, err := q.OrderLeftStock(ctx, orderID)
			if err != nil {
				return Order{}, fmt.Errorf("stock: read what the order's goods cost: %w", err)
			}
			out.Cost = fixed2(cost)
		}
		if o.Total != "" && (o.Customer == CustomerGuest || prices) {
			out.Brings = fixed2(o.Total)
		}
		// Its refunds (#927): both totals, and how far it is refunded.
		refunded, rows, err := refundedOf(ctx, q, orderID)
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
	if err := brings(ctx, q, &out, lines, pointID, day, prices); err != nil {
		return Order{}, err
	}
	return out, nil
}

// orderHead is an order's head as GetOrder reads it.
func orderHead(o db.GetOrderRow) Order {
	out := Order{ID: o.ID, Number: o.Number, Day: o.OccurredOn.Time, Status: o.Status, Type: o.Type,
		Customer: o.Customer, CreatedByName: o.CreatedByName, Lines: []OrderLine{}, Ingredients: []OrderIngredient{},
		Unpriced: []catalogue.Named{}, CustomerPointID: o.CustomerPointID, CustomerPointName: o.CustomerPointName,
		GuestName: o.GuestName, GuestPhone: o.GuestPhone, GuestAddress: o.GuestAddress, Comment: o.Comment,
		RequestID: o.RequestID, PaymentMethod: o.PaymentMethod}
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
	return out
}

// askedOf answers what a request asked for, by product; nothing without a request.
func askedOf(ctx context.Context, q *db.Queries, requestID pgtype.UUID) (map[pgtype.UUID]decimal.Decimal, error) {
	out := map[pgtype.UUID]decimal.Decimal{}
	if !requestID.Valid {
		return out, nil
	}
	rows, err := q.RequestLineQuantities(ctx, requestID)
	if err != nil {
		return nil, fmt.Errorf("stock: read what was asked: %w", err)
	}
	for _, r := range rows {
		if out[r.ProductID], err = parseDec(r.Quantity); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// brings fills what an order to ship brings: for a guest the sum to pay, its stored total; for a point,
// with point.prices.view, each line at the internal price in force at the point on day, or at its
// material cost when it has none, empty while one has neither.
func brings(ctx context.Context, q *db.Queries, out *Order, lines []db.OrderLinesRow, pointID pgtype.UUID,
	day time.Time, prices bool) error {
	if out.Customer == CustomerGuest {
		total := decimal.Zero
		if out.DeliveryPrice != "" {
			d, err := parseDec(out.DeliveryPrice)
			if err != nil {
				return err
			}
			total = d
		}
		for _, l := range lines {
			if l.Total == "" {
				continue
			}
			t, err := parseDec(l.Total)
			if err != nil {
				return err
			}
			total = total.Add(t)
		}
		out.Brings = total.StringFixed(2)
		return nil
	}
	if !prices || len(lines) == 0 {
		return nil
	}
	ids := make([]pgtype.UUID, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.ProductID)
	}
	rows, err := q.InternalPricesInForce(ctx, db.InternalPricesInForceParams{PointID: pointID, Ids: ids,
		Day: pgtype.Date{Time: day, Valid: true}})
	if err != nil {
		return fmt.Errorf("stock: read the internal prices: %w", err)
	}
	internal := map[pgtype.UUID]decimal.Decimal{}
	for _, r := range rows {
		if r.Price == "" {
			continue
		}
		if internal[r.ProductID], err = parseDec(r.Price); err != nil {
			return err
		}
	}
	making, err := catalogue.MakingAt(ctx, q, ids, pointID, pgtype.Date{Time: day, Valid: true})
	if err != nil {
		return err
	}
	total := decimal.Zero
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return err
		}
		fromStock := decimal.Zero
		if l.FromStock != "" {
			if fromStock, err = parseDec(l.FromStock); err != nil {
				return err
			}
		}
		// What is taken from stock goes at the internal price its batches carry, or at their cost.
		taken, err := batchWorth(ctx, q, pointID, l.ProductID, fromStock)
		if err != nil {
			return err
		}
		total = total.Add(taken)
		// What is made comes in at the internal price of the moment, or at its material cost.
		toMake := quantity.Sub(fromStock)
		if !toMake.IsPositive() {
			continue
		}
		if price, ok := internal[l.ProductID]; ok {
			total = total.Add(price.Mul(toMake).Div(perPriceUnit(l.BaseUnit)))
			continue
		}
		unit, missing := making.Material(l.ProductID)
		if _, hasRecipe := making.Recipe(l.ProductID); !hasRecipe || len(missing) > 0 {
			return nil
		}
		total = total.Add(unit.Mul(toMake))
	}
	out.Brings = total.Round(2).StringFixed(2)
	return nil
}

// batchWorth is what a quantity taken from a product's stock at the point is worth between points: its
// batches oldest first, each at the internal price it carries or else at its cost, the last batch's price
// for what they do not cover. See docs/operations/catalog/pricing.md#the-internal-price-travels-with-the-goods.
func batchWorth(ctx context.Context, q *db.Queries, pointID, productID pgtype.UUID, quantity decimal.Decimal) (decimal.Decimal, error) {
	if !quantity.IsPositive() {
		return decimal.Zero, nil
	}
	rows, err := q.ProductBatches(ctx, db.ProductBatchesParams{PointID: pointID, ProductID: productID})
	if err != nil {
		return decimal.Zero, fmt.Errorf("stock: read the batches: %w", err)
	}
	worth, left, last := decimal.Zero, quantity, decimal.Zero
	for _, b := range rows {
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
// asked, the quantity, from stock and to make, and what it brings, as readShipmentOrder answers them.
func shipmentSummary(ctx context.Context, q *db.Queries, o OrderSummary, r db.PointOrdersRow,
	lines []db.OrderLinesRow, pointID pgtype.UUID, day time.Time, prices bool) (OrderSummary, error) {
	o.Type, o.Customer, o.CustomerPointID, o.CustomerPointName = r.Type, r.Customer, r.CustomerPointID,
		r.CustomerPointName
	o.GuestName, o.RequestID = r.GuestName, r.RequestID
	if r.NeededOn.Valid {
		d := r.NeededOn.Time
		o.NeededOn = &d
	}
	asked, err := askedOf(ctx, q, r.RequestID)
	if err != nil {
		return OrderSummary{}, err
	}
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return OrderSummary{}, err
		}
		fromStock := decimal.Zero
		if l.FromStock != "" {
			if fromStock, err = parseDec(l.FromStock); err != nil {
				return OrderSummary{}, err
			}
		}
		line := OrderLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit, Planned: quantity.StringFixed(4),
			FromStock: fromStock.StringFixed(4), ToMake: quantity.Sub(fromStock).StringFixed(4)}
		if a, ok := asked[l.ProductID]; ok {
			line.Asked = a.StringFixed(4)
		}
		if l.UnitPrice != "" {
			line.UnitPrice, line.Total = fixed2(l.UnitPrice), fixed2(l.Total)
		}
		o.Lines = append(o.Lines, line)
	}
	head := Order{Customer: r.Customer}
	if r.Status != OrderOpen {
		// Completed (#926): what it brought is stored; between points seen with prices.view.
		if r.Total != "" && (r.Customer == CustomerGuest || prices) {
			o.Brings = fixed2(r.Total)
		}
		// With prices.view the material cost of a completed one: what its goods cost as they left.
		if prices && r.Status == OrderCompleted {
			cost, err := q.OrderLeftStock(ctx, r.ID)
			if err != nil {
				return OrderSummary{}, fmt.Errorf("stock: read what the order's goods cost: %w", err)
			}
			o.MaterialCost = fixed2(cost)
		}
		// How far it is refunded, read from its refund rows (#927).
		if r.Status == OrderCompleted {
			refunded, rows, err := refundedOf(ctx, q, r.ID)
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
	if err := brings(ctx, q, &head, lines, pointID, day, prices); err != nil {
		return OrderSummary{}, err
	}
	o.Brings = head.Brings
	return o, nil
}
