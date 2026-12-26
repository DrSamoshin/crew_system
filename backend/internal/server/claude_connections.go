package server

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/claude"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/staff"
)

// ListMyClaude answers My Claude: the user's live connections. See docs/web/claude.md#my-claude.
func (s *Server) ListMyClaude(w http.ResponseWriter, r *http.Request) {
	subject := s.claudeSubject(w, r)
	if subject == nil {
		return
	}
	list, err := claude.Mine(r.Context(), s.orgs.Pool, subject.UserID, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.ClaudeConnection, 0, len(list))
	for _, c := range list {
		x := api.ClaudeConnection{Id: c.ID.Bytes, Application: c.Application, Since: c.Since, LastUsedAt: c.LastUsedAt,
			Organisations: make([]api.ClaudeOrganisation, 0, len(c.Organisations))}
		for _, o := range c.Organisations {
			x.Organisations = append(x.Organisations, api.ClaudeOrganisation{Id: o.ID.Bytes, Name: o.Name})
		}
		out = append(out, x)
	}
	writeJSON(w, http.StatusOK, out)
}

// DisconnectMyClaude revokes one of the user's connections.
func (s *Server) DisconnectMyClaude(w http.ResponseWriter, r *http.Request, connectionID openapi_types.UUID) {
	subject := s.claudeSubject(w, r)
	if subject == nil {
		return
	}
	if err := claude.DisconnectMine(r.Context(), s.orgs.Pool, subject.UserID,
		pgtype.UUID{Bytes: connectionID, Valid: true}, "", s.orgs.Now()); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// employeeClaudeSubject returns the subject for the card's Claude: 404 while the claude or the
// staff feature is off.
func (s *Server) employeeClaudeSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.claude {
		notFound(w, r)
		return nil
	}
	return s.staffSubject(w, r, orgID)
}

// GetEmployeeClaude answers the block on an employee's card.
// See docs/web/claude.md#on-an-employees-card.
func (s *Server) GetEmployeeClaude(w http.ResponseWriter, r *http.Request, orgID api.OrgId, employeeID api.EmployeeId) {
	subject := s.employeeClaudeSubject(w, r, orgID)
	if subject == nil {
		return
	}
	c, err := staff.GetEmployeeClaude(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.EmployeeClaude{Connected: c != nil}
	if c != nil {
		out.Since, out.LastUsedAt = &c.Since, c.LastUsedAt
	}
	writeJSON(w, http.StatusOK, out)
}

// DisconnectEmployeeClaude closes this organisation to the employee's Claude.
func (s *Server) DisconnectEmployeeClaude(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId) {
	subject := s.employeeClaudeSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := staff.DisconnectEmployeeClaude(r.Context(), s.orgs.Pool, subject,
		pgtype.UUID{Bytes: employeeID, Valid: true}, s.orgs.Now()); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
