package staff

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The shifts_every_pay feature (#507): a rate per shift as a third form of pay, one form at most,
// a salary with no schedule, and a change checked only for the points of later assignments.

// payOf reads a row's salary, hourly rate and rate per shift, empty for none, and its schedule days.
func payOf(t *testing.T, pool *pgxpool.Pool, id pgtype.UUID) (Pay, int) {
	t.Helper()
	var p Pay
	var days int
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(salary::text, ''), COALESCE(hourly_rate::text, ''),
		COALESCE(shift_rate::text, ''), (SELECT count(*) FROM employee_role_schedules WHERE employee_role_id = $1)
		FROM employee_roles WHERE id = $1`, id).Scan(&p.Salary, &p.HourlyRate, &p.ShiftRate, &days); err != nil {
		t.Fatalf("pay of %v: %v", id, err)
	}
	return p, days
}

func TestGivingARoleTakesARatePerShiftWithShiftsEveryPay(t *testing.T) {
	pool, ids := giveFixture(t)
	grantAdmin(t, pool, "point.payroll.edit", "org.payroll.edit", "org.payroll.view")
	at := []pgtype.UUID{uuid(t, p1)}
	if _, err := pool.Exec(context.Background(), `INSERT INTO roles (id, level, org_id, name, default_shift_rate,
		created_at, updated_at) VALUES (gen_random_uuid(), 'point', $1, 'Runner', 40, now(), now())`, orgID); err != nil {
		t.Fatal(err)
	}
	var runner pgtype.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM roles WHERE name = 'Runner'`).Scan(&runner); err != nil {
		t.Fatal(err)
	}

	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: at,
		Pay: &Pay{HourlyRate: "15", ShiftRate: "55"}, OneWay: true, EveryPay: true}); !errors.Is(err, ErrPayBoth) {
		t.Errorf("an hourly rate and a rate per shift: error %v, want %v", err, ErrPayBoth)
	}
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: at,
		Pay: &Pay{Salary: "1000", ShiftRate: "55"}, OneWay: true, EveryPay: true}); !errors.Is(err, ErrPayBoth) {
		t.Errorf("a salary and a rate per shift: error %v, want %v", err, ErrPayBoth)
	}
	personal, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past, Points: at,
		Pay: &Pay{ShiftRate: "55"}, OneWay: true, EveryPay: true})
	if err != nil {
		t.Fatalf("a personal rate per shift: %v", err)
	}
	if p, _ := payOf(t, pool, personal.ID); p != (Pay{ShiftRate: "55.00"}) {
		t.Errorf("personal pay %+v, want a rate per shift of 55.00", p)
	}
	copied, err := give(t, pool, uEdit, boris, Assignment{RoleID: runner, StartsOn: past, Points: at, EveryPay: true})
	if err != nil {
		t.Fatalf("the role's default rate per shift: %v", err)
	}
	if p, _ := payOf(t, pool, copied.ID); p != (Pay{ShiftRate: "40.00"}) {
		t.Errorf("copied pay %+v, want the default rate per shift of 40.00", p)
	}

	// A salary needs no schedule, and one sent is not used.
	salaried, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Accountant"], StartsOn: past,
		Schedule: []ScheduleDay{{Weekday: 1, StartsAt: "09:00", EndsAt: "17:00"}}, EveryPay: true})
	if err != nil {
		t.Fatalf("a salary with no schedule: %v", err)
	}
	if p, days := payOf(t, pool, salaried.ID); p.Salary != "1500.00" || days != 0 {
		t.Errorf("salaried row %+v with %d schedule days, want the salary and none", p, days)
	}

	// The card shows the rate per shift.
	card, err := GetCard(context.Background(), pool, subject(t, pool, uEdit), uuid(t, eve), now)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range card.Roles {
		if r.ID == personal.ID {
			found = r.Pay != nil && r.Pay.ShiftRate == "55.00"
		}
	}
	if !found {
		t.Errorf("the card does not show the rate per shift of 55.00: %+v", card.Roles)
	}
	for _, g := range card.Givable {
		if g.ID == runner && (g.DefaultPay == nil || g.DefaultPay.ShiftRate != "40.00") {
			t.Errorf("Runner offered with default pay %+v, want a rate per shift of 40.00", g.DefaultPay)
		}
	}
}

