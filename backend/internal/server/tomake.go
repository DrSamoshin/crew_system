package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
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

// withOffers answers a just completed order with the shipments offered after it, while the shipments
// feature is on. The order is already completed and written: when the offer cannot be read, the order is
// answered without it, never as a failure.
func (s *Server) withOffers(r *http.Request, subject *access.Subject, o stock.Order) api.Order {
	out := orderToAPI(o)
	if !s.shipments || o.Status != stock.OrderCompleted {
		return out
	}
	offered, err := stock.OfferShipments(r.Context(), s.orgs.Pool, subject, o)
	if err != nil {
		slog.ErrorContext(r.Context(), "offer the shipments", "error", err)
		return out
	}
	list := make([]api.OfferedShipment, 0, len(offered))
	for _, sh := range offered {
		offer := api.OfferedShipment{RequestId: sh.RequestID.Bytes, NeededOn: openapi_types.Date{Time: sh.NeededOn},
			Customer: api.OfferedShipmentCustomer(sh.Customer), Comment: opt(sh.Comment),
			Lines: make([]api.OfferedLine, 0, len(sh.Lines))}
		if sh.Customer == "point" {
			offer.CustomerPoint = &api.NamedCard{Id: sh.CustomerPointID.Bytes, Name: sh.CustomerPointName}
		} else {
			offer.Guest = &api.OfferedGuest{Name: sh.GuestName, Phone: sh.GuestPhone, Address: sh.GuestAddress,
				DeliveryPrice: sh.DeliveryPrice, PaymentMethod: api.OfferedGuestPaymentMethod(sh.PaymentMethod)}
		}
		for _, l := range sh.Lines {
			offer.Lines = append(offer.Lines, api.OfferedLine{ProductId: l.ProductID.Bytes, Name: l.Name,
				BaseUnit: api.OfferedLineBaseUnit(l.BaseUnit), Asked: l.Asked, Quantity: l.Quantity,
				UnitPrice: opt(l.UnitPrice)})
		}
		list = append(list, offer)
	}
	out.Offered = &list
	return out
}
