package shifts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

// Sunday 13 December 2026, noon UTC.
var now = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

const (
	orgID    = "00000000-0000-0000-0000-00000000af01"
	p1       = "00000000-0000-0000-0000-00000000bf01" // Vilnius, working, Mon–Fri 08:00–20:00
	p2       = "00000000-0000-0000-0000-00000000bf02" // closes on 2026-12-20
	p3       = "00000000-0000-0000-0000-00000000bf03" // opens on 2027-02-01
	uManager = "00000000-0000-0000-0000-0000000000f1" // point.shifts.edit at P1 and P2
	uOther   = "00000000-0000-0000-0000-0000000000f2" // no right
	anna     = "00000000-0000-0000-0000-00000000ef01" // Barista at P1, 12.50 an hour
	boris    = "00000000-0000-0000-0000-00000000ef02" // Barista at P1 with no hourly rate
	vera     = "00000000-0000-0000-0000-00000000ef03" // Cleaner, an org role, 10.00 an hour
	dan      = "00000000-0000-0000-0000-00000000ef04" // Barista and Baker at P1, both hourly
	manager  = "00000000-0000-0000-0000-00000000ef05"
	barista  = "00000000-0000-0000-0000-00000000cf01"
	baker    = "00000000-0000-0000-0000-00000000cf02"
	cleaner  = "00000000-0000-0000-0000-00000000cf03"
	lead     = "00000000-0000-0000-0000-00000000cf04"
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

func fixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	weekdays := `{"monday":{"open":"08:00","close":"20:00"},"tuesday":{"open":"08:00","close":"20:00"},
		"wednesday":{"open":"08:00","close":"20:00"},"thursday":{"open":"08:00","close":"20:00"},
		"friday":{"open":"08:00","close":"20:00"}}`
	for _, q := range []string{
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + orgID + `', 'Coffee', now(), now())`,
		`INSERT INTO points (id, org_id, name, timezone, opens_on, closes_on, created_at, updated_at) VALUES
			('` + p1 + `', '` + orgID + `', 'P1', 'Europe/Vilnius', '2026-01-01', NULL, now(), now()),
			('` + p2 + `', '` + orgID + `', 'P2', 'Europe/Vilnius', '2026-01-01', '2026-12-20', now(), now()),
			('` + p3 + `', '` + orgID + `', 'P3', 'Europe/Vilnius', '2027-02-01', NULL, now(), now())`,
		`INSERT INTO point_hours (id, point_id, hours, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), id, '` + weekdays + `'::jsonb, opens_on, now(), now() FROM points WHERE org_id = '` + orgID + `'`,
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES
			('` + uManager + `', 'M', now(), now()), ('` + uOther + `', 'O', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
			('` + barista + `', 'point', '` + orgID + `', 'Barista', now(), now()),
			('` + baker + `', 'point', '` + orgID + `', 'Baker', now(), now()),
			('` + cleaner + `', 'org', '` + orgID + `', 'Cleaner', now(), now()),
			('` + lead + `', 'point', '` + orgID + `', 'Lead', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), '` + lead + `', 'point.shifts.edit')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at) VALUES
			('` + anna + `', '` + orgID + `', NULL, 'Anna', now(), now()),
			('` + boris + `', '` + orgID + `', NULL, 'Boris', now(), now()),
			('` + vera + `', '` + orgID + `', NULL, 'Vera', now(), now()),
			('` + dan + `', '` + orgID + `', NULL, 'Dan', now(), now()),
			('` + manager + `', '` + orgID + `', '` + uManager + `', 'Manager', now(), now()),
			('00000000-0000-0000-0000-00000000ef06', '` + orgID + `', '` + uOther + `', 'Other', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	give := func(employee, role, hourly string, from string, points ...string) {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, hourly_rate, starts_on,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, NULLIF($3, '')::numeric, $4, now(), now())
			RETURNING id::text`, employee, role, hourly, from).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for _, p := range points {
			if _, err := pool.Exec(ctx, `INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
				VALUES (gen_random_uuid(), $1, $2, now())`, id, p); err != nil {
				t.Fatal(err)
			}
		}
	}
	give(anna, barista, "12.50", "2026-12-01", p1)
	give(boris, barista, "", "2026-01-01", p1)
	give(vera, cleaner, "10.00", "2026-01-01")
	give(dan, barista, "12.00", "2026-01-01", p1)
	give(dan, baker, "13.00", "2026-01-01", p1)
	give(manager, lead, "", "2026-01-01", p1, p2)
	return pool
}

func subject(t *testing.T, pool *pgxpool.Pool, user string) *access.Subject {
	t.Helper()
	s, err := access.Load(context.Background(), pool, uuid(t, user), uuid(t, orgID), now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func day(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }

func assign(t *testing.T, pool *pgxpool.Pool, point string, on time.Time, r Request) (Assignment, error) {
	t.Helper()
	return Assign(context.Background(), pool, subject(t, pool, uManager), uuid(t, point), on, r, now)
}

func shiftTimes(t *testing.T, pool *pgxpool.Pool, point string, on time.Time) (from, to time.Time, ok bool) {
	t.Helper()
	err := pool.QueryRow(context.Background(), `SELECT starts_at, ends_at FROM shifts WHERE point_id = $1 AND date = $2`,
		point, on).Scan(&from, &to)
	return from, to, err == nil
}

func TestTheDefaultTimeIsThePointsHoursOfThatWeekday(t *testing.T) {
	pool := fixture(t)
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna)})
	if err != nil {
		t.Fatalf("Assign: %v", err)
	}
	// Monday 08:00–20:00 in Vilnius, UTC+2 in winter.
	if !a.PlannedFrom.Equal(time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)) ||
		!a.PlannedTo.Equal(time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)) || a.RoleID != uuid(t, barista) {
		t.Errorf("assignment = %+v", a)
	}
	from, to, ok := shiftTimes(t, pool, p1, day(14))
	if !ok || !from.Equal(a.PlannedFrom) || !to.Equal(a.PlannedTo) {
		t.Errorf("shift %v–%v (%v), want the assignment's time", from, to, ok)
	}
}

func TestTheShiftRunsFromTheEarliestStartToTheLatestEnd(t *testing.T) {
	pool := fixture(t)
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "15:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "06:00", To: "11:00"}); err != nil {
		t.Fatal(err)
	}
	// Time past midnight belongs to the day it started.
	late, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, dan), RoleID: uuid(t, baker),
		From: "22:00", To: "02:00"})
	if err != nil {
		t.Fatal(err)
	}
	if !late.PlannedTo.Equal(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("past midnight ends %v, want 2026-12-15 02:00 in Vilnius", late.PlannedTo)
	}
	from, to, _ := shiftTimes(t, pool, p1, day(14))
	if !from.Equal(time.Date(2026, 12, 14, 4, 0, 0, 0, time.UTC)) || !to.Equal(late.PlannedTo) {
		t.Errorf("shift %v–%v, want 06:00 to 02:00 the next day, Vilnius", from, to)
	}
	var shifts int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM shifts`).Scan(&shifts); err != nil || shifts != 1 {
		t.Errorf("%d shifts, %v; want one for the day", shifts, err)
	}
}

