package absences

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const editor = "00000000-0000-0000-0000-0000000000b3" // org.absences.edit

// scheduleAnna adds an editor and puts Anna on a point on 20 June 08:00–12:00 UTC, scheduled,
// and on 22 June, missed.
func scheduleAnna(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + editor + `', 'Ed', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000c0e1', 'org', '` + orgID + `', 'HR', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right")
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000c0e1', 'org.absences.edit')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000ef0e', '` + orgID + `', '` + editor + `', 'Ed', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000ef0e', '00000000-0000-0000-0000-00000000c0e1',
			'2026-01-01', now(), now())`,
		`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000bf01', '` + orgID + `', 'P1', 'UTC', '2026-01-01', now(), now())`,
		`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at) VALUES
			('00000000-0000-0000-0000-0000000005a1', '00000000-0000-0000-0000-00000000bf01', '2026-06-20',
			 '2026-06-20 08:00Z', '2026-06-20 12:00Z', now(), now()),
			('00000000-0000-0000-0000-0000000005a2', '00000000-0000-0000-0000-00000000bf01', '2026-06-22',
			 '2026-06-22 08:00Z', '2026-06-22 12:00Z', now(), now())`,
		`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, status,
			created_by, created_at, updated_at)
			SELECT gen_random_uuid(), s.id, '` + anna + `', '00000000-0000-0000-0000-00000000c0e1', s.starts_at,
			s.ends_at, CASE WHEN s.date = '2026-06-22' THEN 'missed' ELSE 'scheduled' END, '` + editor + `', now(), now()
			FROM shifts s WHERE s.point_id = '00000000-0000-0000-0000-00000000bf01'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func TestAnAbsenceOverScheduledAssignmentsIsRefusedNamingThem(t *testing.T) {
	pool := fixture(t)
	scheduleAnna(t, pool)
	ctx := context.Background()
	s := subject(t, pool, editor)
	_, err := Create(ctx, pool, s, uuid(t, anna), Draft{Kind: UnpaidVacation, StartsOn: date("2026-06-19"),
		EndsOn: date("2026-06-21")}, date("2026-06-18"))
	if !errors.Is(err, ErrScheduled) || !strings.HasSuffix(err.Error(), "P1 on 2026-06-20, 08:00–12:00") {
		t.Errorf("over a scheduled assignment: %v, want it named", err)
	}
	// A missed one does not block it: the sick leave is recorded over the day.
	a, err := Create(ctx, pool, s, uuid(t, anna), Draft{Kind: SickLeave, StartsOn: date("2026-06-22"),
		EndsOn: date("2026-06-22")}, date("2026-06-22"))
	if err != nil {
		t.Fatalf("over a missed assignment: %v", err)
	}
	// Moving it over the scheduled one is refused as well.
	_, err = Change(ctx, pool, s, uuid(t, anna), a.ID, Draft{Kind: SickLeave, StartsOn: date("2026-06-20"),
		EndsOn: date("2026-06-22")}, date("2026-06-22"))
	if !errors.Is(err, ErrScheduled) {
		t.Errorf("moved over a scheduled assignment: %v, want %v", err, ErrScheduled)
	}
}
