package server

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/absences"
	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/calendar"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// calendarMonth returns the subject for the calendar endpoints and the month asked for: 404 while
// the feature is off, 400 for a month that is not YYYY-MM.
func (s *Server) calendarMonth(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	month string) (*access.Subject, int, time.Month) {
	subject := s.calendarSubject(w, r, orgID)
	if subject == nil {
		return nil, 0, 0
	}
	year, m, err := payroll.ParseMonth(month)
	if err != nil {
		failed(w, r, err)
		return nil, 0, 0
	}
	return subject, year, m
}

// GetEmployeeCalendar reads an employee's calendar for a month.
func (s *Server) GetEmployeeCalendar(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	employeeID api.EmployeeId, params api.GetEmployeeCalendarParams) {
	subject, year, month := s.calendarMonth(w, r, orgID, params.Month)
	if subject == nil {
		return
	}
	m, err := calendar.Get(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: employeeID, Valid: true}, year,
		month, s.shiftsEveryPay)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, calendarOut(m))
}

// GetMyCalendar reads the user's own calendar for a month.
func (s *Server) GetMyCalendar(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.GetMyCalendarParams) {
	subject, year, month := s.calendarMonth(w, r, orgID, params.Month)
	if subject == nil {
		return
	}
	m, err := calendar.Mine(r.Context(), s.orgs.Pool, subject, year, month, s.shiftsEveryPay)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, calendarOut(m))
}

func calendarOut(m calendar.Month) api.EmployeeCalendar {
	out := api.EmployeeCalendar{EmployeeId: m.EmployeeID.Bytes, Name: m.Name, Month: monthText(m.Year, m.Month),
		SalaryDays: make([]api.CalendarSalaryDay, 0, len(m.SalaryDays)),
		Shifts:     make([]api.CalendarShift, 0, len(m.Shifts)), Absences: make([]api.Absence, 0, len(m.Absences)),
		Events: make([]api.CalendarEvent, 0, len(m.Events))}
	for _, d := range m.SalaryDays {
		out.SalaryDays = append(out.SalaryDays, api.CalendarSalaryDay{Date: openapi_types.Date{Time: d.Date},
			RoleId: d.RoleID.Bytes, RoleName: d.RoleName, StartsAt: d.StartsAt, EndsAt: d.EndsAt})
	}
	for _, sh := range m.Shifts {
		out.Shifts = append(out.Shifts, api.CalendarShift{Id: sh.ID.Bytes, Date: openapi_types.Date{Time: sh.Date},
			PointId: sh.PointID.Bytes, PointName: sh.PointName, Timezone: sh.Timezone, RoleId: sh.RoleID.Bytes,
			RoleName: sh.RoleName, PlannedFrom: sh.PlannedFrom, PlannedTo: sh.PlannedTo, ActualFrom: sh.ActualFrom,
			ActualTo: sh.ActualTo, Status: api.CalendarShiftStatus(sh.Status), Late: sh.Late, LeftEarly: sh.LeftEarly,
			Minutes: int(sh.Worked() / time.Minute), Amount: fixedOf(sh.Amount)})
		if sh.PayForm != "" {
			form := api.CalendarShiftPayForm(sh.PayForm)
			out.Shifts[len(out.Shifts)-1].PayForm = &form
		}
	}
	for _, a := range m.Absences {
		out.Absences = append(out.Absences, absenceWith(absences.Absence{ID: a.ID, EmployeeID: m.EmployeeID,
			Draft: absences.Draft{Kind: a.Kind, StartsOn: a.StartsOn, EndsOn: a.EndsOn}, Amount: a.Amount,
			Calculated: a.Calculated}, a.Shown))
	}
	for _, e := range m.Events {
		x := api.CalendarEvent{Id: e.ID.Bytes, Name: e.Name, StartsAt: e.StartsAt, EndsAt: e.EndsAt}
		if e.Address != "" {
			address := e.Address
			x.Address = &address
		}
		if e.Participants != nil {
			ids := make([]openapi_types.UUID, 0, len(e.Participants))
			for _, p := range e.Participants {
				ids = append(ids, p.Bytes)
			}
			x.Participants = &ids
		}
		out.Events = append(out.Events, x)
	}
	return out
}
