// Package shifts holds a point's working days and the employees arranged on them: one shift per
// point per day, created with its first assignment and deleted with its last, each assignment an
// employee, a role and a time.
//
// See docs/operations/staff/shifts.md and docs/operations/staff/timesheet.md.
package shifts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/inway"
	"github.com/DrSamoshin/crew_system/backend/internal/points"
)

// The operationIds of arranging shifts, recorded as their actions.
const (
	ActionAssign = "assignShift"
	ActionCancel = "cancelShiftAssignment"
)

// Errors of arranging a shift. The server answers the first group 400, the second 409.
var (
	// ErrTime is returned for a malformed time, or no time on a day the point's hours leave closed.
	ErrTime = errors.New("shifts: a time is HH:MM; on a day the point is closed it is given")
	// ErrRole is returned when the employee holds no role valid on the day at the point — with an
	// hourly rate unless the shifts_every_pay feature is on — or holds several and none is chosen.
	ErrRole = errors.New("shifts: the employee works under a role valid on the day at the point, with an hourly rate unless any pay is put on shifts; with several such roles one is chosen")

	// ErrClosed is returned for a day on or after the point's closing date.
	ErrClosed = errors.New("shifts: the point is closed on that day")
	// ErrOverlap is returned when the employee already works at that time, at any point.
	ErrOverlap = errors.New("shifts: the employee already works at that time")
	// ErrSalaryHours is returned when the time meets the hours of the employee's salary schedule.
	ErrSalaryHours = errors.New("shifts: the time meets the employee's salary hours")
	// ErrAbsence is returned for a scheduled assignment on a day of the employee's absence; the
	// absence is named.
	ErrAbsence = errors.New("shifts: the employee is absent that day; only a missed assignment may lie inside an absence")
	// ErrStarted is returned when cancelling an assignment that has started, or changing its times:
	// what happened is recorded instead.
	ErrStarted = errors.New("shifts: only an assignment that has not started is changed or cancelled")
)

// Request is an assignment to add: the employee, the role — empty when the employee holds one
// role that may be put on the shift — and the time as HH:MM on the shift's day, both empty for the
// point's hours of that weekday. An end at or before the start runs past midnight.
type Request struct {
	EmployeeID pgtype.UUID
	RoleID     pgtype.UUID
	From, To   string
	// EveryPay is the shifts_every_pay feature, given only while its flag is on: any role valid on
	// the day at the point is put on the shift, whatever its pay, and salary hours are not checked.
	// See docs/operations/staff/shifts.md#shift_assignments.
	EveryPay bool
}

// Assignment is an employee on a shift.
type Assignment struct {
	ID          pgtype.UUID
	ShiftID     pgtype.UUID
	EmployeeID  pgtype.UUID
	RoleID      pgtype.UUID
	PlannedFrom time.Time
	PlannedTo   time.Time
}

var clock = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// at is a time of the day, HH:MM already checked, in the point's timezone.
func at(day time.Time, hhmm string, loc *time.Location) time.Time {
	t, _ := time.Parse("15:04", hhmm)
	return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, loc)
}

// period places From and To on the day in the point's timezone; time past midnight belongs to the
// day it started. See docs/operations/staff/timesheet.md#one-shift-per-point-per-day.
func period(day time.Time, from, to string, loc *time.Location) (time.Time, time.Time, error) {
	if !clock.MatchString(from) || !clock.MatchString(to) {
		return time.Time{}, time.Time{}, ErrTime
	}
	start, end := at(day, from, loc), at(day, to, loc)
	if !end.After(start) {
		end = at(day.AddDate(0, 0, 1), to, loc)
	}
	return start, end, nil
}

// defaults are the point's hours in force on the day for its weekday.
// See docs/operations/staff/timesheet.md#the-points-hours-give-the-defaults.
func defaults(ctx context.Context, q *db.Queries, pointID pgtype.UUID, day time.Time) (string, string, error) {
	rows, err := q.PointHoursOf(ctx, []pgtype.UUID{pointID})
	if err != nil {
		return "", "", fmt.Errorf("shifts: read the point's hours: %w", err)
	}
	row, ok := points.InForce(rows, day)
	if !ok {
		return "", "", ErrTime
	}
	var hours points.Hours
	if err := json.Unmarshal(row.Hours, &hours); err != nil {
		return "", "", fmt.Errorf("shifts: the point's hours: %w", err)
	}
	d, ok := hours[points.Weekdays[(int(day.Weekday())+6)%7]]
	if !ok {
		return "", "", ErrTime
	}
	return d.Open, d.Close, nil
}

