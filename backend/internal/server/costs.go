package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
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

func costToAPI(c costs.Cost) api.Cost {
	out := api.Cost{Id: c.ID.Bytes, Name: c.Name, CategoryId: c.CategoryID.Bytes, CategoryName: c.CategoryName,
		Kind: api.CostKind(c.Kind), Amount: c.Amount.StringFixed(2),
		StartsOn: openapi_types.Date{Time: c.StartsOn}}
	if c.PointID.Valid {
		id := openapi_types.UUID(c.PointID.Bytes)
		out.PointId = &id
	}
	if c.PeriodMonths != 0 {
		period := c.PeriodMonths
		out.PeriodMonths = &period
	}
	if c.EndsOn != nil {
		out.EndsOn = &openapi_types.Date{Time: *c.EndsOn}
	}
	return out
}

// ListMonthCosts lists the costs that reach a month within the reader's reach, with their total.
func (s *Server) ListMonthCosts(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.ListMonthCostsParams) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	year, month, err := payroll.ParseMonth(params.Month)
	if err != nil {
		failed(w, r, err)
		return
	}
	var f costs.Filter
	if params.Point != nil {
		if *params.Point == "shared" {
			f.Shared = true
		} else if err := f.PointID.Scan(*params.Point); err != nil {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
	}
	if params.Category != nil {
		f.CategoryID = pgtype.UUID{Bytes: *params.Category, Valid: true}
	}
	m, err := costs.MonthCosts(r.Context(), s.orgs.Pool, subject, year, month, f)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.MonthCosts{Month: params.Month, Costs: make([]api.MonthCost, 0, len(m.Costs)),
		Total: m.Total.StringFixed(2)}
	for _, c := range m.Costs {
		out.Costs = append(out.Costs, api.MonthCost{Cost: costToAPI(c.Cost), InMonth: c.InMonth.StringFixed(2)})
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateCost adds a one-off or recurring cost.
func (s *Server) CreateCost(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewCost
	// No validator enforces the contract's required fields: a missing date or category is refused here.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.StartsOn.IsZero() || body.CategoryId == (openapi_types.UUID{}) {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := costs.Draft{CategoryID: pgtype.UUID{Bytes: body.CategoryId, Valid: true}, Name: body.Name,
		Kind: string(body.Kind), Amount: body.Amount, StartsOn: body.StartsOn.Time}
	if body.PointId != nil {
		d.PointID = pgtype.UUID{Bytes: *body.PointId, Valid: true}
	}
	if body.PeriodMonths != nil {
		d.PeriodMonths = int(*body.PeriodMonths)
	}
	if body.EndsOn != nil {
		end := body.EndsOn.Time
		d.EndsOn = &end
	}
	created, err := costs.CreateCost(r.Context(), s.orgs.Pool, subject, d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, costToAPI(created))
}
