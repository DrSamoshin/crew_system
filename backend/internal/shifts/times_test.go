package shifts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func changeTimes(t *testing.T, pool *pgxpool.Pool, point string, a Assignment, from, to string,
	at time.Time) (Assignment, error) {
	t.Helper()
	return ChangeTimes(context.Background(), pool, subject(t, pool, uManager), uuid(t, point), a.ID, from, to, false, at)
}

// plan reads an assignment's planned times as stored.
func plan(t *testing.T, pool *pgxpool.Pool, a Assignment) (from, to time.Time) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), `SELECT planned_from, planned_to FROM shift_assignments WHERE id = $1`,
		a.ID).Scan(&from, &to); err != nil {
		t.Fatalf("read the assignment: %v", err)
	}
	return from, to
}

func TestNewTimesAreSavedInOneOperationAndTheShiftFollows(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "15:00"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "09:00", To: "12:00"}); err != nil {
		t.Fatal(err)
	}
	moved, err := changeTimes(t, pool, p1, a, "10:00", "18:00", now)
	if err != nil {
		t.Fatalf("ChangeTimes: %v", err)
	}
	// Monday in Vilnius, UTC+2 in winter. The same assignment, never a new one.
	wantFrom, wantTo := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC), time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)
	if moved.ID != a.ID || moved.ShiftID != a.ShiftID || moved.RoleID != a.RoleID ||
		!moved.PlannedFrom.Equal(wantFrom) || !moved.PlannedTo.Equal(wantTo) {
		t.Errorf("moved = %+v", moved)
	}
	if from, to := plan(t, pool, a); !from.Equal(wantFrom) || !to.Equal(wantTo) {
		t.Errorf("stored %v–%v, want %v–%v", from, to, wantFrom, wantTo)
	}
	// The shift runs from Vera's 09:00 to Anna's new 18:00.
	from, to, ok := shiftTimes(t, pool, p1, day(14))
	if !ok || !from.Equal(time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)) || !to.Equal(wantTo) {
		t.Errorf("shift %v–%v (%v), want 09:00–18:00 in Vilnius", from, to, ok)
	}
	// One audit record holding the assignment's old and new times and the shift's.
	var records, cancels, assigns int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND payload->'before' ? ('shift_assignments/' || $2::uuid::text)
		AND payload->'after' ? ('shift_assignments/' || $2::uuid::text)
		AND payload->'after' ? ('shifts/' || $3::uuid::text)`, ActionChangeTimes, a.ID, a.ShiftID).Scan(&records); err != nil ||
		records != 1 {
		t.Errorf("records of the change: %d, %v; want one", records, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE action = $1), count(*) FILTER (WHERE action = $2)
		FROM audit_records`, ActionCancel, ActionAssign).Scan(&cancels, &assigns); err != nil || cancels != 0 || assigns != 2 {
		t.Errorf("cancels %d, assigns %d, %v; want no cancel and no new assignment", cancels, assigns, err)
	}
}

func TestTimesPastMidnightBelongToTheShiftsDay(t *testing.T) {
	pool := fixture(t)
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "15:00"})
	if err != nil {
		t.Fatal(err)
	}
	moved, err := changeTimes(t, pool, p1, a, "20:00", "02:00", now)
	if err != nil {
		t.Fatalf("ChangeTimes: %v", err)
	}
	if !moved.PlannedTo.Equal(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("ends %v, want Tuesday 02:00 in Vilnius", moved.PlannedTo)
	}
	if _, _, ok := shiftTimes(t, pool, p1, day(15)); ok {
		t.Error("a shift on Tuesday: the time belongs to Monday")
	}
}

func TestTimesChangeOnlyUntilThePlannedStart(t *testing.T) {
	pool := fixture(t)
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "15:00"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := changeTimes(t, pool, p1, a, "10:00", "16:00", a.PlannedFrom); !errors.Is(err, ErrStarted) {
		t.Errorf("at the planned start: error %v, want %v", err, ErrStarted)
	}
	// 07:59 in Vilnius, a minute before the start: a later start moves, one already past does not.
	before := a.PlannedFrom.Add(-time.Minute)
	if _, err := changeTimes(t, pool, p1, a, "07:00", "16:00", before); !errors.Is(err, ErrStartPast) {
		t.Errorf("to a start already past: error %v, want %v", err, ErrStartPast)
	}
	if _, err := changeTimes(t, pool, p1, a, "07:59", "16:00", before); !errors.Is(err, ErrStartPast) {
		t.Errorf("to a start now: error %v, want %v", err, ErrStartPast)
	}
	if from, _ := plan(t, pool, a); !from.Equal(a.PlannedFrom) {
		t.Errorf("a refused move changed the start to %v", from)
	}
	if _, err := changeTimes(t, pool, p1, a, "10:00", "16:00", before); err != nil {
		t.Errorf("a minute before the start, to a later one: %v", err)
	}
}

