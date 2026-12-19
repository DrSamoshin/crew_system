package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/config"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/staff"
)

// invitationTTL is how long an employee's invitation is valid: the configured value, or 7 days.
func (s *Server) invitationTTL() time.Duration {
	if s.orgs.InvitationTTL > 0 {
		return s.orgs.InvitationTTL
	}
	return config.DefaultInvitationTTL
}

// GetEmployeeInvitation says what an employee's invitation link is, before signing in.
func (s *Server) GetEmployeeInvitation(w http.ResponseWriter, r *http.Request, code api.InvitationCode) {
	if s.orgs == nil || !s.staff {
		notFound(w, r)
		return
	}
	info, err := staff.InvitationByCode(r.Context(), s.orgs.Pool, code, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.EmployeeInvitationInfo{Status: api.EmployeeInvitationInfoStatus(info.Status)}
	if info.Status == staff.InvitationValid {
		out.Organisation, out.Employee = &info.Organisation, &info.Employee
	}
	writeJSON(w, http.StatusOK, out)
}

// AcceptEmployeeInvitation links the signed-in user to the invitation's employee.
func (s *Server) AcceptEmployeeInvitation(w http.ResponseWriter, r *http.Request, code api.InvitationCode) {
	if s.orgs == nil || !s.staff {
		notFound(w, r)
		return
	}
	subject := s.subject(w, r, pgtype.UUID{})
	if subject == nil {
		return
	}
	orgID, employeeID, err := staff.AcceptInvitation(r.Context(), s.orgs.Pool, subject.UserID, code, s.orgs.Now())
	var refused staff.RefusedError
	switch {
	case errors.As(err, &refused):
		writeJSON(w, http.StatusConflict, api.InvitationRefusal{Status: api.InvitationRefusalStatus(refused.Status)})
	case err != nil:
		fail(w, r, err)
	default:
		writeJSON(w, http.StatusOK, api.AcceptedInvitation{OrgId: orgID.Bytes, EmployeeId: employeeID.Bytes})
	}
}

// CreateEmployeeInvitation invites a person to become the employee's user.
func (s *Server) CreateEmployeeInvitation(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	inv, err := staff.CreateInvitation(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		s.invitationTTL(), s.orgs.Now())
	switch {
	case errors.Is(err, staff.ErrOwnEmployee), errors.Is(err, staff.ErrNotHeld):
		writeJSON(w, http.StatusForbidden, api.ErrorText{Error: err.Error()})
	case errors.Is(err, staff.ErrAlreadyLinked):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: err.Error()})
	case err != nil:
		fail(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, api.EmployeeInvitation{Id: inv.ID.Bytes, Code: inv.Code,
			Link: s.orgs.PublicURL + "/invite/" + inv.Code, ExpiresAt: inv.ExpiresAt})
	}
}

// RevokeEmployeeInvitation revokes a valid invitation of the employee.
func (s *Server) RevokeEmployeeInvitation(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId, invitationID openapi_types.UUID) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	err := staff.RevokeInvitation(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		pgtype.UUID{Bytes: invitationID, Valid: true}, s.orgs.Now())
	switch {
	case errors.Is(err, staff.ErrNotRevocable):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: err.Error()})
	case err != nil:
		fail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// UnlinkEmployeeUser unlinks the employee's user.
func (s *Server) UnlinkEmployeeUser(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId) {
	subject := s.staffSubject(w, r, orgID)
	if subject == nil {
		return
	}
	err := staff.UnlinkUser(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		s.orgs.Now())
	switch {
	case errors.Is(err, staff.ErrNotLinked), errors.Is(err, staff.ErrLastOwnerUser):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: err.Error()})
	case err != nil:
		fail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
