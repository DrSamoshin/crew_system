package server

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// What is ordered from a point, from its open orders (#811, #928, #1365), while the stock and shipments features are on.

// GetToMake answers what is ordered for a day from a point with the order type Shipment or To stock.
func (s *Server) GetToMake(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	params api.GetToMakeParams) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var day *time.Time
	if params.Date != nil {
		d := params.Date.Time
		day = &d
	}
	got, err := stock.ReadToMake(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, day,
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	out := api.ToMake{Date: openapi_types.Date{Time: got.Day}, Products: make([]api.ToMakeProduct, 0, len(got.Products))}
	for _, p := range got.Products {
		product := api.ToMakeProduct{ProductId: p.ProductID.Bytes, Name: p.Name,
			BaseUnit: api.ToMakeProductBaseUnit(p.BaseUnit), Quantity: p.Quantity,
			Orders: make([]api.ToMakeOrder, 0, len(p.Orders))}
		for _, o := range p.Orders {
			order := api.ToMakeOrder{OrderId: o.OrderID.Bytes, Number: int(o.Number), Type: api.ToMakeOrderType(o.Type),
				Customer: api.ToMakeOrderCustomer(o.Customer), GuestName: opt(o.GuestName), Quantity: o.Quantity}
			if o.Customer == stock.CustomerPoint {
				order.CustomerPoint = &api.NamedCard{Id: o.CustomerPointID.Bytes, Name: o.CustomerPointName}
			}
			product.Orders = append(product.Orders, order)
		}
		out.Products = append(out.Products, product)
	}
	writeJSON(w, http.StatusOK, out)
}
