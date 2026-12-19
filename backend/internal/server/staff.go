package server

import (
	"encoding/json"
	"errors"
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
	list, err := staff.List(r.Context(), s.orgs.Pool, subject, f, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.Employee, 0, len(list))
	for _, e := range list {
		out = append(out, employeeToAPI(e))
	}
	writeJSON(w, http.StatusOK, out)
}

func readEmployeeName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body api.EmployeeName
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, r, http.StatusBadRequest, api.InvalidRequest, "the request could not be read")
		return "", false
	}
	return body.Name, true
}

func employeeFailed(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, staff.ErrName) {
		writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: err.Error()})
		return
	}
	fail(w, r, err)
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
		apierror.Write(w, r, http.StatusBadRequest, api.InvalidRequest, "the request could not be read")
		return
	}
	a := staff.Assignment{RoleID: pgtype.UUID{Bytes: body.RoleId, Valid: true}, StartsOn: body.StartsOn.Time,
		OneWay: s.payOneWay}
	if body.Points != nil {
		for _, p := range *body.Points {
			a.Points = append(a.Points, pgtype.UUID{Bytes: p, Valid: true})
		}
	}
	if body.Pay != nil {
		a.Pay = &staff.Pay{}
		if body.Pay.Salary != nil {
			a.Pay.Salary = *body.Pay.Salary
		}
		if body.Pay.HourlyRate != nil {
			a.Pay.HourlyRate = *body.Pay.HourlyRate
		}
	}
	if body.Schedule != nil {
		for _, d := range *body.Schedule {
			a.Schedule = append(a.Schedule, staff.ScheduleDay{Weekday: d.Weekday, StartsAt: d.StartsAt,
				EndsAt: d.EndsAt})
		}
	}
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
	switch {
	case errors.Is(err, staff.ErrPoints), errors.Is(err, staff.ErrPay), errors.Is(err, staff.ErrSchedule),
		errors.Is(err, staff.ErrChangeDate), errors.Is(err, staff.ErrEndDate), errors.Is(err, staff.ErrNothingChanged):
		writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: err.Error()})
	case errors.Is(err, staff.ErrPayBoth):
		writeJSON(w, http.StatusUnprocessableEntity, api.ErrorText{Error: err.Error()})
	case errors.Is(err, staff.ErrOwnEmployee), errors.Is(err, staff.ErrNotHeld), errors.Is(err, staff.ErrPayRight):
		writeJSON(w, http.StatusForbidden, api.ErrorText{Error: err.Error()})
	case errors.Is(err, staff.ErrArchived), errors.Is(err, staff.ErrOverlap), errors.Is(err, staff.ErrLastOwner),
		errors.Is(err, staff.ErrScheduled), errors.Is(err, staff.ErrChangeScheduled), errors.Is(err, staff.ErrAbsences):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: err.Error()})
	default:
		fail(w, r, err)
	}
}

func readBody(w http.ResponseWriter, r *http.Request, body any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(body); err != nil {
		apierror.Write(w, r, http.StatusBadRequest, api.InvalidRequest, "the request could not be read")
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
	if body.Pay != nil {
		c.Pay = &staff.Pay{}
		if body.Pay.Salary != nil {
			c.Pay.Salary = *body.Pay.Salary
		}
		if body.Pay.HourlyRate != nil {
			c.Pay.HourlyRate = *body.Pay.HourlyRate
		}
	}
	if body.Schedule != nil {
		c.ScheduleGiven = true
		for _, d := range *body.Schedule {
			c.Schedule = append(c.Schedule, staff.ScheduleDay{Weekday: d.Weekday, StartsAt: d.StartsAt,
				EndsAt: d.EndsAt})
		}
	}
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
	card, err := staff.GetCard(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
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
			Points: uuids(row.Points), Salaried: row.Salaried, Schedule: make([]api.ScheduleDay, 0, len(row.Schedule)),
			Pay: payToAPI(row.Pay)}
		if row.EndsOn != nil {
			x.EndsOn = &openapi_types.Date{Time: *row.EndsOn}
		}
		for _, d := range row.Schedule {
			x.Schedule = append(x.Schedule, api.ScheduleDay{Weekday: d.Weekday, StartsAt: d.StartsAt, EndsAt: d.EndsAt})
		}
		out.Roles = append(out.Roles, x)
	}
	for _, g := range card.Givable {
		out.GivableRoles = append(out.GivableRoles, api.GivableRole{Id: g.ID.Bytes, Name: g.Name,
			Level: api.GivableRoleLevel(g.Level), Salaried: g.Salaried, Points: uuids(g.Points),
			DefaultPay: payToAPI(g.DefaultPay)})
	}
	writeJSON(w, http.StatusOK, out)
}
