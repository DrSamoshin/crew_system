package absences

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
)

const arranger = "00000000-0000-0000-0000-0000000000b4" // org.absences.edit and point.shifts.edit

// addArranger adds a user holding org.absences.edit and point.shifts.edit at every point, and puts
// Anna on P1 on 21 June 08:00–12:00 UTC as well, scheduled.
func addArranger(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + arranger + `', 'Ari', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000c0e2', 'org', '` + orgID + `', 'Manager', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right") VALUES
			(gen_random_uuid(), '00000000-0000-0000-0000-00000000c0e2', 'org.absences.edit'),
			(gen_random_uuid(), '00000000-0000-0000-0000-00000000c0e2', 'point.shifts.edit')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000ef0f', '` + orgID + `', '` + arranger + `', 'Ari', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000ef0f', '00000000-0000-0000-0000-00000000c0e2',
			'2026-01-01', now(), now())`,
		`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at) VALUES
			('00000000-0000-0000-0000-0000000005a3', '00000000-0000-0000-0000-00000000bf01', '2026-06-21',
			 '2026-06-21 08:00Z', '2026-06-21 12:00Z', now(), now())`,
		`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, status,
			created_by, created_at, updated_at) VALUES
			(gen_random_uuid(), '00000000-0000-0000-0000-0000000005a3', '` + anna + `',
			 '00000000-0000-0000-0000-00000000c0e1', '2026-06-21 08:00Z', '2026-06-21 12:00Z', 'scheduled', '` + editor + `',
			 now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// statuses reads Anna's assignments at P1 by date.
func statuses(t *testing.T, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT s.date::text, a.status FROM shift_assignments a
		JOIN shifts s ON s.id = a.shift_id WHERE a.employee_id = $1`, anna)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var d, st string
		if err := rows.Scan(&d, &st); err != nil {
			t.Fatal(err)
		}
		out[d] = st
	}
	return out
}

func TestClearingAStartedAssignmentMarksItMissedAndALaterOneIsDeleted(t *testing.T) {
	pool := fixture(t)
	scheduleAnna(t, pool)
	addArranger(t, pool)
	ctx := context.Background()
	s := subject(t, pool, arranger)
	// 10:00 on 20 June: that day's assignment is in progress, the next day's has not started.
	now := time.Date(2026, 6, 20, 10, 0, 0, 0, time.UTC)
	a, err := Create(ctx, pool, s, uuid(t, anna), Draft{Kind: SickLeave, StartsOn: date("2026-06-19"),
		EndsOn: date("2026-06-21"), Clear: true}, now)
	if err != nil {
		t.Fatalf("Create clearing: %v", err)
	}
	got := statuses(t, pool)
	if got["2026-06-20"] != shifts.StatusMissed {
		t.Errorf("the started assignment: %q, want missed", got["2026-06-20"])
	}
	if _, ok := got["2026-06-21"]; ok {
		t.Error("the assignment not yet started is still there")
	}
	var shiftsLeft int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM shifts WHERE id = '00000000-0000-0000-0000-0000000005a3'`).
		Scan(&shiftsLeft); err != nil || shiftsLeft != 0 {
		t.Errorf("the emptied shift is still there: %d, %v", shiftsLeft, err)
	}
	// One record: the absence, the missed assignment, the deleted one and its shift.
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND payload->'after' ? ('absences/' || $2::text)
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'after') k WHERE k LIKE 'shift_assignments/%') = 1
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'before') k WHERE k LIKE 'shift_assignments/%') = 2
		AND payload->'before' ? 'shifts/00000000-0000-0000-0000-0000000005a3'`, ActionCreate, a.ID).Scan(&n); err != nil ||
		n != 1 {
		t.Errorf("the audit record of the absence and its assignments: %d, %v", n, err)
	}
}

func TestClearingNeedsShiftsEditAtEveryPoint(t *testing.T) {
	pool := fixture(t)
	scheduleAnna(t, pool)
	ctx := context.Background()
	// The editor holds org.absences.edit only.
	_, err := Create(ctx, pool, subject(t, pool, editor), uuid(t, anna), Draft{Kind: UnpaidVacation,
		StartsOn: date("2026-06-19"), EndsOn: date("2026-06-21"), Clear: true}, date("2026-06-18"))
	if !errors.Is(err, ErrScheduled) {
		t.Errorf("clearing without point.shifts.edit: %v, want %v", err, ErrScheduled)
	}
	if statuses(t, pool)["2026-06-20"] != shifts.StatusScheduled {
		t.Error("the assignment changed although the absence was refused")
	}
}

func TestNotAskedToClearAnAbsenceIsRefusedAsBefore(t *testing.T) {
	pool := fixture(t)
	scheduleAnna(t, pool)
	addArranger(t, pool)
	_, err := Create(context.Background(), pool, subject(t, pool, arranger), uuid(t, anna), Draft{Kind: UnpaidVacation,
		StartsOn: date("2026-06-19"), EndsOn: date("2026-06-21")}, date("2026-06-18"))
	if !errors.Is(err, ErrScheduled) || !strings.Contains(err.Error(), "P1 on 2026-06-20, 08:00–12:00") {
		t.Errorf("not asked to clear: %v, want %v naming the assignments", err, ErrScheduled)
	}
}

