package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// Requests between points (#806): the asking point lists, asks, changes and cancels them in Stock, and the asked one
// lists and declines them, or accepts one together with its order, in Sales (#1369), while the stock and shipments
// features are on.

// WithShipments turns on the shipments feature: requests between points. See
// docs/operations/transfers/requests.md.
func (s *Server) WithShipments() *Server {
	s.shipments = true
	return s
}

// requestsSubject returns the subject for the requests endpoints: 404 while either feature is off.
func (s *Server) requestsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.shipments {
		notFound(w, r)
		return nil
	}
	return s.stockSubject(w, r, orgID)
}

func requestToAPI(q stock.Request) api.Request {
	out := api.Request{Id: q.ID.Bytes, Point: api.NamedCard{Id: q.PointID.Bytes, Name: q.PointName},
		CustomerPoint: api.NamedCard{Id: q.CustomerPointID.Bytes, Name: q.CustomerPointName},
		AskedByName:   opt(q.AskedByName), FromRestock: q.FromRestock,
		NeededOn: openapi_types.Date{Time: q.NeededOn}, Comment: opt(q.Comment),
		Lines: make([]api.RequestLine, 0, len(q.Lines)), Status: api.RequestStatus(q.Status),
		DeclineReason: opt(q.DeclineReason), CreatedAt: q.CreatedAt, UpdatedAt: q.UpdatedAt}
	if q.OrderID.Valid {
		out.Order = &api.RequestOrder{Id: q.OrderID.Bytes, Number: int(q.OrderNumber),
			Status: api.RequestOrderStatus(q.OrderStatus)}
		if len(q.OrderLines) > 0 {
			lines := make([]api.RequestOrderLine, 0, len(q.OrderLines))
			for _, l := range q.OrderLines {
				lines = append(lines, api.RequestOrderLine{ProductId: l.ProductID.Bytes, Name: l.Name,
					BaseUnit: api.RequestOrderLineBaseUnit(l.BaseUnit), Quantity: l.Quantity, Came: opt(l.Came)})
			}
			out.Order.Lines = &lines
		}
	}
	if q.ShipmentID.Valid {
		out.Shipment = &api.RequestShipment{Id: q.ShipmentID.Bytes, Status: api.RequestShipmentStatus(q.ShipmentStatus)}
	}
	for _, l := range q.Lines {
		out.Lines = append(out.Lines, api.RequestLine{ProductId: l.ProductID.Bytes, Name: l.Name,
			BaseUnit: api.RequestLineBaseUnit(l.BaseUnit), Quantity: l.Quantity, Came: opt(l.Came)})
	}
	return out
}

func requestsToAPI(list []stock.Request) api.RequestList {
	out := api.RequestList{Requests: make([]api.Request, 0, len(list))}
	for _, q := range list {
		out.Requests = append(out.Requests, requestToAPI(q))
	}
	return out
}

// requestDraft reads the lines of a request as entered; false when a unit is not one of the contract.
func requestDraft(lines []api.RequestLineDraft) ([]stock.RequestLineDraft, bool) {
	out := make([]stock.RequestLineDraft, 0, len(lines))
	for _, l := range lines {
		if !l.Unit.Valid() {
			return nil, false
		}
		out = append(out, stock.RequestLineDraft{ProductID: pgtype.UUID{Bytes: l.ProductId, Valid: true},
			Quantity: l.Quantity, Unit: string(l.Unit)})
	}
	return out, true
}

// ListRequests answers what a point asked of others.
func (s *Server) ListRequests(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	params api.ListRequestsParams) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	closed := params.Closed != nil && *params.Closed
	got, err := stock.Requests(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, closed,
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, requestsToAPI(got))
}

// ListSaleRequests answers what other points ask of a point (#1369): 404 while the sales or the shipments feature is
// off.
func (s *Server) ListSaleRequests(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	params api.ListSaleRequestsParams) {
	if !s.shipments {
		notFound(w, r)
		return
	}
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.SaleRequests(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		params.Answered != nil && *params.Answered, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, requestsToAPI(got))
}

// GetSaleRequest answers one request another point asks of a point (#1369).
func (s *Server) GetSaleRequest(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	requestID api.RequestId) {
	if !s.shipments {
		notFound(w, r)
		return
	}
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.ReadSaleRequest(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: requestID, Valid: true}, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, requestToAPI(got))
}

// CreateRequest asks another point for goods.
func (s *Server) CreateRequest(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines, ok := requestDraft(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.CreateRequest(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: body.PointId, Valid: true},
		stock.RequestDraft{NeededOn: body.NeededOn.Time, Comment: deref(body.Comment), Lines: lines}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, requestToAPI(got))
}

// ChangeRequest replaces the day, the comment and the lines of a new request.
func (s *Server) ChangeRequest(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	requestID api.RequestId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.RequestChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines, ok := requestDraft(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.ChangeRequest(s.restockingContext(r), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: requestID, Valid: true},
		stock.RequestDraft{NeededOn: body.NeededOn.Time, Comment: deref(body.Comment), Lines: lines}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, requestToAPI(got))
}

// CancelRequest cancels a new request.
func (s *Server) CancelRequest(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	requestID api.RequestId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.CancelRequest(s.restockingContext(r), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: requestID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, requestToAPI(got))
}

// AcceptRequest accepts a request asked of the point together with its order.
func (s *Server) AcceptRequest(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	requestID api.RequestId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.RequestAccept
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.NeededOn.IsZero() || body.RequestUpdatedAt.IsZero() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	drafts, ok := requestDraft(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines := make([]stock.ShipLineDraft, 0, len(drafts))
	for _, l := range drafts {
		lines = append(lines, stock.ShipLineDraft(l))
	}
	got, err := stock.AcceptRequest(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: requestID, Valid: true}, stock.RequestOrderDraft{Seen: body.RequestUpdatedAt,
			NeededOn: body.NeededOn.Time, Comment: deref(body.Comment), Lines: lines}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, orderToAPI(got))
}

// DeclineRequest declines a request asked of the point.
func (s *Server) DeclineRequest(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	requestID api.RequestId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.RequestDecline
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.DeclineRequest(s.restockingContext(r), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: requestID, Valid: true}, deref(body.Reason), s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, requestToAPI(got))
}