func TestNewTimesPassEveryCheckOfANewAssignment(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// Vera at P1 on Monday 08:00–12:00, and at P2 on the same day 13:00–15:00.
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "08:00", To: "12:00"}); err != nil {
		t.Fatal(err)
	}
	a, err := assign(t, pool, p2, day(14), Request{EmployeeID: uuid(t, vera), From: "13:00", To: "15:00"})
	if err != nil {
		t.Fatal(err)
	}
	unchanged := func(name string) {
		t.Helper()
		if from, to := plan(t, pool, a); !from.Equal(a.PlannedFrom) || !to.Equal(a.PlannedTo) {
			t.Errorf("%s: the assignment moved to %v–%v", name, from, to)
		}
		if from, to, ok := shiftTimes(t, pool, p2, day(14)); !ok || !from.Equal(a.PlannedFrom) || !to.Equal(a.PlannedTo) {
			t.Errorf("%s: the shift moved to %v–%v (%v)", name, from, to, ok)
		}
	}

	// Overlap with another assignment of the employee at another point, named.
	_, err = changeTimes(t, pool, p2, a, "11:00", "15:00", now)
	if !errors.Is(err, ErrOverlap) || !strings.HasSuffix(err.Error(), "P1 on 2026-12-14, 08:00–12:00") {
		t.Errorf("overlap: error %v, want the other assignment named", err)
	}
	unchanged("overlap")
	// Its own old time does not stand in its way.
	if _, err := changeTimes(t, pool, p2, a, "14:00", "16:00", now); err != nil {
		t.Errorf("over its own old time: %v", err)
	}
	if _, err := changeTimes(t, pool, p2, a, "13:00", "15:00", now); err != nil {
		t.Fatalf("back: %v", err)
	}
	// A malformed time.
	if _, err := changeTimes(t, pool, p2, a, "25:00", "15:00", now); !errors.Is(err, ErrTime) {
		t.Errorf("malformed: error %v, want %v", err, ErrTime)
	}
	if _, err := changeTimes(t, pool, p2, a, "", "", now); !errors.Is(err, ErrTime) {
		t.Errorf("missing: error %v, want %v", err, ErrTime)
	}
	unchanged("time")

	// The salary hours, placed in the point's timezone.
	salaried(t, pool, map[int][2]string{1: {"16:00", "18:00"}})
	_, err = changeTimes(t, pool, p2, a, "13:00", "17:00", now)
	if !errors.Is(err, ErrSalaryHours) || !strings.HasSuffix(err.Error(), "Head on 2026-12-14, 16:00–18:00") {
		t.Errorf("salary hours: error %v, want them named", err)
	}
	unchanged("salary hours")

	// An absence on the day.
	if _, err := pool.Exec(ctx, `INSERT INTO absences (id, employee_id, kind, starts_on, ends_on, created_by,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 'sick_leave', '2026-12-14', '2026-12-14', $2, now(), now())`,
		vera, uManager); err != nil {
		t.Fatal(err)
	}
	if _, err := changeTimes(t, pool, p2, a, "13:00", "14:00", now); !errors.Is(err, ErrAbsence) {
		t.Errorf("absent: error %v, want %v", err, ErrAbsence)
	}
	unchanged("absence")
	if _, err := pool.Exec(ctx, `DELETE FROM absences`); err != nil {
		t.Fatal(err)
	}

	// The role no longer valid on the day: it ended the day before.
	if _, err := pool.Exec(ctx, `UPDATE employee_roles SET ends_on = '2026-12-13' WHERE employee_id = $1
		AND role_id = $2`, vera, cleaner); err != nil {
		t.Fatal(err)
	}
	if _, err := changeTimes(t, pool, p2, a, "13:00", "14:00", now); !errors.Is(err, ErrRole) {
		t.Errorf("the role ended: error %v, want %v", err, ErrRole)
	}
	unchanged("role")
	if _, err := pool.Exec(ctx, `UPDATE employee_roles SET ends_on = NULL WHERE employee_id = $1 AND role_id = $2`,
		vera, cleaner); err != nil {
		t.Fatal(err)
	}

	// The point closed on the day.
	if _, err := pool.Exec(ctx, `UPDATE points SET closes_on = '2026-12-14' WHERE id = $1`, p2); err != nil {
		t.Fatal(err)
	}
	if _, err := changeTimes(t, pool, p2, a, "13:00", "14:00", now); !errors.Is(err, ErrClosed) {
		t.Errorf("closed: error %v, want %v", err, ErrClosed)
	}
	unchanged("closed")
}

func TestTimesChangeOnlyAtItsPointWithTheRight(t *testing.T) {
	pool := fixture(t)
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := changeTimes(t, pool, p2, a, "10:00", "12:00", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("at another point: error %v, want %v", err, access.ErrNotFound)
	}
	_, err = ChangeTimes(context.Background(), pool, subject(t, pool, uOther), uuid(t, p1), a.ID, "10:00", "12:00", false, now)
	if !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with no right: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestAMissedAssignmentMovesOnADayOfAbsence(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "15:00"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO absences (id, employee_id, kind, starts_on, ends_on, created_by,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 'sick_leave', '2026-12-14', '2026-12-14', $2, now(), now())`,
		anna, uManager); err != nil {
		t.Fatal(err)
	}
	if _, err := changeTimes(t, pool, p1, a, "09:00", "15:00", now); !errors.Is(err, ErrAbsence) {
		t.Errorf("scheduled: error %v, want %v", err, ErrAbsence)
	}
	// Only a missed assignment may lie inside an absence.
	if _, err := pool.Exec(ctx, `UPDATE shift_assignments SET status = 'missed' WHERE id = $1`, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := changeTimes(t, pool, p1, a, "09:00", "15:00", now); err != nil {
		t.Errorf("missed: %v", err)
	}
}
