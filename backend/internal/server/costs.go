package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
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
		Kind: api.CostKind(c.Kind), Amount: c.Amount.StringFixed(2), VatRate: economics.RateText(c.VATRate),
		StartsOn: openapi_types.Date{Time: c.StartsOn}}
	if c.PointID.Valid {
		id := openapi_types.UUID(c.PointID.Bytes)
		out.PointId = &id
		name := c.PointName
		out.PointName = &name
	}
	if c.EquipmentID.Valid {
		id := openapi_types.UUID(c.EquipmentID.Bytes)
		name := c.EquipmentName
		out.EquipmentId, out.EquipmentName = &id, &name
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
	out, err := s.readMonthCosts(r.Context(), subject, year, month, f)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readMonthCosts is what listMonthCosts answers; Claude's list_costs answers the same.
func (s *Server) readMonthCosts(ctx context.Context, subject *access.Subject, year int, month time.Month,
	f costs.Filter) (api.MonthCosts, error) {
	m, err := costs.MonthCosts(ctx, s.orgs.Pool, subject, year, month, f)
	if err != nil {
		return api.MonthCosts{}, err
	}
	out := api.MonthCosts{Month: monthText(year, month), Costs: make([]api.MonthCost, 0, len(m.Costs)),
		Total: m.Total.StringFixed(2)}
	for _, c := range m.Costs {
		out.Costs = append(out.Costs, api.MonthCost{Cost: costToAPI(c.Cost), InMonth: c.InMonth.StringFixed(2)})
	}
	return out, nil
}

// CreateCost adds a one-off or recurring cost.
func (s *Server) CreateCost(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := s.readCost(w, r)
	if !ok {
		return
	}
	created, err := costs.CreateCost(r.Context(), s.orgs.Pool, subject, d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, costToAPI(created))
}

// readCost reads a cost's fields from the request body. No validator enforces the contract's required
// fields: a missing date or category, or both a point and an item, is refused here. A cost that names
// an item is not found while equipment is not released.
func (s *Server) readCost(w http.ResponseWriter, r *http.Request) (costs.Draft, bool) {
	var body api.NewCost
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.StartsOn.IsZero() || body.CategoryId == (openapi_types.UUID{}) ||
		(body.PointId != nil && body.EquipmentId != nil) {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return costs.Draft{}, false
	}
	if body.EquipmentId != nil && !s.equipment {
		notFound(w, r)
		return costs.Draft{}, false
	}
	d := costs.Draft{CategoryID: pgtype.UUID{Bytes: body.CategoryId, Valid: true}, Name: body.Name,
		Kind: string(body.Kind), Amount: body.Amount, VAT: s.vatEntry(body.VatRate),
		StartsOn: body.StartsOn.Time}
	if body.PointId != nil {
		d.PointID = pgtype.UUID{Bytes: *body.PointId, Valid: true}
	}
	if body.EquipmentId != nil {
		d.EquipmentID = pgtype.UUID{Bytes: *body.EquipmentId, Valid: true}
	}
	if body.PeriodMonths != nil {
		d.PeriodMonths = int(*body.PeriodMonths)
	}
	if body.EndsOn != nil {
		end := body.EndsOn.Time
		d.EndsOn = &end
	}
	return d, true
}

func costID(id api.CostId) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

func monthRuns(runs []costs.Range) api.CostMonths {
	out := api.CostMonths{Months: make([]api.MonthRun, 0, len(runs))}
	for _, r := range runs {
		run := api.MonthRun{From: r.From.Format("2006-01")}
		if r.To != nil {
			to := r.To.Format("2006-01")
			run.To = &to
		}
		out.Months = append(out.Months, run)
	}
	return out
}

// CorrectCost corrects a mistake in a cost.
func (s *Server) CorrectCost(w http.ResponseWriter, r *http.Request, orgID api.OrgId, id api.CostId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := s.readCost(w, r)
	if !ok {
		return
	}
	corrected, err := costs.CorrectCost(r.Context(), s.orgs.Pool, subject, costID(id), d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, costToAPI(corrected))
}

// DeleteCost deletes a cost entered by mistake.
func (s *Server) DeleteCost(w http.ResponseWriter, r *http.Request, orgID api.OrgId, id api.CostId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := costs.DeleteCost(r.Context(), s.orgs.Pool, subject, costID(id)); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PreviewCostDeletion says which months deleting a cost recalculates.
func (s *Server) PreviewCostDeletion(w http.ResponseWriter, r *http.Request, orgID api.OrgId, id api.CostId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	runs, err := costs.DeleteMonths(r.Context(), s.orgs.Pool, subject, costID(id))
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, monthRuns(runs))
}

// PreviewCostCorrection says which months correcting a cost recalculates.
func (s *Server) PreviewCostCorrection(w http.ResponseWriter, r *http.Request, orgID api.OrgId, id api.CostId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := s.readCost(w, r)
	if !ok {
		return
	}
	runs, err := costs.CorrectMonths(r.Context(), s.orgs.Pool, subject, costID(id), d)
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, monthRuns(runs))
}

// ChangeCost changes a recurring cost's amount from a date.
func (s *Server) ChangeCost(w http.ResponseWriter, r *http.Request, orgID api.OrgId, id api.CostId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.CostChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.From.IsZero() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	changed, err := costs.ChangeCost(r.Context(), s.orgs.Pool, subject, costID(id), body.From.Time, body.Amount,
		s.vatEntry(body.VatRate), s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, costToAPI(changed))
}

// EndCost ends a recurring cost on a date.
func (s *Server) EndCost(w http.ResponseWriter, r *http.Request, orgID api.OrgId, id api.CostId) {
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.CostEnd
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.On.IsZero() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	ended, err := costs.EndCost(r.Context(), s.orgs.Pool, subject, costID(id), body.On.Time, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, costToAPI(ended))
}

// WithCostPointsOffered turns on the cost_points_offered feature: the points the reader may enter
// costs for, which answer 404 without it. It is given only while the flag is on, and needs the costs
// endpoints (WithCosts). See docs/operations/economics/costs.md#rights.
func (s *Server) WithCostPointsOffered() *Server {
	s.costPointsOffered = true
	return s
}

// ListCostPoints lists the points the reader may enter costs for, with their closing dates.
func (s *Server) ListCostPoints(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	if !s.costPointsOffered {
		notFound(w, r)
		return
	}
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := costs.Points(r.Context(), s.orgs.Pool, subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.CostPoint, 0, len(list))
	for _, p := range list {
		point := api.CostPoint{Id: p.ID.Bytes, Name: p.Name}
		if p.ClosesOn != nil {
			point.ClosesOn = &openapi_types.Date{Time: *p.ClosesOn}
		}
		out = append(out, point)
	}
	writeJSON(w, http.StatusOK, out)
}
