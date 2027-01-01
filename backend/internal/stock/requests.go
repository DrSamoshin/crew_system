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

// Requests between points (#806, the shipments feature): a point asks another point of its
// organisation that is not closed and has the order type Shipment for goods kept in stock, for a day and
// with a comment; the asking point changes or cancels it while it is new, with point.stock.edit. A request is a wish
// (#924): new, accepted, declined or cancelled. The asked point answers it in Sales (#1369), with point.sales.edit
// (shipEdit): it accepts it together with its order of the type Shipment, which may differ from what was asked, or
// declines it with an optional reason. One whose order was cancelled is answered again, in the same two ways. What was
// asked is never changed once accepted; how far it has got is read from its order and that order's shipment.
// point.stock.view reads what a point asked of others, point.sales.view what others ask of it.
// See docs/operations/transfers/requests.md.

// The operationIds of a request's writes, recorded as their actions.
const (
	ActionCreateRequest  = "createRequest"
	ActionChangeRequest  = "changeRequest"
	ActionCancelRequest  = "cancelRequest"
	ActionAcceptRequest  = "acceptRequest"
	ActionDeclineRequest = "declineRequest"
)

// The statuses of a request.
const (
	RequestNew       = "new"
	RequestAccepted  = "accepted"
	RequestDeclined  = "declined"
	RequestCancelled = "cancelled"
)

// The lists of a point's requests, as PointRequests names them: what it asked of others; what waits for its answer;
// what it accepted or declined.
const (
	requestsAsked    = "asked"
	requestsNew      = "new"
	requestsAnswered = "answered"
)

var (
	// ErrRequestNoLines is returned for a request with no line.
	ErrRequestNoLines = errors.New("stock: a request asks for at least one product")
	// ErrRequestQuantity is returned for a quantity that is not above zero with up to four decimals.
	ErrRequestQuantity = errors.New("stock: a requested quantity is above zero with up to four decimals")
	// ErrRequestComment is returned for a comment over 500 characters.
	ErrRequestComment = errors.New("stock: a request's comment has up to 500 characters")
	// ErrRequestPoint is returned when the asked point is not another point of the organisation that is
	// not closed.
	ErrRequestPoint = errors.New("stock: goods are asked of another point of the organisation that is not closed")
	// ErrRequestProduct is returned for a line of a card that is not a shown product kept in stock.
	ErrRequestProduct = errors.New("stock: only a shown product kept in stock is asked for")
	// ErrRequestProductTwice is returned for a product on two lines of one request.
	ErrRequestProductTwice = errors.New("stock: a product is on one line of a request")
	// ErrRequestNotNew is returned for changing or cancelling a request that is not new, and for accepting
	// one that is not new and has no cancelled order either.
	ErrRequestNotNew = errors.New("stock: the request is not new")
	// ErrRequestNotDeclinable is returned for declining a request that is declined or cancelled, or
	// accepted with a live order.
	ErrRequestNotDeclinable = errors.New("stock: the request can no longer be declined")
	// ErrRequestChanged is returned for accepting a request that is not any more as whoever accepts has seen it (#1369).
	ErrRequestChanged = errors.New("stock: the request was changed meanwhile")
	// ErrRequestDeclineReason is returned for a reason over 300 characters.
	ErrRequestDeclineReason = errors.New("stock: a reason has up to 300 characters")
)

// RequestLineDraft is a line as it is entered: a product and a quantity in its unit or in kg / l.
type RequestLineDraft struct {
	ProductID pgtype.UUID
	Quantity  string
	Unit      string
}

// RequestDraft is what the asking point enters: the day it is needed, a comment and the lines.
type RequestDraft struct {
	NeededOn time.Time
	Comment  string
	Lines    []RequestLineDraft
}

// RequestLine is what a request asks for of a product, in the base unit.
type RequestLine struct {
	ProductID pgtype.UUID
	Name      string
	BaseUnit  string
	Quantity  string
	// Came is, for a request whose order's shipment was received, what came of the product on it (#887, #924).
	Came string
}

