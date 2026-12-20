package shifts

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

// The shifts_every_pay feature (#508): an assignment under any role valid on the day at the point,
// whatever its pay, and no check against salary hours.

const other = "00000000-0000-0000-0000-00000000ef06"

func TestWithShiftsEveryPayAnyRoleValidAtThePointIsPutOnAShift(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// Monday 14 December: Vera's salaried Head has hours 09:00–13:00.
	salaried(t, pool, map[int][2]string{1: {"09:00", "13:00"}})
	var head pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM roles WHERE org_id = $1 AND name = 'Head'`, orgID).Scan(&head); err != nil {
		t.Fatal(err)
	}
	// Other holds Runner at P1, paid by the shift.
	if _, err := pool.Exec(ctx, `WITH r AS (
			INSERT INTO roles (id, level, org_id, name, default_shift_rate, created_at, updated_at)
			VALUES (gen_random_uuid(), 'point', $1, 'Runner', 50, now(), now()) RETURNING id),
		er AS (INSERT INTO employee_roles (id, employee_id, role_id, shift_rate, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), $2, r.id, 50, '2026-01-01', now(), now() FROM r RETURNING id)
		INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		SELECT gen_random_uuid(), er.id, $3, now() FROM er`, orgID, other, p1); err != nil {
		t.Fatal(err)
	}

	// An unpaid role.
	if b, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, boris), From: "08:00", To: "12:00",
		EveryPay: true}); err != nil || b.RoleID != uuid(t, barista) {
		t.Errorf("an unpaid role: %+v, %v; want Barista", b, err)
	}
	// A rate per shift.
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, other), EveryPay: true}); err != nil {
		t.Errorf("a rate per shift: %v", err)
	}
	// A salaried role, within its old salary hours: they are not checked.
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), RoleID: head, From: "12:00", To: "14:00",
		EveryPay: true})
	if err != nil {
		t.Fatalf("a salaried role at its old hours: %v", err)
	}
	if a.RoleID != head {
		t.Errorf("role %v, want Head", a.RoleID)
	}
	// Vera holds Cleaner and Head, both valid at P1: one is chosen.
	if _, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, vera), EveryPay: true}); !errors.Is(err, ErrRole) {
		t.Errorf("two roles, none chosen: error %v, want %v", err, ErrRole)
	}
	// Changing the times passes the same checks: salary hours are not met.
	if _, err := ChangeTimes(ctx, pool, subject(t, pool, uManager), uuid(t, p1), a.ID, "10:00", "12:00", true, now); err != nil {
		t.Errorf("new times within the old salary hours: %v", err)
	}
	// ... but not over another assignment of hers.
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), RoleID: uuid(t, cleaner),
		From: "15:00", To: "17:00", EveryPay: true}); err != nil {
		t.Fatalf("Vera as cleaner later: %v", err)
	}
	if _, err := ChangeTimes(ctx, pool, subject(t, pool, uManager), uuid(t, p1), a.ID, "14:00", "16:00", true,
		now); !errors.Is(err, ErrOverlap) {
		t.Errorf("new times over another assignment: error %v, want %v", err, ErrOverlap)
	}

	// The rest stays: overlap with another assignment of the employee, and the role valid that day
	// at the point.
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, boris), From: "11:00", To: "15:00",
		EveryPay: true}); !errors.Is(err, ErrOverlap) {
		t.Errorf("overlapping another assignment: error %v, want %v", err, ErrOverlap)
	}
	if _, err := assign(t, pool, p2, day(14), Request{EmployeeID: uuid(t, boris), EveryPay: true}); !errors.Is(err, ErrRole) {
		t.Errorf("a role not at the point: error %v, want %v", err, ErrRole)
	}
	if _, err := assign(t, pool, p1, day(1).AddDate(0, 0, -1), Request{EmployeeID: uuid(t, anna),
		EveryPay: true}); !errors.Is(err, ErrRole) {
		t.Errorf("a role not yet valid: error %v, want %v", err, ErrRole)
	}
}

func TestWithoutShiftsEveryPayOnlyAnHourlyRateIsPutOnAShift(t *testing.T) {
	pool := fixture(t)
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, boris)}); !errors.Is(err, ErrRole) {
		t.Errorf("an unpaid role: error %v, want %v", err, ErrRole)
	}
	salaried(t, pool, map[int][2]string{1: {"09:00", "13:00"}})
	if _, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), RoleID: uuid(t, cleaner),
		From: "12:00", To: "14:00"}); !errors.Is(err, ErrSalaryHours) {
		t.Errorf("meeting salary hours: error %v, want %v", err, ErrSalaryHours)
	}
}