func TestTheRoleIsValidOnTheDayWithAnHourlyRateAtThePoint(t *testing.T) {
	pool := fixture(t)
	for name, c := range map[string]struct {
		point string
		on    time.Time
		r     Request
	}{
		"no hourly rate":       {p1, day(14), Request{EmployeeID: uuid(t, boris)}},
		"not at the point":     {p2, day(14), Request{EmployeeID: uuid(t, anna)}},
		"before the role":      {p1, day(1).AddDate(0, 0, -1), Request{EmployeeID: uuid(t, anna)}},
		"several, none chosen": {p1, day(14), Request{EmployeeID: uuid(t, dan)}},
		"a role they lack":     {p1, day(14), Request{EmployeeID: uuid(t, anna), RoleID: uuid(t, baker)}},
	} {
		if _, err := assign(t, pool, c.point, c.on, c.r); !errors.Is(err, ErrRole) {
			t.Errorf("%s: error %v, want %v", name, err, ErrRole)
		}
	}
	// An org role reaches every point; with several roles, the one chosen.
	if _, err := assign(t, pool, p2, day(15), Request{EmployeeID: uuid(t, vera)}); err != nil {
		t.Errorf("an org role at P2: %v", err)
	}
	if a, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, dan), RoleID: uuid(t, barista)}); err != nil ||
		a.RoleID != uuid(t, barista) {
		t.Errorf("Dan as barista: %+v, %v", a, err)
	}
}