// role picks the role the employee works under: the one asked for, or the only one possible.
// It must be valid on the day and reach the point, and carry an hourly rate unless everyPay — the
// shifts_every_pay feature — puts a role on a shift whatever its pay.
// See docs/operations/staff/shifts.md#shift_assignments.
func role(rows []db.EmployeeRolesOnDayRow, asked pgtype.UUID, everyPay bool) (pgtype.UUID, error) {
	var possible []pgtype.UUID
	for _, r := range rows {
		if (r.HourlyRate == "" && !everyPay) || !r.AtPoint {
			continue
		}
		if asked.Valid && r.RoleID == asked {
			return r.RoleID, nil
		}
		possible = append(possible, r.RoleID)
	}
	if !asked.Valid && len(possible) == 1 {
		return possible[0], nil
	}
	return pgtype.UUID{}, ErrRole
}

// recorded names a shift whose time the change recalculated, when it moved.
func recorded(change *audit.Change, id pgtype.UUID, startsAt, endsAt pgtype.Timestamptz,
	now db.RecalculateShiftRow) error {
	if startsAt.Time.Equal(now.StartsAt.Time) && endsAt.Time.Equal(now.EndsAt.Time) {
		return nil
	}
	return change.Updated("shifts", id, audit.Fields{"starts_at": startsAt.Time, "ends_at": endsAt.Time},
		audit.Fields{"starts_at": now.StartsAt.Time, "ends_at": now.EndsAt.Time})
}

// Overlap names what an assignment's time meets: another assignment of the employee at any point,
// or the hours of their salary. It wraps ErrOverlap or ErrSalaryHours.
type Overlap struct {
	err  error
	What string
	// With is what is met, as the answer's parameters: the other assignment (point, date, from,
	// to) or the salary hours (role, date, from, to).
	With map[string]string
}

func (o *Overlap) Error() string { return o.err.Error() + ": " + o.What }

func (o *Overlap) Unwrap() error { return o.err }

// Params are the overlap's parameters for the answer with a code: what the time meets.
func (o *Overlap) Params() map[string]any {
	if errors.Is(o.err, ErrSalaryHours) {
		return map[string]any{"salary_hours": o.With}
	}
	return map[string]any{"shift": o.With}
}

// clash refuses a time that meets another assignment of the employee, at any point of the
// organisation and around midnight included, missed ones counted, naming it; or the hours of
// their salary schedule on the shift's date, and the previous date's hours that run past
// midnight, placed in the point's timezone. The database enforces the first as well. An
// assignment whose times change is not met by itself: except names it (invalid for a new one).
// With everyPay — the shifts_every_pay feature — a salary has no hours, so only the first is
// checked. See docs/operations/staff/shifts.md#shift_assignments.
func clash(ctx context.Context, q *db.Queries, employeeID, except pgtype.UUID, day, start, end time.Time,
	loc *time.Location, everyPay bool) error {
	other, err := q.OverlappingAssignment(ctx, db.OverlappingAssignmentParams{EmployeeID: employeeID,
		PlannedFrom: pgtype.Timestamptz{Time: start, Valid: true}, PlannedTo: pgtype.Timestamptz{Time: end, Valid: true},
		ExceptID: except})
	switch {
	case err == nil:
		there, err := time.LoadLocation(other.Timezone)
		if err != nil {
			return fmt.Errorf("shifts: the other point's timezone: %w", err)
		}
		with := map[string]string{"point": other.PointName, "date": other.Date.Time.Format(time.DateOnly),
			"from": other.PlannedFrom.Time.In(there).Format("15:04"), "to": other.PlannedTo.Time.In(there).Format("15:04")}
		return &Overlap{err: ErrOverlap, With: with, What: fmt.Sprintf("%s on %s, %s–%s", with["point"],
			with["date"], with["from"], with["to"])}
	case !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("shifts: find an overlapping assignment: %w", err)
	}
	if everyPay {
		return nil
	}

	before := day.AddDate(0, 0, -1)
	rows, err := q.SalaryHoursAround(ctx, db.SalaryHoursAroundParams{EmployeeID: employeeID,
		Day: pgtype.Date{Time: day, Valid: true}, DayBefore: pgtype.Date{Time: before, Valid: true}})
	if err != nil {
		return fmt.Errorf("shifts: read the salary hours: %w", err)
	}
	for _, d := range []time.Time{before, day} {
		// 1 Monday to 7 Sunday.
		weekday := int16((int(d.Weekday())+6)%7 + 1)
		for _, r := range rows {
			if r.Weekday != weekday || d.Before(r.StartsOn.Time) || (r.EndsOn.Valid && d.After(r.EndsOn.Time)) {
				continue
			}
			from, to, err := period(d, r.StartsAt, r.EndsAt, loc)
			if err != nil {
				return fmt.Errorf("shifts: the stored salary hours %s–%s: %s", r.StartsAt, r.EndsAt, err.Error())
			}
			if from.Before(end) && start.Before(to) {
				with := map[string]string{"role": r.Name, "date": d.Format(time.DateOnly),
					"from": r.StartsAt, "to": r.EndsAt}
				return &Overlap{err: ErrSalaryHours, With: with, What: fmt.Sprintf("%s on %s, %s–%s", r.Name,
					d.Format(time.DateOnly), r.StartsAt, r.EndsAt)}
			}
		}
	}
	return nil
}

