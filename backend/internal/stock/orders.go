package stock

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Orders to stock (#796, the orders_to_stock feature): a point that works to stock opens orders with
// products kept in stock with a recipe and planned quantities, with point.stock.edit; nothing leaves
// stock until it is completed (#797). Whoever holds point.stock.view reads them: the list, and an
// order with what leaves stock for it — for an open one an estimate, for made quantities sent with the
// request or else the planned ones; for a completed or cancelled one what its movements took. Costs
// come only with point.prices.view. See docs/operations/selling/order.md#an-order-to-stock.

// The operationIds of an order's writes, recorded as their actions.
const (
	ActionOpenOrder        = "openOrder"
	ActionChangeOrderLines = "changeOrderLines"
	ActionCancelOrder      = "cancelOrder"
)

// The statuses of an order to stock.
const (
	OrderOpen      = "open"
	OrderCompleted = "completed"
	OrderCancelled = "cancelled"
)

var (
	// ErrOrderNotToStock is returned for an order at a point that does not work to stock.
	ErrOrderNotToStock = errors.New("stock: the point does not work to stock")
	// ErrOrderProduct is returned for a line of a card that is not a shown product kept in stock with
	// a recipe.
	ErrOrderProduct = errors.New("stock: only a product kept in stock and with a recipe is made to stock")
	// ErrOrderQuantity is returned for a quantity that is not above zero with up to four decimals, or
	// a made quantity below zero.
	ErrOrderQuantity = errors.New("stock: a planned quantity is above zero with up to four decimals")
	// ErrOrderNoLines is returned for an order with no line.
	ErrOrderNoLines = errors.New("stock: an order makes at least one product")
	// ErrOrderFuture is returned for an order dated after the point's today.
	ErrOrderFuture = errors.New("stock: an order is dated today or earlier")
	// ErrOrderProductTwice is returned for a product on two lines of one order.
	ErrOrderProductTwice = errors.New("stock: a product is on one line of an order")
	// ErrOrderNotOpen is returned for changing or cancelling an order that is no longer open here.
	ErrOrderNotOpen = errors.New("stock: the order is not open")
)

// OrderLineDraft is a line as it is entered: a product and a quantity in its unit or in kg / l.
type OrderLineDraft struct {
	ProductID pgtype.UUID
	Quantity  string
	Unit      string
}

// OrderLine is what an order makes of a product: planned, and made — for an open order the made
// quantity sent with the request — in the base unit; with point.prices.view the material cost of one
// kilogram, litre or piece and of the line, empty when an ingredient has no price.
type OrderLine struct {
	ProductID pgtype.UUID
	Name      string
	BaseUnit  string
	Planned   string
	Made      string
	UnitCost  string
	Cost      string
	// Of an order to ship (#938): what was asked when it came from a request, in the base unit; for a guest the
	// external price of a kilogram, litre or piece and the line's total. Missing, of an open one, is what there
	// is not enough of a product without a recipe: it has to be bought (#954).
	Asked     string
	Missing   string
	UnitPrice string
	Total     string
	// CardDeleted says the card of a line of an order to ship is deleted: nothing of it comes back into stock with a
	// refund (#1392).
	CardDeleted bool
}

// OrderIngredient is what leaves stock of an ingredient for the order: how much; for an open order
// what is on hand and what stays, and whether it is short; with point.prices.view its cost.
type OrderIngredient struct {
	ProductID pgtype.UUID
	Name      string
	BaseUnit  string
	Leaves    string
	OnHand    string
	Stays     string
	Short     bool
	Cost      string
}

// Order is an order to stock: its number, day, status and who opened it, what it makes and what leaves
// stock for it, short ones first; with point.prices.view its total cost and, for an open order, the
// ingredients that have no price.
type Order struct {
	ID            pgtype.UUID
	PointID       pgtype.UUID
	Number        int32
	Day           time.Time
	Status        string
	CreatedByName string
	CompletedAt   *time.Time
	Lines         []OrderLine
	Ingredients   []OrderIngredient
	Cost          string
	Unpriced      []catalogue.Named
	// Short names, in the answer of completing it, the ingredients that went short (#797).
	Short []catalogue.Named
	// Cancellable says a completed order may still be cancelled (#798); cancelling checks again.
	Cancellable bool
	// CancelledAt and CancelledByName say when a completed order was cancelled and by whom.
	CancelledAt     *time.Time
	CancelledByName string
	// Type is to_stock or shipment, Customer point or guest (#938); an order to ship says for whom, the
	// day needed, the comment, the request it came from and what it brings (see guestBrings and pointBrings).
	Type              string
	Customer          string
	CustomerPointID   pgtype.UUID
	CustomerPointName string
	// Of one to ship (#1367): when it was opened, and who wrote the request it came from.
	CreatedAt       *time.Time
	RequestedByName string
	GuestName       string
	GuestPhone      string
	GuestAddress    string
	DeliveryPrice   string
	NeededOn        *time.Time
	Comment         string
	RequestID       pgtype.UUID
	Brings          string
	// Of a completed order to ship (#926): how a guest paid, and its shipment with its status.
	PaymentMethod  string
	ShipmentID     pgtype.UUID
	ShipmentStatus string
	// Shipped is what its latest shipment carries: what was sent, and what came once it was received (#1367).
	Shipped []ShippedLine
	// Of a completed one (#927): its refund rows, the system's included; how far it is refunded; what it
	// brings now, the sum less what was refunded; and the day a guest's delivery price was given back.
	Refunds            []OrderRefund
	Refunded           string
	BringsNow          string
	DeliveryRefundedOn *time.Time
}

// OrderSummary is an order as the list shows it: number, day, who opened it, status, its products
// with planned and made, and with point.prices.view the material cost of a completed one.
type OrderSummary struct {
	ID            pgtype.UUID
	Number        int32
	Day           time.Time
	Status        string
	CreatedByName string
	Lines         []OrderLine
	MaterialCost  string
	// CancelledAt and CancelledByName say when a completed order was cancelled and by whom (#798).
	CancelledAt     *time.Time
	CancelledByName string
	// Of an order to ship (#938): for whom, the day needed, the request it came from and what it brings.
	Type              string
	Customer          string
	CustomerPointID   pgtype.UUID
	CustomerPointName string
	GuestName         string
	NeededOn          *time.Time
	RequestID         pgtype.UUID
	Brings            string
	// Refunded says how far a completed one is refunded (#927): RefundedPartly, RefundedWhole or nothing.
	Refunded string
}

// ordersAt finds the point, refuses one that does not work to stock, and answers its today.
func ordersAt(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID, now time.Time) (time.Time, error) {
	today, err := pointToday(ctx, q, s, pointID, now)
	if err != nil {
		return time.Time{}, err
	}
	types, err := q.PointOrderTypes(ctx, []pgtype.UUID{pointID})
	if err != nil {
		return time.Time{}, fmt.Errorf("stock: read the order types: %w", err)
	}
	if len(types) == 0 || !types[0].OrdersToStock {
		return time.Time{}, ErrOrderNotToStock
	}
	return today, nil
}

// orderLines checks the lines of an order: each a shown product of the organisation kept in stock with
// a recipe, its quantity above zero in its unit or in kg / l. It answers the quantities in base units.
func orderLines(ctx context.Context, q *db.Queries, s *access.Subject, lines []OrderLineDraft) ([]decimal.Decimal, []db.MakeableCardRow, error) {
	if len(lines) == 0 {
		return nil, nil, ErrOrderNoLines
	}
	quantities := make([]decimal.Decimal, 0, len(lines))
	cards := make([]db.MakeableCardRow, 0, len(lines))
	seen := map[pgtype.UUID]bool{}
	for _, l := range lines {
		if seen[l.ProductID] {
			return nil, nil, ErrOrderProductTwice
		}
		seen[l.ProductID] = true
		n, ok := number(l.Quantity, 4, 10, true)
		if !ok {
			return nil, nil, ErrOrderQuantity
		}
		card, err := q.MakeableCard(ctx, db.MakeableCardParams{OrgID: s.OrgID, ID: l.ProductID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, ErrOrderProduct
		}
		if err != nil {
			return nil, nil, fmt.Errorf("stock: read the card: %w", err)
		}
		if !card.IsStored || !card.IsActive || !card.HasRecipe {
			return nil, nil, ErrOrderProduct
		}
		f, ok := factor(l.Unit, card.BaseUnit)
		if !ok {
			return nil, nil, ErrSupplyUnit
		}
		base := n.Mul(f)
		if base.GreaterThanOrEqual(decimal.New(1, 10)) || !base.Round(4).IsPositive() {
			return nil, nil, ErrOrderQuantity
		}
		quantities = append(quantities, base.Round(4))
		cards = append(cards, card)
	}
	return quantities, cards, nil
}

// checkCounted refuses a day before the last count of a product of the order or of what its recipe
// takes: the movements of its completion are dated on it.
func checkCounted(ctx context.Context, q *db.Queries, pointID pgtype.UUID, day time.Time, products []pgtype.UUID) error {
	making, err := catalogue.MakingAt(ctx, q, products, pointID, pgtype.Date{Time: day, Valid: true})
	if err != nil {
		return err
	}
	seen := map[pgtype.UUID]bool{}
	ids := append([]pgtype.UUID{}, products...)
	for _, p := range products {
		lines, _ := making.Recipe(p)
		for _, l := range lines {
			ids = append(ids, l.Input)
		}
	}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if err := checkDay(ctx, q, Move{PointID: pointID, ProductID: id, Day: day}); err != nil {
			return err
		}
	}
	return nil
}

// writeLines writes an order's lines in their order and records them.
func writeLines(ctx context.Context, q *db.Queries, change *audit.Change, orderID pgtype.UUID,
	lines []OrderLineDraft, quantities []decimal.Decimal, now time.Time) error {
	for i, l := range lines {
		qn, err := numeric(quantities[i], 4)
		if err != nil {
			return err
		}
		id, err := q.InsertOrderLine(ctx, db.InsertOrderLineParams{OrderID: orderID, Position: int32(i + 1),
			ProductID: l.ProductID, Quantity: qn, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("stock: write the line: %w", err)
		}
		change.Created("order_lines", id, audit.Fields{"order_id": orderID, "position": i + 1,
			"product_id": l.ProductID, "quantity": quantities[i].StringFixed(4)})
	}
	return nil
}

// OpenOrder opens an order to stock at a point that works to stock: its lines in their order, each a
// product kept in stock with a recipe and a planned quantity, and its day — the point's today when
// nil, not later, and not before the last count of what it makes or takes. The number is taken inside
// the insert, per point and day. Nothing leaves stock. It needs point.stock.edit and is recorded. See
// docs/operations/selling/order.md#an-order-to-stock and #numbering.
func OpenOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID,
	lines []OrderLineDraft, day *time.Time, now time.Time) (Order, error) {
	return openOrder(ctx, conn, s, pointID, lines, nil, day, now)
}

// OpenCompletedOrder opens an order and completes it in one step, with the quantity made of each line
// (#797): "made 57" entered in the evening. See CompleteOrder.
func OpenCompletedOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID,
	lines, made []OrderLineDraft, day *time.Time, now time.Time) (Order, error) {
	if made == nil {
		made = []OrderLineDraft{}
	}
	return openOrder(ctx, conn, s, pointID, lines, made, day, now)
}

func openOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID,
	lines, made []OrderLineDraft, day *time.Time, now time.Time) (Order, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Order{}, err
	}
	request := map[string]any{"point_id": pointID, "lines": draftsOf(lines), "date": day}
	if made != nil {
		request["made"] = draftsOf(made)
	}
	op := audit.Operation{Action: ActionOpenOrder, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
	var out Order
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := ordersAt(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		on := today
		if day != nil {
			on = dateOf(*day)
		}
		if on.After(today) {
			return ErrOrderFuture
		}
		quantities, cards, err := orderLines(ctx, q, s, lines)
		if err != nil {
			return err
		}
		products := make([]pgtype.UUID, 0, len(cards))
		for _, c := range cards {
			products = append(products, c.ID)
		}
		if err := checkCounted(ctx, q, pointID, on, products); err != nil {
			return err
		}
		if _, err := q.LockPointForOrder(ctx, pointID); err != nil {
			return fmt.Errorf("stock: lock the point: %w", err)
		}
		row, err := q.InsertOrder(ctx, db.InsertOrderParams{PointID: pointID, OccurredOn: pgtype.Date{Time: on, Valid: true},
			CreatedBy: s.UserID, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("stock: open the order: %w", err)
		}
		change.Target("orders", row.ID)
		created := audit.Fields{"point_id": pointID, "number": row.Number, "occurred_on": on.Format(time.DateOnly),
			"type": "to_stock", "customer": "point", "status": OrderOpen, "created_by": s.UserID}
		change.Created("orders", row.ID, created)
		if err := writeLines(ctx, q, change, row.ID, lines, quantities, now); err != nil {
			return err
		}
		var short []catalogue.Named
		if made != nil {
			quantities, err := madeOf(ctx, q, s, made)
			if err != nil {
				return err
			}
			o, err := lockOpenOrder(ctx, q, pointID, row.ID)
			if err != nil {
				return err
			}
			if short, err = completeOrder(ctx, q, s, change, pointID, o, quantities, true, today, now); err != nil {
				return err
			}
			// Recorded once, as it stands at the end of the write.
			created["status"], created["completed_at"], created["completed_on"] = OrderCompleted, now,
				on.Format(time.DateOnly)
			change.Created("orders", row.ID, created)
		}
		if out, err = readOrder(ctx, q, s, pointID, row.ID, nil); err != nil {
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

// draftsOf is the lines as the audit log records the request.
func draftsOf(lines []OrderLineDraft) []map[string]any {
	out := make([]map[string]any, 0, len(lines))
	for _, l := range lines {
		out = append(out, map[string]any{"product_id": l.ProductID, "quantity": l.Quantity, "unit": l.Unit})
	}
	return out
}

// lockOpenOrder finds and locks an order to stock of the point that is still open.
func lockOpenOrder(ctx context.Context, q *db.Queries, pointID, orderID pgtype.UUID) (db.LockOrderRow, error) {
	o, err := q.LockOrder(ctx, db.LockOrderParams{ID: orderID, PointID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockOrderRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockOrderRow{}, fmt.Errorf("stock: find the order: %w", err)
	}
	if o.Status != OrderOpen {
		return db.LockOrderRow{}, ErrOrderNotOpen
	}
	return o, nil
}

// ChangeOrderLines replaces the lines of an open order, checked as when it is opened. It needs
// point.stock.edit and is recorded.
func ChangeOrderLines(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	lines []OrderLineDraft, now time.Time) (Order, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Order{}, err
	}
	op := audit.Operation{Action: ActionChangeOrderLines, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "order_id": orderID, "lines": draftsOf(lines)}}
	var out Order
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := ordersAt(ctx, q, s, pointID, now); err != nil {
			return err
		}
		o, err := lockOpenOrder(ctx, q, pointID, orderID)
		if err != nil {
			return err
		}
		quantities, cards, err := orderLines(ctx, q, s, lines)
		if err != nil {
			return err
		}
		products := make([]pgtype.UUID, 0, len(cards))
		for _, c := range cards {
			products = append(products, c.ID)
		}
		if err := checkCounted(ctx, q, pointID, o.OccurredOn.Time, products); err != nil {
			return err
		}
		before, err := q.OrderLines(ctx, []pgtype.UUID{orderID})
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		if err := q.DeleteOrderLines(ctx, orderID); err != nil {
			return fmt.Errorf("stock: remove the lines: %w", err)
		}
		change.Target("orders", orderID)
		for _, l := range before {
			change.Deleted("order_lines", l.ID, audit.Fields{"order_id": orderID, "position": l.Position,
				"product_id": l.ProductID, "quantity": l.Quantity})
		}
		if err := writeLines(ctx, q, change, orderID, lines, quantities, now); err != nil {
			return err
		}
		out, err = readOrder(ctx, q, s, pointID, orderID, nil)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// CancelOrder cancels an order: an open one, which took nothing, so nothing returns; or a completed one
// (#798), whose products leave and whose ingredients come back at the figures and on the day it moved
// them, refused when something of it was counted since or what it made is not all there any more. It
// needs point.stock.edit and is recorded. See docs/operations/selling/statuses.md#cancellation and
// docs/operations/selling/order.md#cancelling-a-completed-order-to-stock.
//
// With shipments (the shipments feature, #925) an open order to ship is cancelled too: it frees its reserve
// and moves nothing, and the request it came from stays accepted with no live order. With the sales feature it
// needs point.sales.edit instead (#1367).
func CancelOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	shipments bool, now time.Time) (Order, error) {
	rights, err := orderRights(ctx, s, pointID)
	if err != nil {
		return Order{}, err
	}
	op := audit.Operation{Action: ActionCancelOrder, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(access.Grant{}),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "order_id": orderID}}
	var out Order
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		o, err := q.LockOrder(ctx, db.LockOrderParams{ID: orderID, PointID: pointID})
		if errors.Is(err, pgx.ErrNoRows) && shipments {
			if err := rights.allowOrder(ctx, change, OrderTypeShipment); err != nil {
				return err
			}
			return cancelShipmentOrder(ctx, q, s, change, pointID, orderID, now, &out)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("stock: find the order: %w", err)
		}
		if err := rights.allowOrder(ctx, change, OrderTypeToStock); err != nil {
			return err
		}
		change.Target("orders", orderID)
		switch o.Status {
		case OrderOpen:
			if err := q.SetOrderStatus(ctx, db.SetOrderStatusParams{Status: OrderCancelled, Now: ts(now), ID: orderID}); err != nil {
				return fmt.Errorf("stock: cancel the order: %w", err)
			}
			if err := change.Updated("orders", orderID, audit.Fields{"status": OrderOpen},
				audit.Fields{"status": OrderCancelled}); err != nil {
				return err
			}
		case OrderCompleted:
			if err := cancelCompleted(ctx, q, s, change, pointID, o, now); err != nil {
				return err
			}
		default:
			return ErrOrderNotOpen
		}
		out, err = readOrder(ctx, q, s, pointID, orderID, nil)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// Orders lists the orders of a point, newest first, of one status and one type when asked: number, day,
// who opened it, status, its products with planned and — for one that was completed — made, and with
// point.prices.view the material cost of a completed one: the amount its products came in at. With
// shipments (the shipments feature, #938) orders to ship too, with for whom, the day needed, per line what
// was asked, and what it brings; without it orders to stock only. With the sales feature the list holds what the point
// makes for its own stock, and orders to ship only when asked for by their type, those for other points, with
// point.sales.view instead of point.stock.view (#1367). What the orders are put together from is read for all of
// them at once (#1398). See docs/web/stock.md#orders.
func Orders(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, status, kind string,
	shipments bool, now time.Time) ([]OrderSummary, error) {
	views, err := orderViews(ctx, s, pointID)
	if err != nil {
		return nil, err
	}
	if salesOn(ctx) && kind == "" {
		kind = OrderTypeToStock
	}
	if kind != OrderTypeShipment && !views.toStock || kind == OrderTypeShipment && !views.toShip {
		return nil, access.ErrNotFound
	}
	q := db.New(conn)
	today, err := pointToday(ctx, q, s, pointID, now)
	if err != nil {
		return nil, err
	}
	prices, err := holds(s, access.PointPricesView, pointID)
	if err != nil {
		return nil, err
	}
	types := orderTypes(shipments)
	if kind != "" {
		types = []string{kind}
		if kind == OrderTypeShipment && !shipments {
			types = []string{}
		}
	}
	filter := pgtype.Text{String: status, Valid: status != ""}
	rows, err := q.PointOrders(ctx, db.PointOrdersParams{PointID: pointID, Types: types, Status: filter})
	if err != nil {
		return nil, fmt.Errorf("stock: read the orders: %w", err)
	}
	if salesOn(ctx) {
		// With sales Stock's orders leave guests' orders out: they are in Sales (#1124).
		rows = slices.DeleteFunc(rows, func(r db.PointOrdersRow) bool { return r.Customer == CustomerGuest })
	}
	read, err := readListedOrders(ctx, q, pointID, rows, today, prices)
	if err != nil {
		return nil, err
	}
	out := make([]OrderSummary, 0, len(rows))
	for _, r := range rows {
		o := OrderSummary{ID: r.ID, Number: r.Number, Day: r.OccurredOn.Time, Status: r.Status,
			CreatedByName: r.CreatedByName, Lines: []OrderLine{}}
		if r.Type == OrderTypeShipment {
			if o, err = shipmentSummary(o, r, read); err != nil {
				return nil, err
			}
			out = append(out, o)
			continue
		}
		if shipments {
			o.Type, o.Customer = r.Type, r.Customer
		}
		for _, l := range read.lines[r.ID] {
			planned, err := parseDec(l.Quantity)
			if err != nil {
				return nil, err
			}
			line := OrderLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit, Planned: planned.StringFixed(4)}
			if l.MadeQuantity != "" && r.Status != OrderOpen {
				made, err := parseDec(l.MadeQuantity)
				if err != nil {
					return nil, err
				}
				line.Made = made.StringFixed(4)
			}
			o.Lines = append(o.Lines, line)
		}
		if c, ok := read.cancelled[r.ID]; ok {
			o.CancelledAt, o.CancelledByName = &c.at, c.by
		}
		if prices && r.Status == OrderCompleted {
			o.MaterialCost = read.costs[r.ID]
		}
		out = append(out, o)
	}
	return out, nil
}

// listedOrders is what the orders of a list are put together from, read for all of them at once (#1398): by order its
// lines, its cancellation, its refund rows and what its goods cost; by request what was asked; and for what open orders
// for other points bring, what they take ready and the prices. prices says whether the subject holds point.prices.view.
type listedOrders struct {
	prices    bool
	lines     map[pgtype.UUID][]db.OrderLinesRow
	cancelled map[pgtype.UUID]cancellation
	refunds   map[pgtype.UUID][]db.OrderRefundsRow
	costs     map[pgtype.UUID]string
	asked     map[pgtype.UUID]map[pgtype.UUID]decimal.Decimal
	shares    map[shareKey]decimal.Decimal
	worth     worthRead
}

func readListedOrders(ctx context.Context, q *db.Queries, pointID pgtype.UUID, rows []db.PointOrdersRow,
	day time.Time, prices bool) (listedOrders, error) {
	out := listedOrders{prices: prices}
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]pgtype.UUID, 0, len(rows))
	var made, cancelled, sent, requests, forPoints []pgtype.UUID
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.Type == OrderTypeShipment {
			requests = append(requests, r.RequestID)
		}
		switch {
		case r.Type == OrderTypeShipment && r.Status == OrderCompleted:
			sent = append(sent, r.ID)
		case r.Type == OrderTypeShipment && r.Status == OrderOpen && r.Customer != CustomerGuest:
			forPoints = append(forPoints, r.ID)
		case r.Type != OrderTypeShipment && r.Status == OrderCompleted:
			made = append(made, r.ID)
		case r.Type != OrderTypeShipment && r.Status == OrderCancelled:
			cancelled = append(cancelled, r.ID)
		}
	}
	lines, err := q.OrderLines(ctx, ids)
	if err != nil {
		return listedOrders{}, fmt.Errorf("stock: read the lines: %w", err)
	}
	out.lines = byOrder(lines, func(r db.OrderLinesRow) pgtype.UUID { return r.OrderID })
	if out.cancelled, err = cancellationsOf(ctx, q, cancelled); err != nil {
		return listedOrders{}, err
	}
	if out.asked, err = askedOf(ctx, q, requests); err != nil {
		return listedOrders{}, err
	}
	if len(sent) > 0 {
		refunds, err := q.OrderRefunds(ctx, sent)
		if err != nil {
			return listedOrders{}, fmt.Errorf("stock: read the refunds: %w", err)
		}
		out.refunds = byOrder(refunds, func(r db.OrderRefundsRow) pgtype.UUID { return r.OrderID })
	}
	if !prices {
		return out, nil
	}
	if out.costs, err = leftStockOf(ctx, q, sent); err != nil {
		return listedOrders{}, err
	}
	if len(made) > 0 {
		for _, id := range made {
			out.costs[id] = "0.00"
		}
		came, err := q.OrdersCameIn(ctx, made)
		if err != nil {
			return listedOrders{}, fmt.Errorf("stock: read what the orders' products came in at: %w", err)
		}
		for _, r := range came {
			out.costs[r.OrderID] = fixed2(r.Amount)
		}
	}
	if len(forPoints) > 0 {
		if _, out.shares, err = orderReservations(ctx, q, pointID, pgtype.UUID{}); err != nil {
			return listedOrders{}, err
		}
		var products []pgtype.UUID
		for _, id := range forPoints {
			for _, l := range out.lines[id] {
				products = append(products, l.ProductID)
			}
		}
		if out.worth, err = worthAt(ctx, q, pointID, products, day); err != nil {
			return listedOrders{}, err
		}
	}
	return out, nil
}

