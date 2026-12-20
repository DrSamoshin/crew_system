package shifts

import (
	"context"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/points"
)

func TestThePointsWithShiftsNeedNoPointsView(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// The manager's Lead, a point role at P1 and P2, holds point.shifts.edit and no points.view.
	list, err := points.WithShifts(ctx, pool, subject(t, pool, uManager), now)
	if err != nil {
		t.Fatalf("WithShifts: %v", err)
	}
	if len(list) != 2 || list[0].Name != "P1" || list[1].Name != "P2" || list[0].Timezone != "Europe/Vilnius" ||
		list[0].Hours["monday"].Open != "08:00" {
		t.Errorf("points = %+v", list)
	}
	// Nobody sees a point their shifts right does not reach.
	if list, err := points.WithShifts(ctx, pool, subject(t, pool, uOther), now); err != nil || len(list) != 0 {
		t.Errorf("no right: %+v, %v", list, err)
	}
	// An organisation role holding shifts reaches every point.
	for _, q := range []string{
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000cf09', 'org', '` + orgID + `', 'Scheduler', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right")
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000cf09', 'point.shifts.view')`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000ef06', '00000000-0000-0000-0000-00000000cf09',
			'2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if list, err := points.WithShifts(ctx, pool, subject(t, pool, uOther), now); err != nil || len(list) != 3 {
		t.Errorf("an organisation role: %+v, %v", list, err)
	}
}

func TestTheCardsCountTodaysPeopleOnShiftOnThePointsClock(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// Today is Sunday 13 December in Vilnius, 14:00 there. Anna twice and Vera at P1 count as two.
	for _, r := range []Request{
		{EmployeeID: uuid(t, anna), From: "08:00", To: "10:00"},
		{EmployeeID: uuid(t, anna), From: "18:00", To: "19:00"},
		{EmployeeID: uuid(t, vera), From: "12:00", To: "16:00"},
	} {
		if _, err := assign(t, pool, p1, day(13), r); err != nil {
			t.Fatal(err)
		}
	}
	// Tomorrow does not count.
	if _, err := assign(t, pool, p2, day(14), Request{EmployeeID: uuid(t, vera), From: "08:00", To: "10:00"}); err != nil {
		t.Fatal(err)
	}
	list, err := points.WithShifts(ctx, pool, subject(t, pool, uManager), now)
	if err != nil {
		t.Fatal(err)
	}
	people, err := points.OnShiftToday(ctx, pool, list, now)
	if err != nil {
		t.Fatalf("OnShiftToday: %v", err)
	}
	if people[uuid(t, p1)] != 2 || people[uuid(t, p2)] != 0 {
		t.Errorf("people = %v, want 2 at P1 and none at P2", people)
	}
	// Late in the evening in Vilnius it is already Monday there: Vera's shift at P2 is today.
	people, err = points.OnShiftToday(ctx, pool, list, time.Date(2026, 12, 13, 22, 30, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if people[uuid(t, p1)] != 0 || people[uuid(t, p2)] != 1 {
		t.Errorf("Monday in Vilnius: people = %v, want none at P1 and one at P2", people)
	}
}
