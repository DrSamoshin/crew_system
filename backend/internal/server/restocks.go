package server

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// Restock requests (#1023), behind the restocking feature (WithRestocking). See
// docs/operations/supply/restocking.md.

// restockSubject returns the subject for the restocking endpoints: 404 while the feature is off.
func (s *Server) restockSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.restocking {
		notFound(w, r)
		return nil
	}
	return s.limitsSubject(w, r, orgID)
}

func restockLineToAPI(l stock.RestockLine) api.RestockLine {
	return api.RestockLine{Id: l.ID.Bytes, RestockId: l.RestockID.Bytes, ProductId: l.ProductID.Bytes,
		Quantity: l.Quantity, Status: api.RestockLineStatus(l.Status)}
}

// AskToRestock writes what a point needs.
func (s *Server) AskToRestock(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewRestock
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines, ok := requestDraft(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := stock.RestockDraft{Lines: lines}
	if body.Comment != nil {
		d.Comment = *body.Comment
	}
	got, err := stock.AskToRestock(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, d,
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	out := make([]api.RestockLine, 0, len(got))
	for _, l := range got {
		out = append(out, restockLineToAPI(l))
	}
	writeJSON(w, http.StatusOK, out)
}

// ListRestockLines answers the lines a point asked for: the open ones, or the closed ones.
func (s *Server) ListRestockLines(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	params api.ListRestockLinesParams) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	closed := params.Closed != nil && *params.Closed
	got, err := stock.RestockLines(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, closed,
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.AskedRestockLine, 0, len(got))
	for _, l := range got {
		a := api.AskedRestockLine{Id: l.ID.Bytes, RestockId: l.RestockID.Bytes, ProductId: l.ProductID.Bytes,
			ProductName: l.ProductName, BaseUnit: api.AskedRestockLineBaseUnit(l.BaseUnit), Quantity: l.Quantity,
			DecidedQuantity: opt(l.DecidedQuantity), Status: api.AskedRestockLineStatus(l.Status), Reason: opt(l.Reason),
			Comment: opt(l.Comment), AskedByName: l.AskedByName, AskedAt: l.AskedAt, DecidedAt: l.DecidedAt,
			Came: l.Came}
		if q := l.Request; q != nil {
			req := api.RestockLineRequest{Id: q.ID.Bytes, PointName: q.PointName,
				Status: api.RestockLineRequestStatus(q.Status)}
			if q.OrderStatus != "" {
				st := api.RestockLineRequestOrderStatus(q.OrderStatus)
				req.OrderStatus = &st
			}
			if q.ShipmentStatus != "" {
				st := api.RestockLineRequestShipmentStatus(q.ShipmentStatus)
				req.ShipmentStatus = &st
			}
			a.Request = &req
		}
		out = append(out, a)
	}
	writeJSON(w, http.StatusOK, out)
}

// WithdrawRestockLine withdraws a waiting line of a point.
func (s *Server) WithdrawRestockLine(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	lineID openapi_types.UUID) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	l, err := stock.WithdrawRestockLine(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: lineID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, restockLineToAPI(l))
}

// GetRestockOffer answers what a restock request of a point is offered.
func (s *Server) GetRestockOffer(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.RestockOffer(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.OfferedRestock, 0, len(got))
	for _, o := range got {
		out = append(out, api.OfferedRestock{ProductId: o.Card.ID.Bytes, Name: o.Card.Name,
			CategoryName: o.Card.CategoryName, BaseUnit: api.OfferedRestockBaseUnit(o.Card.BaseUnit),
			Hidden: o.Card.Hidden, Available: o.Available, Coming: o.Coming,
			Limits: api.StockLimits{Minimum: o.Limits.Minimum, UpTo: o.Limits.UpTo}, Quantity: o.Quantity})
	}
	writeJSON(w, http.StatusOK, out)
}

// restockingContext is the request's context, marked while the restocking feature is on so that requests
// made from restock lines follow them (#1029).
func (s *Server) restockingContext(r *http.Request) context.Context {
	if s.restocking {
		return stock.WithRestocking(r.Context())
	}
	return r.Context()
}
