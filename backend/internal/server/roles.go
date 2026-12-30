package server

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/roles"
)

// WithRoles turns the roles endpoints on; without them they answer 404. It is given only while
// the roles flag is on, and needs the organisation endpoints (WithOrgs), which authenticate the
// request.
func (s *Server) WithRoles() *Server {
	s.roles = true
	return s
}

// WithPayOneWay turns on the pay_one_way feature in the roles and employees endpoints: a salary
// and an hourly rate together, as a role's default pay or an employee's role pay, are refused with
// 422. It is given only while the pay_one_way flag is on.
// See docs/operations/access/memberships.md#roles.
func (s *Server) WithPayOneWay() *Server {
	s.payOneWay = true
	return s
}

// WithCosts turns on the costs feature: the costs endpoints, which answer 404 without it; closing a
// point refused while its recurring costs run on; and in the roles endpoints the rights catalogue
// offers its rights and a role can be given them. It is given only while the costs flag is on, and
// needs the organisation endpoints (WithOrgs), which authenticate the request. See
// docs/operations/economics/costs.md#rights.
func (s *Server) WithCosts() *Server {
	s.costs = true
	return s
}

// WithCatalogue turns on the catalogue feature: the product categories and products endpoints, and
// in the roles endpoints the catalog and prices rights are offered and a role can be given them.
// See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue and docs/web/catalogue.md.
func (s *Server) WithCatalogue() *Server {
	s.catalogue = true
	return s
}

// rolesSubject returns the subject for the roles endpoints: 404 while the feature is off.
func (s *Server) rolesSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.roles {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

func money(a string) *api.Money {
	if a == "" {
		return nil
	}
	return &a
}

func role(r roles.Role) api.Role {
	out := api.Role{Id: r.ID.Bytes, Name: r.Name, Level: api.RoleLevel(r.Level), Owner: r.Owner, Archived: r.Archived,
		Rights: make([]string, 0, len(r.Rights)), DefaultSalary: money(r.DefaultSalary),
		DefaultHourlyRate: money(r.DefaultHourlyRate), DefaultShiftRate: money(r.DefaultShiftRate),
		Employees: int(r.Employees)}
	for _, right := range r.Rights {
		out.Rights = append(out.Rights, string(right))
	}
	return out
}

func draft(c api.RoleChange) roles.Draft {
	d := roles.Draft{Name: c.Name, Rights: c.Rights}
	if c.DefaultSalary != nil {
		d.DefaultSalary = *c.DefaultSalary
	}
	if c.DefaultHourlyRate != nil {
		d.DefaultHourlyRate = *c.DefaultHourlyRate
	}
	if c.DefaultShiftRate != nil {
		d.DefaultShiftRate = *c.DefaultShiftRate
	}
	if d.Rights == nil {
		d.Rights = []string{}
	}
	return d
}

// roleFailed answers an error of creating or changing a role.
func roleFailed(w http.ResponseWriter, r *http.Request, err error) {
	failed(w, r, err)
}

// ListRoles lists the organisation's roles, Owner first.
func (s *Server) ListRoles(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.rolesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	out, err := s.readRoles(r.Context(), subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readRoles is what listRoles answers; Claude's list_roles answers the same.
func (s *Server) readRoles(ctx context.Context, subject *access.Subject) ([]api.Role, error) {
	list, err := roles.List(ctx, s.orgs.Pool, subject, s.orgs.Now())
	if err != nil {
		return nil, err
	}
	out := make([]api.Role, 0, len(list))
	for _, x := range list {
		out = append(out, role(x))
	}
	return out, nil
}

// CreateRole creates a role of the organisation.
func (s *Server) CreateRole(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.rolesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewRole
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := draft(api.RoleChange{Name: body.Name, Rights: body.Rights, DefaultSalary: body.DefaultSalary,
		DefaultHourlyRate: body.DefaultHourlyRate, DefaultShiftRate: body.DefaultShiftRate})
	d.OneWay = s.payOneWay
	d.Costs = s.costs
	d.Claude = s.claude
	d.Catalogue = s.catalogue
	d.Stock = s.stock
	d.StockLimits = s.stockLimits
	d.Sales = s.sales
	created, err := roles.Create(r.Context(), s.orgs.Pool, subject, string(body.Level), d, s.orgs.Now())
	if err != nil {
		roleFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, role(created))
}

// UpdateRole changes a role's name, rights and default pay.
func (s *Server) UpdateRole(w http.ResponseWriter, r *http.Request, orgID api.OrgId, roleID api.RoleId) {
	subject := s.rolesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.RoleChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := draft(body)
	d.OneWay = s.payOneWay
	d.Costs = s.costs
	d.Claude = s.claude
	d.Catalogue = s.catalogue
	d.Stock = s.stock
	d.StockLimits = s.stockLimits
	d.Sales = s.sales
	updated, err := roles.Update(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: roleID, Valid: true},
		d, s.orgs.Now())
	if err != nil {
		roleFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, role(updated))
}

// DeleteRole removes a role: deleted when nobody ever held it, archived when it has a history.
func (s *Server) DeleteRole(w http.ResponseWriter, r *http.Request, orgID api.OrgId, roleID api.RoleId) {
	subject := s.rolesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	out, err := roles.Remove(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: roleID, Valid: true},
		s.orgs.Now())
	if err != nil {
		roleFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.RoleRemoval{Outcome: api.RoleRemovalOutcome(out)})
}

// levelNames are the API's names of the levels an organisation's role is made at.
var levelNames = map[access.Level]api.RightsFeatureLevel{
	access.Org:   api.RightsFeatureLevelOrg,
	access.Point: api.RightsFeatureLevelPoint,
}

// ListRightsCatalogue serves the rights a role editor offers, grouped by feature, from the code.
func (s *Server) ListRightsCatalogue(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.rolesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if _, err := subject.Can(access.OrgRolesView, access.OrgResource{ID: subject.OrgID}); err != nil {
		fail(w, r, err)
		return
	}
	out := []api.RightsFeature{}
	for _, f := range access.Features() {
		level, ok := levelNames[f.Level]
		if !ok {
			continue // platform rights are not given by an organisation's roles
		}
		if f.Name == access.FeatureCosts && !s.costs {
			continue // not offered while the costs flag is off
		}
		if f.Name == access.FeatureClaude && !s.claude {
			continue // not offered while the claude flag is off
		}
		if (f.Name == access.FeatureCatalog || f.Name == access.FeaturePrices) && !s.catalogue {
			continue // not offered while the catalogue flag is off
		}
		if (f.Name == access.FeatureStock || f.Name == access.FeatureInventory) && !s.stock {
			continue // not offered while the stock flag is off
		}
		if f.Name == access.FeaturePurchasing && !s.stockLimits {
			continue // not offered while the stock_limits flag is off
		}
		if f.Name == access.FeatureSales && !s.sales {
			continue // not offered while the sales flag is off
		}
		rights := make([]string, 0, len(f.Rights))
		for _, right := range f.Rights {
			rights = append(rights, string(right))
		}
		out = append(out, api.RightsFeature{Feature: f.Name, Level: level, Rights: rights})
	}
	writeJSON(w, http.StatusOK, out)
}