// ReadOrder answers an order to stock of a point with what leaves stock for it. For an open order the
// made quantities may be sent (nothing is saved), by product, else the planned ones count; the lines
// are worked through in their order, so what an earlier line makes is there for a later one; each
// ingredient says what is on hand and what stays, short ones first; with point.prices.view each at its
// price in the stock of the point as pricing.md gives it, the cost of one piece and of each line, and
// the ingredients with no price named. For a completed or cancelled order what its movements took, at
// their amounts. It needs point.stock.view. See docs/web/stock.md#orders.
//
// With shipments (the shipments feature, #938) an order to ship is read too (readShipmentOrder), and an
// order to stock answers its type. With the sales feature one to ship needs point.sales.view instead (#1367).
func ReadOrder(ctx context.Context, conn db.DBTX, s *access.Subject, pointID, orderID pgtype.UUID,
	made map[pgtype.UUID]string, shipments bool, now time.Time) (Order, error) {
	views, err := orderViews(ctx, s, pointID)
	if err != nil {
		return Order{}, err
	}
	q := db.New(conn)
	today, err := pointToday(ctx, q, s, pointID, now)
	if err != nil {
		return Order{}, err
	}
	if shipments {
		head, err := findOrder(ctx, q, pointID, orderID)
		if err != nil {
			return Order{}, err
		}
		if !views.sees(head.Type) {
			return Order{}, access.ErrNotFound
		}
		if head.Type == OrderTypeShipment {
			return readShipmentOrder(ctx, q, s, pointID, orderID, today)
		}
	}
	if !views.toStock {
		return Order{}, access.ErrNotFound
	}
	sent := map[pgtype.UUID]decimal.Decimal{}
	for id, v := range made {
		n, ok := number(v, 4, 10, false)
		if !ok {
			return Order{}, ErrOrderQuantity
		}
		sent[id] = n
	}
	out, err := readOrder(ctx, q, s, pointID, orderID, sent)
	if err == nil && shipments {
		out.Type, out.Customer = OrderTypeToStock, CustomerPoint
	}
	return out, err
}

