package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/events"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// WithCalendar turns the events endpoints on; without it they answer 404. It is given only while
// the calendar flag is on, and needs the organisation endpoints (WithOrgs), which authenticate the
// request.
func (s *Server) WithCalendar() *Server {
	s.calendar = true
	return s
}

// calendarSubject returns the subject for the events endpoints: 404 while the feature is off.
func (s *Server) calendarSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.calendar {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

// readEvent reads an event's fields and participants from the request body.
func readEvent(w http.ResponseWriter, r *http.Request) (events.Draft, bool) {
	var body api.EventChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, r, http.StatusBadRequest, api.InvalidRequest, "the request could not be read")
		return events.Draft{}, false
	}
	d := events.Draft{Name: body.Name, StartsAt: body.StartsAt, EndsAt: body.EndsAt,
		Participants: make([]pgtype.UUID, 0, len(body.Participants))}
	if body.Address != nil {
		d.Address = *body.Address
	}
	for _, p := range body.Participants {
		d.Participants = append(d.Participants, pgtype.UUID{Bytes: p, Valid: true})
	}
	return d, true
}

func eventToAPI(e events.Event) api.Event {
	out := api.Event{Id: e.ID.Bytes, Name: e.Name, StartsAt: e.StartsAt, EndsAt: e.EndsAt,
		Participants: make([]openapi_types.UUID, 0, len(e.Participants))}
	if e.Address != "" {
		address := e.Address
		out.Address = &address
	}
	for _, p := range e.Participants {
		out.Participants = append(out.Participants, p.Bytes)
	}
	return out
}

// eventFailed answers an error of saving an event.
func eventFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, events.ErrName), errors.Is(err, events.ErrTimes), errors.Is(err, events.ErrParticipant):
		writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: err.Error()})
	default:
		fail(w, r, err)
	}
}

// CreateEvent creates an event with its participants.
func (s *Server) CreateEvent(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.calendarSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := readEvent(w, r)
	if !ok {
		return
	}
	created, err := events.Create(r.Context(), s.orgs.Pool, subject, d, s.orgs.Now())
	if err != nil {
		eventFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, eventToAPI(created))
}

// UpdateEvent changes an event and its participants.
func (s *Server) UpdateEvent(w http.ResponseWriter, r *http.Request, orgID api.OrgId, eventID api.EventId) {
	subject := s.calendarSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := readEvent(w, r)
	if !ok {
		return
	}
	updated, err := events.Update(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: eventID, Valid: true},
		d, s.orgs.Now())
	if err != nil {
		eventFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, eventToAPI(updated))
}

// DeleteEvent deletes an event with its participants.
func (s *Server) DeleteEvent(w http.ResponseWriter, r *http.Request, orgID api.OrgId, eventID api.EventId) {
	subject := s.calendarSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := events.Delete(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: eventID, Valid: true}); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