// RequestOrderLine is what the live order of a request holds of a product, in the base unit, and once its shipment was
// received what came of it (#1369).
type RequestOrderLine struct {
	ProductID pgtype.UUID
	Name      string
	BaseUnit  string
	Quantity  string
	Came      string
}

// Request is a request as both points read it: the asked point, the asking one and who of it asked, the day, what, the
// comment, the status, a declined one's reason, and its order — the live one with what it holds, else the latest — with
// that order's latest shipment (#924). FromRestock says it was made from restocking, UpdatedAt when it last changed.
type Request struct {
	ID                pgtype.UUID
	PointID           pgtype.UUID
	PointName         string
	CustomerPointID   pgtype.UUID
	CustomerPointName string
	AskedByName       string
	FromRestock       bool
	NeededOn          time.Time
	Comment           string
	Lines             []RequestLine
	Status            string
	DeclineReason     string
	OrderID           pgtype.UUID
	OrderNumber       int32
	OrderStatus       string
	OrderLines        []RequestOrderLine
	ShipmentID        pgtype.UUID
	ShipmentStatus    string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// requestLines checks the lines of a request: each a shown product of the organisation kept in stock,
// on one line, its quantity above zero in its unit or in kg / l. It answers the quantities in base
// units.
func requestLines(ctx context.Context, q *db.Queries, s *access.Subject, lines []RequestLineDraft) ([]decimal.Decimal, error) {
	if len(lines) == 0 {
		return nil, ErrRequestNoLines
	}
	quantities := make([]decimal.Decimal, 0, len(lines))
	seen := map[pgtype.UUID]bool{}
	for _, l := range lines {
		if seen[l.ProductID] {
			return nil, ErrRequestProductTwice
		}
		seen[l.ProductID] = true
		n, ok := number(l.Quantity, 4, 10, true)
		if !ok {
			return nil, ErrRequestQuantity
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
			return nil, ErrRequestQuantity
		}
		quantities = append(quantities, base.Round(4))
	}
	return quantities, nil
}

// checkComment refuses a comment over 500 characters.
func checkComment(comment string) error {
	if utf8.RuneCountInString(comment) > 500 {
		return ErrRequestComment
	}
	return nil
}

// textOf is a text that is null when empty.
func textOf(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// writeRequestLines writes a request's lines and records them.
func writeRequestLines(ctx context.Context, q *db.Queries, change *audit.Change, requestID pgtype.UUID,
	lines []RequestLineDraft, quantities []decimal.Decimal, now time.Time) error {
	for i, l := range lines {
		qn, err := numeric(quantities[i], 4)
		if err != nil {
			return err
		}
		id, err := q.InsertRequestLine(ctx, db.InsertRequestLineParams{RequestID: requestID, ProductID: l.ProductID,
			Quantity: qn, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("stock: write the line: %w", err)
		}
		change.Created("request_lines", id, audit.Fields{"request_id": requestID, "product_id": l.ProductID,
			"quantity": quantities[i].StringFixed(4)})
	}
	return nil
}

// requestDraftOf is the draft as the audit log records the request.
func requestDraftOf(d RequestDraft) map[string]any {
	lines := make([]map[string]any, 0, len(d.Lines))
	for _, l := range d.Lines {
		lines = append(lines, map[string]any{"product_id": l.ProductID, "quantity": l.Quantity, "unit": l.Unit})
	}
	return map[string]any{"needed_on": d.NeededOn.Format(time.DateOnly), "comment": d.Comment, "lines": lines}
}

// CreateRequest asks another point for goods: the asking point is pointID, the asked one another point
// of the organisation that is not closed in its own today. The request is new. It needs
// point.stock.edit at the asking point and is recorded.
func CreateRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, askedID pgtype.UUID,
	d RequestDraft, now time.Time) (Request, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Request{}, err
	}
	request := requestDraftOf(d)
	request["point_id"], request["asked_point_id"] = pointID, askedID
	op := audit.Operation{Action: ActionCreateRequest, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
	var out Request
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		if err := checkComment(d.Comment); err != nil {
			return err
		}
		if askedID == pointID {
			return ErrRequestPoint
		}
		asked, err := q.GetPoint(ctx, db.GetPointParams{OrgID: s.OrgID, ID: askedID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRequestPoint
		}
		if err != nil {
			return fmt.Errorf("stock: find the asked point: %w", err)
		}
		askedToday, err := today(asked.Timezone, now)
		if err != nil {
			return err
		}
		// Not closed, as Stock reads it (ReadDirectory): closed from its closing date.
		if asked.ClosesOn.Valid && !asked.ClosesOn.Time.After(askedToday) {
			return ErrRequestPoint
		}
		// Only a point with the order type Shipment is asked for goods (#924).
		if err := pointShips(ctx, q, askedID); err != nil {
			return err
		}
		quantities, err := requestLines(ctx, q, s, d.Lines)
		if err != nil {
			return err
		}
		neededOn := dateOf(d.NeededOn)
		id, err := q.InsertRequest(ctx, db.InsertRequestParams{PointID: askedID, CustomerPointID: pointID,
			NeededOn: pgtype.Date{Time: neededOn, Valid: true}, Comment: textOf(d.Comment), CreatedBy: s.UserID,
			Now: ts(now)})
		if err != nil {
			return fmt.Errorf("stock: write the request: %w", err)
		}
		change.Target("requests", id)
		created := audit.Fields{"point_id": askedID, "customer": "point", "customer_point_id": pointID,
			"needed_on": neededOn.Format(time.DateOnly), "status": RequestNew, "created_by": s.UserID}
		if d.Comment != "" {
			created["comment"] = d.Comment
		}
		change.Created("requests", id, created)
		if err := writeRequestLines(ctx, q, change, id, d.Lines, quantities, now); err != nil {
			return err
		}
		out, err = readRequest(ctx, q, id)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return out, nil
}

// lockRequest finds and locks a request of the organisation in which the point plays its part: when
// asking, the asking point, else the asked one. Any other request is not found.
func lockRequest(ctx context.Context, q *db.Queries, s *access.Subject, pointID, requestID pgtype.UUID,
	asking bool) (db.LockRequestToOrderRow, error) {
	r, err := q.LockRequestToOrder(ctx, db.LockRequestToOrderParams{ID: requestID, OrgID: s.OrgID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockRequestToOrderRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockRequestToOrderRow{}, fmt.Errorf("stock: find the request: %w", err)
	}
	if asking && r.CustomerPointID != pointID || !asking && r.PointID != pointID {
		return db.LockRequestToOrderRow{}, access.ErrNotFound
	}
	return r, nil
}

// ChangeRequest replaces the day, the comment and the lines of a new request the point asked, checked as
// when it is asked. It needs point.stock.edit at the asking point and is recorded.
func ChangeRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	d RequestDraft, now time.Time) (Request, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Request{}, err
	}
	request := requestDraftOf(d)
	request["point_id"], request["request_id"] = pointID, requestID
	op := audit.Operation{Action: ActionChangeRequest, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
	var out Request
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		r, err := lockRequest(ctx, q, s, pointID, requestID, true)
		if err != nil {
			return err
		}
		if r.Status != RequestNew {
			return ErrRequestNotNew
		}
		// Made from restocking, it is not changed, only cancelled (#1029).
		if err := fromRestock(ctx, q, requestID); err != nil {
			return err
		}
		if err := checkComment(d.Comment); err != nil {
			return err
		}
		quantities, err := requestLines(ctx, q, s, d.Lines)
		if err != nil {
			return err
		}
		neededOn := dateOf(d.NeededOn)
		if err := q.UpdateRequest(ctx, db.UpdateRequestParams{NeededOn: pgtype.Date{Time: neededOn, Valid: true},
			Comment: textOf(d.Comment), Now: ts(now), ID: requestID}); err != nil {
			return fmt.Errorf("stock: change the request: %w", err)
		}
		change.Target("requests", requestID)
		if err := change.Updated("requests", requestID,
			audit.Fields{"needed_on": r.NeededOn.Time.Format(time.DateOnly), "comment": r.Comment},
			audit.Fields{"needed_on": neededOn.Format(time.DateOnly), "comment": d.Comment}); err != nil {
			return err
		}
		before, err := q.RequestLines(ctx, []pgtype.UUID{requestID})
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		if err := q.DeleteRequestLines(ctx, requestID); err != nil {
			return fmt.Errorf("stock: remove the lines: %w", err)
		}
		for _, l := range before {
			change.Deleted("request_lines", l.ID, audit.Fields{"request_id": requestID, "product_id": l.ProductID,
				"quantity": l.Quantity})
		}
		if err := writeRequestLines(ctx, q, change, requestID, d.Lines, quantities, now); err != nil {
			return err
		}
		out, err = readRequest(ctx, q, requestID)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return out, nil
}

// setRequestStatus moves a request the point plays its part in to a status, when allowed answers nil for its current
// one; reason is a declined one's reason. It needs right at the point and is recorded.
func setRequestStatus(ctx context.Context, conn audit.Beginner, s *access.Subject, action string, right access.Right,
	pointID, requestID pgtype.UUID, asking bool, status, reason string, allowed func(db.LockRequestToOrderRow) error,
	now time.Time) (Request, error) {
	g, err := s.Can(right, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Request{}, err
	}
	request := map[string]any{"point_id": pointID, "request_id": requestID}
	if reason != "" {
		request["reason"] = reason
	}
	op := audit.Operation{Action: action, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g), PointID: pointID,
		Request: request}
	var out Request
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		r, err := lockRequest(ctx, q, s, pointID, requestID, asking)
		if err != nil {
			return err
		}
		if err := allowed(r); err != nil {
			return err
		}
		if err := writeRequestStatus(ctx, q, change, r, status, reason, now); err != nil {
			return err
		}
		// Declined or cancelled, the restock lines it was made from wait again with the reason (#1029).
		if err := giveBackRestockLines(ctx, q, change, requestID, reason, now); err != nil {
			return err
		}
		out, err = readRequest(ctx, q, requestID)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return out, nil
}

// writeRequestStatus sets the status of a locked request and records it.
func writeRequestStatus(ctx context.Context, q *db.Queries, change *audit.Change, r db.LockRequestToOrderRow,
	status, reason string, now time.Time) error {
	if err := q.SetRequestStatus(ctx, db.SetRequestStatusParams{Status: status, DeclineReason: textOf(reason),
		Now: ts(now), ID: r.ID}); err != nil {
		return fmt.Errorf("stock: set the request's status: %w", err)
	}
	change.Target("requests", r.ID)
	before, after := audit.Fields{"status": r.Status}, audit.Fields{"status": status}
	if reason != "" {
		after["decline_reason"] = reason
	}
	return change.Updated("requests", r.ID, before, after)
}

// orderAccess is what the subject may do with the orders of a point: point.stock.edit for those to stock, and with the
// sales feature point.sales.edit for those to ship (#1367, see allowOrder).
type orderAccess struct {
	stockGrant, salesGrant access.Grant
	stockErr, salesErr     error
}

// orderRights checks both rights at the point, refusing as point.stock.edit does when neither is held.
func orderRights(ctx context.Context, s *access.Subject, pointID pgtype.UUID) (orderAccess, error) {
	at := access.PointResource{ID: pointID, OrgID: s.OrgID}
	g, stockErr := s.Can(access.PointStockEdit, at)
	out := orderAccess{stockGrant: g, stockErr: stockErr, salesErr: access.ErrNotFound}
	if salesOn(ctx) {
		out.salesGrant, out.salesErr = s.Can(access.PointSalesEdit, at)
	}
	if stockErr != nil && out.salesErr != nil {
		return orderAccess{}, stockErr
	}
	return out, nil
}

// CancelRequest cancels a new request the point asked. It needs point.stock.edit at that point and is recorded.
func CancelRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	now time.Time) (Request, error) {
	return setRequestStatus(ctx, conn, s, ActionCancelRequest, access.PointStockEdit, pointID, requestID, true,
		RequestCancelled, "", func(r db.LockRequestToOrderRow) error {
			if r.Status != RequestNew {
				return ErrRequestNotNew
			}
			return nil
		}, now)
}

// RequestOrderDraft is the order a request is accepted with (#1369): its day, comment and lines, and when the request
// was last changed as whoever accepts has seen it.
type RequestOrderDraft struct {
	Seen     time.Time
	NeededOn time.Time
	Comment  string
	Lines    []ShipLineDraft
}

// AcceptRequest accepts a request asked of the point together with its order (#1369): the order of the type Shipment is
// written for the asking point with the day, the comment and the lines of the draft, which may differ from what was
// asked, and only then is the request accepted. What was asked stays as it was asked. One whose order was cancelled is
// accepted again the same way. A request changed since it was seen is refused, and so is one that is not waiting for an
// answer any more. It needs point.sales.edit (shipEdit) at the asked point, answers the order and is recorded. See
// docs/operations/transfers/requests.md#statuses.
func AcceptRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	d RequestOrderDraft, now time.Time) (Order, error) {
	g, err := s.Can(shipEdit(ctx), access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Order{}, err
	}
	draft := ShipOrderDraft{NeededOn: d.NeededOn, Comment: d.Comment, Lines: d.Lines}
	request := shipDraftOf(pointID, draft)
	request["request_id"] = requestID
	op := audit.Operation{Action: ActionAcceptRequest, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
	var out Order
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		day, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		r, err := lockRequest(ctx, q, s, pointID, requestID, false)
		if err != nil {
			return err
		}
		if r.Status != RequestNew && (r.Status != RequestAccepted || r.LiveOrderID.Valid) {
			return ErrRequestNotNew
		}
		if !r.UpdatedAt.Time.Equal(d.Seen) {
			return ErrRequestChanged
		}
		draft.CustomerPointID = r.CustomerPointID
		orderID, err := openShipOrder(ctx, q, s, change, pointID, draft, requestID, day, now)
		if err != nil {
			return err
		}
		change.Target("requests", requestID)
		if r.Status == RequestNew {
			if err := writeRequestStatus(ctx, q, change, r, RequestAccepted, "", now); err != nil {
				return err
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

// DeclineRequest declines a request asked of the point, with an optional reason of up to 300 characters:
// a new one, or an accepted one while it has no live order. It needs point.sales.edit (shipEdit) at the asked point
// and is recorded.
func DeclineRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	reason string, now time.Time) (Request, error) {
	return setRequestStatus(ctx, conn, s, ActionDeclineRequest, shipEdit(ctx), pointID, requestID, false,
		RequestDeclined, reason, func(r db.LockRequestToOrderRow) error {
			if utf8.RuneCountInString(reason) > 300 {
				return ErrRequestDeclineReason
			}
			if r.Status == RequestNew || r.Status == RequestAccepted && !r.LiveOrderID.Valid {
				return nil
			}
			return ErrRequestNotDeclinable
		}, now)
}

// Requests lists what a point asked of others: open ones first by the day they are needed, and with closed those
// received, declined and cancelled after them, the latest day first. It needs point.stock.view. See
// docs/web/stock.md#requests.
func Requests(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, closed bool,
	now time.Time) ([]Request, error) {
	if _, err := s.Can(access.PointStockView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return nil, err
	}
	q := db.New(conn)
	if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
		return nil, err
	}
	return requestsOf(ctx, q, db.PointRequestsParams{List: requestsAsked, PointID: pointID, Closed: closed})
}

// SaleRequests lists what other points ask of a point (#1369): those that wait for its answer, the ones whose order was
// cancelled included, by the day they are needed; with answered those it accepted or declined instead, the ones not yet
// received first. It needs point.sales.view. See docs/web/sales.md#requests.
func SaleRequests(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, answered bool,
	now time.Time) ([]Request, error) {
	q := db.New(conn)
	if _, err := salesAt(ctx, q, s, access.PointSalesView, pointID, now); err != nil {
		return nil, err
	}
	list := requestsNew
	if answered {
		list = requestsAnswered
	}
	return requestsOf(ctx, q, db.PointRequestsParams{List: list, PointID: pointID})
}

// ReadSaleRequest answers one request another point asks of the point, whatever became of it (#1369). It needs
// point.sales.view. See docs/web/sales.md#an-order-by-a-request.
func ReadSaleRequest(ctx context.Context, conn db.DBTX, s *access.Subject, pointID, requestID pgtype.UUID,
	now time.Time) (Request, error) {
	q := db.New(conn)
	if _, err := salesAt(ctx, q, s, access.PointSalesView, pointID, now); err != nil {
		return Request{}, err
	}
	r, err := readRequest(ctx, q, requestID)
	if err != nil {
		return Request{}, err
	}
	if r.PointID != pointID {
		return Request{}, access.ErrNotFound
	}
	return r, nil
}

// readRequest answers one request.
func readRequest(ctx context.Context, q *db.Queries, requestID pgtype.UUID) (Request, error) {
	list, err := requestsOf(ctx, q, db.PointRequestsParams{ID: requestID})
	if err != nil {
		return Request{}, err
	}
	if len(list) == 0 {
		return Request{}, access.ErrNotFound
	}
	return list[0], nil
}

// requestsOf reads the requests params ask for, with their lines and those of their live orders.
func requestsOf(ctx context.Context, q *db.Queries, params db.PointRequestsParams) ([]Request, error) {
	rows, err := q.PointRequests(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("stock: read the requests: %w", err)
	}
	out := make([]Request, 0, len(rows))
	ids := make([]pgtype.UUID, 0, len(rows))
	at := map[pgtype.UUID]int{}
	for _, r := range rows {
		at[r.ID] = len(out)
		ids = append(ids, r.ID)
		out = append(out, Request{ID: r.ID, PointID: r.PointID, PointName: r.PointName,
			CustomerPointID: r.CustomerPointID, CustomerPointName: r.CustomerPointName, AskedByName: r.AskedByName,
			FromRestock: r.FromRestock, NeededOn: r.NeededOn.Time, Comment: r.Comment, Lines: []RequestLine{},
			Status: r.Status, DeclineReason: r.DeclineReason, OrderID: r.OrderID, OrderNumber: r.OrderNumber,
			OrderStatus: r.OrderStatus, OrderLines: []RequestOrderLine{}, ShipmentID: r.ShipmentID,
			ShipmentStatus: r.ShipmentStatus, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time})
	}
	if len(ids) == 0 {
		return out, nil
	}
	lines, err := q.RequestLines(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("stock: read the lines: %w", err)
	}
	for _, l := range lines {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return nil, err
		}
		i := at[l.RequestID]
		out[i].Lines = append(out[i].Lines, RequestLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit,
			Quantity: quantity.StringFixed(4)})
	}
	ordered, err := q.RequestOrderLines(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("stock: read what is in the orders: %w", err)
	}
	for _, l := range ordered {
		quantity, err := parseDec(l.Quantity)
		if err != nil {
			return nil, err
		}
		i := at[l.RequestID]
		out[i].OrderLines = append(out[i].OrderLines, RequestOrderLine{ProductID: l.ProductID, Name: l.Name,
			BaseUnit: l.BaseUnit, Quantity: quantity.StringFixed(4)})
	}
	// A request whose shipment was received says, per line, what came: nothing when the line was not on it.
	var done []pgtype.UUID
	for _, r := range out {
		if r.ShipmentStatus == ShipmentReceived {
			done = append(done, r.ID)
		}
	}
	if len(done) == 0 {
		return out, nil
	}
	cameRows, err := q.RequestsReceived(ctx, done)
	if err != nil {
		return nil, fmt.Errorf("stock: read what came: %w", err)
	}
	type key struct{ request, product pgtype.UUID }
	came := map[key]decimal.Decimal{}
	for _, c := range cameRows {
		if came[key{c.RequestID, c.ProductID}], err = parseDec(c.Came); err != nil {
			return nil, err
		}
	}
	for i := range out {
		if out[i].ShipmentStatus != ShipmentReceived {
			continue
		}
		for j, l := range out[i].Lines {
			out[i].Lines[j].Came = came[key{out[i].ID, l.ProductID}].StringFixed(4)
		}
		for j, l := range out[i].OrderLines {
			out[i].OrderLines[j].Came = came[key{out[i].ID, l.ProductID}].StringFixed(4)
		}
	}
	return out, nil
}
