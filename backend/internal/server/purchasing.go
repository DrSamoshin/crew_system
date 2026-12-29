package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// What Purchasing reads (#1026), behind the restocking feature. See docs/web/stock.md#purchasing.

// onlyPoint is the point a filter names, or none.
func onlyPoint(id *openapi_types.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

func purchasingLineToAPI(l stock.PurchasingLine) api.PurchasingLine {
	out := api.PurchasingLine{Id: l.ID.Bytes, PointId: l.PointID.Bytes, PointName: l.PointName,
		ProductId: l.ProductID.Bytes, ProductName: l.ProductName, CategoryName: l.CategoryName,
		BaseUnit: api.PurchasingLineBaseUnit(l.BaseUnit), Quantity: l.Quantity, DecidedQuantity: opt(l.DecidedQuantity),
		Status: api.PurchasingLineStatus(l.Status), Reason: opt(l.Reason), AskedByName: l.AskedByName,
		AskedAt: l.AskedAt, DecidedAt: l.DecidedAt, RequestPointName: opt(l.RequestPointName),
		Available: opt(l.Available)}
	if l.RequestStatus != "" {
		st := api.PurchasingLineRequestStatus(l.RequestStatus)
		out.RequestStatus = &st
	}
	if l.OrderStatus != "" {
		st := api.PurchasingLineOrderStatus(l.OrderStatus)
		out.OrderStatus = &st
	}
	if l.ShipmentStatus != "" {
		st := api.PurchasingLineShipmentStatus(l.ShipmentStatus)
		out.ShipmentStatus = &st
	}
	if l.Limits != nil {
		out.Limits = &api.StockLimits{Minimum: l.Limits.Minimum, UpTo: l.Limits.UpTo}
	}
	return out
}

func purchasingLinesToAPI(lines []stock.PurchasingLine) []api.PurchasingLine {
	out := make([]api.PurchasingLine, 0, len(lines))
	for _, l := range lines {
		out = append(out, purchasingLineToAPI(l))
	}
	return out
}

// ListPurchasingToDecide answers the waiting lines grouped by product.
func (s *Server) ListPurchasingToDecide(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.ListPurchasingToDecideParams) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.PurchasingToDecide(r.Context(), s.orgs.Pool, subject, onlyPoint(params.PointId), s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.ToDecide, 0, len(got))
	for _, d := range got {
		shipping := make([]api.PointAvailable, 0, len(d.Shipping))
		for _, p := range d.Shipping {
			shipping = append(shipping, api.PointAvailable{PointId: p.PointID.Bytes, PointName: p.PointName,
				Available: p.Available})
		}
		out = append(out, api.ToDecide{ProductId: d.ProductID.Bytes, Name: d.Name, CategoryName: d.CategoryName,
			BaseUnit: api.ToDecideBaseUnit(d.BaseUnit), Sum: d.Sum, Lines: purchasingLinesToAPI(d.Lines),
			Shipping: shipping})
	}
	writeJSON(w, http.StatusOK, out)
}

// ListPurchasingComing answers the lines that have not come.
func (s *Server) ListPurchasingComing(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.ListPurchasingComingParams) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.PurchasingComing(r.Context(), s.orgs.Pool, subject, onlyPoint(params.PointId))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, purchasingLinesToAPI(got))
}

// ListPurchasingDone answers the received and declined lines.
func (s *Server) ListPurchasingDone(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.ListPurchasingDoneParams) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.PurchasingDone(r.Context(), s.orgs.Pool, subject, onlyPoint(params.PointId))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, purchasingLinesToAPI(got))
}

// OrderRestockLines marks waiting lines as ordered.
func (s *Server) OrderRestockLines(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.OrderRestockLines
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	drafts := make([]stock.OrderedDraft, 0, len(body.Lines))
	for _, l := range body.Lines {
		d := stock.OrderedDraft{LineID: pgtype.UUID{Bytes: l.LineId, Valid: true}}
		if l.Quantity != nil {
			d.Quantity = *l.Quantity
		}
		drafts = append(drafts, d)
	}
	got, err := stock.OrderRestockLines(r.Context(), s.orgs.Pool, subject, drafts, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeRestockLines(w, got)
}

// DeclineRestockLines declines waiting lines.
func (s *Server) DeclineRestockLines(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.DeclineRestockLines
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	ids := make([]pgtype.UUID, 0, len(body.LineIds))
	for _, id := range body.LineIds {
		ids = append(ids, pgtype.UUID{Bytes: id, Valid: true})
	}
	reason := ""
	if body.Reason != nil {
		reason = *body.Reason
	}
	got, err := stock.DeclineRestockLines(r.Context(), s.orgs.Pool, subject, ids, reason, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeRestockLines(w, got)
}

// TakeBackRestockLine makes an ordered line wait again.
func (s *Server) TakeBackRestockLine(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	lineID openapi_types.UUID) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	l, err := stock.TakeBackRestockLine(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: lineID, Valid: true},
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, restockLineToAPI(l))
}

func writeRestockLines(w http.ResponseWriter, lines []stock.RestockLine) {
	out := make([]api.RestockLine, 0, len(lines))
	for _, l := range lines {
		out = append(out, restockLineToAPI(l))
	}
	writeJSON(w, http.StatusOK, out)
}

// RequestRestockLines decides waiting lines as from a point.
func (s *Server) RequestRestockLines(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.RequestRestockLines
	// The day is given: a body without it is not read.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.NeededOn.Time.IsZero() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	drafts := make([]stock.OrderedDraft, 0, len(body.Lines))
	for _, l := range body.Lines {
		d := stock.OrderedDraft{LineID: pgtype.UUID{Bytes: l.LineId, Valid: true}}
		if l.Quantity != nil {
			d.Quantity = *l.Quantity
		}
		drafts = append(drafts, d)
	}
	got, err := stock.RequestRestockLines(r.Context(), s.orgs.Pool, subject,
		pgtype.UUID{Bytes: body.PointId, Valid: true}, body.NeededOn.Time, drafts, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	out := api.RestockRequested{Requests: got.Requests, Lines: make([]api.RestockLine, 0, len(got.Lines))}
	for _, l := range got.Lines {
		out.Lines = append(out.Lines, restockLineToAPI(l))
	}
	writeJSON(w, http.StatusOK, out)
}