// MoveMade and MoveUsed are the movements of a completed order to stock: what it made and what it took.
const (
	MoveMade = "made"
	MoveUsed = "used"
)

func readOrder(ctx context.Context, q *db.Queries, s *access.Subject, pointID, orderID pgtype.UUID,
	sent map[pgtype.UUID]decimal.Decimal) (Order, error) {
	o, err := q.LockOrder(ctx, db.LockOrderParams{ID: orderID, PointID: pointID})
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
	out := Order{ID: o.ID, PointID: pointID, Number: o.Number, Day: o.OccurredOn.Time, Status: o.Status,
		CreatedByName: o.CreatedByName, Lines: []OrderLine{}, Ingredients: []OrderIngredient{},
		Unpriced: []catalogue.Named{}}
	if o.CompletedAt.Valid {
		at := o.CompletedAt.Time
		out.CompletedAt = &at
	}
	lines, err := q.OrderLines(ctx, []pgtype.UUID{orderID})
	if err != nil {
		return Order{}, fmt.Errorf("stock: read the lines: %w", err)
	}
	if o.Status == OrderOpen {
		return estimateOrder(ctx, q, out, lines, pointID, o.OccurredOn, sent, nil, prices)
	}
	switch o.Status {
	case OrderCompleted:
		rows, err := q.OrderMovementRows(ctx, orderID)
		if err != nil {
			return Order{}, fmt.Errorf("stock: read the order's movements: %w", err)
		}
		block := cancelBlock(ctx, q, pointID, o, rows)
		var named *OrderProductsError
		if block != nil && !errors.As(block, &named) {
			return Order{}, block
		}
		out.Cancellable = block == nil
	case OrderCancelled:
		cancelled, err := cancellationsOf(ctx, q, []pgtype.UUID{orderID})
		if err != nil {
			return Order{}, err
		}
		if c, ok := cancelled[orderID]; ok {
			out.CancelledAt, out.CancelledByName = &c.at, c.by
		}
	}
	// A cancelled order answers what it made and took, and no cost.
	return wroteOrder(ctx, q, out, lines, prices && o.Status == OrderCompleted)
}

