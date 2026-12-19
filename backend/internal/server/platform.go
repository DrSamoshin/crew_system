package server

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

// Orgs is what the organisation endpoints run with (the orgs feature): the database, the signer
// that checks access tokens, and the lifetime of a registration invitation.
type Orgs struct {
	Pool *pgxpool.Pool
	// PublicURL is the address the web is reached at; links are built on it.
	PublicURL       string
	Tokens          *token.Signer
	RegistrationTTL time.Duration
	// InvitationTTL is how long an employee's invitation is valid; zero for the default.
	InvitationTTL time.Duration
	Now           func() time.Time
}

// WithOrgs turns the organisation endpoints on; without it they answer 404. It is given only
// while the orgs flag is on.
func (s *Server) WithOrgs(o *Orgs) *Server {
	if o.Now == nil {
		o.Now = time.Now
	}
	s.orgs = o
	return s
}

// subject authenticates the request by its access token and loads the user's roles once, for
// the organisation of the path (orgID) or for none. It answers the error itself and returns nil.
func (s *Server) subject(w http.ResponseWriter, r *http.Request, orgID pgtype.UUID) *access.Subject {
	if s.orgs == nil {
		notFound(w, r)
		return nil
	}
	now := s.orgs.Now()
	// The access token, kept in the page's memory, comes as `Authorization: Bearer <token>`.
	var userID pgtype.UUID
	scheme, raw, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if ok && strings.EqualFold(scheme, "Bearer") {
		if sub, err := s.orgs.Tokens.User(raw, now); err == nil {
			if err := userID.Scan(sub); err != nil {
				userID = pgtype.UUID{} // not a user: refused below
			}
		}
	}
	if !userID.Valid {
		apierror.Write(w, r, http.StatusUnauthorized, api.SignInAgain, "sign in again")
		return nil
	}
	subject, err := access.Load(r.Context(), s.orgs.Pool, userID, orgID, now.UTC())
	if errors.Is(err, access.ErrNotFound) {
		notFound(w, r)
		return nil
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "load the subject", "error", err)
		apierror.Write(w, r, http.StatusInternalServerError, api.SomethingWentWrong, "something went wrong")
		return nil
	}
	return subject
}

// fail answers a service error: not found is 404, anything unexpected 500.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, access.ErrNotFound) {
		notFound(w, r)
		return
	}
	slog.ErrorContext(r.Context(), "request failed", "error", err)
	apierror.Write(w, r, http.StatusInternalServerError, api.SomethingWentWrong, "something went wrong")
}

func (s *Server) registrationInvitation(i platform.RegistrationInvitation) api.RegistrationInvitation {
	out := api.RegistrationInvitation{
		Id:        i.ID.Bytes,
		Code:      i.Code,
		Link:      s.orgs.PublicURL + "/register/" + i.Code,
		Status:    api.RegistrationInvitationStatus(i.Status),
		ExpiresAt: i.ExpiresAt,
		CreatedAt: i.CreatedAt,
	}
	if i.OrgID.Valid {
		out.Organisation = &api.OrganisationRef{Id: i.OrgID.Bytes, Name: i.OrgName}
	}
	return out
}

// ListRegistrationInvitations lists the invitations to register an organisation.
func (s *Server) ListRegistrationInvitations(w http.ResponseWriter, r *http.Request) {
	subject := s.subject(w, r, pgtype.UUID{})
	if subject == nil {
		return
	}
	list, err := platform.ListRegistrationInvitations(r.Context(), s.orgs.Pool, subject, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.RegistrationInvitation, 0, len(list))
	for _, i := range list {
		out = append(out, s.registrationInvitation(i))
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateRegistrationInvitation creates an invitation to register an organisation.
func (s *Server) CreateRegistrationInvitation(w http.ResponseWriter, r *http.Request) {
	subject := s.subject(w, r, pgtype.UUID{})
	if subject == nil {
		return
	}
	i, err := platform.CreateRegistrationInvitation(r.Context(), s.orgs.Pool, subject,
		s.orgs.RegistrationTTL, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.registrationInvitation(i))
}

// RevokeRegistrationInvitation revokes a valid invitation.
func (s *Server) RevokeRegistrationInvitation(w http.ResponseWriter, r *http.Request,
	invitationID openapi_types.UUID) {
	subject := s.subject(w, r, pgtype.UUID{})
	if subject == nil {
		return
	}
	id := pgtype.UUID{Bytes: invitationID, Valid: true}
	err := platform.RevokeRegistrationInvitation(r.Context(), s.orgs.Pool, subject, id, s.orgs.Now())
	switch {
	case errors.Is(err, platform.ErrNotRevocable):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: "this invitation is no longer valid"})
	case err != nil:
		fail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
