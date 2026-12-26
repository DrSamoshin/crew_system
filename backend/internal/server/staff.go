package server

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/staff"
)

// WithStaff turns the employees endpoints on; without it they answer 404. It is given only while
// the staff flag is on, and needs the organisation endpoints (WithOrgs), which authenticate the
// request.
func (s *Server) WithStaff() *Server {
	s.staff = true
	return s
}

// staffSubject returns the subject for the employees endpoints: 404 while the feature is off.
func (s *Server) staffSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.staff {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

func employeeToAPI(e staff.Employee) api.Employee {
	out := api.Employee{Id: e.ID.Bytes, Name: e.Name, Account: api.EmployeeAccount(e.Account), Former: e.Former,
		Roles: make([]api.EmployeeRole, 0, len(e.Roles))}
	for _, r := range e.Roles {
		role := api.EmployeeRole{Id: r.ID.Bytes, RoleId: r.RoleID.Bytes, Name: r.Name,
			Level: api.EmployeeRoleLevel(r.Level), StartsOn: openapi_types.Date{Time: r.StartsOn},
			Points: make([]openapi_types.UUID, 0, len(r.Points))}
		if r.EndsOn != nil {
			role.EndsOn = &openapi_types.Date{Time: *r.EndsOn}
		}
		for _, p := range r.Points {
			role.Points = append(role.Points, p.Bytes)
		}
		out.Roles = append(out.Roles, role)
	}
	return out
}

// ListEmployees lists the employees the user may see, with their roles and account.
func (s *Server) ListEmployees(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.ListEmployeesParams) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var f staff.Filter
	if params.PointId != nil {
		f.PointID = pgtype.UUID{Bytes: *params.PointId, Valid: true}
	}
	if params.RoleId != nil {
		f.RoleID = pgtype.UUID{Bytes: *params.RoleId, Valid: true}
	}
	if params.Former != nil {
		f.Former = *params.Former
	}
	out, err := s.readEmployees(r.Context(), subject, f)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readEmployees is what listEmployees answers; Claude's list_employees answers the same.
func (s *Server) readEmployees(ctx context.Context, subject *access.Subject, f staff.Filter) ([]api.Employee, error) {
	list, err := staff.List(ctx, s.orgs.Pool, subject, f, s.orgs.Now())
	if err != nil {
		return nil, err
	}
	out := make([]api.Employee, 0, len(list))
	for _, e := range list {
		out = append(out, employeeToAPI(e))
	}
	return out, nil
}

func readEmployeeName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body api.EmployeeName
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return "", false
	}
	return body.Name, true
}

func employeeFailed(w http.ResponseWriter, r *http.Request, err error) {
	failed(w, r, err)
}

// CreateEmployee creates an employee with only a name.
func (s *Server) CreateEmployee(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	name, ok := readEmployeeName(w, r)
	if !ok {
		return
	}
	created, err := staff.Create(r.Context(), s.orgs.Pool, subject, name, s.orgs.Now())
	if err != nil {
		employeeFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, employeeToAPI(created))
}

// RenameEmployee changes an employee's name.
func (s *Server) RenameEmployee(w http.ResponseWriter, r *http.Request, orgID api.OrgId, employeeID api.EmployeeId) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	name, ok := readEmployeeName(w, r)
	if !ok {
		return
	}
	renamed, err := staff.Rename(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		name, s.orgs.Now())
	if err != nil {
		employeeFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, employeeToAPI(renamed))
}

// GiveEmployeeRole gives an employee a role from a day.
func (s *Server) GiveEmployeeRole(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewEmployeeRole
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	a := staff.Assignment{RoleID: pgtype.UUID{Bytes: body.RoleId, Valid: true}, StartsOn: body.StartsOn.Time,
		OneWay: s.payOneWay}
	if body.Points != nil {
		for _, p := range *body.Points {
			a.Points = append(a.Points, pgtype.UUID{Bytes: p, Valid: true})
		}
	}
	a.Pay = payFromAPI(body.Pay)
	given, err := staff.GiveRole(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		a, s.orgs.Now())
	if err != nil {
		assignmentFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, roleToAPI(given))
}

func roleToAPI(r staff.Role) api.EmployeeRole {
	return employeeToAPI(staff.Employee{Roles: []staff.Role{r}}).Roles[0]
}

// assignmentFailed answers an error of giving, changing or ending a role.
func assignmentFailed(w http.ResponseWriter, r *http.Request, err error) {
	failed(w, r, err)
}

func readBody(w http.ResponseWriter, r *http.Request, body any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return false
	}
	return true
}

// ChangeEmployeeRole changes a role from a day.
func (s *Server) ChangeEmployeeRole(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId, employeeRoleID api.EmployeeRoleId) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.EmployeeRoleChange
	if !readBody(w, r, &body) {
		return
	}
	c := staff.Change{From: body.From.Time, OneWay: s.payOneWay}
	if body.Points != nil {
		c.PointsGiven = true
		for _, p := range *body.Points {
			c.Points = append(c.Points, pgtype.UUID{Bytes: p, Valid: true})
		}
	}
	c.Pay = payFromAPI(body.Pay)
	changed, err := staff.ChangeRole(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		pgtype.UUID{Bytes: employeeRoleID, Valid: true}, c, s.orgs.Now())
	if err != nil {
		assignmentFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, roleToAPI(changed))
}

