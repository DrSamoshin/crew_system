package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/absences"
	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
)

// WithAbsences turns the absences endpoints on; without it they answer 404. It is given only while
// the absences flag is on, and needs the organisation endpoints (WithOrgs), which authenticate the
// request.
func (s *Server) WithAbsences() *Server {
	s.absences = true
	return s
}

// WithAbsenceClearsShifts turns on the absence_clears_shifts feature: an absence asked to clear the
// scheduled assignments in its way clears them instead of being refused. Without it the request's
// clear_assignments is ignored. See docs/operations/staff/absence.md#an-absence-blocks-shifts.
func (s *Server) WithAbsenceClearsShifts() *Server {
	s.absenceClearsShifts = true
	return s
}

// absencesSubject returns the subject for the absences endpoints: 404 while the feature is off.
func (s *Server) absencesSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.absences {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

// WithMyVacationBalance turns on the user's own vacation balance; without it the endpoint answers
// 404. It is given only while the my_vacation_balance flag is on, and needs the organisation
// endpoints (WithOrgs), which authenticate the request.
func (s *Server) WithMyVacationBalance() *Server {
	s.myVacationBalance = true
	return s
}

// GetMyVacationBalance reads the user's own vacation balance on a day, today by default, with no
// right. See docs/operations/access/visibility.md#an-employee-always-sees-themselves.
func (s *Server) GetMyVacationBalance(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.GetMyVacationBalanceParams) {
	if !s.myVacationBalance {
		notFound(w, r)
		return
	}
	subject := s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
	if subject == nil {
		return
	}
	on := s.orgs.Now()
	if params.On != nil {
		on = params.On.Time
	}
	b, err := absences.MyBalance(r.Context(), s.orgs.Pool, subject, on)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.VacationBalance{On: openapi_types.Date{Time: b.On}, Accrued: b.Accrued,
		Used: int(b.Used), Balance: b.Balance})
}

// GetVacationBalance reads an employee's vacation balance on a day, today by default.
func (s *Server) GetVacationBalance(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId, params api.GetVacationBalanceParams) {
	subject := s.absencesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	on := s.orgs.Now()
	if params.On != nil {
		on = params.On.Time
	}
	days := 0
	if params.Days != nil {
		if *params.Days < 1 {
			writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: absences.ErrDays.Error()})
			return
		}
		days = *params.Days
	}
	b, err := absences.GetBalance(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		on, days)
	switch {
	case errors.Is(err, absences.ErrDays):
		writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: err.Error()})
	case err != nil:
		fail(w, r, err)
	default:
		writeJSON(w, http.StatusOK, api.VacationBalance{On: openapi_types.Date{Time: b.On}, Accrued: b.Accrued,
			Used: int(b.Used), Balance: b.Balance, LeftAfter: b.LeftAfter})
	}
}

func absenceFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, absences.ErrKind), errors.Is(err, absences.ErrDates), errors.Is(err, absences.ErrAmount):
		writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: err.Error()})
	case errors.Is(err, absences.ErrNoRole), errors.Is(err, absences.ErrOverlap), errors.Is(err, absences.ErrScheduled),
		errors.Is(err, absences.ErrUnpaidAmount):
		writeJSON(w, http.StatusConflict, api.ErrorText{Error: err.Error()})
	default:
		fail(w, r, err)
	}
}

func (s *Server) absenceDraft(w http.ResponseWriter, r *http.Request) (absences.Draft, bool) {
	var body api.NewAbsence
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, r, http.StatusBadRequest, api.InvalidRequest, "the request could not be read")
		return absences.Draft{}, false
	}
	d := absences.Draft{Kind: string(body.Kind), StartsOn: body.StartsOn.Time, EndsOn: body.EndsOn.Time}
	d.Clear = s.absenceClearsShifts && body.ClearAssignments != nil && *body.ClearAssignments
	return d, true
}

// absenceOut is an absence as answered: the amounts only with org.payroll.view.
// See docs/operations/staff/absence.md#three-kinds.
func absenceOut(subject *access.Subject, a absences.Absence) api.Absence {
	_, err := subject.Can(access.OrgPayrollView, access.OrgResource{ID: subject.OrgID})
	return absenceWith(a, err == nil)
}

