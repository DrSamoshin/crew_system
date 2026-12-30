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

// WithSales turns on the sales feature: in the roles endpoints the sales rights are offered and a role
// can be given them; guests' orders are written at a point (#1117). Selling is apart from stock: it needs
// neither the stock feature nor a stock right. See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue
// and docs/operations/selling/order.md#a-guests-order.
func (s *Server) WithSales() *Server {
	s.sales = true
	return s
}

// salesSubject returns the subject for the sales endpoints: 404 while the feature is off.
func (s *Server) salesSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.sales {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

// ListSaleProducts answers what is sold at a point today, for the tiles of a new order (#1117).
func (s *Server) ListSaleProducts(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.SaleProducts(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.SaleProductList{Products: make([]api.SaleProduct, 0, len(got))}
	for _, p := range got {
		out.Products = append(out.Products, api.SaleProduct{Id: p.ID.Bytes, Name: p.Name,
			BaseUnit: api.SaleProductBaseUnit(p.BaseUnit), CategoryId: p.CategoryID.Bytes,
			CategoryName: p.CategoryName, Price: p.Price})
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateSaleOrder writes a guest's order on site or to go when the guest pays (#1117).
func (s *Server) CreateSaleOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewSaleOrder
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || !body.Type.Valid() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines := make([]stock.SaleLineDraft, 0, len(body.Lines))
	for _, l := range body.Lines {
		if !l.Unit.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		lines = append(lines, stock.SaleLineDraft{ProductID: pgtype.UUID{Bytes: l.ProductId, Valid: true},
			Quantity: l.Quantity, Unit: string(l.Unit)})
	}
	got, err := stock.CreateSaleOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		stock.SaleOrderDraft{Type: string(body.Type), PaymentMethod: body.PaymentMethod, Lines: lines}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, saleOrderToAPI(got))
}

func saleOrderToAPI(o stock.SaleOrder) api.SaleOrder {
	out := api.SaleOrder{Id: o.ID.Bytes, Number: int(o.Number), Date: openapi_types.Date{Time: o.Day},
		Type: api.SaleOrderType(o.Type), Status: api.SaleOrderStatus(o.Status),
		PaymentMethod: api.SaleOrderPaymentMethod(o.PaymentMethod), PaidOn: openapi_types.Date{Time: o.PaidOn},
		Total: o.Total, CreatedByName: o.CreatedByName, CreatedAt: o.CreatedAt,
		Lines: make([]api.SaleLine, 0, len(o.Lines))}
	for _, l := range o.Lines {
		out.Lines = append(out.Lines, api.SaleLine{Id: l.ID.Bytes, ProductId: l.ProductID.Bytes, Name: l.Name,
			CategoryName: l.CategoryName, BaseUnit: api.SaleLineBaseUnit(l.BaseUnit), Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Total: l.Total})
	}
	return out
}
