package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/points"
)

// WithPoints turns the points endpoints on; without it they answer 404. It is given only while
// the points flag is on, and needs the organisation endpoints (WithOrgs), which authenticate the
// request.
func (s *Server) WithPoints() *Server {
	s.points = true
	return s
}

// pointsSubject returns the subject for the points endpoints: 404 while the feature is off.
func (s *Server) pointsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.points {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

// weekDays pairs each weekday with its field of the API's weekly hours.
func weekDays(h *api.WeekHours) map[string]**api.DayHours {
	return map[string]**api.DayHours{
		"monday": &h.Monday, "tuesday": &h.Tuesday, "wednesday": &h.Wednesday, "thursday": &h.Thursday,
		"friday": &h.Friday, "saturday": &h.Saturday, "sunday": &h.Sunday,
	}
}

func hoursToAPI(h points.Hours) api.WeekHours {
	var out api.WeekHours
	for weekday, d := range weekDays(&out) {
		if day, ok := h[weekday]; ok {
			*d = &api.DayHours{Open: day.Open, Close: day.Close}
		}
	}
	return out
}

// pointToAPI answers a point; one seen without org.points.view shows its name, address and hours
// only.
func pointToAPI(p points.Point) api.Point {
	out := api.Point{Id: p.ID.Bytes, Name: p.Name, Hours: hoursToAPI(p.Hours)}
	if p.Address != "" {
		address := p.Address
		out.Address = &address
	}
	if !p.Full {
		return out
	}
	timezone, status := p.Timezone, api.PointStatus(p.Status)
	out.Timezone, out.Status = &timezone, &status
	out.OpensOn = &openapi_types.Date{Time: p.OpensOn}
	if p.ClosesOn != nil {
		out.ClosesOn = &openapi_types.Date{Time: *p.ClosesOn}
	}
	return out
}

// ListPoints lists the organisation's points the user may see.
func (s *Server) ListPoints(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.pointsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := points.List(r.Context(), s.orgs.Pool, subject, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.Point, 0, len(list))
	for _, p := range list {
		out = append(out, pointToAPI(p))
	}
	writeJSON(w, http.StatusOK, out)
}

// CreatePoint creates a point with its weekly hours.
func (s *Server) CreatePoint(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.pointsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
	var body api.NewPoint
	// The hours are read as they came, so an unknown weekday is refused instead of dropped.
	var hours struct {
		Hours *points.Hours `json:"hours"`
	}
	if err != nil || json.Unmarshal(raw, &body) != nil || json.Unmarshal(raw, &hours) != nil {
		writeJSON(w, http.StatusBadRequest, api.Error{Error: "the request could not be read"})
		return
	}
	if body.OpensOn.Time.IsZero() {
		writeJSON(w, http.StatusBadRequest, api.Error{Error: "a point needs its opening date"})
		return
	}
	if hours.Hours == nil {
		writeJSON(w, http.StatusBadRequest, api.Error{Error: points.ErrHours.Error()})
		return
	}
	d := points.Draft{Name: body.Name, Timezone: body.Timezone, OpensOn: body.OpensOn.Time, Hours: *hours.Hours}
	if body.Address != nil {
		d.Address = *body.Address
	}
	created, err := points.Create(r.Context(), s.orgs.Pool, subject, d, s.orgs.Now())
	switch {
	case errors.Is(err, points.ErrName), errors.Is(err, points.ErrTimezone), errors.Is(err, points.ErrHours):
		writeJSON(w, http.StatusBadRequest, api.Error{Error: err.Error()})
	case errors.Is(err, points.ErrNameTaken):
		writeJSON(w, http.StatusConflict, api.Error{Error: err.Error()})
	case err != nil:
		fail(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, pointToAPI(created))
	}
}