// estimateOrder fills an open order: the made quantities sent, else the planned ones, worked through
// line by line in their order. ready is how much of each product the order hands over from the shelf: it is not
// there for the recipes.
func estimateOrder(ctx context.Context, q *db.Queries, out Order, lines []db.OrderLinesRow, pointID pgtype.UUID,
	day pgtype.Date, sent, ready map[pgtype.UUID]decimal.Decimal, prices bool) (Order, error) {
	products := make([]pgtype.UUID, 0, len(lines))
	for _, l := range lines {
		products = append(products, l.ProductID)
	}
	making, err := catalogue.MakingAt(ctx, q, products, pointID, day)
	if err != nil {
		return Order{}, err
	}
	// Everything the order moves, and what is on hand of it now.
	ids := append([]pgtype.UUID{}, products...)
	for _, p := range products {
		recipe, _ := making.Recipe(p)
		for _, r := range recipe {
			ids = append(ids, r.Input)
		}
	}
	onHand, err := q.OnHandOf(ctx, db.OnHandOfParams{PointID: pointID, Ids: ids})
	if err != nil {
		return Order{}, fmt.Errorf("stock: read what is on hand: %w", err)
	}
	balance, before := map[pgtype.UUID]decimal.Decimal{}, map[pgtype.UUID]decimal.Decimal{}
	for _, r := range onHand {
		if balance[r.ProductID], err = parseDec(r.OnHand); err != nil {
			return Order{}, err
		}
		before[r.ProductID] = balance[r.ProductID]
	}
	for p, quantity := range ready {
		balance[p] = balance[p].Sub(quantity)
	}
	type taken struct {
		ingredient OrderIngredient
		first      int
		leaves     decimal.Decimal
		onHand     decimal.Decimal
		short      bool
		price      decimal.Decimal
		priced     bool
	}
	byIngredient := map[pgtype.UUID]*taken{}
	order := 0
	unpriced := map[pgtype.UUID]catalogue.Named{}
	total, totalKnown := decimal.Zero, true
	for _, l := range lines {
		planned, err := parseDec(l.Quantity)
		if err != nil {
			return Order{}, err
		}
		quantity := planned
		line := OrderLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit, Planned: planned.StringFixed(4)}
		if m, ok := sent[l.ProductID]; ok {
			quantity = m
			line.Made = m.StringFixed(4)
		}
		recipe, _ := making.Recipe(l.ProductID)
		for _, r := range recipe {
			t := byIngredient[r.Input]
			if t == nil {
				t = &taken{ingredient: OrderIngredient{ProductID: r.Input, Name: r.Name, BaseUnit: r.BaseUnit},
					first: order, onHand: before[r.Input]}
				t.price, t.priced = making.UnitPrice(r.Input, r.Name)
				if !t.priced {
					unpriced[r.Input] = catalogue.Named{ID: r.Input, Name: r.Name}
				}
				byIngredient[r.Input] = t
				order++
			}
			need := r.PerUnit.Mul(quantity)
			t.leaves = t.leaves.Add(need)
			balance[r.Input] = balance[r.Input].Sub(need)
			if balance[r.Input].IsNegative() {
				t.short = true
			}
		}
		balance[l.ProductID] = balance[l.ProductID].Add(quantity)
		if prices {
			unit, missing := making.Material(l.ProductID)
			if len(missing) == 0 {
				line.UnitCost = unit.Mul(perPriceUnit(l.BaseUnit)).Round(2).StringFixed(2)
				line.Cost = unit.Mul(quantity).Round(2).StringFixed(2)
			} else {
				totalKnown = false
			}
		}
		out.Lines = append(out.Lines, line)
	}
	list := make([]*taken, 0, len(byIngredient))
	for _, t := range byIngredient {
		list = append(list, t)
	}
	sort.Slice(list, func(a, b int) bool {
		if list[a].short != list[b].short {
			return list[a].short
		}
		return list[a].first < list[b].first
	})
	for _, t := range list {
		i := t.ingredient
		i.Leaves, i.OnHand = t.leaves.Round(4).StringFixed(4), t.onHand.Round(4).StringFixed(4)
		i.Stays, i.Short = balance[i.ProductID].Round(4).StringFixed(4), t.short
		if prices && t.priced {
			cost := t.leaves.Mul(t.price)
			i.Cost = cost.Round(2).StringFixed(2)
			total = total.Add(cost)
		}
		out.Ingredients = append(out.Ingredients, i)
	}
	if prices {
		if totalKnown && len(unpriced) == 0 {
			out.Cost = total.Round(2).StringFixed(2)
		}
		for _, n := range unpriced {
			out.Unpriced = append(out.Unpriced, n)
		}
		sort.Slice(out.Unpriced, func(a, b int) bool { return out.Unpriced[a].Name < out.Unpriced[b].Name })
	}
	return out, nil
}

