package server

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
)

// ListPlatformOrganisations lists every organisation of the platform.
func (s *Server) ListPlatformOrganisations(w http.ResponseWriter, r *http.Request,
	params api.ListPlatformOrganisationsParams) {
	subject := s.subject(w, r, pgtype.UUID{})
	if subject == nil {
		return
	}
	search := ""
	if params.Search != nil {
		search = *params.Search
	}
	list, err := platform.ListOrganisations(r.Context(), s.orgs.Pool, subject, search, s.orgs.Now().UTC())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.PlatformOrganisation, 0, len(list))
	for _, o := range list {
		out = append(out, api.PlatformOrganisation{Id: o.ID.Bytes, Name: o.Name,
			CreatedAt: o.CreatedAt, Active: o.Active, Employees: int(o.Employees)})
	}
	writeJSON(w, http.StatusOK, out)
}

// DeactivateOrganisation stops a whole business; nothing is removed.
func (s *Server) DeactivateOrganisation(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	s.setOrganisationActive(w, r, orgID, false)
}

// ReactivateOrganisation restarts a business as it was.
func (s *Server) ReactivateOrganisation(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	s.setOrganisationActive(w, r, orgID, true)
}

func (s *Server) setOrganisationActive(w http.ResponseWriter, r *http.Request, orgID api.OrgId, active bool) {
	subject := s.subject(w, r, pgtype.UUID{})
	if subject == nil {
		return
	}
	err := platform.SetOrganisationActive(r.Context(), s.orgs.Pool, subject,
		pgtype.UUID{Bytes: orgID, Valid: true}, active, s.orgs.Now())
	switch {
	case errors.Is(err, platform.ErrNoChange):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: "the organisation already is so"})
	case err != nil:
		fail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
