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
// with a comment; the asking point changes or cancels it while it is new. A request is a wish (#924): new,
// accepted, declined or cancelled, never paid. The asked point accepts it, which opens one order of the
// type Shipment for it; declines it with an optional reason while it is new, or accepted with no live
// order; and opens a new order for it once its order was cancelled. What was asked is never changed once
// accepted; how far it has got is read from its order and that order's shipment. Each acts with
// point.stock.edit at its own point; whoever holds point.stock.view at a point lists the requests to it and
// from it. See docs/operations/transfers/requests.md.

// The operationIds of a request's writes, recorded as their actions.
const (
	ActionCreateRequest  = "createRequest"
	ActionChangeRequest  = "changeRequest"
	ActionCancelRequest  = "cancelRequest"
	ActionAcceptRequest  = "acceptRequest"
	ActionDeclineRequest = "declineRequest"
	// ActionOpenRequestOrder opens a new order for an accepted request whose order was cancelled (#924).
	ActionOpenRequestOrder = "openRequestOrder"
)

// The statuses of a request.
const (
	RequestNew       = "new"
	RequestAccepted  = "accepted"
	RequestDeclined  = "declined"
	RequestCancelled = "cancelled"
)

// The directions of a request as a point reads it.
const (
	RequestTo   = "to"
	RequestFrom = "from"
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
	// ErrRequestNotNew is returned for changing, cancelling or accepting a request that is not new.
	ErrRequestNotNew = errors.New("stock: the request is not new")
	// ErrRequestNotDeclinable is returned for declining a request that is declined or cancelled, or
	// accepted with a live order.
	ErrRequestNotDeclinable = errors.New("stock: the request can no longer be declined")
	// ErrRequestOrdered is returned for opening an order for a request that is not accepted, or that has a
	// live order (#924).
	ErrRequestOrdered = errors.New("stock: an order is opened for an accepted request with no live order")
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
	// A guest's only (#807): the external price of a kilogram, litre or piece when the line was added,
	// and what the line is worth.
	UnitPrice string
	Amount    string
	// Came is, for a request whose order's shipment was received, what came of the product on it (#887, #924).
	Came string
}

