package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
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
		writeJSON(w, http.StatusBadRequest, api.Error{Error: "the request could not be read"})
		return "", false
	}
	return body.Name, true
}

func employeeFailed(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, staff.ErrName) {
		writeJSON(w, http.StatusBadRequest, api.Error{Error: err.Error()})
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
		writeJSON(w, http.StatusBadRequest, api.Error{Error: "the request could not be read"})
		return
	}
	a := staff.Assignment{RoleID: pgtype.UUID{Bytes: body.RoleId, Valid: true}, StartsOn: body.StartsOn.Time}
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
	switch {
	case err == nil:
		out := employeeToAPI(staff.Employee{Roles: []staff.Role{given}})
		writeJSON(w, http.StatusCreated, out.Roles[0])
	case errors.Is(err, staff.ErrPoints), errors.Is(err, staff.ErrPay), errors.Is(err, staff.ErrSchedule):
		writeJSON(w, http.StatusBadRequest, api.Error{Error: err.Error()})
	case errors.Is(err, staff.ErrOwnEmployee), errors.Is(err, staff.ErrNotHeld), errors.Is(err, staff.ErrPayRight):
		writeJSON(w, http.StatusForbidden, api.Error{Error: err.Error()})
	case errors.Is(err, staff.ErrArchived), errors.Is(err, staff.ErrOverlap):
		writeJSON(w, http.StatusConflict, api.Error{Error: err.Error()})
	default:
		fail(w, r, err)
	}
}
