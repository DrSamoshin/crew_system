package staff

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

const (
	uOwner  = "00000000-0000-0000-0000-0000000000a6"
	uPlat   = "00000000-0000-0000-0000-0000000000a7"
	owner1  = "00000000-0000-0000-0000-00000000ee11"
	owner2  = "00000000-0000-0000-0000-00000000ee12"
	ownerID = "00000000-0000-0000-0000-00000000c001"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// changeFixture adds to the staff fixture an Owner held by owner1, whose user is uOwner, and by
// owner2, who has no user; and a platform Administrator, uPlat.
func changeFixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := fixture(t)
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + uOwner + `', 'O', now(), now()),
			('` + uPlat + `', 'P', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + uPlat + `', id, now() FROM roles WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ('` + ownerID + `', 'org', '` + orgID + `', 'Owner', true, now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right")
			SELECT gen_random_uuid(), '` + ownerID + `', "right" FROM role_rights rr JOIN roles r ON r.id = rr.role_id
			WHERE r.level = 'platform' AND r.name = 'Administrator' AND "right" NOT LIKE 'platform.%'`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ('` + owner1 + `', '` + orgID + `', '` + uOwner + `', 'Owner one', now(), now()),
			('` + owner2 + `', '` + orgID + `', NULL, 'Owner two', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + owner1 + `', '` + ownerID + `', '2026-01-01', now(), now()),
			(gen_random_uuid(), '` + owner2 + `', '` + ownerID + `', '2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return pool
}

// rowOf is the employee's row of the role starting on the day.
func rowOf(t *testing.T, pool *pgxpool.Pool, employee string, starts time.Time) (id pgtype.UUID, ends pgtype.Date,
	hourly string) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), `SELECT id, ends_on, COALESCE(hourly_rate::text, '')
		FROM employee_roles WHERE employee_id = $1 AND starts_on = $2`, employee, starts).Scan(&id, &ends,
		&hourly); err != nil {
		t.Fatalf("row of %s from %s: %v", employee, starts, err)
	}
	return id, ends, hourly
}

func TestAChangeFromADayClosesTheRowAndOpensANewOneInOneRecord(t *testing.T) {
	pool := changeFixture(t)
	ctx := context.Background()
	old, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	change := Change{From: date(2026, 12, 1), Pay: &Pay{HourlyRate: "14"}}
	// Any change of pay needs payroll.edit.
	if _, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), old, change, now); !errors.Is(err, ErrPayRight) {
		t.Fatalf("without payroll.edit: error %v, want %v", err, ErrPayRight)
	}
	grantAdmin(t, pool, "point.payroll.edit")
	r, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), old, change, now)
	if err != nil {
		t.Fatalf("ChangeRole: %v", err)
	}
	if !r.StartsOn.Equal(date(2026, 12, 1)) || r.EndsOn != nil || len(r.Points) != 1 || r.Points[0] != uuid(t, p1) {
		t.Errorf("new row = %+v, want from 2026-12-01 at P1 with no end", r)
	}
	_, ends, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	if !ends.Valid || !ends.Time.Equal(date(2026, 11, 30)) {
		t.Errorf("old row ends %v, want 2026-11-30", ends)
	}
	if _, _, hourly := rowOf(t, pool, anna, date(2026, 12, 1)); hourly != "14.00" {
		t.Errorf("new hourly rate %q, want 14.00", hourly)
	}
	var records, rows int
	if err := pool.QueryRow(ctx, `SELECT count(*), max((SELECT count(*) FROM jsonb_object_keys(payload->'after')))
		FROM audit_records WHERE action = $1`, ActionChangeEmployeeRole).Scan(&records, &rows); err != nil {
		t.Fatal(err)
	}
	// The old row's end, the new row and its point.
	if records != 1 || rows != 3 {
		t.Errorf("%d records with %d rows after, want 1 with 3", records, rows)
	}
}

func TestChangingPointsNeedsStaffEditAtTheOldAndTheNewPoints(t *testing.T) {
	pool := changeFixture(t)
	ctx := context.Background()
	old, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	move := Change{From: date(2026, 12, 1), PointsGiven: true, Points: []pgtype.UUID{uuid(t, p2)}}
	if _, err := ChangeRole(ctx, pool, subject(t, pool, uPoint), uuid(t, anna), old, move, now); !errors.Is(err, ErrNotHeld) {
		t.Errorf("the lead, at P1 only: error %v, want %v", err, ErrNotHeld)
	}
	r, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), old, move, now)
	if err != nil || len(r.Points) != 1 || r.Points[0] != uuid(t, p2) {
		t.Errorf("Admin moving to P2: %+v, %v", r, err)
	}
}

