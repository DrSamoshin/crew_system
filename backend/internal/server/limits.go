package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// The limits of a product at a point (#1016), behind the stock_limits feature (WithStockLimits). See
// docs/operations/supply/restocking.md#limits.

// limitsSubject returns the subject for the limits endpoints: 404 while the feature is off.
func (s *Server) limitsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.stockLimits {
		notFound(w, r)
		return nil
	}
	return s.stockSubject(w, r, orgID)
}

// SetStockLimits sets or changes the limits of a product at a point.
func (s *Server) SetStockLimits(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	productID api.ProductId) {
	subject := s.limitsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.SetStockLimitsJSONBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	l, err := stock.SetLimits(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: productID, Valid: true}, body.Minimum, body.UpTo, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.StockLimits{Minimum: l.Minimum, UpTo: l.UpTo})
}

// RemoveStockLimits removes the limits of a product at a point.
func (s *Server) RemoveStockLimits(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	productID api.ProductId) {
	subject := s.limitsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := stock.RemoveLimits(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: productID, Valid: true}, s.orgs.Now()); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// WithRestocking turns on the restocking feature: the limits of a point, as the Limits screen reads them
// (#1031). See docs/operations/supply/restocking.md and docs/web/stock.md#limits.
func (s *Server) WithRestocking() *Server {
	s.restocking = true
	return s
}

// ListPointLimits answers the ingredients of a point with what is available and their limits.
func (s *Server) ListPointLimits(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := stock.PointLimits(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.PointLimit, 0, len(list))
	for _, l := range list {
		p := api.PointLimit{ProductId: l.ProductID.Bytes, Name: l.Name, CategoryName: l.CategoryName,
			BaseUnit: api.PointLimitBaseUnit(l.BaseUnit), Available: l.Available}
		if l.Limits != nil {
			p.Limits = &api.StockLimits{Minimum: l.Limits.Minimum, UpTo: l.Limits.UpTo}
		}
		out = append(out, p)
	}
	writeJSON(w, http.StatusOK, out)
}

// WithLimitsTabAndCard turns on the limits_tab_and_card feature: the limits of a product at every point, as
// its catalogue card reads them (#1232). It needs the catalogue and restocking (WithCatalogue,
// WithRestocking). See docs/web/catalogue.md#a-card.
func (s *Server) WithLimitsTabAndCard() *Server {
	s.limitsTabAndCard = true
	return s
}

// ListProductLimits answers the points with what is available of a product there, its limits and what is
// coming.
func (s *Server) ListProductLimits(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	productID api.ProductId) {
	if !s.limitsTabAndCard || !s.catalogue {
		notFound(w, r)
		return
	}
	subject := s.restockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := stock.ProductLimits(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: productID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.ProductLimit, 0, len(list))
	for _, l := range list {
		p := api.ProductLimit{PointId: l.PointID.Bytes, PointName: l.PointName, Available: l.Available,
			Coming: comingToAPI(l.Coming)}
		if l.Limits != nil {
			p.Limits = &api.StockLimits{Minimum: l.Limits.Minimum, UpTo: l.Limits.UpTo}
		}
		out = append(out, p)
	}
	writeJSON(w, http.StatusOK, out)
}
