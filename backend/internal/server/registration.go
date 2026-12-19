package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
)

// GetRegistrationInvitation says what a registration link is, before signing in.
func (s *Server) GetRegistrationInvitation(w http.ResponseWriter, r *http.Request, code api.InvitationCode) {
	if s.orgs == nil {
		notFound(w, r)
		return
	}
	status, err := platform.RegistrationInvitationStatus(r.Context(), s.orgs.Pool, code, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.InvitationStatus{Status: api.InvitationStatusStatus(status)})
}

// AcceptRegistrationInvitation creates the organisation with the signed-in user as its owner.
func (s *Server) AcceptRegistrationInvitation(w http.ResponseWriter, r *http.Request, code api.InvitationCode) {
	subject := s.subject(w, r, pgtype.UUID{})
	if subject == nil {
		return
	}
	var body api.NewOrganisation
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, r, http.StatusBadRequest, api.InvalidRequest, "the request could not be read")
		return
	}
	now := s.orgs.Now()
	var unusable platform.UnusableError
	orgID, err := platform.AcceptRegistrationInvitation(r.Context(), s.orgs.Pool, subject.UserID, code,
		body.Name, now)
	switch {
	case errors.Is(err, platform.ErrOrganisationName):
		writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: "the organisation needs a name of 1 to 100 characters"})
	case errors.As(err, &unusable):
		writeJSON(w, http.StatusConflict, api.InvitationStatus{Status: api.InvitationStatusStatus(unusable.Status)})
	case err != nil:
		fail(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, api.OrganisationRef{Id: orgID.Bytes, Name: strings.TrimSpace(body.Name)})
	}
}