func TestAChangeFallsWithinTheRowAfterItsFirstDay(t *testing.T) {
	pool := changeFixture(t)
	ctx := context.Background()
	annas, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	dans, _, _ := rowOf(t, pool, dan, date(2026, 1, 1))
	for name, c := range map[string]struct {
		employee string
		row      pgtype.UUID
		from     time.Time
	}{
		"its first day": {anna, annas, date(2026, 1, 1)},
		"before it":     {anna, annas, date(2025, 12, 1)},
		"after its end": {dan, dans, date(2026, 7, 1)},
	} {
		if _, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, c.employee), c.row,
			Change{From: c.from, PointsGiven: true, Points: []pgtype.UUID{uuid(t, p1)}}, now); !errors.Is(err, ErrChangeDate) {
			t.Errorf("%s: error %v, want %v", name, err, ErrChangeDate)
		}
	}
}

func TestEndingARoleSetsItsLastDay(t *testing.T) {
	pool := changeFixture(t)
	ctx := context.Background()
	row, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	if _, err := EndRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), row, date(2025, 12, 31), now); !errors.Is(err, ErrEndDate) {
		t.Errorf("before its start: error %v, want %v", err, ErrEndDate)
	}
	r, err := EndRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), row, date(2026, 12, 31), now)
	if err != nil || r.EndsOn == nil || !r.EndsOn.Equal(date(2026, 12, 31)) {
		t.Fatalf("EndRole: %+v, %v", r, err)
	}
	if _, err := EndRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), row, date(2027, 1, 31), now); err != nil {
		t.Errorf("an end moved later: %v", err)
	}
	if _, err := EndRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), row, date(2026, 12, 20), now); err != nil {
		t.Errorf("earlier than its end: %v", err)
	}
}

func TestARoleGrantsNothingOutsideItsPeriod(t *testing.T) {
	pool := changeFixture(t)
	ctx := context.Background()
	row, _, _ := rowOf(t, pool, lead, date(2026, 1, 1))
	// The platform Administrator holds the Shift lead's point.staff.edit; Admin does not.
	if _, err := EndRole(ctx, pool, subject(t, pool, uEdit), uuid(t, lead), row, date(2026, 12, 1), now); !errors.Is(err, ErrNotHeld) {
		t.Errorf("without the role's rights: error %v, want %v", err, ErrNotHeld)
	}
	if _, err := EndRole(ctx, pool, subject(t, pool, uPlat), uuid(t, lead), row, date(2026, 12, 1), now); err != nil {
		t.Fatalf("EndRole: %v", err)
	}
	// On 2026-12-13 the lead's ended role grants nothing.
	if _, err := List(ctx, pool, subject(t, pool, uPoint), Filter{}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("after the end: error %v, want %v", err, access.ErrNotFound)
	}
	before := date(2026, 11, 20)
	s, err := access.Load(ctx, pool, uuid(t, uPoint), uuid(t, orgID), before)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := List(ctx, pool, s, Filter{}, before); err != nil {
		t.Errorf("within the period: %v", err)
	}
}

func TestDismissingEndsEveryValidRole(t *testing.T) {
	pool := changeFixture(t)
	ctx := context.Background()
	grantAdmin(t, pool, "point.payroll.edit")
	old, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	// A second row of Anna's from December, and Dan's ended role, which stays as it was.
	if _, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), old,
		Change{From: date(2026, 12, 1), Pay: &Pay{HourlyRate: "14"}}, now); err != nil {
		t.Fatal(err)
	}
	if err := Dismiss(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), date(2026, 12, 20), now); err != nil {
		t.Fatalf("Dismiss: %v", err)
	}
	if _, ends, _ := rowOf(t, pool, anna, date(2026, 12, 1)); !ends.Valid || !ends.Time.Equal(date(2026, 12, 20)) {
		t.Errorf("December row ends %v, want 2026-12-20", ends)
	}
	if _, ends, _ := rowOf(t, pool, anna, date(2026, 1, 1)); !ends.Time.Equal(date(2026, 11, 30)) {
		t.Errorf("the earlier row ends %v, want 2026-11-30 as it was", ends)
	}
	if err := Dismiss(ctx, pool, subject(t, pool, uPoint), uuid(t, lead), date(2026, 12, 20), now); !errors.Is(err, ErrOwnEmployee) {
		t.Errorf("oneself: error %v, want %v", err, ErrOwnEmployee)
	}
}

func TestDismissingBeforeALaterRowDeletesIt(t *testing.T) {
	pool := changeFixture(t)
	ctx := context.Background()
	grantAdmin(t, pool, "point.payroll.edit")
	old, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	later, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), old,
		Change{From: date(2026, 12, 1), Pay: &Pay{HourlyRate: "14"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := Dismiss(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), date(2026, 11, 15), now); err != nil {
		t.Fatalf("Dismiss before a later row: %v", err)
	}
	if _, ends, _ := rowOf(t, pool, anna, date(2026, 1, 1)); !ends.Valid || !ends.Time.Equal(date(2026, 11, 15)) {
		t.Errorf("the current row ends %v, want 2026-11-15", ends)
	}
	var rows, points int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM employee_roles WHERE id = $1`, later.ID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM employee_role_points WHERE employee_role_id = $1`,
		later.ID).Scan(&points); err != nil {
		t.Fatal(err)
	}
	if rows != 0 || points != 0 {
		t.Errorf("the later row: %d rows and %d points left, want none", rows, points)
	}
	var records, before int
	if err := pool.QueryRow(ctx, `SELECT count(*), max((SELECT count(*) FROM jsonb_object_keys(payload->'before')))
		FROM audit_records WHERE action = $1`, ActionDismissEmployee).Scan(&records, &before); err != nil {
		t.Fatal(err)
	}
	// The current row's end, the later row and its point.
	if records != 1 || before != 3 {
		t.Errorf("%d records with %d rows before, want 1 with 3", records, before)
	}
}