// wroteOrder fills a completed or cancelled order from what its movements moved: the ingredients it
// took and what its products came in at.
func wroteOrder(ctx context.Context, q *db.Queries, out Order, lines []db.OrderLinesRow,
	prices bool) (Order, error) {
	moves, err := q.OrderMovements(ctx, out.ID)
	if err != nil {
		return Order{}, fmt.Errorf("stock: read the order's movements: %w", err)
	}
	madeAmount := map[pgtype.UUID]decimal.Decimal{}
	type used struct {
		quantity, amount decimal.Decimal
	}
	usedBy := map[pgtype.UUID]used{}
	var usedIDs []pgtype.UUID
	for _, m := range moves {
		qty, err := parseDec(m.Quantity)
		if err != nil {
			return Order{}, err
		}
		amount, err := parseDec(m.Amount)
		if err != nil {
			return Order{}, err
		}
		switch m.Type {
		case MoveMade:
			madeAmount[m.ProductID] = amount
		case MoveUsed:
			usedBy[m.ProductID] = used{quantity: qty.Neg(), amount: amount.Neg()}
			usedIDs = append(usedIDs, m.ProductID)
		}
	}
	total := decimal.Zero
	for _, l := range lines {
		planned, err := parseDec(l.Quantity)
		if err != nil {
			return Order{}, err
		}
		line := OrderLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit, Planned: planned.StringFixed(4)}
		if l.MadeQuantity != "" {
			made, err := parseDec(l.MadeQuantity)
			if err != nil {
				return Order{}, err
			}
			line.Made = made.StringFixed(4)
			if a, ok := madeAmount[l.ProductID]; ok && prices {
				line.Cost = a.Round(2).StringFixed(2)
				if made.IsPositive() {
					line.UnitCost = a.Div(made).Mul(perPriceUnit(l.BaseUnit)).Round(2).StringFixed(2)
				}
				total = total.Add(a)
			}
		}
		out.Lines = append(out.Lines, line)
	}
	cards, err := q.CardsOfHistory(ctx, usedIDs)
	if err != nil {
		return Order{}, fmt.Errorf("stock: read the cards: %w", err)
	}
	for _, card := range cards {
		u := usedBy[card.ID]
		i := OrderIngredient{ProductID: card.ID, Name: card.Name, BaseUnit: card.BaseUnit, Leaves: u.quantity.StringFixed(4)}
		if prices {
			i.Cost = u.amount.Round(2).StringFixed(2)
		}
		out.Ingredients = append(out.Ingredients, i)
	}
	sort.SliceStable(out.Ingredients, func(a, b int) bool { return out.Ingredients[a].Name < out.Ingredients[b].Name })
	if prices && len(madeAmount) > 0 {
		out.Cost = total.Round(2).StringFixed(2)
	}
	return out, nil
}

