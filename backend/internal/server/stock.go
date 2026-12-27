package server

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// WithStock turns on the stock feature: in the roles endpoints the stock and inventory rights are
// offered and a role can be given them, and the points a user may open in Stock and the stock
// directory are served. See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue and
// docs/web/stock.md.
func (s *Server) WithStock() *Server {
	s.stock = true
	return s
}

// stockSubject returns the subject for the stock endpoints: 404 while the feature is off.
func (s *Server) stockSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.stock {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

// ListStockPoints answers the points the user may open in Stock.
func (s *Server) ListStockPoints(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := stock.Points(r.Context(), s.orgs.Pool, subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.StockPoint, 0, len(list))
	for _, p := range list {
		sp := api.StockPoint{Id: p.ID.Bytes, Name: p.Name, Stock: p.Stock, Inventory: p.Inventory}
		if s.ordersToStock {
			toStock := p.ToStock
			sp.ToStock = &toStock
		}
		if p.ClosesOn != nil {
			sp.ClosesOn = &openapi_types.Date{Time: *p.ClosesOn}
		}
		out = append(out, sp)
	}
	writeJSON(w, http.StatusOK, out)
}

// GetStockDirectory answers the names a stock worker reads.
func (s *Server) GetStockDirectory(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, err := stock.ReadDirectory(r.Context(), s.orgs.Pool, subject, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.StockDirectory{Cards: make([]api.StockCard, 0, len(d.Cards)),
		Points: make([]api.StockDirectoryPoint, 0, len(d.Points))}
	for _, c := range d.Cards {
		out.Cards = append(out.Cards, api.StockCard{Id: c.ID.Bytes, Name: c.Name, CategoryName: c.CategoryName,
			BaseUnit: api.StockCardBaseUnit(c.BaseUnit)})
	}
	for _, p := range d.Points {
		out.Points = append(out.Points, api.StockDirectoryPoint{Id: p.ID.Bytes, Name: p.Name})
	}
	writeJSON(w, http.StatusOK, out)
}
