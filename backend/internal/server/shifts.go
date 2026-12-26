package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/points"
	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
	"github.com/DrSamoshin/crew_system/backend/internal/staff"
)

// WithShifts turns the shifts endpoints on; without it they answer 404. It is given only while the
// shifts flag is on, and needs the organisation endpoints (WithOrgs), which authenticate the
// request.
func (s *Server) WithShifts() *Server {
	s.shifts = true
	return s
}

// WithScheduleDetails turns on the schedule_details feature in the shifts endpoints: changing a
// future shift's times, and the week carrying the events, the absences' kinds and the hourly rates.
// Without it changing times answers 404, and the week is as before. It needs the
// shifts endpoints (WithShifts). See docs/operations/staff/shifts.md#shift_assignments and
// docs/web/schedule.md.
func (s *Server) WithScheduleDetails() *Server {
	s.scheduleDetails = true
	return s
}

// WithScheduleAllPoints turns on the schedule_all_points feature in the shifts endpoints: the week
// of every point where the user holds shifts, in one list of employees. Without it that read answers
// 404. It needs the shifts endpoints (WithShifts). See docs/web/schedule.md#all-points.
func (s *Server) WithScheduleAllPoints() *Server {
	s.scheduleAllPoints = true
	return s
}

// WithScheduleOneRole turns on the schedule_one_role feature in the shifts endpoints: each role of a
// week's row carries the days of the week it is held at the point. Without it the weeks are as
// before. It needs the shifts endpoints (WithShifts). See docs/web/schedule.md#one-role.
func (s *Server) WithScheduleOneRole() *Server {
	s.scheduleOneRole = true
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
	failed(w, r, err)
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
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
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
		failed(w, r, shifts.ErrTime)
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

// ChangeShiftTimes moves a future assignment to new planned times in one step.
func (s *Server) ChangeShiftTimes(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	assignmentID openapi_types.UUID) {
	if !s.scheduleDetails {
		notFound(w, r)
		return
	}
	subject := s.shiftsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.ShiftTimes
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	a, err := shifts.ChangeTimes(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: assignmentID, Valid: true}, body.From, body.To, s.orgs.Now())
	if err != nil {
		shiftFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.ShiftAssignment{Id: a.ID.Bytes, ShiftId: a.ShiftID.Bytes,
		EmployeeId: a.EmployeeID.Bytes, RoleId: a.RoleID.Bytes, PlannedFrom: a.PlannedFrom, PlannedTo: a.PlannedTo})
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
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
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

// ListSchedulePoints lists the points where the user holds shifts.
func (s *Server) ListSchedulePoints(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.shiftsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := points.WithShifts(r.Context(), s.orgs.Pool, subject, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.SchedulePoint, 0, len(list))
	for _, p := range list {
		out = append(out, api.SchedulePoint{Id: p.ID.Bytes, Name: p.Name, Timezone: p.Timezone})
	}
	writeJSON(w, http.StatusOK, out)
}

// GetOrgWeek reads the week of every point where the user holds shifts, in one list of employees:
// 404 while the schedule_all_points feature is off.
func (s *Server) GetOrgWeek(w http.ResponseWriter, r *http.Request, orgID api.OrgId, params api.GetOrgWeekParams) {
	if !s.scheduleAllPoints {
		notFound(w, r)
		return
	}
	subject := s.shiftsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	out, err := s.readOrgWeek(r.Context(), subject, params.Week.Time, params.Timezone)
	if err != nil {
		shiftFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readOrgWeek is what getOrgWeek answers; Claude's get_schedule of all points answers the same.
func (s *Server) readOrgWeek(ctx context.Context, subject *access.Subject, monday time.Time,
	timezone string) (api.OrgWeek, error) {
	week, err := shifts.GetOrgWeek(ctx, s.orgs.Pool, subject, monday, timezone, s.orgs.Now())
	if err != nil {
		return api.OrgWeek{}, err
	}
	out := api.OrgWeek{Points: make([]api.OrgWeekPoint, 0, len(week.Points)),
		Employees:   make([]api.OrgWeekEmployee, 0, len(week.Employees)),
		Assignments: make([]api.OrgWeekAssignment, 0, len(week.Assignments)),
		Absences:    make([]api.WeekAbsence, 0, len(week.Absences))}
	for _, p := range week.Points {
		x := api.OrgWeekPoint{Id: p.ID.Bytes, Name: p.Name, Timezone: p.Timezone, Days: make([]api.OrgWeekPointDay, 0, 7)}
		for _, d := range p.Days {
			day := api.OrgWeekPointDay{Date: openapi_types.Date{Time: d.Date}}
			if d.Hours != nil {
				day.Hours = &api.DayHours{Open: d.Hours.Open, Close: d.Hours.Close}
			}
			x.Days = append(x.Days, day)
		}
		out.Points = append(out.Points, x)
	}
	for _, e := range week.Employees {
		x := api.OrgWeekEmployee{Id: e.ID.Bytes, Name: e.Name, Points: make([]api.OrgWeekEmployeePoint, 0, len(e.Points)),
			Days: make([]api.OrgWeekAssignDay, 0, len(e.Days))}
		for _, p := range e.Points {
			roles := make([]api.WeekRole, 0, len(p.Roles))
			for _, role := range p.Roles {
				roles = append(roles, weekRoleToAPI(role, s.scheduleOneRole))
			}
			x.Points = append(x.Points, api.OrgWeekEmployeePoint{PointId: p.PointID.Bytes, Roles: roles})
		}
		for _, d := range e.Days {
			day := api.OrgWeekAssignDay{Date: openapi_types.Date{Time: d.Date},
				Points: make([]api.OrgWeekAssignPoint, 0, len(d.Points))}
			if d.PointID.Valid {
				id := openapi_types.UUID(d.PointID.Bytes)
				day.PointId = &id
			}
			for _, o := range d.Points {
				offer := api.OrgWeekAssignPoint{PointId: o.PointID.Bytes}
				if o.RoleID.Valid {
					id := openapi_types.UUID(o.RoleID.Bytes)
					offer.RoleId = &id
				}
				day.Points = append(day.Points, offer)
			}
			x.Days = append(x.Days, day)
		}
		out.Employees = append(out.Employees, x)
	}
	for _, a := range week.Assignments {
		out.Assignments = append(out.Assignments, api.OrgWeekAssignment{Id: a.ID.Bytes, PointId: a.PointID.Bytes,
			Date: openapi_types.Date{Time: a.Date}, EmployeeId: a.EmployeeID.Bytes, RoleId: a.RoleID.Bytes,
			RoleName: a.RoleName, PlannedFrom: a.PlannedFrom, PlannedTo: a.PlannedTo, ActualFrom: a.ActualFrom,
			ActualTo: a.ActualTo, Status: api.OrgWeekAssignmentStatus(a.Status), Late: a.Late, LeftEarly: a.LeftEarly,
			Minutes: int(a.Worked() / time.Minute)})
	}
	// Absences are shown only while the absences feature is on.
	for _, a := range week.Absences {
		if !s.absences {
			break
		}
		x := api.WeekAbsence{EmployeeId: a.EmployeeID.Bytes,
			StartsOn: openapi_types.Date{Time: a.StartsOn}, EndsOn: openapi_types.Date{Time: a.EndsOn}}
		if a.Kind != "" {
			kind := api.WeekAbsenceKind(a.Kind)
			x.Kind = &kind
		}
		out.Absences = append(out.Absences, x)
	}
	// Events come only while the calendar feature, whose events they are, is on.
	if s.calendar {
		events := make([]api.WeekEvent, 0, len(week.Events))
		for _, e := range week.Events {
			events = append(events, api.WeekEvent{EmployeeId: e.EmployeeID.Bytes, Name: e.Name, StartsAt: e.StartsAt,
				EndsAt: e.EndsAt})
		}
		out.Events = &events
	}
	return out, nil
}

// GetPointWeek reads a point's week as the schedule grid shows it.
func (s *Server) GetPointWeek(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	params api.GetPointWeekParams) {
	subject := s.shiftsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	out, err := s.readPointWeek(r.Context(), subject, pgtype.UUID{Bytes: pointID, Valid: true}, params.Week.Time)
	if err != nil {
		shiftFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readPointWeek is what getPointWeek answers; Claude's get_schedule of one point answers the same.
func (s *Server) readPointWeek(ctx context.Context, subject *access.Subject, pointID pgtype.UUID,
	monday time.Time) (api.PointWeek, error) {
	week, err := shifts.GetWeek(ctx, s.orgs.Pool, subject, pointID, monday, s.scheduleDetails)
	if err != nil {
		return api.PointWeek{}, err
	}
	out := api.PointWeek{Name: week.PointName, Timezone: week.Timezone, Days: make([]api.WeekDay, 0, 7), Employees: make([]api.WeekEmployee, 0, len(week.Employees)),
		Assignments: make([]api.WeekAssignment, 0, len(week.Assignments)),
		Absences:    make([]api.WeekAbsence, 0, len(week.Absences))}
	// Absences are shown only while the absences feature is on.
	for _, a := range week.Absences {
		if !s.absences {
			break
		}
		x := api.WeekAbsence{EmployeeId: a.EmployeeID.Bytes,
			StartsOn: openapi_types.Date{Time: a.StartsOn}, EndsOn: openapi_types.Date{Time: a.EndsOn}}
		if a.Kind != "" {
			kind := api.WeekAbsenceKind(a.Kind)
			x.Kind = &kind
		}
		out.Absences = append(out.Absences, x)
	}
	// Events come only with the schedule's details (the schedule_details feature), and while the
	// calendar feature, whose events they are, is on.
	if week.Events != nil && s.calendar {
		events := make([]api.WeekEvent, 0, len(week.Events))
		for _, e := range week.Events {
			events = append(events, api.WeekEvent{EmployeeId: e.EmployeeID.Bytes, Name: e.Name, StartsAt: e.StartsAt,
				EndsAt: e.EndsAt})
		}
		out.Events = &events
	}
	for _, d := range week.Days {
		day := api.WeekDay{Date: openapi_types.Date{Time: d.Date}}
		if d.Hours != nil {
			day.Hours = &api.DayHours{Open: d.Hours.Open, Close: d.Hours.Close}
		}
		if d.Shift != nil {
			day.Shift = &api.WeekShift{Id: d.Shift.ID.Bytes, StartsAt: d.Shift.StartsAt, EndsAt: d.Shift.EndsAt}
		}
		out.Days = append(out.Days, day)
	}
	for _, e := range week.Employees {
		x := api.WeekEmployee{Id: e.ID.Bytes, Name: e.Name, Roles: make([]api.WeekRole, 0, len(e.Roles))}
		for _, role := range e.Roles {
			x.Roles = append(x.Roles, weekRoleToAPI(role, s.scheduleOneRole))
		}
		if e.Suggested != nil {
			suggested := make([]api.WeekSuggestedRole, 0, len(e.Suggested))
			for _, sg := range e.Suggested {
				suggested = append(suggested, api.WeekSuggestedRole{Date: openapi_types.Date{Time: sg.Date},
					RoleId: sg.RoleID.Bytes})
			}
			x.SuggestedRoles = &suggested
		}
		out.Employees = append(out.Employees, x)
	}
	for _, a := range week.Assignments {
		x := api.WeekAssignment{Id: a.ID.Bytes,
			Date: openapi_types.Date{Time: a.Date}, EmployeeId: a.EmployeeID.Bytes, RoleId: a.RoleID.Bytes,
			RoleName: a.RoleName, PlannedFrom: a.PlannedFrom, PlannedTo: a.PlannedTo, ActualFrom: a.ActualFrom,
			ActualTo: a.ActualTo, Status: api.WeekAssignmentStatus(a.Status), Late: a.Late, LeftEarly: a.LeftEarly,
			Minutes: int(a.Worked() / time.Minute)}
		out.Assignments = append(out.Assignments, x)
	}
	return out, nil
}

// weekRoleToAPI answers a role of a week's row, with its hourly rate and pay when the week carries
// them, and with the schedule's choice of one role (`dates`) the days it is held.
func weekRoleToAPI(role shifts.WeekRole, dates bool) api.WeekRole {
	wr := api.WeekRole{Id: role.ID.Bytes, Name: role.Name}
	if dates {
		days := make([]openapi_types.Date, 0, len(role.Dates))
		for _, d := range role.Dates {
			days = append(days, openapi_types.Date{Time: d})
		}
		wr.Dates = &days
	}
	if role.HourlyRate != nil {
		v := role.HourlyRate.StringFixed(2)
		wr.HourlyRate = &v
	}
	if role.Pay != nil {
		wr.Pay = payToAPI(&staff.Pay{Salary: role.Pay.Salary, HourlyRate: role.Pay.HourlyRate,
			ShiftRate: role.Pay.ShiftRate})
	}
	return wr
}