// cancelShipmentOrder cancels an open order to ship (#925): nothing has left stock, so nothing returns;
// its reserve is gone with it. A completed one is not cancelled: what went wrong after it is a refund.
func cancelShipmentOrder(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change,
	pointID, orderID pgtype.UUID, now time.Time, out *Order) error {
	o, err := q.LockOrderOfTypes(ctx, db.LockOrderOfTypesParams{ID: orderID, PointID: pointID,
		Types: []string{OrderTypeShipment}})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("stock: find the order: %w", err)
	}
	if o.Status != OrderOpen {
		return ErrOrderNotOpen
	}
	// With sales a guest's order is never cancelled: it is paid, and Sales' (#1124).
	if salesOn(ctx) && o.Customer == CustomerGuest {
		return ErrOrderGuestInSales
	}
	change.Target("orders", orderID)
	if err := q.SetOrderStatus(ctx, db.SetOrderStatusParams{Status: OrderCancelled, Now: ts(now), ID: orderID}); err != nil {
		return fmt.Errorf("stock: cancel the order: %w", err)
	}
	if err := change.Updated("orders", orderID, audit.Fields{"status": OrderOpen},
		audit.Fields{"status": OrderCancelled}); err != nil {
		return err
	}
	day, err := pointToday(ctx, q, s, pointID, now)
	if err != nil {
		return err
	}
	*out, err = readShipmentOrder(ctx, q, s, pointID, orderID, day)
	return err
}
