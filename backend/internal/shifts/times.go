package shifts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ActionChangeTimes is the operationId of moving an assignment in advance, recorded as its action.
const ActionChangeTimes = "changeShiftTimes"

// ErrStartPast is returned when an assignment is moved to a start already past: that would write a
// plan for time that has begun, where only what happened is recorded.
var ErrStartPast = errors.New("shifts: the new start has passed; it lies in the future")

// ChangeTimes moves an assignment that has not started to new planned times on the same day, the new
// start still in the future; From and To as HH:MM in the point's timezone, an end at or before the
// start running past midnight. It
// needs point.shifts.edit at the point. One operation and one audit record, never a cancel and a
// new assignment; the shift's time is recalculated in the same transaction. The new times pass
// every check of a new assignment, and a refusal leaves the assignment and its shift as they were;
// everyPay is the shifts_every_pay feature, as in Request.
// See docs/operations/staff/shifts.md#shift_assignments.
func ChangeTimes(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, id pgtype.UUID,
	from, to string, everyPay bool, now time.Time) (Assignment, error) {
	g, err := s.Can(access.PointShiftsEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Assignment{}, err
	}
	op := audit.Operation{Action: ActionChangeTimes, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "assignment_id": id, "from": from, "to": to}}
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
		a, err := q.AssignmentForTimes(ctx, db.AssignmentForTimesParams{ID: id, PointID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("shifts: find the assignment: %w", err)
		}
		// Plans change until the planned start; from then on only what happened is recorded.
		if !now.Before(a.PlannedFrom.Time) {
			return ErrStarted
		}
		day := a.Date.Time
		if p.ClosesOn.Valid && !day.Before(p.ClosesOn.Time) {
			return ErrClosed
		}
		loc, err := time.LoadLocation(p.Timezone)
		if err != nil {
			return fmt.Errorf("shifts: the point's timezone: %w", err)
		}
		start, end, err := period(day, from, to, loc)
		if err != nil {
			return err
		}
		if !now.Before(start) {
			return ErrStartPast
		}
		if a.Status != "missed" {
			if err := absent(ctx, q, a.EmployeeID, day); err != nil {
				return err
			}
		}
		rows, err := q.EmployeeRolesOnDay(ctx, db.EmployeeRolesOnDayParams{PointID: pointID, OrgID: s.OrgID,
			EmployeeID: a.EmployeeID, Day: pgtype.Date{Time: day, Valid: true}})
		if err != nil {
			return fmt.Errorf("shifts: read the employee's roles: %w", err)
		}
		if _, err := role(rows, a.RoleID, everyPay); err != nil {
			return err
		}
		if err := clash(ctx, q, a.EmployeeID, a.ID, day, start, end, loc, everyPay); err != nil {
			return err
		}

		ts := func(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
		err = q.ChangeAssignmentTimes(ctx, db.ChangeAssignmentTimesParams{ID: a.ID, PlannedFrom: ts(start),
			PlannedTo: ts(end), Now: ts(now)})
		if overlap(err) {
			return ErrOverlap
		}
		if err != nil {
			return fmt.Errorf("shifts: change the times: %w", err)
		}
		times, err := q.RecalculateShift(ctx, db.RecalculateShiftParams{ID: a.ShiftID, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("shifts: recalculate the shift: %w", err)
		}
		change.Target("shift_assignments", a.ID)
		if err := change.Updated("shift_assignments", a.ID,
			audit.Fields{"planned_from": a.PlannedFrom.Time, "planned_to": a.PlannedTo.Time},
			audit.Fields{"planned_from": start, "planned_to": end}); err != nil {
			return err
		}
		if err := recorded(change, a.ShiftID, a.ShiftStartsAt, a.ShiftEndsAt, times); err != nil {
			return err
		}
		out = Assignment{ID: a.ID, ShiftID: a.ShiftID, EmployeeID: a.EmployeeID, RoleID: a.RoleID,
			PlannedFrom: start, PlannedTo: end}
		return nil
	})
	if err != nil {
		return Assignment{}, err
	}
	return out, nil
}
