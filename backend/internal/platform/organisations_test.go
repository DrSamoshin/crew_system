package platform

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func TestListOrganisations(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	orgID := uuid(t, "00000000-0000-0000-0000-0000000000f1")
	if _, err := pool.Exec(ctx, `INSERT INTO organisations (id, name, created_at, updated_at)
		VALUES ($1, 'Coffee on Mira', now(), now()), (gen_random_uuid(), 'Bakery 50%', now(), now())`,
		orgID); err != nil {
		t.Fatal(err)
	}
	// Two employees hold a role today; a third, former one holds none.
	if _, err := pool.Exec(ctx, `
		WITH role AS (
			INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, 'Staff', now(), now()) RETURNING id
		), emp AS (
			INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			SELECT gen_random_uuid(), $1, n, now(), now() FROM unnest(ARRAY['A', 'B', 'C']) AS n
			RETURNING id, display_name
		)
		INSERT INTO employee_roles (id, employee_id, role_id, starts_on, ends_on, created_at, updated_at)
		SELECT gen_random_uuid(), emp.id, role.id, '2026-01-01',
			CASE WHEN emp.display_name = 'C' THEN DATE '2026-06-30' END, now(), now()
		FROM emp, role`, orgID); err != nil {
		t.Fatal(err)
	}
	list, err := ListOrganisations(ctx, pool, admin, "", regNow)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 || list[1].ID != orgID || list[1].Employees != 2 || !list[1].Active {
		t.Errorf("list = %+v, want Bakery then Coffee on Mira with 2 employees", list)
	}
	found, _ := ListOrganisations(ctx, pool, admin, "mira", regNow)
	if len(found) != 1 || found[0].ID != orgID {
		t.Errorf("search mira = %+v", found)
	}
	literal, _ := ListOrganisations(ctx, pool, admin, "50%", regNow)
	if len(literal) != 1 || literal[0].Name != "Bakery 50%" {
		t.Errorf("search 50%% = %+v", literal)
	}
	if _, err := ListOrganisations(ctx, pool, nobody, "", regNow); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without platform.orgs.view: error %v", err)
	}
}

func TestDeactivateAndReactivate(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	orgID := uuid(t, "00000000-0000-0000-0000-0000000000f1")
	if _, err := pool.Exec(ctx, `INSERT INTO organisations (id, name, created_at, updated_at)
		VALUES ($1, 'Coffee', now(), now())`, orgID); err != nil {
		t.Fatal(err)
	}
	if err := SetOrganisationActive(ctx, pool, nobody, orgID, false, regNow); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without platform.orgs.edit: error %v", err)
	}
	if err := SetOrganisationActive(ctx, pool, admin, orgID, false, regNow); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM organisations WHERE id = $1 AND NOT is_active", orgID); n != 1 {
		t.Error("the organisation was not deactivated, or it is gone")
	}
	// It disappears for its employees, and a platform role still enters it.
	employeeUser := uuid(t, "00000000-0000-0000-0000-0000000000c3")
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'Emp', now(), now())`, employeeUser); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 'Emp', now(), now())`, orgID, employeeUser); err != nil {
		t.Fatal(err)
	}
	if _, err := access.Load(ctx, pool, employeeUser, orgID, regNow); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an employee of the deactivated organisation: error %v, want %v", err, access.ErrNotFound)
	}
	employee, _ := access.Load(ctx, pool, employeeUser, pgtype.UUID{}, regNow)
	if mine, _ := access.MyOrganisations(ctx, pool, employee, "", regNow); len(mine.List) != 0 {
		t.Errorf("choosing an organisation still offers it: %+v", mine)
	}
	if _, err := access.Load(ctx, pool, admin.UserID, orgID, regNow); err != nil {
		t.Errorf("the administrator could not enter it: %v", err)
	}
	if err := SetOrganisationActive(ctx, pool, admin, orgID, false, regNow); !errors.Is(err, ErrNoChange) {
		t.Errorf("deactivating twice: error %v, want %v", err, ErrNoChange)
	}
	if err := SetOrganisationActive(ctx, pool, admin, orgID, true, regNow); err != nil {
		t.Fatalf("reactivate: %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM organisations WHERE id = $1 AND is_active", orgID); n != 1 {
		t.Error("the organisation was not reactivated")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE org_id = $1
		AND action IN ('deactivateOrganisation', 'reactivateOrganisation')`, orgID); n != 2 {
		t.Errorf("records = %d, want 2", n)
	}
	missing := uuid(t, "00000000-0000-0000-0000-00000000dead")
	if err := SetOrganisationActive(ctx, pool, admin, missing, false, regNow); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an unknown organisation: error %v", err)
	}
}
