package costs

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

var now = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

const (
	orgID   = "00000000-0000-0000-0000-00000000ca01"
	otherID = "00000000-0000-0000-0000-00000000cb01"
	owner   = "00000000-0000-0000-0000-0000000000d1" // holds Owner
	picker  = "00000000-0000-0000-0000-0000000000d2" // point.costs.edit in an organisation role
	viewer  = "00000000-0000-0000-0000-0000000000d3" // org.costs.view only
	nobody  = "00000000-0000-0000-0000-0000000000d4" // org.staff.view only
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

// fixture: an organisation with four employees, each holding one role since 2026-01-01, and another
// organisation with a category of its own, whose id it returns.
func fixture(t *testing.T) (*pgxpool.Pool, pgtype.UUID) {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, o := range []string{orgID, otherID} {
		exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Org', now(), now())`, o)
	}
	give := func(user, name string, isOwner bool, rights []access.Right) {
		t.Helper()
		var roleID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, $2, $3, now(), now()) RETURNING id::text`,
			orgID, name, isOwner).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, string(r))
		}
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		var empID string
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`,
			orgID, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now())`, empID, roleID)
	}
	give(owner, "Owner", true, access.OwnerRights())
	give(picker, "Point manager", false, []access.Right{access.PointCostsEdit})
	give(viewer, "Accountant", false, []access.Right{access.OrgCostsView})
	give(nobody, "HR", false, []access.Right{access.OrgStaffView})
	var foreign string
	if err := pool.QueryRow(ctx, `INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Theirs', now(), now()) RETURNING id::text`, otherID).Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	return pool, uuid(t, foreign)
}