// absent refuses a scheduled assignment on a day of the employee's absence, naming the absence; a
// missed one may lie inside it. See docs/operations/staff/absence.md#an-absence-blocks-shifts.
func absent(ctx context.Context, q *db.Queries, employeeID pgtype.UUID, day time.Time) error {
	a, err := q.AbsenceOnDay(ctx, db.AbsenceOnDayParams{EmployeeID: employeeID, Day: pgtype.Date{Time: day, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("shifts: find an absence on the day: %w", err)
	}
	return inway.Absence(ErrAbsence, a.StartsOn.Time, a.EndsOn.Time)
}

func overlap(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23P01"
}

// Assign puts an employee on a point's day. It needs point.shifts.edit at the point. The shift is
// created with its first assignment and its time recalculated in the same transaction. Refused on
// or after the point's closing date and on a day of the employee's absence; allowed before the
// point opens and outside its hours. It is recorded.
func Assign(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID, day time.Time,
	r Request, now time.Time) (Assignment, error) {
	g, err := s.Can(access.PointShiftsEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Assignment{}, err
	}
	request := map[string]any{"point_id": pointID, "date": day.Format(time.DateOnly), "employee_id": r.EmployeeID}
	if r.RoleID.Valid {
		request["role_id"] = r.RoleID
	}
	if r.From != "" || r.To != "" {
		request["from"], request["to"] = r.From, r.To
	}
	op := audit.Operation{Action: ActionAssign, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
	var out Assignment
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		p, err := q.PointForShift(ctx, db.PointForShiftParams{OrgID: s.OrgID, ID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("shifts: find the point: %w", err)
		}
		if p.ClosesOn.Valid && !day.Before(p.ClosesOn.Time) {
			return ErrClosed
		}
		loc, err := time.LoadLocation(p.Timezone)
		if err != nil {
			return fmt.Errorf("shifts: the point's timezone: %w", err)
		}
		in, err := q.EmployeeInOrganisation(ctx, db.EmployeeInOrganisationParams{OrgID: s.OrgID, ID: r.EmployeeID})
		if err != nil {
			return fmt.Errorf("shifts: find the employee: %w", err)
		}
		if !in {
			return access.ErrNotFound
		}
		if err := absent(ctx, q, r.EmployeeID, day); err != nil {
			return err
		}
		rows, err := q.EmployeeRolesOnDay(ctx, db.EmployeeRolesOnDayParams{PointID: pointID, OrgID: s.OrgID,
			EmployeeID: r.EmployeeID, Day: pgtype.Date{Time: day, Valid: true}})
		if err != nil {
			return fmt.Errorf("shifts: read the employee's roles: %w", err)
		}
		roleID, err := role(rows, r.RoleID, r.EveryPay)
		if err != nil {
			return err
		}
		from, to := r.From, r.To
		if from == "" && to == "" {
			if from, to, err = defaults(ctx, q, pointID, day); err != nil {
				return err
			}
		}
		start, end, err := period(day, from, to, loc)
		if err != nil {
			return err
		}

		if err := clash(ctx, q, r.EmployeeID, pgtype.UUID{}, day, start, end, loc, r.EveryPay); err != nil {
			return err
		}

		ts := func(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
		shift, err := q.UpsertShift(ctx, db.UpsertShiftParams{PointID: pointID, Date: pgtype.Date{Time: day, Valid: true},
			StartsAt: ts(start), EndsAt: ts(end), Now: ts(now)})
		if err != nil {
			return fmt.Errorf("shifts: find or create the shift: %w", err)
		}
		id, err := q.InsertShiftAssignment(ctx, db.InsertShiftAssignmentParams{ShiftID: shift.ID,
			EmployeeID: r.EmployeeID, RoleID: roleID, PlannedFrom: ts(start), PlannedTo: ts(end),
			CreatedBy: s.UserID, Now: ts(now)})
		if overlap(err) {
			return ErrOverlap
		}
		if err != nil {
			return fmt.Errorf("shifts: assign: %w", err)
		}
		times, err := q.RecalculateShift(ctx, db.RecalculateShiftParams{ID: shift.ID, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("shifts: recalculate the shift: %w", err)
		}
		if shift.Created {
			change.Created("shifts", shift.ID, audit.Fields{"point_id": pointID, "date": day.Format(time.DateOnly),
				"starts_at": times.StartsAt.Time, "ends_at": times.EndsAt.Time})
		} else if err := recorded(change, shift.ID, shift.StartsAt, shift.EndsAt, times); err != nil {
			return err
		}
		change.Target("shift_assignments", id)
		change.Created("shift_assignments", id, audit.Fields{"shift_id": shift.ID, "employee_id": r.EmployeeID,
			"role_id": roleID, "planned_from": start, "planned_to": end, "created_by": s.UserID})
		out = Assignment{ID: id, ShiftID: shift.ID, EmployeeID: r.EmployeeID, RoleID: roleID, PlannedFrom: start,
			PlannedTo: end}
		return nil
	})
	if err != nil {
		return Assignment{}, err
	}
	return out, nil
}

// Cancel deletes an assignment that has not started, and the shift with its last one; the audit
// log keeps what it was. It needs point.shifts.edit at the point. An assignment that has started is
// recorded as missed or corrected instead. See docs/operations/staff/shifts.md#shift_assignments.
func Cancel(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, id pgtype.UUID,
	now time.Time) error {
	g, err := s.Can(access.PointShiftsEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionCancel, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "assignment_id": id}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := q.PointForShift(ctx, db.PointForShiftParams{OrgID: s.OrgID, ID: pointID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return access.ErrNotFound
			}
			return fmt.Errorf("shifts: find the point: %w", err)
		}
		a, err := q.ShiftAssignmentForUpdate(ctx, db.ShiftAssignmentForUpdateParams{ID: id, PointID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("shifts: find the assignment: %w", err)
		}
		if !now.Before(a.PlannedFrom.Time) {
			return ErrStarted
		}
		if err := q.DeleteShiftAssignment(ctx, id); err != nil {
			return fmt.Errorf("shifts: cancel: %w", err)
		}
		change.Target("shift_assignments", id)
		change.Deleted("shift_assignments", id, audit.Fields{"shift_id": a.ShiftID, "employee_id": a.EmployeeID,
			"role_id": a.RoleID, "planned_from": a.PlannedFrom.Time, "planned_to": a.PlannedTo.Time})
		left, err := q.ShiftAssignmentsLeft(ctx, a.ShiftID)
		if err != nil {
			return fmt.Errorf("shifts: count the shift's assignments: %w", err)
		}
		at := pgtype.Timestamptz{Time: now, Valid: true}
		if left == 0 {
			if err := q.DeleteShift(ctx, a.ShiftID); err != nil {
				return fmt.Errorf("shifts: delete the shift: %w", err)
			}
			change.Deleted("shifts", a.ShiftID, audit.Fields{"point_id": pointID, "date": a.Date.Time.Format(time.DateOnly),
				"starts_at": a.ShiftStartsAt.Time, "ends_at": a.ShiftEndsAt.Time})
			return nil
		}
		times, err := q.RecalculateShift(ctx, db.RecalculateShiftParams{ID: a.ShiftID, Now: at})
		if err != nil {
			return fmt.Errorf("shifts: recalculate the shift: %w", err)
		}
		return recorded(change, a.ShiftID, a.ShiftStartsAt, a.ShiftEndsAt, times)
	})
}
