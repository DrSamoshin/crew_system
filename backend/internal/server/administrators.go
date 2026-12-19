package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
)

// WithPlatformAdmin turns the administrators endpoints on; without it they answer 404. It is
// given only while the platform_admin flag is on, and needs the organisation endpoints (WithOrgs),
// which authenticate the request.
func (s *Server) WithPlatformAdmin() *Server {
	s.platformAdmin = true
	return s
}

// adminSubject is subject for the administrators endpoints: 404 while the feature is off.
func (s *Server) adminSubject(w http.ResponseWriter, r *http.Request) *access.Subject {
	if !s.platformAdmin {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{})
}

func platformUser(u platform.User) api.PlatformUser {
	out := api.PlatformUser{Id: u.ID.Bytes, Name: u.Name}
	if u.Email != "" {
		email := u.Email
		out.Email = &email
	}
	return out
}

func platformUsers(list []platform.User) []api.PlatformUser {
	out := make([]api.PlatformUser, 0, len(list))
	for _, u := range list {
		out = append(out, platformUser(u))
	}
	return out
}

// ListAdministrators lists the platform's current administrators.
func (s *Server) ListAdministrators(w http.ResponseWriter, r *http.Request) {
	subject := s.adminSubject(w, r)
	if subject == nil {
		return
	}
	list, err := platform.ListAdministrators(r.Context(), s.orgs.Pool, subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, platformUsers(list))
}

// SearchUsers finds users by name or email, to appoint one.
func (s *Server) SearchUsers(w http.ResponseWriter, r *http.Request, params api.SearchUsersParams) {
	subject := s.adminSubject(w, r)
	if subject == nil {
		return
	}
	list, err := platform.SearchUsers(r.Context(), s.orgs.Pool, subject, params.Search)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, platformUsers(list))
}

// AppointAdministrator gives a user the Administrator role.
func (s *Server) AppointAdministrator(w http.ResponseWriter, r *http.Request) {
	subject := s.adminSubject(w, r)
	if subject == nil {
		return
	}
	var body api.NewAdministrator
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, r, http.StatusBadRequest, api.InvalidRequest, "the request could not be read")
		return
	}
	u, err := platform.AppointAdministrator(r.Context(), s.orgs.Pool, subject,
		pgtype.UUID{Bytes: body.UserId, Valid: true})
	switch {
	case errors.Is(err, platform.ErrAlreadyAdministrator):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: "the user already is an administrator"})
	case err != nil:
		fail(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, platformUser(u))
	}
}

// RemoveAdministrator takes the Administrator role from a user: never oneself, never the last.
func (s *Server) RemoveAdministrator(w http.ResponseWriter, r *http.Request, userID api.UserId) {
	subject := s.adminSubject(w, r)
	if subject == nil {
		return
	}
	err := platform.RemoveAdministrator(r.Context(), s.orgs.Pool, subject,
		pgtype.UUID{Bytes: userID, Valid: true})
	switch {
	case errors.Is(err, platform.ErrRemoveSelf):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: "you cannot remove yourself"})
	case errors.Is(err, platform.ErrLastAdministrator):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: "the last administrator cannot be removed"})
	case err != nil:
		fail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