func TestAClosedPointTakesNoShiftsButOneNotYetOpenDoes(t *testing.T) {
	pool := fixture(t)
	if _, err := assign(t, pool, p2, day(20), Request{EmployeeID: uuid(t, vera)}); !errors.Is(err, ErrClosed) {
		t.Errorf("on the closing date: error %v, want %v", err, ErrClosed)
	}
	if _, err := assign(t, pool, p2, day(19), Request{EmployeeID: uuid(t, vera), From: "10:00", To: "12:00"}); err != nil {
		t.Errorf("the day before closing: %v", err)
	}
	// Preparing a point before it opens is real labour of it. The manager arranges P3 too here.
	if _, err := pool.Exec(context.Background(), `INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		SELECT gen_random_uuid(), id, $2, now() FROM employee_roles WHERE employee_id = $1`, manager, p3); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p3, day(14), Request{EmployeeID: uuid(t, vera)}); !errors.Is(err, ErrTime) {
		t.Errorf("before opening with no hours in force: error %v, want %v", err, ErrTime)
	}
	if _, err := assign(t, pool, p3, day(14), Request{EmployeeID: uuid(t, vera), From: "09:00", To: "17:00"}); err != nil {
		t.Errorf("before opening with a time: %v", err)
	}
	// Outside the hours: a Sunday, which the hours leave closed, with a time given.
	if _, err := assign(t, pool, p1, day(20), Request{EmployeeID: uuid(t, anna)}); !errors.Is(err, ErrTime) {
		t.Errorf("a closed weekday with no time: error %v, want %v", err, ErrTime)
	}
	if _, err := assign(t, pool, p1, day(20), Request{EmployeeID: uuid(t, anna), From: "10:00", To: "14:00"}); err != nil {
		t.Errorf("a closed weekday with a time: %v", err)
	}
}

func TestNobodyWorksTwiceAtOnce(t *testing.T) {
	pool := fixture(t)
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "08:00", To: "12:00"}); err != nil {
		t.Fatal(err)
	}
	_, err := assign(t, pool, p2, day(14), Request{EmployeeID: uuid(t, vera), From: "11:00", To: "15:00"})
	if !errors.Is(err, ErrOverlap) {
		t.Fatalf("error %v, want %v", err, ErrOverlap)
	}
	// The refusal names the other assignment, in its point's time.
	if !strings.HasSuffix(err.Error(), "P1 on 2026-12-14, 08:00–12:00") {
		t.Errorf("error %q does not name the other assignment", err)
	}
	// Times that only touch do not overlap.
	if _, err := assign(t, pool, p2, day(14), Request{EmployeeID: uuid(t, vera), From: "12:00", To: "15:00"}); err != nil {
		t.Errorf("touching times: %v", err)
	}
}

func TestAMissedAssignmentAndOneAroundMidnightCount(t *testing.T) {
	pool := fixture(t)
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "22:00", To: "02:00"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE shift_assignments SET status = 'missed' WHERE id = $1`, a.ID); err != nil {
		t.Fatal(err)
	}
	// The next day's shift at another point starting before 02:00 meets the missed one.
	if _, err := assign(t, pool, p2, day(15), Request{EmployeeID: uuid(t, vera), From: "01:00", To: "05:00"}); !errors.Is(err, ErrOverlap) {
		t.Errorf("error %v, want %v", err, ErrOverlap)
	}
	if _, err := assign(t, pool, p2, day(15), Request{EmployeeID: uuid(t, vera), From: "02:00", To: "05:00"}); err != nil {
		t.Errorf("after the missed one: %v", err)
	}
}

// salaried gives Vera a salaried org role with schedule days (1 Monday to 7 Sunday).
func salaried(t *testing.T, pool *pgxpool.Pool, days map[int][2]string) {
	t.Helper()
	ctx := context.Background()
	var row string
	if err := pool.QueryRow(ctx, `WITH r AS (
			INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, 'Head', now(), now()) RETURNING id)
		INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), $2, r.id, 1500, '2026-01-01', now(), now() FROM r RETURNING id::text`,
		orgID, vera).Scan(&row); err != nil {
		t.Fatal(err)
	}
	for weekday, hours := range days {
		if _, err := pool.Exec(ctx, `INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at,
			ends_at, created_at) VALUES (gen_random_uuid(), $1, $2, $3::time, $4::time, now())`,
			row, weekday, hours[0], hours[1]); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNoAssignmentMeetsTheSalaryHours(t *testing.T) {
	pool := fixture(t)
	// Monday 14 December: salary hours 09:00–13:00 in the point's timezone.
	salaried(t, pool, map[int][2]string{1: {"09:00", "13:00"}})
	_, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "12:00", To: "20:00"})
	if !errors.Is(err, ErrSalaryHours) || !strings.HasSuffix(err.Error(), "Head on 2026-12-14, 09:00–13:00") {
		t.Errorf("error %v, want the salary hours named", err)
	}
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "13:00", To: "20:00"}); err != nil {
		t.Errorf("after the salary hours: %v", err)
	}
	// Tuesday has no salary hours.
	if _, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, vera), From: "10:00", To: "12:00"}); err != nil {
		t.Errorf("a day with no salary hours: %v", err)
	}
}

func TestTheDayBeforesSalaryHoursPastMidnightCount(t *testing.T) {
	pool := fixture(t)
	// Sunday 13 December 22:00 to Monday 02:00.
	salaried(t, pool, map[int][2]string{7: {"22:00", "02:00"}})
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "01:00", To: "05:00"}); !errors.Is(err, ErrSalaryHours) {
		t.Errorf("error %v, want %v", err, ErrSalaryHours)
	}
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "02:00", To: "05:00"}); err != nil {
		t.Errorf("after the night's hours: %v", err)
	}
}

func TestShiftsNeedShiftsEditAtThePoint(t *testing.T) {
	pool := fixture(t)
	_, err := Assign(context.Background(), pool, subject(t, pool, uOther), uuid(t, p1), day(14),
		Request{EmployeeID: uuid(t, anna)}, now)
	if !errors.Is(err, access.ErrNotFound) {
		t.Errorf("error %v, want %v", err, access.ErrNotFound)
	}
	_, err = Assign(context.Background(), pool, subject(t, pool, uManager), uuid(t, p3), day(14),
		Request{EmployeeID: uuid(t, vera), From: "09:00", To: "10:00"}, now)
	if !errors.Is(err, access.ErrNotFound) {
		t.Errorf("at a point outside the manager's: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestCancellingInAdvanceDeletesTheAssignmentAndTheLastOneTheShift(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	first, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "15:00"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "12:00", To: "20:00"})
	if err != nil {
		t.Fatal(err)
	}
	m := subject(t, pool, uManager)
	if err := Cancel(ctx, pool, m, uuid(t, p1), first.ID, now); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	from, _, ok := shiftTimes(t, pool, p1, day(14))
	if !ok || !from.Equal(second.PlannedFrom) {
		t.Errorf("shift starts %v (%v), want the remaining assignment's start", from, ok)
	}
	// Once it has started, what happened is recorded instead.
	if err := Cancel(ctx, pool, m, uuid(t, p1), second.ID, second.PlannedFrom); !errors.Is(err, ErrStarted) {
		t.Errorf("started: error %v, want %v", err, ErrStarted)
	}
	if err := Cancel(ctx, pool, m, uuid(t, p1), second.ID, now); err != nil {
		t.Fatalf("Cancel the last: %v", err)
	}
	if _, _, ok := shiftTimes(t, pool, p1, day(14)); ok {
		t.Error("the shift is left without assignments")
	}
	var kept int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action = $1
		AND payload->'before' ? ('shift_assignments/' || $2::uuid::text)`, ActionCancel, first.ID).Scan(&kept); err != nil || kept != 1 {
		t.Errorf("the log keeps what it was: %d, %v", kept, err)
	}
}