func TestAnOrganisationKeepsAnOwnerWithAUser(t *testing.T) {
	pool := changeFixture(t)
	ctx := context.Background()
	row, _, _ := rowOf(t, pool, owner1, date(2026, 1, 1))
	// Owner two has no user, so owner one is the last owner who can sign in.
	if _, err := EndRole(ctx, pool, subject(t, pool, uPlat), uuid(t, owner1), row, date(2026, 12, 31), now); !errors.Is(err, ErrLastOwner) {
		t.Errorf("the last owner with a user: error %v, want %v", err, ErrLastOwner)
	}
	if err := Dismiss(ctx, pool, subject(t, pool, uPlat), uuid(t, owner1), date(2026, 12, 31), now); !errors.Is(err, ErrLastOwner) {
		t.Errorf("dismissing the last owner with a user: error %v, want %v", err, ErrLastOwner)
	}
	// Anna's user moves to owner two: a user is one employee of an organisation at most.
	if _, err := pool.Exec(ctx, `UPDATE employees SET user_id = NULL WHERE id = $1`, anna); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE employees SET user_id = $1 WHERE id = $2`, uAnna, owner2); err != nil {
		t.Fatal(err)
	}
	if _, err := EndRole(ctx, pool, subject(t, pool, uPlat), uuid(t, owner1), row, date(2026, 12, 31), now); err != nil {
		t.Errorf("with another owner who has a user: %v", err)
	}
}

func TestAnOwnerFromALaterDayLeavesAGap(t *testing.T) {
	pool := changeFixture(t)
	ctx := context.Background()
	// Owner two gets a user but holds Owner only from 2027-03-01.
	for _, q := range []string{
		`UPDATE employees SET user_id = NULL WHERE id = '` + anna + `'`,
		`UPDATE employees SET user_id = '` + uAnna + `' WHERE id = '` + owner2 + `'`,
		`UPDATE employee_roles SET starts_on = '2027-03-01' WHERE employee_id = '` + owner2 + `'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	row, _, _ := rowOf(t, pool, owner1, date(2026, 1, 1))
	if _, err := EndRole(ctx, pool, subject(t, pool, uPlat), uuid(t, owner1), row, date(2026, 12, 31), now); !errors.Is(err, ErrLastOwner) {
		t.Errorf("an owner only from later: error %v, want %v", err, ErrLastOwner)
	}
}

func TestOnlyEndingAnOwnerIsHeldToKeepingOne(t *testing.T) {
	pool := changeFixture(t)
	ctx := context.Background()
	// No owner has a user: ending somebody else's role is still allowed.
	if _, err := pool.Exec(ctx, `UPDATE employees SET user_id = NULL WHERE id = '`+owner1+`'`); err != nil {
		t.Fatal(err)
	}
	row, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	if _, err := EndRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), row, date(2026, 12, 31), now); err != nil {
		t.Errorf("ending a role that is not Owner: %v", err)
	}
}

func TestAChangeGivesSomething(t *testing.T) {
	pool := changeFixture(t)
	row, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	if _, err := ChangeRole(context.Background(), pool, subject(t, pool, uEdit), uuid(t, anna), row,
		Change{From: date(2026, 12, 1)}, now); !errors.Is(err, ErrNothingChanged) {
		t.Errorf("error %v, want %v", err, ErrNothingChanged)
	}
}

func TestAChangeOfPayIsPaidOneWay(t *testing.T) {
	pool := changeFixture(t)
	grantAdmin(t, pool, "point.payroll.edit")
	ctx := context.Background()
	old, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	both := Change{From: date(2026, 12, 1), Pay: &Pay{Salary: "1000", HourlyRate: "14"},
		Schedule: []ScheduleDay{{Weekday: 1, StartsAt: "09:00", EndsAt: "17:00"}}, ScheduleGiven: true, OneWay: true}
	if _, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), old, both, now); !errors.Is(err, ErrPayBoth) {
		t.Errorf("changing to both: error %v, want %v", err, ErrPayBoth)
	}
	if _, err := ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), old,
		Change{From: date(2026, 12, 1), Pay: &Pay{HourlyRate: "14"}, OneWay: true}, now); err != nil {
		t.Errorf("changing to a rate alone: %v", err)
	}
}
