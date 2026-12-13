package platform

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func TestListAdministrators(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	list, err := ListAdministrators(ctx, pool, admin)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].ID != admin.UserID || list[0].Name != "Owner" {
		t.Errorf("administrators = %+v, want the one Administrator", list)
	}
	if _, err := ListAdministrators(ctx, pool, nobody); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without platform.admins.view: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestSearchUsers(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, email, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), 'Anna Petrova', 'anna@example.com', true, now(), now()),
		       (gen_random_uuid(), 'Boris', 'boris_50%@example.com', true, now(), now()),
		       (gen_random_uuid(), 'Anna Gone', 'gone@example.com', false, now(), now())`); err != nil {
		t.Fatal(err)
	}
	byName, err := SearchUsers(ctx, pool, admin, "anna")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(byName) != 1 || byName[0].Name != "Anna Petrova" || byName[0].Email != "anna@example.com" {
		t.Errorf("search anna = %+v, want only the active Anna", byName)
	}
	byEmail, _ := SearchUsers(ctx, pool, admin, "_50%@")
	if len(byEmail) != 1 || byEmail[0].Name != "Boris" {
		t.Errorf("search by email = %+v, want Boris", byEmail)
	}
	if empty, _ := SearchUsers(ctx, pool, admin, "  "); len(empty) != 0 {
		t.Errorf("an empty search = %+v, want nobody", empty)
	}
	if _, err := SearchUsers(ctx, pool, nobody, "anna"); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without platform.admins.edit: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestAppointAdministrator(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	if _, err := AppointAdministrator(ctx, pool, nobody, nobody.UserID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without platform.admins.edit: error %v, want %v", err, access.ErrNotFound)
	}
	u, err := AppointAdministrator(ctx, pool, admin, nobody.UserID)
	if err != nil {
		t.Fatalf("Appoint: %v", err)
	}
	if u.ID != nobody.UserID || u.Name != "Other" {
		t.Errorf("appointed = %+v", u)
	}
	if n := count(t, pool, administrators, nobody.UserID); n != 1 {
		t.Errorf("Administrator assignments = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'appointAdministrator'
		AND user_id = $1 AND org_id IS NULL AND target_type = 'platform_assignments'`, admin.UserID); n != 1 {
		t.Error("the appointment was not recorded")
	}
	if _, err := AppointAdministrator(ctx, pool, admin, nobody.UserID); !errors.Is(err, ErrAlreadyAdministrator) {
		t.Errorf("appointing twice: error %v, want %v", err, ErrAlreadyAdministrator)
	}
	missing := uuid(t, "00000000-0000-0000-0000-00000000dead")
	if _, err := AppointAdministrator(ctx, pool, admin, missing); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a user who never signed in: error %v, want %v", err, access.ErrNotFound)
	}
	inactive := uuid(t, "00000000-0000-0000-0000-0000000000c9")
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, is_active, created_at, updated_at)
		VALUES ($1, 'Gone', false, now(), now())`, inactive); err != nil {
		t.Fatal(err)
	}
	if _, err := AppointAdministrator(ctx, pool, admin, inactive); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an inactive user: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestRemoveAdministrator(t *testing.T) {
	pool, admin, other := admins(t)
	ctx := context.Background()
	if err := RemoveAdministrator(ctx, pool, other, admin.UserID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without platform.admins.edit: error %v, want %v", err, access.ErrNotFound)
	}
	if err := RemoveAdministrator(ctx, pool, admin, admin.UserID); !errors.Is(err, ErrRemoveSelf) {
		t.Errorf("removing oneself: error %v, want %v", err, ErrRemoveSelf)
	}
	if err := RemoveAdministrator(ctx, pool, admin, other.UserID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("removing a user who is not an administrator: error %v, want %v", err, access.ErrNotFound)
	}
	if _, err := AppointAdministrator(ctx, pool, admin, other.UserID); err != nil {
		t.Fatal(err)
	}
	if err := RemoveAdministrator(ctx, pool, admin, other.UserID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if n := count(t, pool, administrators, other.UserID); n != 0 {
		t.Error("the administrator was not removed")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'removeAdministrator'
		AND user_id = $1 AND payload ? 'before'`, admin.UserID); n != 1 {
		t.Error("the removal was not recorded with what was removed")
	}
}

func TestRemoveRefusesTheLastAdministrator(t *testing.T) {
	pool, admin, other := admins(t)
	ctx := context.Background()
	// A platform role that may edit administrators but is not Administrator: its holder would
	// leave the platform with nobody to run it by removing the last Administrator.
	if _, err := pool.Exec(ctx, `
		WITH role AS (
			INSERT INTO roles (id, level, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'platform', 'Admin keeper', now(), now()) RETURNING id
		), rights AS (
			INSERT INTO role_rights (id, role_id, "right")
			SELECT gen_random_uuid(), id, 'platform.admins.edit' FROM role
		)
		INSERT INTO platform_assignments (id, user_id, role_id, created_at)
		SELECT gen_random_uuid(), $1, id, now() FROM role`, other.UserID); err != nil {
		t.Fatal(err)
	}
	keeper, err := access.Load(ctx, pool, other.UserID, pgtype.UUID{}, regNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := RemoveAdministrator(ctx, pool, keeper, admin.UserID); !errors.Is(err, ErrLastAdministrator) {
		t.Errorf("removing the last administrator: error %v, want %v", err, ErrLastAdministrator)
	}
	if n := count(t, pool, administrators, admin.UserID); n != 1 {
		t.Error("the last administrator was removed")
	}
}

func TestAnInactiveAdministratorDoesNotCount(t *testing.T) {
	pool, admin, other := admins(t)
	ctx := context.Background()
	if _, err := AppointAdministrator(ctx, pool, admin, other.UserID); err != nil {
		t.Fatal(err)
	}
	other, err := access.Load(ctx, pool, other.UserID, pgtype.UUID{}, regNow)
	if err != nil {
		t.Fatal(err)
	}
	// The administrator appointed first is deactivated later.
	if _, err := pool.Exec(ctx, `UPDATE users SET is_active = false WHERE id = $1`, admin.UserID); err != nil {
		t.Fatal(err)
	}
	list, err := ListAdministrators(ctx, pool, other)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].ID != other.UserID {
		t.Errorf("administrators = %+v, want only the active one", list)
	}
	// The deactivated one can be removed; the last active one is kept by the self rule.
	if err := RemoveAdministrator(ctx, pool, other, admin.UserID); err != nil {
		t.Errorf("removing the deactivated administrator: %v", err)
	}
}