// absenceWith is an absence as answered, with its amounts or without them.
func absenceWith(a absences.Absence, amounts bool) api.Absence {
	out := api.Absence{Id: a.ID.Bytes, EmployeeId: a.EmployeeID.Bytes, Kind: api.AbsenceKind(a.Kind),
		StartsOn: openapi_types.Date{Time: a.StartsOn}, EndsOn: openapi_types.Date{Time: a.EndsOn}}
	if !amounts {
		return out
	}
	if a.Amount != nil {
		v := a.Amount.StringFixed(2)
		out.Amount = &v
	} else if a.Kind == absences.SickLeave {
		waiting := true
		out.Waiting = &waiting
	}
	if a.Calculated != nil {
		v := a.Calculated.StringFixed(2)
		out.CalculatedAmount = &v
	}
	return out
}

// CreateAbsence records an absence of the employee.
func (s *Server) CreateAbsence(w http.ResponseWriter, r *http.Request, orgID api.OrgId, employeeID api.EmployeeId) {
	subject := s.absencesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := s.absenceDraft(w, r)
	if !ok {
		return
	}
	a, err := absences.Create(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true}, d,
		s.orgs.Now())
	if err != nil {
		absenceFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, absenceOut(subject, a))
}

// ChangeAbsence gives an absence a kind and dates.
func (s *Server) ChangeAbsence(w http.ResponseWriter, r *http.Request, orgID api.OrgId, employeeID api.EmployeeId,
	absenceID api.AbsenceId) {
	subject := s.absencesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, ok := s.absenceDraft(w, r)
	if !ok {
		return
	}
	a, err := absences.Change(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		pgtype.UUID{Bytes: absenceID, Valid: true}, d, s.orgs.Now())
	if err != nil {
		absenceFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, absenceOut(subject, a))
}

// DeleteAbsence removes an absence.
func (s *Server) DeleteAbsence(w http.ResponseWriter, r *http.Request, orgID api.OrgId, employeeID api.EmployeeId,
	absenceID api.AbsenceId) {
	subject := s.absencesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := absences.Delete(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		pgtype.UUID{Bytes: absenceID, Valid: true}); err != nil {
		absenceFailed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SetAbsenceAmount sets what is paid for an absence, with org.payroll.edit.
func (s *Server) SetAbsenceAmount(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId, absenceID api.AbsenceId) {
	subject := s.absencesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.AbsenceAmount
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, r, http.StatusBadRequest, api.InvalidRequest, "the request could not be read")
		return
	}
	a, err := absences.SetAmount(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		pgtype.UUID{Bytes: absenceID, Valid: true}, body.Amount, s.orgs.Now())
	if err != nil {
		absenceFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, absenceOut(subject, a))
}

// GetAbsencePreview reads what an absence would meet before it is saved: the scheduled assignments
// in its way and, with org.payroll.view, a paid vacation's suggestion. It writes nothing.
func (s *Server) GetAbsencePreview(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId, params api.GetAbsencePreviewParams) {
	subject := s.absencesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	p, err := absences.GetPreview(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true},
		absences.Draft{Kind: string(params.Kind), StartsOn: params.StartsOn.Time, EndsOn: params.EndsOn.Time})
	if err != nil {
		absenceFailed(w, r, err)
		return
	}
	out := api.AbsencePreview{Assignments: make([]api.AbsenceInTheWay, 0, len(p.InTheWay))}
	var outcomes []absences.Outcome
	if s.absenceClearsShifts {
		outcomes = absences.Outcomes(subject, p.InTheWay, s.orgs.Now())
	}
	for i, a := range p.InTheWay {
		item := api.AbsenceInTheWay{Id: a.ID.Bytes,
			Date: openapi_types.Date{Time: a.Date.Time}, PointId: a.PointID.Bytes, PointName: a.PointName,
			Timezone: a.Timezone, PlannedFrom: a.PlannedFrom.Time, PlannedTo: a.PlannedTo.Time}
		// What clearing would do to each, and whether the caller may clear it, come with the
		// absence_clears_shifts feature. See docs/web/calendar.md#adding-an-absence.
		if s.absenceClearsShifts {
			clears := api.AbsenceInTheWayClearsRemoved
			if outcomes[i].Clears == shifts.ClearedMissed {
				clears = api.AbsenceInTheWayClearsMissed
			}
			may := outcomes[i].MayClear
			item.Clears, item.MayClear = &clears, &may
		}
		out.Assignments = append(out.Assignments, item)
	}
	if p.Calculated != nil {
		v := p.Calculated.StringFixed(2)
		out.CalculatedAmount = &v
	}
	writeJSON(w, http.StatusOK, out)
}
