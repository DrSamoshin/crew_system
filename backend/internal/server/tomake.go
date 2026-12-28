package server

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// What a point has to make and the shipments offered after an order (#811), while the stock and shipments
// features are on.

// GetToMake answers what a point that works to stock has to make for a day.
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
			BaseUnit: api.ToMakeProductBaseUnit(p.BaseUnit), Asked: p.Asked, Available: p.Available, ToMake: p.ToMake,
			Missing: p.Missing, Requests: make([]api.ToMakeRequest, 0, len(p.Requests))}
		for _, q := range p.Requests {
			request := api.ToMakeRequest{RequestId: q.RequestID.Bytes, Customer: api.ToMakeRequestCustomer(q.Customer),
				Quantity: q.Quantity}
			if q.Customer == "point" {
				request.CustomerPoint = &api.NamedCard{Id: q.CustomerPointID.Bytes, Name: q.CustomerPointName}
			} else {
				request.GuestName = opt(q.GuestName)
			}
			product.Requests = append(product.Requests, request)
		}
		out.Products = append(out.Products, product)
	}
	writeJSON(w, http.StatusOK, out)
}
