package shifts

import (
	"context"
	"testing"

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