// Request is a request as a point reads it: whether it is to the point or from it, the asked point,
// who asks — a point, or a guest by name — the day, what, the comment, the status, a declined one's reason,
// and its order — the live one, else the latest — with that order's latest shipment (#924).
type Request struct {
	ID                pgtype.UUID
	Direction         string
	PointID           pgtype.UUID
	PointName         string
	Customer          string
	CustomerPointID   pgtype.UUID
	CustomerPointName string
	GuestName         string
	// A guest's only (#807): the telephone, the address, the delivery price and what the lines and the
	// delivery come to.
	GuestPhone    string
	GuestAddress  string
	DeliveryPrice string
	Sum           string
	// PaymentMethod and PaidOn are a guest's request paid with the sales feature (#1126); empty and nil unpaid.
	PaymentMethod  string
	PaidOn         *time.Time
	NeededOn       time.Time
	Comment        string
	Lines          []RequestLine
	Status         string
	DeclineReason  string
	OrderID        pgtype.UUID
	OrderNumber    int32
	OrderStatus    string
	ShipmentID     pgtype.UUID
	ShipmentStatus string
	CreatedAt      time.Time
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

// writeRequestLines writes a request's lines and records them; a guest's with their prices, nil for a
// point's.
func writeRequestLines(ctx context.Context, q *db.Queries, change *audit.Change, requestID pgtype.UUID,
	lines []RequestLineDraft, quantities []decimal.Decimal, prices map[pgtype.UUID]decimal.Decimal, now time.Time) error {
	for i, l := range lines {
		qn, err := numeric(quantities[i], 4)
		if err != nil {
			return err
		}
		params := db.InsertRequestLineParams{RequestID: requestID, ProductID: l.ProductID, Quantity: qn, Now: ts(now)}
		fields := audit.Fields{"request_id": requestID, "product_id": l.ProductID,
			"quantity": quantities[i].StringFixed(4)}
		if prices != nil {
			price := prices[l.ProductID]
			if params.UnitPrice, err = numeric(price, 2); err != nil {
				return err
			}
			fields["unit_price"] = price.StringFixed(2)
		}
		id, err := q.InsertRequestLine(ctx, params)
		if err != nil {
			return fmt.Errorf("stock: write the line: %w", err)
		}
		change.Created("request_lines", id, fields)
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
		if err := writeRequestLines(ctx, q, change, id, d.Lines, quantities, nil, now); err != nil {
			return err
		}
		out, err = readRequest(ctx, q, pointID, id)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return out, nil
}

// lockRequest finds and locks a request of the organisation in which the point plays its part: when
// asking, the asking point, or for a guest's request the asked point that wrote it down (#807); else
// the asked point. Any other request is not found.
func lockRequest(ctx context.Context, q *db.Queries, s *access.Subject, pointID, requestID pgtype.UUID,
	asking bool) (db.LockRequestToOrderRow, error) {
	r, err := q.LockRequestToOrder(ctx, db.LockRequestToOrderParams{ID: requestID, OrgID: s.OrgID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockRequestToOrderRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockRequestToOrderRow{}, fmt.Errorf("stock: find the request: %w", err)
	}
	asker := r.Customer == "point" && r.CustomerPointID == pointID || r.Customer == "guest" && r.PointID == pointID
	if asking && !asker || !asking && r.PointID != pointID {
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
		if r.Customer != "point" {
			return access.ErrNotFound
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
		if err := writeRequestLines(ctx, q, change, requestID, d.Lines, quantities, nil, now); err != nil {
			return err
		}
		out, err = readRequest(ctx, q, pointID, requestID)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return out, nil
}

// setRequestStatus moves a request the point plays its part in to a status, when allowed answers true
// for its current one; reason is a declined one's reason. then, when given, runs in the same write once the
// status is set, on the point's day (#924: accepting opens the order). It needs point.stock.edit at the point;
// with the sales feature a guest's request needs point.sales.edit instead (#1126). method is how a guest's
// request is paid on accepting, recorded when given.
func setRequestStatus(ctx context.Context, conn audit.Beginner, s *access.Subject, action string, pointID,
	requestID pgtype.UUID, asking bool, status, reason, method string, allowed func(db.LockRequestToOrderRow) error,
	then func(q *db.Queries, change *audit.Change, r db.LockRequestToOrderRow, day time.Time) error,
	now time.Time) (Request, error) {
	rights, err := requestRights(ctx, s, pointID)
	if err != nil {
		return Request{}, err
	}
	g := rights.grant
	request := map[string]any{"point_id": pointID, "request_id": requestID}
	if reason != "" {
		request["reason"] = reason
	}
	if method != "" {
		request["payment_method"] = method
	}
	op := audit.Operation{Action: action, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g), PointID: pointID,
		Request: request}
	var out Request
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		day, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		r, err := lockRequest(ctx, q, s, pointID, requestID, asking)
		if err != nil {
			return err
		}
		if err := rights.allow(ctx, r.Customer); err != nil {
			return err
		}
		if err := allowed(r); err != nil {
			return err
		}
		if then != nil {
			if err := then(q, change, r, day); err != nil {
				return err
			}
		}
		if status == r.Status {
			change.Target("requests", requestID)
			out, err = readRequest(ctx, q, pointID, requestID)
			return err
		}
		if err := q.SetRequestStatus(ctx, db.SetRequestStatusParams{Status: status, DeclineReason: textOf(reason),
			Now: ts(now), ID: requestID}); err != nil {
			return fmt.Errorf("stock: set the request's status: %w", err)
		}
		change.Target("requests", requestID)
		before, after := audit.Fields{"status": r.Status}, audit.Fields{"status": status}
		if reason != "" {
			after["decline_reason"] = reason
		}
		if err := change.Updated("requests", requestID, before, after); err != nil {
			return err
		}
		// Declined or cancelled, the restock lines it was made from wait again with the reason (#1029).
		if status == RequestDeclined || status == RequestCancelled {
			if err := giveBackRestockLines(ctx, q, change, requestID, reason, now); err != nil {
				return err
			}
		}
		out, err = readRequest(ctx, q, pointID, requestID)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return out, nil
}

// requestAccess is what the subject may do with the requests of a point: point.stock.edit, and with the sales
// feature point.sales.edit, which a guest's request needs instead (#1126). See
// docs/operations/transfers/requests.md#a-guests-request and
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
type requestAccess struct {
	grant              access.Grant
	stockErr, salesErr error
}

// requestRights checks both rights at the point, refusing as point.stock.edit does when neither is held.
func requestRights(ctx context.Context, s *access.Subject, pointID pgtype.UUID) (requestAccess, error) {
	at := access.PointResource{ID: pointID, OrgID: s.OrgID}
	g, stockErr := s.Can(access.PointStockEdit, at)
	out := requestAccess{grant: g, stockErr: stockErr, salesErr: access.ErrNotFound}
	if salesOn(ctx) {
		var sg access.Grant
		if sg, out.salesErr = s.Can(access.PointSalesEdit, at); out.salesErr == nil && stockErr != nil {
			out.grant = sg
		}
	}
	if stockErr != nil && out.salesErr != nil {
		return requestAccess{}, stockErr
	}
	return out, nil
}

// allow refuses a request of customer the subject may not touch: with sales a guest's needs point.sales.edit,
// any other point.stock.edit.
func (r requestAccess) allow(ctx context.Context, customer string) error {
	if salesOn(ctx) && customer == CustomerGuest {
		return r.salesErr
	}
	return r.stockErr
}

// guestRequestRights checks the right a guest's request needs at the point: point.stock.edit, or with the sales
// feature point.sales.edit instead.
func guestRequestRights(ctx context.Context, s *access.Subject, pointID pgtype.UUID) (access.Grant, error) {
	r, err := requestRights(ctx, s, pointID)
	if err != nil {
		return access.Grant{}, err
	}
	if err := r.allow(ctx, CustomerGuest); err != nil {
		return access.Grant{}, err
	}
	return r.grant, nil
}

// onlyNew allows a request that is new.
func onlyNew(r db.LockRequestToOrderRow) error {
	if r.Status != RequestNew {
		return ErrRequestNotNew
	}
	return nil
}

// CancelRequest cancels a new request the point asked, or a guest's it wrote down that is not paid (#1126). It
// needs point.stock.edit at that point — for a guest's, with the sales feature, point.sales.edit instead — and
// is recorded.
func CancelRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	now time.Time) (Request, error) {
	return setRequestStatus(ctx, conn, s, ActionCancelRequest, pointID, requestID, true, RequestCancelled, "", "",
		func(r db.LockRequestToOrderRow) error {
			if err := onlyNew(r); err != nil {
				return err
			}
			if r.PaymentMethod != "" {
				return ErrRequestPaid
			}
			return nil
		}, nil, now)
}

// AcceptRequest accepts a new request asked of the point: what was asked is not changed any more, and one
// order of the type Shipment is opened for it at the point (orderFromRequest). With the sales feature a guest's
// request not yet paid is paid now with method (#1126); method is not read otherwise. It needs point.stock.edit
// at the asked point — for a guest's, with the sales feature, point.sales.edit instead — and is recorded.
func AcceptRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	method string, now time.Time) (Request, error) {
	if !salesOn(ctx) {
		method = ""
	}
	return setRequestStatus(ctx, conn, s, ActionAcceptRequest, pointID, requestID, false, RequestAccepted, "", method,
		onlyNew, func(q *db.Queries, change *audit.Change, r db.LockRequestToOrderRow, day time.Time) error {
			return orderFromRequest(ctx, q, s, change, r, method, day, now)
		}, now)
}

// OpenRequestOrder opens a new order for an accepted request asked of the point whose order was cancelled,
// as accepting opens one (#924). It needs point.stock.edit at the asked point and is recorded.
func OpenRequestOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	now time.Time) (Request, error) {
	return setRequestStatus(ctx, conn, s, ActionOpenRequestOrder, pointID, requestID, false, RequestAccepted, "", "",
		func(r db.LockRequestToOrderRow) error {
			if r.Status != RequestAccepted || r.LiveOrderID.Valid {
				return ErrRequestOrdered
			}
			return nil
		}, func(q *db.Queries, change *audit.Change, r db.LockRequestToOrderRow, day time.Time) error {
			return orderFromRequest(ctx, q, s, change, r, "", day, now)
		}, now)
}

// orderFromRequest opens the order of a request at the asked point: of the type Shipment, with what was
// asked, to whoever asked, the day needed and the comment; for a guest the name, telephone, address, the
// prices of the request's lines and the delivery price. What is taken from stock is proposed as for any new
// order. See docs/operations/selling/order.md#from-a-request-or-without-one. With the sales feature a guest's
// order is written paid in Sales instead (saleOrderFromRequest).
func orderFromRequest(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change,
	r db.LockRequestToOrderRow, method string, day, now time.Time) error {
	if r.Customer == CustomerGuest && salesOn(ctx) {
		return saleOrderFromRequest(ctx, q, s, change, r, method, day, now)
	}
	lines, err := q.RequestLines(ctx, []pgtype.UUID{r.ID})
	if err != nil {
		return fmt.Errorf("stock: read the lines: %w", err)
	}
	d := ShipOrderDraft{NeededOn: r.NeededOn.Time, Comment: r.Comment, Lines: make([]ShipLineDraft, 0, len(lines))}
	kept := map[pgtype.UUID]decimal.Decimal{}
	for _, l := range lines {
		d.Lines = append(d.Lines, ShipLineDraft{ProductID: l.ProductID, Quantity: l.Quantity, Unit: l.BaseUnit})
		if l.UnitPrice != "" {
			if kept[l.ProductID], err = parseDec(l.UnitPrice); err != nil {
				return err
			}
		}
	}
	if r.Customer == "guest" {
		d.Guest = &Guest{Name: r.GuestName, Phone: r.GuestPhone, Address: r.GuestAddress,
			DeliveryPrice: fixed2(r.DeliveryPrice)}
	} else {
		d.CustomerPointID = r.CustomerPointID
	}
	if _, err := openShipOrder(ctx, q, s, change, r.PointID, d, r.ID, kept, day, now); err != nil {
		return err
	}
	return nil
}

// DeclineRequest declines a request asked of the point, with an optional reason of up to 300 characters:
// a new one, or an accepted one while it has no live order; a guest's that is paid is not (#1126). It needs
// point.stock.edit at the asked point — for a guest's, with the sales feature, point.sales.edit instead — and
// is recorded.
func DeclineRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	reason string, now time.Time) (Request, error) {
	return setRequestStatus(ctx, conn, s, ActionDeclineRequest, pointID, requestID, false, RequestDeclined, reason, "",
		func(r db.LockRequestToOrderRow) error {
			if utf8.RuneCountInString(reason) > 300 {
				return ErrRequestDeclineReason
			}
			if r.PaymentMethod != "" {
				return ErrRequestPaid
			}
			if r.Status == RequestNew || r.Status == RequestAccepted && !r.LiveOrderID.Valid {
				return nil
			}
			return ErrRequestNotDeclinable
		}, nil, now)
}