func subject(t *testing.T, pool *pgxpool.Pool, user string) *access.Subject {
	t.Helper()
	s, err := access.Load(context.Background(), pool, uuid(t, user), uuid(t, orgID), now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// addCost gives the category a shared one-off cost.
func addCost(t *testing.T, pool *pgxpool.Pool, category pgtype.UUID) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO costs (id, org_id, category_id, name, kind, amount,
		starts_on, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'Repair', 'one_off', 100,
		'2026-12-01', now(), now())`, orgID, category); err != nil {
		t.Fatalf("cost: %v", err)
	}
}

func uuidText(id pgtype.UUID) string {
	v, _ := id.Value()
	return v.(string)
}

func names(list []Category) string {
	var out []string
	for _, c := range list {
		out = append(out, c.Name)
	}
	return strings.Join(out, ",")
}

// The fixture's organisation is written straight to the database, with no categories, as one
// registered before this feature is, and as registering a new one leaves it.
func TestANewOrganisationHasNoCategories(t *testing.T) {
	pool, _ := fixture(t)
	list, err := Categories(context.Background(), pool, subject(t, pool, owner))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("categories = %+v, want none", list)
	}
}

func TestCategoriesAreReadWithCostsViewAnywhere(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	rent, err := CreateCategory(ctx, pool, s, " Аренда ", now)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if rent.Name != "Аренда" || rent.Hidden || rent.Costs != 0 {
		t.Errorf("created = %+v", rent)
	}
	for _, name := range []string{"utilities", "Bookkeeping"} {
		if _, err := CreateCategory(ctx, pool, s, name, now); err != nil {
			t.Fatal(err)
		}
	}
	old, err := CreateCategory(ctx, pool, s, "Advertising", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateCategory(ctx, pool, s, old.ID, "Advertising", true, now); err != nil {
		t.Fatal(err)
	}
	addCost(t, pool, rent.ID)
	addCost(t, pool, rent.ID)

	for _, user := range []string{owner, picker, viewer} {
		list, err := Categories(ctx, pool, subject(t, pool, user))
		if err != nil {
			t.Fatalf("%s reads: %v", user, err)
		}
		// Shown ones by name in any letter case, hidden ones last; names as entered.
		if got := names(list); got != "Bookkeeping,utilities,Аренда,Advertising" {
			t.Errorf("%s reads %s", user, got)
		}
		if !list[3].Hidden || list[0].Hidden || list[2].Costs != 2 || list[0].Costs != 0 {
			t.Errorf("%s reads %+v", user, list)
		}
	}
	if _, err := Categories(ctx, pool, subject(t, pool, nobody)); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without costs.view: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestWritesNeedOrgCostsEdit(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	c, err := CreateCategory(ctx, pool, subject(t, pool, owner), "Rent", now)
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{picker, viewer, nobody} {
		s := subject(t, pool, user)
		if _, err := CreateCategory(ctx, pool, s, "Other", now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s creates: error %v, want %v", user, err, access.ErrNotFound)
		}
		if _, err := UpdateCategory(ctx, pool, s, c.ID, "Other", true, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s changes: error %v, want %v", user, err, access.ErrNotFound)
		}
		if err := DeleteCategory(ctx, pool, s, c.ID); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s deletes: error %v, want %v", user, err, access.ErrNotFound)
		}
	}
}

func TestANameIsNotRepeatedWhateverItsCase(t *testing.T) {
	pool, foreign := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	rent, err := CreateCategory(ctx, pool, s, "Rent", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateCategory(ctx, pool, s, "RENT", now); !errors.Is(err, ErrCategoryNameTaken) {
		t.Errorf("the name in another case: error %v, want %v", err, ErrCategoryNameTaken)
	}
	// Another organisation's names do not count.
	if _, err := CreateCategory(ctx, pool, s, "theirs", now); err != nil {
		t.Errorf("another organisation's name: %v", err)
	}
	if _, err := UpdateCategory(ctx, pool, s, rent.ID, "THEIRS", false, now); !errors.Is(err, ErrCategoryNameTaken) {
		t.Errorf("renaming to a name taken: error %v, want %v", err, ErrCategoryNameTaken)
	}
	// A category keeps its own name in another case.
	if u, err := UpdateCategory(ctx, pool, s, rent.ID, "rent", false, now); err != nil || u.Name != "rent" {
		t.Errorf("renaming in another case: %+v %v", u, err)
	}
	for _, name := range []string{"  ", strings.Repeat("я", 101)} {
		if _, err := CreateCategory(ctx, pool, s, name, now); !errors.Is(err, ErrCategoryName) {
			t.Errorf("name %q: error %v, want %v", name, err, ErrCategoryName)
		}
		if _, err := UpdateCategory(ctx, pool, s, rent.ID, name, false, now); !errors.Is(err, ErrCategoryName) {
			t.Errorf("renaming to %q: error %v, want %v", name, err, ErrCategoryName)
		}
	}
	if _, err := CreateCategory(ctx, pool, s, strings.Repeat("я", 100), now); err != nil {
		t.Errorf("a name of 100 characters: %v", err)
	}
	// Another organisation's category is not found.
	if _, err := UpdateCategory(ctx, pool, s, foreign, "Mine", false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("changing another organisation's: error %v, want %v", err, access.ErrNotFound)
	}
	if err := DeleteCategory(ctx, pool, s, foreign); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting another organisation's: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestHiddenNotDeletedOnceACostHasIt(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	rent, err := CreateCategory(ctx, pool, s, "Rent", now)
	if err != nil {
		t.Fatal(err)
	}
	spare, err := CreateCategory(ctx, pool, s, "Spare", now)
	if err != nil {
		t.Fatal(err)
	}
	addCost(t, pool, rent.ID)
	if err := DeleteCategory(ctx, pool, s, rent.ID); !errors.Is(err, ErrCategoryHasCosts) {
		t.Errorf("deleting a category with a cost: error %v, want %v", err, ErrCategoryHasCosts)
	}
	h, err := UpdateCategory(ctx, pool, s, rent.ID, "Rent", true, now)
	if err != nil || !h.Hidden || h.Costs != 1 {
		t.Errorf("hiding: %+v %v", h, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM costs WHERE category_id = $1`, rent.ID); n != 1 {
		t.Error("the cost lost its hidden category")
	}
	if g, err := UpdateCategory(ctx, pool, s, rent.ID, "Rent", false, now); err != nil || g.Hidden {
		t.Errorf("showing again: %+v %v", g, err)
	}
	if err := DeleteCategory(ctx, pool, s, spare.ID); err != nil {
		t.Errorf("deleting a category with no costs: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM cost_categories WHERE id = $1`, spare.ID); n != 0 {
		t.Error("the category was not deleted")
	}
	if err := DeleteCategory(ctx, pool, s, spare.ID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting it again: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestEveryWriteIsRecorded(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	c, err := CreateCategory(ctx, pool, s, "Rent", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateCategory(ctx, pool, s, c.ID, "Lease", true, now); err != nil {
		t.Fatal(err)
	}
	if err := DeleteCategory(ctx, pool, s, c.ID); err != nil {
		t.Fatal(err)
	}
	key := "cost_categories/" + uuidText(c.ID)
	for action, where := range map[string]string{
		ActionCreateCategory: `payload->'after'->$4::text->>'name' = 'Rent'
			AND (payload->'after'->$4::text->>'is_active')::boolean`,
		ActionUpdateCategory: `payload->'before'->$4::text->>'name' = 'Rent'
			AND payload->'after'->$4::text->>'name' = 'Lease'
			AND (payload->'before'->$4::text->>'is_active')::boolean
			AND NOT (payload->'after'->$4::text->>'is_active')::boolean`,
		ActionDeleteCategory: `payload->'before'->$4::text->>'name' = 'Lease'`,
	} {
		if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND org_id = $2
			AND target_id = $3 AND `+where, action, orgID, c.ID, key); n != 1 {
			t.Errorf("%s: %d records, want 1", action, n)
		}
	}
}
