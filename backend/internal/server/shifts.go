package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
)

// WithShifts turns the shifts endpoints on; without it they answer 404. It is given only while the
// shifts flag is on, and needs the organisation endpoints (WithOrgs), which authenticate the
// request.
func (s *Server) WithShifts() *Server {
	s.shifts = true
	return s
}

// shiftsSubject returns the subject for the shifts endpoints: 404 while the feature is off.
func (s *Server) shiftsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.shifts {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

func shiftFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, shifts.ErrTime), errors.Is(err, shifts.ErrRole), errors.Is(err, shifts.ErrRecord):
		writeJSON(w, http.StatusBadRequest, api.Error{Error: err.Error()})
	case errors.Is(err, shifts.ErrClosed), errors.Is(err, shifts.ErrOverlap), errors.Is(err, shifts.ErrSalaryHours),
		errors.Is(err, shifts.ErrStarted), errors.Is(err, shifts.ErrNotYet):
		writeJSON(w, http.StatusConflict, api.Error{Error: err.Error()})
	default:
		fail(w, r, err)
	}
}

// AssignShift puts an employee on a point's day.
func (s *Server) AssignShift(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	date openapi_types.Date) {
	subject := s.shiftsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewShiftAssignment
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, api.Error{Error: "the request could not be read"})
		return
	}
	req := shifts.Request{EmployeeID: pgtype.UUID{Bytes: body.EmployeeId, Valid: true}}
	if body.RoleId != nil {
		req.RoleID = pgtype.UUID{Bytes: *body.RoleId, Valid: true}
	}
	if body.From != nil {
		req.From = *body.From
	}
	if body.To != nil {
		req.To = *body.To
	}
	if (req.From == "") != (req.To == "") {
		writeJSON(w, http.StatusBadRequest, api.Error{Error: shifts.ErrTime.Error()})
		return
	}
	a, err := shifts.Assign(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, date.Time,
		req, s.orgs.Now())
	if err != nil {
		shiftFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, api.ShiftAssignment{Id: a.ID.Bytes, ShiftId: a.ShiftID.Bytes,
		EmployeeId: a.EmployeeID.Bytes, RoleId: a.RoleID.Bytes, PlannedFrom: a.PlannedFrom, PlannedTo: a.PlannedTo})
}

// CancelShiftAssignment cancels an assignment in advance.
func (s *Server) CancelShiftAssignment(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	pointID api.PointId, assignmentID openapi_types.UUID) {
	subject := s.shiftsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := shifts.Cancel(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: assignmentID, Valid: true}, s.orgs.Now()); err != nil {
		shiftFailed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RecordShiftAssignment records what happened on an assignment.
func (s *Server) RecordShiftAssignment(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	pointID api.PointId, assignmentID openapi_types.UUID) {
	subject := s.shiftsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.ShiftRecord
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, api.Error{Error: "the request could not be read"})
		return
	}
	flag := func(b *bool) bool { return b != nil && *b }
	rec := shifts.Record{Missed: flag(body.Missed), ActualFrom: body.ActualFrom, ActualTo: body.ActualTo,
		Late: flag(body.Late), LeftEarly: flag(body.LeftEarly)}
	a, err := shifts.RecordWhat(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: assignmentID, Valid: true}, rec, s.orgs.Now())
	if err != nil {
		shiftFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.RecordedShiftAssignment{Id: a.ID.Bytes, EmployeeId: a.EmployeeID.Bytes,
		RoleId: a.RoleID.Bytes, PlannedFrom: a.PlannedFrom, PlannedTo: a.PlannedTo, ActualFrom: a.ActualFrom,
		ActualTo: a.ActualTo, Status: api.RecordedShiftAssignmentStatus(a.Status), Late: a.Late,
		LeftEarly: a.LeftEarly, Minutes: int(a.Worked() / time.Minute)})
}