// Requests lists the requests asked of a point and those it asked: open ones first by the day they are
// needed, and with closed the declined and cancelled ones after them, the latest day first. It
// needs point.stock.view. See docs/web/stock.md#requests.
func Requests(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, closed bool,
	now time.Time) ([]Request, error) {
	if _, err := s.Can(access.PointStockView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return nil, err
	}
	q := db.New(conn)
	if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
		return nil, err
	}
	return requestsOf(ctx, q, pointID, closed, nil)
}

// readRequest answers one request as the point reads it.
func readRequest(ctx context.Context, q *db.Queries, pointID, requestID pgtype.UUID) (Request, error) {
	list, err := requestsOf(ctx, q, pointID, true, &requestID)
	if err != nil {
		return Request{}, err
	}
	if len(list) == 0 {
		return Request{}, access.ErrNotFound
	}
	return list[0], nil
}

// requestsOf reads the requests of a point, only one when only is set, with their lines.
func requestsOf(ctx context.Context, q *db.Queries, pointID pgtype.UUID, closed bool, only *pgtype.UUID) ([]Request, error) {
	params := db.PointRequestsParams{PointID: pointID, Closed: closed}
	if only != nil {
		params.ID = *only
	}
	rows, err := q.PointRequests(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("stock: read the requests: %w", err)
	}
	out := make([]Request, 0, len(rows))
	ids := make([]pgtype.UUID, 0, len(rows))
	at := map[pgtype.UUID]int{}
	for _, r := range rows {
		direction := RequestTo
		if r.PointID != pointID {
			direction = RequestFrom
		}
		at[r.ID] = len(out)
		ids = append(ids, r.ID)
		out = append(out, Request{ID: r.ID, Direction: direction, PointID: r.PointID, PointName: r.PointName,
			Customer: r.Customer, CustomerPointID: r.CustomerPointID, CustomerPointName: r.CustomerPointName,
			GuestName: r.GuestName, GuestPhone: r.GuestPhone, GuestAddress: r.GuestAddress,
			NeededOn: r.NeededOn.Time, Comment: r.Comment, Lines: []RequestLine{}, Status: r.Status,
			DeclineReason: r.DeclineReason, OrderID: r.OrderID, OrderNumber: r.OrderNumber,
			OrderStatus: r.OrderStatus, ShipmentID: r.ShipmentID, ShipmentStatus: r.ShipmentStatus,
			CreatedAt: r.CreatedAt.Time, PaymentMethod: r.PaymentMethod})
		if r.PaidOn.Valid {
			paid := r.PaidOn.Time
			out[len(out)-1].PaidOn = &paid
		}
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
		line := RequestLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit, Quantity: quantity.StringFixed(4)}
		if l.UnitPrice != "" {
			price, err := parseDec(l.UnitPrice)
			if err != nil {
				return nil, err
			}
			line.UnitPrice, line.Amount = price.StringFixed(2), lineWorth(price, quantity, l.BaseUnit).StringFixed(2)
		}
		out[i].Lines = append(out[i].Lines, line)
	}
	for i, r := range rows {
		if r.Customer != "guest" {
			continue
		}
		delivery, err := parseDec(r.DeliveryPrice)
		if err != nil {
			return nil, err
		}
		sum := delivery
		for _, l := range out[i].Lines {
			if l.Amount != "" {
				a, err := parseDec(l.Amount)
				if err != nil {
					return nil, err
				}
				sum = sum.Add(a)
			}
		}
		out[i].DeliveryPrice, out[i].Sum = delivery.StringFixed(2), sum.StringFixed(2)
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
	}
	return out, nil
}