// EndEmployeeRole ends a role on a day.
func (s *Server) EndEmployeeRole(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId, employeeRoleID api.EmployeeRoleId) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.RoleEnd
	if !readBody(w, r, &body) {
		return
	}
	ended, err := staff.EndRole(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		pgtype.UUID{Bytes: employeeRoleID, Valid: true}, body.EndsOn.Time, s.orgs.Now())
	if err != nil {
		assignmentFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, roleToAPI(ended))
}

// DismissEmployee ends every valid role of an employee on a day.
func (s *Server) DismissEmployee(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.RoleEnd
	if !readBody(w, r, &body) {
		return
	}
	if err := staff.Dismiss(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		body.EndsOn.Time, s.orgs.Now()); err != nil {
		assignmentFailed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// WithDeleteEmployee turns on the delete_employee feature: deleting an employee who has never held
// a role. Without it the operation answers 404. It needs the employees endpoints (WithStaff).
// See docs/operations/access/employees.md#rules.
func (s *Server) WithDeleteEmployee() *Server {
	s.deleteEmployee = true
	return s
}

// DeleteEmployee deletes an employee who has never held a role, with their invitations.
func (s *Server) DeleteEmployee(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId) {
	if !s.deleteEmployee {
		notFound(w, r)
		return
	}
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := staff.Delete(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		s.orgs.Now()); err != nil {
		employeeFailed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func payToAPI(p *staff.Pay) *api.EmployeeRolePay {
	if p == nil {
		return nil
	}
	out := &api.EmployeeRolePay{}
	if p.Salary != "" {
		out.Salary = &p.Salary
	}
	if p.HourlyRate != "" {
		out.HourlyRate = &p.HourlyRate
	}
	if p.ShiftRate != "" {
		out.ShiftRate = &p.ShiftRate
	}
	return out
}

// payFromAPI reads pay given in a request; nil when none is given.
func payFromAPI(p *api.EmployeeRolePay) *staff.Pay {
	if p == nil {
		return nil
	}
	out := &staff.Pay{}
	if p.Salary != nil {
		out.Salary = *p.Salary
	}
	if p.HourlyRate != nil {
		out.HourlyRate = *p.HourlyRate
	}
	if p.ShiftRate != nil {
		out.ShiftRate = *p.ShiftRate
	}
	return out
}

func uuids(ids []pgtype.UUID) []openapi_types.UUID {
	out := make([]openapi_types.UUID, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.Bytes)
	}
	return out
}

// GetEmployee reads an employee's card.
func (s *Server) GetEmployee(w http.ResponseWriter, r *http.Request, orgID api.OrgId, employeeID api.EmployeeId) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	out, err := s.readEmployeeCard(r.Context(), subject, pgtype.UUID{Bytes: employeeID, Valid: true})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readEmployeeCard is what getEmployee answers; Claude's get_employee answers the same, less the
// invitation's link.
func (s *Server) readEmployeeCard(ctx context.Context, subject *access.Subject,
	employeeID pgtype.UUID) (api.EmployeeCard, error) {
	card, err := staff.GetCard(ctx, s.orgs.Pool, subject, employeeID, s.orgs.Now())
	if err != nil {
		return api.EmployeeCard{}, err
	}
	out := api.EmployeeCard{Id: card.ID.Bytes, Name: card.Name, Account: api.EmployeeCardAccount(card.Account),
		Former: card.Former, Roles: make([]api.EmployeeRoleRow, 0, len(card.Roles)),
		GivableRoles: make([]api.GivableRole, 0, len(card.Givable))}
	if card.User != nil {
		out.User = &api.EmployeeUser{Name: card.User.Name}
		if card.User.Email != "" {
			out.User.Email = &card.User.Email
		}
	}
	if card.Invitation != nil {
		out.Invitation = &api.EmployeeInvitationState{Id: card.Invitation.ID.Bytes, Code: card.Invitation.Code,
			Link: s.orgs.PublicURL + "/invite/" + card.Invitation.Code, ExpiresAt: card.Invitation.ExpiresAt}
	}
	for _, row := range card.Roles {
		x := api.EmployeeRoleRow{Id: row.ID.Bytes, RoleId: row.RoleID.Bytes, Name: row.Name,
			Level: api.EmployeeRoleRowLevel(row.Level), StartsOn: openapi_types.Date{Time: row.StartsOn},
			Points: uuids(row.Points), Salaried: row.Salaried, Pay: payToAPI(row.Pay)}
		if row.EndsOn != nil {
			x.EndsOn = &openapi_types.Date{Time: *row.EndsOn}
		}
		out.Roles = append(out.Roles, x)
	}
	for _, g := range card.Givable {
		out.GivableRoles = append(out.GivableRoles, api.GivableRole{Id: g.ID.Bytes, Name: g.Name,
			Level: api.GivableRoleLevel(g.Level), Salaried: g.Salaried, Points: uuids(g.Points),
			DefaultPay: payToAPI(g.DefaultPay)})
	}
	return out, nil
}
