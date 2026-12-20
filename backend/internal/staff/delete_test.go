package staff

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func TestAnEmployeeWhoNeverHeldARoleIsDeletedWithEveryInvitation(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// Eve has an open invitation; a used and a revoked one go with her too.
	if _, err := pool.Exec(ctx, `INSERT INTO invitations (id, employee_id, code, expires_at, used_at, revoked_at,
		created_by, created_at) VALUES
		(gen_random_uuid(), $1, 'EVE0000002', '2026-12-01', '2026-11-25', NULL, $2, now()),
		(gen_random_uuid(), $1, 'EVE0000003', '2026-12-01', NULL, '2026-11-26', $2, now())`, eve, uEdit); err != nil {
		t.Fatal(err)
	}
	// The lead holds point.staff.edit at P1 only: an employee with no role is reached by any point scope.
	if err := Delete(ctx, pool, subject(t, pool, uPoint), uuid(t, eve), now); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	var employees, invitations int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM employees WHERE id = $1),
		(SELECT count(*) FROM invitations WHERE employee_id = $1)`, eve).Scan(&employees, &invitations); err != nil {
		t.Fatal(err)
	}
	if employees != 0 || invitations != 0 {
		t.Errorf("left: %d employees and %d invitations, want none", employees, invitations)
	}
	// The open invitation stops working.
	if _, err := InvitationByCode(ctx, pool, "EVE0000001", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the open invitation after the delete: error %v, want %v", err, access.ErrNotFound)
	}
	if got := names(t, pool, uView, Filter{Former: true}); slices.Contains(got, "Eve") {
		t.Errorf("list = %v, want Eve gone", got)
	}

	// One record targeting the employee, with every deleted row before and no invitation code.
	var records int
	var target, keys string
	var withCode bool
	if err := pool.QueryRow(ctx, `SELECT count(*), max(target_type || '/' || target_id::text),
		max((SELECT string_agg(split_part(k, '/', 1), ',' ORDER BY split_part(k, '/', 1))
		     FROM jsonb_object_keys(payload->'before') k)),
		bool_or(payload::text LIKE '%EVE000000%')
		FROM audit_records WHERE action = $1`, ActionDeleteEmployee).Scan(&records, &target, &keys, &withCode); err != nil {
		t.Fatal(err)
	}
	if records != 1 || target != "employees/"+eve {
		t.Errorf("%d records targeting %q, want 1 targeting employees/%s", records, target, eve)
	}
	if keys != "employees,invitations,invitations,invitations" {
		t.Errorf("before holds %q, want the employee and the three invitations", keys)
	}
	if withCode {
		t.Error("an invitation code is in the log; it is a credential")
	}
}

func TestDeletingKeepsTheEarlierRecordsAndALinkedUser(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	addUser(t, pool, uNew)
	created, err := Create(ctx, pool, subject(t, pool, uEdit), "Fiona", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE employees SET user_id = $1 WHERE id = $2`, uNew, created.ID); err != nil {
		t.Fatal(err)
	}
	if err := Delete(ctx, pool, subject(t, pool, uEdit), created.ID, now); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	var users, creations int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM users WHERE id = $1),
		(SELECT count(*) FROM audit_records WHERE action = $2 AND target_id = $3)`,
		uNew, ActionCreateEmployee, created.ID).Scan(&users, &creations); err != nil {
		t.Fatal(err)
	}
	if users != 1 || creations != 1 {
		t.Errorf("%d users and %d creation records, want the user and the record kept", users, creations)
	}
	// The user no longer belongs to the organisation.
	s, err := access.Load(ctx, pool, uuid(t, uNew), uuid(t, orgID), now)
	if err != nil {
		t.Fatal(err)
	}
	if s.EmployeeID.Valid {
		t.Errorf("the user is still employee %v of the organisation after the delete", s.EmployeeID)
	}
}

func TestAnEmployeeWhoHasEverHeldARoleIsNotDeleted(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// Dan's role ended on 2026-06-30: former, still with a history. Gil's role ended on its first day.
	const gil = "00000000-0000-0000-0000-00000000ee08"
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
		VALUES ($1, $2, 'Gil', now(), now())`, gil, orgID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, ends_on, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, '2026-12-10', '2026-12-10', now(), now())`, gil, barista); err != nil {
		t.Fatal(err)
	}
	for _, emp := range []string{anna, dan, gil} {
		if err := Delete(ctx, pool, subject(t, pool, uEdit), uuid(t, emp), now); !errors.Is(err, ErrHeldRole) {
			t.Errorf("Delete %s: error %v, want %v", emp, err, ErrHeldRole)
		}
	}
	var employees, records int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM employees WHERE id IN ($1, $2, $3)),
		(SELECT count(*) FROM audit_records WHERE action = $4)`, anna, dan, gil, ActionDeleteEmployee).Scan(&employees,
		&records); err != nil {
		t.Fatal(err)
	}
	if employees != 3 || records != 0 {
		t.Errorf("%d employees and %d records, want all three kept and nothing recorded", employees, records)
	}
}

func TestDeletingNeedsStaffEditReachingTheEmployee(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// HR only views; Anna holds no staff right; the lead's P1 does not reach Boris at P2.
	for _, c := range []struct{ user, employee string }{{uView, eve}, {uAnna, eve}, {uPoint, boris}} {
		if err := Delete(ctx, pool, subject(t, pool, c.user), uuid(t, c.employee), now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s deleting %s: error %v, want %v", c.user, c.employee, err, access.ErrNotFound)
		}
	}
	if err := Delete(ctx, pool, subject(t, pool, uEdit), uuid(t, "00000000-0000-0000-0000-00000000ee99"), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("no such employee: error %v, want %v", err, access.ErrNotFound)
	}
}
