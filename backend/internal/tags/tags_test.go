package tags

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

// The organisation's list of tags for orders (#1112). See docs/operations/selling/tags.md and
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

var now = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

const (
	orgID   = "00000000-0000-0000-0000-00000000fa01"
	otherID = "00000000-0000-0000-0000-00000000fb01"
	pointID = "00000000-0000-0000-0000-00000000fa11"
	editor  = "00000000-0000-0000-0000-0000000000f1" // org.settings.edit
	viewer  = "00000000-0000-0000-0000-0000000000f2" // org.settings.view
	nobody  = "00000000-0000-0000-0000-0000000000f3" // an employee with no settings right
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// fixture: two organisations, a point and three employees of the first.
func fixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, o := range []string{orgID, otherID} {
		exec(t, pool, `INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Coffee', now(), now())`, o)
	}
	exec(t, pool, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, pointID, orgID)
	for user, rights := range map[string][]string{
		editor: {"org.settings.edit"},
		viewer: {"org.settings.view"},
		nobody: {"org.staff.view"},
	} {
		exec(t, pool, `INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		var roleID, empID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, $2, now(), now()) RETURNING id::text`, orgID, user).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(t, pool, `INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, r)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`,
			orgID, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		exec(t, pool, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now())`, empID, roleID)
	}
	return pool
}

func subject(t *testing.T, pool *pgxpool.Pool, user string) *access.Subject {
	t.Helper()
	s, err := access.Load(context.Background(), pool, uuid(t, user), uuid(t, orgID), now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

// carry writes a guest's order at the point that carries the tag.
func carry(t *testing.T, pool *pgxpool.Pool, tagID pgtype.UUID) {
	t.Helper()
	var orderID string
	if err := pool.QueryRow(context.Background(), `INSERT INTO orders (id, point_id, number, occurred_on, type,
		customer, status, created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 1, '2026-12-30',
		'takeaway', 'guest', 'open', $2, now(), now()) RETURNING id::text`, pointID, editor).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO order_tags (order_id, tag_id) VALUES ($1, $2)`, orderID, tagID)
}

func TestTagsAreAddedWithAName(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, editor)
	insta, err := Create(ctx, pool, s, "  Instagram ", now)
	if err != nil || insta.Name != "Instagram" || insta.Hidden || insta.Used {
		t.Fatalf("created = %+v, %v", insta, err)
	}
	if _, err := Create(ctx, pool, s, strings.Repeat("я", 50), now); err != nil {
		t.Errorf("a name of 50 characters: %v", err)
	}
	for _, c := range []struct {
		what, name string
		want       error
	}{
		{"no name", "  ", ErrName},
		{"a name of 51 characters", strings.Repeat("a", 51), ErrName},
		{"the same name in other letters", "INSTAGRAM", ErrNameTaken},
	} {
		if _, err := Create(ctx, pool, s, c.name, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	exec(t, pool, `INSERT INTO tags (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Instagram', now(), now())`, otherID)
	list, err := List(ctx, pool, subject(t, pool, viewer))
	if err != nil || len(list) != 2 {
		t.Errorf("list = %+v, %v", list, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionCreate); n != 2 {
		t.Errorf("%d records of an added tag, want 2", n)
	}
}

func TestTagsAreRenamedHiddenAndDeletedWhileUnused(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, editor)
	staff, err := Create(ctx, pool, s, "Staff", now)
	if err != nil {
		t.Fatal(err)
	}
	spare, err := Create(ctx, pool, s, "Spare", now)
	if err != nil {
		t.Fatal(err)
	}
	carry(t, pool, staff.ID)

	// A new name shows on past orders too: they refer to the tag.
	renamed, err := Update(ctx, pool, s, staff.ID, "Our staff", false, now)
	if err != nil || renamed.Name != "Our staff" || !renamed.Used {
		t.Errorf("renamed = %+v, %v", renamed, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM order_tags ot JOIN tags t ON t.id = ot.tag_id
		WHERE t.name = 'Our staff'`); n != 1 {
		t.Error("the order does not show the new name")
	}
	if _, err := Update(ctx, pool, s, staff.ID, "spare", false, now); !errors.Is(err, ErrNameTaken) {
		t.Errorf("a name taken: error %v, want %v", err, ErrNameTaken)
	}
	if _, err := Update(ctx, pool, s, staff.ID, "Our staff", true, now); err != nil {
		t.Errorf("hiding: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM order_tags WHERE tag_id = $1`, staff.ID); n != 1 {
		t.Error("a hidden tag left the order")
	}
	list, err := List(ctx, pool, subject(t, pool, viewer))
	if err != nil || len(list) != 2 || list[0].Name != "Spare" || list[1].Name != "Our staff" || !list[1].Hidden ||
		!list[1].Used || list[0].Used {
		t.Errorf("list, hidden last = %+v, %v", list, err)
	}
	if err := Delete(ctx, pool, s, staff.ID); !errors.Is(err, ErrUsed) {
		t.Errorf("deleting a used tag: error %v, want %v", err, ErrUsed)
	}
	if err := Delete(ctx, pool, s, spare.ID); err != nil {
		t.Errorf("deleting an unused tag: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM tags`); n != 1 {
		t.Errorf("%d tags left, want 1", n)
	}
	for action, want := range map[string]int{ActionUpdate: 2, ActionDelete: 1} {
		if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1`, action); n != want {
			t.Errorf("%d records of %s, want %d", n, action, want)
		}
	}
	var foreign pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO tags (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Theirs', now(), now()) RETURNING id`, otherID).Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(ctx, pool, s, foreign, "Mine", false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("renaming another organisation's: error %v, want not found", err)
	}
	if err := Delete(ctx, pool, s, foreign); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting another organisation's: error %v, want not found", err)
	}
}

func TestTagsNeedTheSettingsRights(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	if _, err := List(ctx, pool, subject(t, pool, nobody)); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("list without settings.view: error %v, want not found", err)
	}
	staff, err := Create(ctx, pool, subject(t, pool, editor), "Staff", now)
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{viewer, nobody} {
		s := subject(t, pool, user)
		if _, err := Create(ctx, pool, s, "Mine", now); err == nil {
			t.Errorf("%s added a tag without settings.edit", user)
		}
		if _, err := Update(ctx, pool, s, staff.ID, "Mine", true, now); err == nil {
			t.Errorf("%s changed a tag without settings.edit", user)
		}
		if err := Delete(ctx, pool, s, staff.ID); err == nil {
			t.Errorf("%s deleted a tag without settings.edit", user)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM tags WHERE name = 'Staff' AND is_active`); n != 1 {
		t.Error("a tag changed without the right")
	}
}
