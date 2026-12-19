package shifts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Cleared says what clearing did to an assignment in an absence's way.
type Cleared string

// What clearing does: see docs/operations/staff/absence.md#an-absence-blocks-shifts.
const (
	// ClearedMissed is an assignment whose planned start has passed: it became missed.
	ClearedMissed Cleared = "missed"
	// ClearedDeleted is an assignment not yet started: it was deleted, and its shift with its last
	// one.
	ClearedDeleted Cleared = "deleted"
	// ClearedNothing is an assignment no longer scheduled or no longer there when clearing came to
	// it.
	ClearedNothing Cleared = ""
)

// ClearFor is what clearing will do to a scheduled assignment planned to start at plannedFrom:
// one whose planned start has passed — the one in progress and any earlier one — becomes missed,
// one not yet started is deleted. Planned times are instants, so the point's timezone needs no
// conversion.
func ClearFor(plannedFrom, now time.Time) Cleared {
	if now.Before(plannedFrom) {
		return ClearedDeleted
	}
	return ClearedMissed
}

// Clear clears a scheduled assignment at the point for an absence of its employee, inside the
// caller's transaction, and records the change in its audit record. The caller checks
// point.shifts.edit at the point. See docs/operations/staff/absence.md#an-absence-blocks-shifts.
func Clear(ctx context.Context, tx pgx.Tx, change *audit.Change, pointID, id pgtype.UUID,
	now time.Time) (Cleared, error) {
	q := db.New(tx)
	a, err := q.AssignmentForRecord(ctx, db.AssignmentForRecordParams{ID: id, PointID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ClearedNothing, nil
	}
	if err != nil {
		return ClearedNothing, fmt.Errorf("shifts: find the assignment: %w", err)
	}
	if a.Status != StatusScheduled {
		return ClearedNothing, nil
	}
	at := pgtype.Timestamptz{Time: now, Valid: true}
	if ClearFor(a.PlannedFrom.Time, now) == ClearedMissed {
		if err := q.RecordAssignment(ctx, db.RecordAssignmentParams{ID: id, Status: StatusMissed,
			Now: at}); err != nil {
			return ClearedNothing, fmt.Errorf("shifts: mark the assignment missed: %w", err)
		}
		if err := change.Updated("shift_assignments", id,
			fields(a.Status, timeOrNil(a.ActualFrom), timeOrNil(a.ActualTo), a.Late, a.LeftEarly),
			fields(StatusMissed, nil, nil, false, false)); err != nil {
			return ClearedNothing, err
		}
		return ClearedMissed, nil
	}
	s, err := q.ShiftAssignmentForUpdate(ctx, db.ShiftAssignmentForUpdateParams{ID: id, PointID: pointID})
	if err != nil {
		return ClearedNothing, fmt.Errorf("shifts: lock the shift: %w", err)
	}
	if err := q.DeleteShiftAssignment(ctx, id); err != nil {
		return ClearedNothing, fmt.Errorf("shifts: delete the assignment: %w", err)
	}
	change.Deleted("shift_assignments", id, audit.Fields{"shift_id": s.ShiftID, "employee_id": s.EmployeeID,
		"role_id": s.RoleID, "planned_from": s.PlannedFrom.Time, "planned_to": s.PlannedTo.Time})
	left, err := q.ShiftAssignmentsLeft(ctx, s.ShiftID)
	if err != nil {
		return ClearedNothing, fmt.Errorf("shifts: count the shift's assignments: %w", err)
	}
	if left == 0 {
		if err := q.DeleteShift(ctx, s.ShiftID); err != nil {
			return ClearedNothing, fmt.Errorf("shifts: delete the shift: %w", err)
		}
		change.Deleted("shifts", s.ShiftID, audit.Fields{"point_id": pointID, "date": s.Date.Time.Format(time.DateOnly),
			"starts_at": s.ShiftStartsAt.Time, "ends_at": s.ShiftEndsAt.Time})
		return ClearedDeleted, nil
	}
	times, err := q.RecalculateShift(ctx, db.RecalculateShiftParams{ID: s.ShiftID, Now: at})
	if err != nil {
		return ClearedNothing, fmt.Errorf("shifts: recalculate the shift: %w", err)
	}
	return ClearedDeleted, recorded(change, s.ShiftID, s.ShiftStartsAt, s.ShiftEndsAt, times)
}
