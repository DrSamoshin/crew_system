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

// ActionRecord is the operationId of recording what happened on an assignment.
const ActionRecord = "recordShiftAssignment"

// The statuses of an assignment.
const (
	StatusScheduled = "scheduled"
	StatusMissed    = "missed"
)

// Errors of recording what happened. The server answers ErrRecord 400 and ErrNotYet 409.
var (
	// ErrRecord is returned for a missed assignment with times or marks, an end not after the
	// start, late without a later actual start or left early without an earlier actual end.
	ErrRecord = errors.New("shifts: a missed assignment has no times or marks; late needs a later actual start, left early an earlier actual end; the end is after the start")
	// ErrNotYet is returned before the shift's day in the point's timezone.
	ErrNotYet = errors.New("shifts: what happened is recorded on the day of the shift or later")
)

// Record is what happened on an assignment; nil actual times read as the planned ones.
type Record struct {
	Missed     bool
	ActualFrom *time.Time
	ActualTo   *time.Time
	Late       bool
	LeftEarly  bool
}

// Recorded is an assignment with what happened.
type Recorded struct {
	ID, EmployeeID, RoleID pgtype.UUID
	PlannedFrom, PlannedTo time.Time
	Record
	Status string
}

// Worked is the time worked: zero when missed, otherwise from the actual times, a missing one
// read as planned. See docs/operations/staff/shifts.md#shift_assignments.
func (r Recorded) Worked() time.Duration {
	if r.Status == StatusMissed {
		return 0
	}
	from, to := r.PlannedFrom, r.PlannedTo
	if r.ActualFrom != nil {
		from = *r.ActualFrom
	}
	if r.ActualTo != nil {
		to = *r.ActualTo
	}
	return to.Sub(from)
}

// check applies the rules of what happened to an assignment planned from–to.
func (rec Record) check(plannedFrom, plannedTo time.Time) error {
	if rec.Missed {
		if rec.ActualFrom != nil || rec.ActualTo != nil || rec.Late || rec.LeftEarly {
			return ErrRecord
		}
		return nil
	}
	from, to := plannedFrom, plannedTo
	if rec.ActualFrom != nil {
		from = *rec.ActualFrom
	}
	if rec.ActualTo != nil {
		to = *rec.ActualTo
	}
	if !to.After(from) {
		return ErrRecord
	}
	if rec.Late && (rec.ActualFrom == nil || !rec.ActualFrom.After(plannedFrom)) {
		return ErrRecord
	}
	if rec.LeftEarly && (rec.ActualTo == nil || !rec.ActualTo.Before(plannedTo)) {
		return ErrRecord
	}
	return nil
}

func tsOrNull(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func timeOrNil(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// value is a time for the audit record: null when absent.
func value(t *time.Time) any {
	if t == nil {
		return nil
	}
	return *t
}

func fields(status string, from, to *time.Time, late, leftEarly bool) audit.Fields {
	return audit.Fields{"status": status, "actual_from": value(from), "actual_to": value(to), "late": late,
		"left_early": leftEarly}
}

// RecordWhat records what happened on an assignment, replacing what was recorded: missed, or the
// actual times with late and left early. It needs point.shifts.edit at the point and is allowed
// only on the shift's day in the point's timezone or later. Only a missed assignment may lie on a
// day of the employee's absence. It is recorded in the audit log.
// See docs/operations/staff/shifts.md#shift_assignments.
func RecordWhat(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, id pgtype.UUID, rec Record,
	now time.Time) (Recorded, error) {
	g, err := s.Can(access.PointShiftsEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Recorded{}, err
	}
	request := map[string]any{"point_id": pointID, "assignment_id": id, "missed": rec.Missed, "late": rec.Late,
		"left_early": rec.LeftEarly}
	if rec.ActualFrom != nil {
		request["actual_from"] = *rec.ActualFrom
	}
	if rec.ActualTo != nil {
		request["actual_to"] = *rec.ActualTo
	}
	op := audit.Operation{Action: ActionRecord, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
	var out Recorded
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		p, err := q.PointForShift(ctx, db.PointForShiftParams{OrgID: s.OrgID, ID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("shifts: find the point: %w", err)
		}
		a, err := q.AssignmentForRecord(ctx, db.AssignmentForRecordParams{ID: id, PointID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("shifts: find the assignment: %w", err)
		}
		loc, err := time.LoadLocation(p.Timezone)
		if err != nil {
			return fmt.Errorf("shifts: the point's timezone: %w", err)
		}
		y, m, d := now.In(loc).Date()
		if time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Before(a.Date.Time) {
			return ErrNotYet
		}
		if err := rec.check(a.PlannedFrom.Time, a.PlannedTo.Time); err != nil {
			return err
		}
		status := StatusScheduled
		if rec.Missed {
			status = StatusMissed
		} else if err := absent(ctx, q, a.EmployeeID, a.Date.Time); err != nil {
			// A missed assignment turned back to scheduled must not lie inside an absence.
			return err
		}
		if err := q.RecordAssignment(ctx, db.RecordAssignmentParams{ID: id, ActualFrom: tsOrNull(rec.ActualFrom),
			ActualTo: tsOrNull(rec.ActualTo), Status: status, Late: rec.Late, LeftEarly: rec.LeftEarly,
			Now: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
			return fmt.Errorf("shifts: record: %w", err)
		}
		change.Target("shift_assignments", id)
		if err := change.Updated("shift_assignments", id,
			fields(a.Status, timeOrNil(a.ActualFrom), timeOrNil(a.ActualTo), a.Late, a.LeftEarly),
			fields(status, rec.ActualFrom, rec.ActualTo, rec.Late, rec.LeftEarly)); err != nil {
			return err
		}
		out = Recorded{ID: id, EmployeeID: a.EmployeeID, RoleID: a.RoleID, PlannedFrom: a.PlannedFrom.Time,
			PlannedTo: a.PlannedTo.Time, Record: rec, Status: status}
		return nil
	})
	if err != nil {
		return Recorded{}, err
	}
	return out, nil
}