func TestChangingAnAbsenceClearsAsCreatingOneDoes(t *testing.T) {
	pool := fixture(t)
	scheduleAnna(t, pool)
	addArranger(t, pool)
	ctx := context.Background()
	s := subject(t, pool, arranger)
	// A missed assignment never blocks an absence.
	a, err := Create(ctx, pool, s, uuid(t, anna), Draft{Kind: SickLeave, StartsOn: date("2026-06-22"),
		EndsOn: date("2026-06-22")}, date("2026-06-18"))
	if err != nil {
		t.Fatalf("over a missed assignment: %v", err)
	}
	// 10:00 on 20 June: that day's assignment has started, the next day's has not.
	now := time.Date(2026, 6, 20, 10, 0, 0, 0, time.UTC)
	if _, err := Change(ctx, pool, s, uuid(t, anna), a.ID, Draft{Kind: SickLeave, StartsOn: date("2026-06-20"),
		EndsOn: date("2026-06-22"), Clear: true}, now); err != nil {
		t.Fatalf("Change clearing: %v", err)
	}
	got := statuses(t, pool)
	if got["2026-06-20"] != shifts.StatusMissed {
		t.Errorf("the started assignment after the change: %q, want missed", got["2026-06-20"])
	}
	if _, ok := got["2026-06-21"]; ok {
		t.Error("an assignment not yet started is still there after the change")
	}
	if got["2026-06-22"] != shifts.StatusMissed {
		t.Errorf("the missed assignment: %q, want it kept", got["2026-06-22"])
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'before') k WHERE k LIKE 'shift_assignments/%') = 2`,
		ActionChange, a.ID).Scan(&n); err != nil || n != 1 {
		t.Errorf("the change's audit record names both assignments: %d, %v", n, err)
	}
}

func TestClearingIsRefusedWithoutTheRightAtOneOfThePoints(t *testing.T) {
	pool := fixture(t)
	scheduleAnna(t, pool)
	ctx := context.Background()
	const pointer = "00000000-0000-0000-0000-0000000000b5"
	// Pat holds org.absences.edit and point.shifts.edit at P1 only; Anna is on P2 on 21 June.
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + pointer + `', 'Pat', now(), now())`,
		`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000bf02', '` + orgID + `', 'P2', 'UTC', '2026-01-01', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
			('00000000-0000-0000-0000-00000000c0e3', 'point', '` + orgID + `', 'Shift lead', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right") VALUES
			(gen_random_uuid(), '00000000-0000-0000-0000-00000000c0e3', 'point.shifts.edit')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000ef10', '` + orgID + `', '` + pointer + `', 'Pat', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at) VALUES
			(gen_random_uuid(), '00000000-0000-0000-0000-00000000ef10', '00000000-0000-0000-0000-00000000c0e1',
			 '2026-01-01', now(), now()),
			('00000000-0000-0000-0000-00000000e7a1', '00000000-0000-0000-0000-00000000ef10',
			 '00000000-0000-0000-0000-00000000c0e3', '2026-01-01', now(), now())`,
		`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at) VALUES
			(gen_random_uuid(), '00000000-0000-0000-0000-00000000e7a1', '00000000-0000-0000-0000-00000000bf01', now())`,
		`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at) VALUES
			('00000000-0000-0000-0000-0000000005a4', '00000000-0000-0000-0000-00000000bf02', '2026-06-21',
			 '2026-06-21 08:00Z', '2026-06-21 12:00Z', now(), now())`,
		`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, status,
			created_by, created_at, updated_at) VALUES
			(gen_random_uuid(), '00000000-0000-0000-0000-0000000005a4', '` + anna + `',
			 '00000000-0000-0000-0000-00000000c0e1', '2026-06-21 08:00Z', '2026-06-21 12:00Z', 'scheduled', '` + editor + `',
			 now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_, err := Create(ctx, pool, subject(t, pool, pointer), uuid(t, anna), Draft{Kind: UnpaidVacation,
		StartsOn: date("2026-06-19"), EndsOn: date("2026-06-21"), Clear: true}, date("2026-06-18"))
	if !errors.Is(err, ErrScheduled) || !strings.Contains(err.Error(), "P1 on 2026-06-20, 08:00–12:00") ||
		!strings.Contains(err.Error(), "P2 on 2026-06-21, 08:00–12:00") {
		t.Errorf("without the right at P2: %v, want %v naming both", err, ErrScheduled)
	}
	got := statuses(t, pool)
	if got["2026-06-20"] != shifts.StatusScheduled || got["2026-06-21"] != shifts.StatusScheduled {
		t.Errorf("assignments changed although the absence was refused: %v", got)
	}
}

func TestThePreviewSaysWhatClearingDoesAndWhoMayDoIt(t *testing.T) {
	pool := fixture(t)
	scheduleAnna(t, pool)
	addArranger(t, pool)
	ctx := context.Background()
	d := Draft{Kind: SickLeave, StartsOn: date("2026-06-19"), EndsOn: date("2026-06-23")}
	p, err := GetPreview(ctx, pool, subject(t, pool, arranger), uuid(t, anna), d)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.InTheWay) != 2 || p.InTheWay[0].PointName != "P1" {
		t.Fatalf("in the way: %+v, want 20 and 21 June at P1", p.InTheWay)
	}
	// 10:00 on 20 June: that day's assignment has started, the next day's has not.
	now := time.Date(2026, 6, 20, 10, 0, 0, 0, time.UTC)
	got := Outcomes(subject(t, pool, arranger), p.InTheWay, now)
	want := []Outcome{{Clears: shifts.ClearedMissed, MayClear: true}, {Clears: shifts.ClearedDeleted, MayClear: true}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("with point.shifts.edit: %+v, want %+v", got, want)
	}
	// The editor holds org.absences.edit only.
	denied := Outcomes(subject(t, pool, editor), p.InTheWay, now)
	if len(denied) != 2 {
		t.Fatalf("without point.shifts.edit: %+v, want two", denied)
	}
	for _, o := range denied {
		if o.MayClear {
			t.Errorf("without point.shifts.edit: %+v, want may not clear", o)
		}
	}
}
