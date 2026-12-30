package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// Requests between points (#806): list, ask, change, cancel, accept and decline them, while the stock
// and shipments features are on.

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
	out := api.Request{Id: q.ID.Bytes, Direction: api.RequestDirection(q.Direction),
		Point: api.NamedCard{Id: q.PointID.Bytes, Name: q.PointName}, Customer: api.RequestCustomer(q.Customer),
		NeededOn: openapi_types.Date{Time: q.NeededOn}, Comment: opt(q.Comment),
		Lines: make([]api.RequestLine, 0, len(q.Lines)), Status: api.RequestStatus(q.Status),
		DeclineReason: opt(q.DeclineReason), CreatedAt: q.CreatedAt}
	if q.Customer == "point" {
		out.CustomerPoint = &api.NamedCard{Id: q.CustomerPointID.Bytes, Name: q.CustomerPointName}
	} else {
		out.GuestName = opt(q.GuestName)
		out.GuestPhone, out.GuestAddress = opt(q.GuestPhone), opt(q.GuestAddress)
		out.DeliveryPrice, out.Sum = opt(q.DeliveryPrice), opt(q.Sum)
		if q.PaymentMethod != "" {
			method := api.RequestPaymentMethod(q.PaymentMethod)
			out.PaymentMethod = &method
		}
		if q.PaidOn != nil {
			out.PaidOn = &openapi_types.Date{Time: *q.PaidOn}
		}
	}
	if q.OrderID.Valid {
		out.Order = &api.RequestOrder{Id: q.OrderID.Bytes, Number: int(q.OrderNumber),
			Status: api.RequestOrderStatus(q.OrderStatus)}
	}
	if q.ShipmentID.Valid {
		out.Shipment = &api.RequestShipment{Id: q.ShipmentID.Bytes, Status: api.RequestShipmentStatus(q.ShipmentStatus)}
	}
	for _, l := range q.Lines {
		out.Lines = append(out.Lines, api.RequestLine{ProductId: l.ProductID.Bytes, Name: l.Name,
			BaseUnit: api.RequestLineBaseUnit(l.BaseUnit), Quantity: l.Quantity, UnitPrice: opt(l.UnitPrice),
			Amount: opt(l.Amount), Came: opt(l.Came)})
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

// ListRequests answers the requests to a point and from it.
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
	out := api.RequestList{Requests: make([]api.Request, 0, len(got))}
	for _, q := range got {
		out.Requests = append(out.Requests, requestToAPI(q))
	}
	writeJSON(w, http.StatusOK, out)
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

// AcceptRequest accepts a new request asked of the point.
func (s *Server) AcceptRequest(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	requestID api.RequestId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	// The body is optional: a guest's request not yet paid is paid on accepting with its method (#1126).
	var body api.RequestAccept
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
	}
	method := ""
	if body.PaymentMethod != nil {
		method = string(*body.PaymentMethod)
	}
	got, err := stock.AcceptRequest(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: requestID, Valid: true}, method, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, requestToAPI(got))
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

// ListGuestProducts answers what a guest is offered at a point, with its external prices (#807).
func (s *Server) ListGuestProducts(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.GuestProducts(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.GuestProductList{Products: make([]api.GuestProduct, 0, len(got))}
	for _, p := range got {
		out.Products = append(out.Products, api.GuestProduct{Id: p.ID.Bytes, Name: p.Name,
			BaseUnit: api.GuestProductBaseUnit(p.BaseUnit), Price: p.Price})
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateGuestRequest writes down a guest's request for delivery at the point that is asked (#807).
func (s *Server) CreateGuestRequest(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewGuestRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines, ok := requestDraft(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.CreateGuestRequest(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		stock.GuestDraft{Name: body.GuestName, Phone: body.GuestPhone, Address: body.GuestAddress,
			DeliveryPrice: body.DeliveryPrice, NeededOn: body.NeededOn.Time,
			Comment: deref(body.Comment), Lines: lines, PaymentMethod: paymentOf(body.PaymentMethod)}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, requestToAPI(got))
}

// ChangeGuestRequest replaces the guest, the delivery price, the day, the comment and the lines of a new
// guest's request (#807).
func (s *Server) ChangeGuestRequest(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	requestID api.RequestId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.GuestRequestChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines, ok := requestDraft(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.ChangeGuestRequest(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: requestID, Valid: true},
		stock.GuestDraft{Name: body.GuestName, Phone: body.GuestPhone, Address: body.GuestAddress,
			DeliveryPrice: body.DeliveryPrice, NeededOn: body.NeededOn.Time, Comment: deref(body.Comment), Lines: lines},
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, requestToAPI(got))
}

// OpenRequestOrder opens a new order for an accepted request whose order was cancelled (#924).
func (s *Server) OpenRequestOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	requestID api.RequestId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.OpenRequestOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: requestID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, requestToAPI(got))
}

// paymentOf is how a guest paid a request at once, none when not given (#1126).
func paymentOf(m *api.NewGuestRequestPaymentMethod) string {
	if m == nil {
		return ""
	}
	return string(*m)
}
