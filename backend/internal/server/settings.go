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
	"github.com/DrSamoshin/crew_system/backend/internal/settings"
)

// WithSettings turns the organisation settings endpoints on; without it they answer 404. It is
// given only while the settings flag is on, and needs the organisation endpoints (WithOrgs),
// which authenticate the request.
func (s *Server) WithSettings() *Server {
	s.settings = true
	return s
}

// settingsSubject returns the subject for the settings endpoints: 404 while the feature is off.
func (s *Server) settingsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.settings {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

func vacationNorm(n settings.Norm) api.VacationNorm {
	return api.VacationNorm{Id: n.ID.Bytes, DaysPerYear: n.DaysPerYear,
		StartsOn: openapi_types.Date{Time: n.StartsOn}}
}

// GetOrganisationSettings reads the organisation's name and vacation norm, with its history.
func (s *Server) GetOrganisationSettings(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.settingsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := settings.Get(r.Context(), s.orgs.Pool, subject, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.OrganisationSettings{Name: got.Name, VacationNorms: make([]api.VacationNorm, 0, len(got.Norms))}
	for _, n := range got.Norms {
		out.VacationNorms = append(out.VacationNorms, vacationNorm(n))
	}
	if got.Current != nil {
		current := vacationNorm(*got.Current)
		out.VacationNorm = &current
	}
	writeJSON(w, http.StatusOK, out)
}

// RenameOrganisation changes the organisation's name.
func (s *Server) RenameOrganisation(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.settingsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewOrganisation
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, r, http.StatusBadRequest, api.InvalidRequest, "the request could not be read")
		return
	}
	err := settings.Rename(r.Context(), s.orgs.Pool, subject, body.Name, s.orgs.Now())
	switch {
	case errors.Is(err, settings.ErrName):
		writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: "the organisation needs a name of 1 to 100 characters"})
	case err != nil:
		fail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// CreateVacationNorm changes the vacation norm from a day: today or later. A norm already from a
// later day is replaced.
func (s *Server) CreateVacationNorm(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.settingsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewVacationNorm
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, r, http.StatusBadRequest, api.InvalidRequest, "the request could not be read")
		return
	}
	n, err := settings.ChangeNorm(r.Context(), s.orgs.Pool, subject, body.DaysPerYear,
		body.StartsOn.Time, s.orgs.Now())
	switch {
	case errors.Is(err, settings.ErrDays):
		writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: "the days per year must be 0 to 32767"})
	case errors.Is(err, settings.ErrPast):
		writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: "a new norm starts today or later"})
	case errors.Is(err, settings.ErrNormExists):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: "a norm from today is in force and is not replaced"})
	case err != nil:
		fail(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, vacationNorm(n))
	}
}
