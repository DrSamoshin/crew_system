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
// organisation that is not closed for goods kept in stock, for a day and with a comment; the asking
// point changes or cancels it while it is new; the asked point accepts it, or declines it with an
// optional reason while it is new, or accepted with no open shipment. What was asked is never changed
// once accepted. Each acts with point.stock.edit at its own point; whoever holds point.stock.view at a
// point lists the requests to it and from it. See docs/operations/transfers/requests.md.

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
	RequestDone      = "done"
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
	// ErrRequestNotDeclinable is returned for declining a request that is done, declined or cancelled,
	// or accepted with an open shipment.
	ErrRequestNotDeclinable = errors.New("stock: the request can no longer be declined")
	// ErrRequestUnpaid is returned for accepting a guest's request that is not paid (#807).
	ErrRequestUnpaid = errors.New("stock: a guest's request is accepted only once paid")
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
	// Came is, for a done request, what came of the product on its shipment (#887).
	Came string
}

// Request is a request as a point reads it: whether it is to the point or from it, the asked point,
// who asks — a point, or a guest by name, with whether they paid — the day, what, the comment, the
// status, a declined one's reason and whether it has an open shipment.
type Request struct {
	ID                pgtype.UUID
	Direction         string
	PointID           pgtype.UUID
	PointName         string
	Customer          string
	CustomerPointID   pgtype.UUID
	CustomerPointName string
	GuestName         string
	Paid              bool
	// A guest's only (#807): the telephone, the address, the delivery price, how it was paid — empty
	// until paid — and the sum to pay: the lines with the delivery price.
	GuestPhone      string
	GuestAddress    string
	DeliveryPrice   string
	PaymentMethod   string
	Sum             string
	NeededOn        time.Time
	Comment         string
	Lines           []RequestLine
	Status          string
	DeclineReason   string
	HasOpenShipment bool
	CreatedAt       time.Time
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
		if !card.IsStored || !card.IsActive {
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
	asking bool) (db.LockRequestRow, error) {
	r, err := q.LockRequest(ctx, db.LockRequestParams{ID: requestID, OrgID: s.OrgID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockRequestRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockRequestRow{}, fmt.Errorf("stock: find the request: %w", err)
	}
	// Read again now the request is locked: a shipment committed while waiting counts.
	if r.HasOpenShipment, err = q.RequestHasOpenShipment(ctx, requestID); err != nil {
		return db.LockRequestRow{}, fmt.Errorf("stock: read the request's shipment: %w", err)
	}
	asker := r.Customer == "point" && r.CustomerPointID == pointID || r.Customer == "guest" && r.PointID == pointID
	if asking && !asker || !asking && r.PointID != pointID {
		return db.LockRequestRow{}, access.ErrNotFound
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
// for its current one; reason is a declined one's reason.
func setRequestStatus(ctx context.Context, conn audit.Beginner, s *access.Subject, action string, pointID,
	requestID pgtype.UUID, asking bool, status, reason string, allowed func(db.LockRequestRow) error,
	now time.Time) (Request, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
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
		out, err = readRequest(ctx, q, pointID, requestID)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return out, nil
}

// onlyNew allows a request that is new.
func onlyNew(r db.LockRequestRow) error {
	if r.Status != RequestNew {
		return ErrRequestNotNew
	}
	return nil
}

// CancelRequest cancels a new request the point asked, or an unpaid guest's it wrote down. It needs
// point.stock.edit at that point and is recorded.
func CancelRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	now time.Time) (Request, error) {
	return setRequestStatus(ctx, conn, s, ActionCancelRequest, pointID, requestID, true, RequestCancelled, "",
		func(r db.LockRequestRow) error {
			if err := onlyNew(r); err != nil {
				return err
			}
			// A paid request of a guest is not cancelled; the point may decline it (#807).
			if r.Customer == "guest" && r.PaymentMethod != "" {
				return ErrRequestPaid
			}
			return nil
		}, now)
}

// AcceptRequest accepts a new request asked of the point: it takes it into work, and what was asked is not
// changed any more; a guest's only once paid (#807). It needs point.stock.edit at the asked point and is
// recorded.
func AcceptRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	now time.Time) (Request, error) {
	return setRequestStatus(ctx, conn, s, ActionAcceptRequest, pointID, requestID, false, RequestAccepted, "",
		func(r db.LockRequestRow) error {
			if err := onlyNew(r); err != nil {
				return err
			}
			if r.Customer == "guest" && r.PaymentMethod == "" {
				return ErrRequestUnpaid
			}
			return nil
		}, now)
}

// DeclineRequest declines a request asked of the point, with an optional reason of up to 300 characters:
// a new one, or an accepted one while it has no open shipment. It needs point.stock.edit at the asked
// point and is recorded.
func DeclineRequest(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, requestID pgtype.UUID,
	reason string, now time.Time) (Request, error) {
	return setRequestStatus(ctx, conn, s, ActionDeclineRequest, pointID, requestID, false, RequestDeclined, reason,
		func(r db.LockRequestRow) error {
			if utf8.RuneCountInString(reason) > 300 {
				return ErrRequestDeclineReason
			}
			if r.Status == RequestNew || r.Status == RequestAccepted && !r.HasOpenShipment {
				return nil
			}
			return ErrRequestNotDeclinable
		}, now)
}

// Requests lists the requests asked of a point and those it asked: open ones first by the day they are
// needed, and with closed the done, declined and cancelled ones after them, the latest day first. It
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
			GuestName: r.GuestName, Paid: r.Paid, GuestPhone: r.GuestPhone, GuestAddress: r.GuestAddress,
			PaymentMethod: r.PaymentMethod, NeededOn: r.NeededOn.Time, Comment: r.Comment, Lines: []RequestLine{},
			Status: r.Status, DeclineReason: r.DeclineReason, HasOpenShipment: r.HasOpenShipment,
			CreatedAt: r.CreatedAt.Time})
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
	// A done request says, per line, what came on its shipment: nothing when the line was not on it.
	var done []pgtype.UUID
	for _, r := range out {
		if r.Status == RequestDone {
			done = append(done, r.ID)
		}
	}
	if len(done) == 0 {
		return out, nil
	}
	cameRows, err := q.RequestsCame(ctx, done)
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
		if out[i].Status != RequestDone {
			continue
		}
		for j, l := range out[i].Lines {
			out[i].Lines[j].Came = came[key{out[i].ID, l.ProductID}].StringFixed(4)
		}
	}
	return out, nil
}
