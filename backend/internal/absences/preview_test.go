package absences

import (
	"context"
	"errors"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

const reckoner = "00000000-0000-0000-0000-0000000000b5" // org.absences.edit and org.payroll.view

func TestAPreviewNamesTheAssignmentsInTheWayAndWritesNothing(t *testing.T) {
	pool := fixture(t)
	scheduleAnna(t, pool) // the editor holds org.absences.edit only
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + reckoner + `', 'R', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000c0e3', 'org', '` + orgID + `', 'Manager', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right") VALUES
			(gen_random_uuid(), '00000000-0000-0000-0000-00000000c0e3', 'org.absences.edit'),
			(gen_random_uuid(), '00000000-0000-0000-0000-00000000c0e3', 'org.payroll.view')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000ef10', '` + orgID + `', '` + reckoner + `', 'R', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000ef10', '00000000-0000-0000-0000-00000000c0e3',
			'2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var before int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM absences`).Scan(&before); err != nil {
		t.Fatal(err)
	}

	// 19–23 June: the scheduled assignment on 20 June is in the way, the missed one on 22 June is not.
	paid := Draft{Kind: PaidVacation, StartsOn: date("2026-06-19"), EndsOn: date("2026-06-23")}
	p, err := GetPreview(ctx, pool, subject(t, pool, reckoner), uuid(t, anna), paid)
	if err != nil {
		t.Fatalf("GetPreview: %v", err)
	}
	if len(p.InTheWay) != 1 || p.InTheWay[0].PointName != "P1" ||
		p.InTheWay[0].Date.Time.Format("2006-01-02") != "2026-06-20" {
		t.Errorf("in the way = %+v, want the scheduled one on 2026-06-20", p.InTheWay)
	}
	// No earnings in the months before it: the suggestion is zero, as createAbsence would save it.
	if p.Calculated == nil || p.Calculated.StringFixed(2) != "0.00" {
		t.Errorf("suggestion = %v, want 0.00", p.Calculated)
	}

	// Without payroll.view no amount; for other kinds there is none to suggest.
	p, err = GetPreview(ctx, pool, subject(t, pool, editor), uuid(t, anna), paid)
	if err != nil || p.Calculated != nil || len(p.InTheWay) != 1 {
		t.Errorf("without payroll.view: %+v, %v; want the assignment and no amount", p, err)
	}
	p, err = GetPreview(ctx, pool, subject(t, pool, reckoner), uuid(t, anna),
		Draft{Kind: SickLeave, StartsOn: date("2026-06-22"), EndsOn: date("2026-06-22")})
	if err != nil || p.Calculated != nil || len(p.InTheWay) != 0 {
		t.Errorf("a sick leave over a missed assignment: %+v, %v; want nothing in the way, no amount", p, err)
	}

	// Only org.absences.edit reads it, and only for an employee of the organisation.
	if _, err := GetPreview(ctx, pool, subject(t, pool, viewer), uuid(t, anna), paid); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with absences.view: %v, want %v", err, access.ErrNotFound)
	}
	if _, err := GetPreview(ctx, pool, subject(t, pool, reckoner), uuid(t, stranger), paid); !errors.Is(err,
		access.ErrNotFound) {
		t.Errorf("another organisation's employee: %v, want %v", err, access.ErrNotFound)
	}
	if _, err := GetPreview(ctx, pool, subject(t, pool, reckoner), uuid(t, anna),
		Draft{Kind: PaidVacation, StartsOn: date("2026-06-23"), EndsOn: date("2026-06-19")}); !errors.Is(err, ErrDates) {
		t.Errorf("the last day before the first: %v, want %v", err, ErrDates)
	}
	if _, err := GetPreview(ctx, pool, subject(t, pool, reckoner), uuid(t, anna),
		Draft{Kind: "holiday", StartsOn: date("2026-06-19"), EndsOn: date("2026-06-19")}); !errors.Is(err, ErrKind) {
		t.Errorf("an unknown kind: %v, want %v", err, ErrKind)
	}

	var after int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM absences`).Scan(&after); err != nil || after != before {
		t.Errorf("absences after previews = %d, %v; want %d", after, err, before)
	}
}
