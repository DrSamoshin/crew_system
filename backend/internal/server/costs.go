package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// costsSubject returns the subject for the costs endpoints: 404 while the feature is off.
func (s *Server) costsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.costs {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

func costCategory(c costs.Category) api.CostCategory {
	return api.CostCategory{Id: c.ID.Bytes, Name: c.Name, Hidden: c.Hidden, Costs: int(c.Costs)}
}

// ListCostCategories lists the organisation's cost categories, hidden ones last.
func (s *Server) ListCostCategories(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := costs.Categories(r.Context(), s.orgs.Pool, subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.CostCategory, 0, len(list))
	for _, c := range list {
		out = append(out, costCategory(c))
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateCostCategory creates a cost category.
func (s *Server) CreateCostCategory(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewCostCategory
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	created, err := costs.CreateCategory(r.Context(), s.orgs.Pool, subject, body.Name, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, costCategory(created))
}

// UpdateCostCategory renames a cost category, hides it or shows it again.
func (s *Server) UpdateCostCategory(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	categoryID api.CostCategoryId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	// api.CostCategoryChange with hidden as a pointer: a change that leaves it out is refused rather
	// than read as shown.
	var body struct {
		Name   string `json:"name"`
		Hidden *bool  `json:"hidden"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.Hidden == nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	updated, err := costs.UpdateCategory(r.Context(), s.orgs.Pool, subject,
		pgtype.UUID{Bytes: categoryID, Valid: true}, body.Name, *body.Hidden, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, costCategory(updated))
}

// DeleteCostCategory deletes a cost category no cost has.
func (s *Server) DeleteCostCategory(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	categoryID api.CostCategoryId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := costs.DeleteCategory(r.Context(), s.orgs.Pool, subject,
		pgtype.UUID{Bytes: categoryID, Valid: true}); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