func TestAnAssignmentIsCancelledOnlyAtItsPoint(t *testing.T) {
	pool := fixture(t)
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna)})
	if err != nil {
		t.Fatal(err)
	}
	if err := Cancel(context.Background(), pool, subject(t, pool, uManager), uuid(t, p2), a.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("at another point: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestDefaultHoursPastMidnightBelongToTheDayTheyStart(t *testing.T) {
	pool := fixture(t)
	if _, err := pool.Exec(context.Background(), `INSERT INTO point_hours (id, point_id, hours, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '{"tuesday":{"open":"18:00","close":"02:00"}}'::jsonb, '2026-12-14', now(), now())`, p1); err != nil {
		t.Fatal(err)
	}
	a, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, anna)})
	if err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if !a.PlannedFrom.Equal(time.Date(2026, 12, 15, 16, 0, 0, 0, time.UTC)) ||
		!a.PlannedTo.Equal(time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("assignment %v–%v, want Tuesday 18:00 to Wednesday 02:00 in Vilnius", a.PlannedFrom, a.PlannedTo)
	}
	if _, _, ok := shiftTimes(t, pool, p1, day(15)); !ok {
		t.Error("no shift on Tuesday, the day it started")
	}
}

func TestARoleThatHasEndedIsNotPutOnAShift(t *testing.T) {
	pool := fixture(t)
	if _, err := pool.Exec(context.Background(), `UPDATE employee_roles SET ends_on = '2026-12-14' WHERE employee_id = $1`,
		anna); err != nil {
		t.Fatal(err)
	}
	if _, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, anna)}); !errors.Is(err, ErrRole) {
		t.Errorf("after the role's end: error %v, want %v", err, ErrRole)
	}
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna)}); err != nil {
		t.Errorf("on its last day: %v", err)
	}
}

func TestAMovedShiftTimeIsRecorded(t *testing.T) {
	pool := fixture(t)
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, anna), From: "08:00", To: "15:00"}); err != nil {
		t.Fatal(err)
	}
	second, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "06:00", To: "11:00"})
	if err != nil {
		t.Fatal(err)
	}
	var moved int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_records
		WHERE target_id = $1 AND payload->'after' ? ('shifts/' || $2::uuid::text)`, second.ID, second.ShiftID).Scan(&moved); err != nil ||
		moved != 1 {
		t.Errorf("the shift's new time in the record: %d, %v", moved, err)
	}
}