func TestARatePerShiftIsNotTakenWithoutShiftsEveryPay(t *testing.T) {
	pool, ids := giveFixture(t)
	grantAdmin(t, pool, "point.payroll.edit")
	r, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Cook"], StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1)}, Pay: &Pay{HourlyRate: "15", ShiftRate: "55"}, OneWay: true})
	if err != nil {
		t.Fatalf("giving: %v", err)
	}
	if p, _ := payOf(t, pool, r.ID); p != (Pay{HourlyRate: "15.00"}) {
		t.Errorf("pay %+v, want the hourly rate alone", p)
	}
	// And a salary still needs its schedule.
	if _, err := give(t, pool, uEdit, eve, Assignment{RoleID: ids["Accountant"], StartsOn: past}); !errors.Is(err, ErrSchedule) {
		t.Errorf("a salary without a schedule: error %v, want %v", err, ErrSchedule)
	}
}

func TestAChangeWithShiftsEveryPayChecksOnlyThePointsOfLaterAssignments(t *testing.T) {
	pool := changeFixture(t)
	scheduleAnna(t, pool)
	grantAdmin(t, pool, "point.payroll.edit", "org.payroll.edit")
	ctx := context.Background()
	row, _, _ := rowOf(t, pool, anna, date(2026, 1, 1))
	from := date(2026, 12, 16)
	change := func(id pgtype.UUID, c Change) (Role, error) {
		c.OneWay, c.EveryPay = true, true
		return ChangeRole(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), id, c, now)
	}
	// Moved to P2 only, the assignment at P1 loses its point.
	_, err := change(row, Change{From: from, Points: []pgtype.UUID{uuid(t, p2)}, PointsGiven: true})
	if !errors.Is(err, ErrChangeScheduled) || !strings.HasSuffix(err.Error(), named) {
		t.Errorf("losing the point: %v, want it named", err)
	}
	if _, err := change(row, Change{From: from, Pay: &Pay{HourlyRate: "10", ShiftRate: "50"}}); !errors.Is(err, ErrPayBoth) {
		t.Errorf("two forms of pay: %v, want %v", err, ErrPayBoth)
	}
	// A schedule alone is not used, so it changes nothing.
	if _, err := change(row, Change{From: from, Schedule: []ScheduleDay{{Weekday: 1, StartsAt: "09:00",
		EndsAt: "17:00"}}, ScheduleGiven: true}); !errors.Is(err, ErrNothingChanged) {
		t.Errorf("a schedule alone: %v, want %v", err, ErrNothingChanged)
	}
	// The pay changes form freely: from an hourly rate to a salary with no schedule, the assignment
	// at P1 staying.
	changed, err := change(row, Change{From: from, Pay: &Pay{Salary: "1000"}})
	if err != nil {
		t.Fatalf("changing to a salary: %v", err)
	}
	if p, days := payOf(t, pool, changed.ID); p != (Pay{Salary: "1000.00"}) || days != 0 {
		t.Errorf("new row %+v with %d schedule days, want a salary of 1000.00 and none", p, days)
	}
	if _, err := change(changed.ID, Change{From: date(2026, 12, 18), Pay: &Pay{ShiftRate: "50"}}); err != nil {
		t.Errorf("changing to a rate per shift: %v", err)
	}

	// A salaried row with a schedule from before loses it when changed, and its hours block nothing.
	salaried := salariedRole(t, pool)
	moved, err := change(salaried, Change{From: from, Pay: &Pay{Salary: "1200"}})
	if err != nil {
		t.Fatalf("changing the salaried role: %v", err)
	}
	if p, days := payOf(t, pool, moved.ID); p != (Pay{Salary: "1200.00"}) || days != 0 {
		t.Errorf("new salaried row %+v with %d schedule days, want a salary of 1200.00 and none", p, days)
	}
}
