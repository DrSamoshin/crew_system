package server

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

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
