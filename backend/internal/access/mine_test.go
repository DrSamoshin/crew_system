package access

import (
	"context"
	"slices"
	"testing"
)

func TestMyOrganisationsOfAnEmployee(t *testing.T) {
	pool := fixture(t)
	mine, err := MyOrganisations(context.Background(), pool, load(t, pool, manager, ""), "", today)
	if err != nil {
		t.Fatalf("MyOrganisations: %v", err)
	}
	if mine.Platform || len(mine.List) != 1 {
		t.Fatalf("mine = %+v, want organisation A only", mine)
	}
	o := mine.List[0]
	if o.ID != id(t, orgA) || !o.Employee || !slices.Equal(o.Roles, []string{"Manager"}) {
		t.Errorf("organisation = %+v, want A with Manager", o)
	}

	// A former employee still sees the organisation, with no role today.
	formerMine, _ := MyOrganisations(context.Background(), pool, load(t, pool, former, ""), "", today)
	if len(formerMine.List) != 1 || len(formerMine.List[0].Roles) != 0 {
		t.Errorf("former = %+v", formerMine)
	}

	// A deactivated organisation is left out.
	if _, err := pool.Exec(context.Background(), "UPDATE organisations SET is_active = false WHERE id = $1", orgA); err != nil {
		t.Fatal(err)
	}
	gone, _ := MyOrganisations(context.Background(), pool, load(t, pool, manager, ""), "", today)
	if len(gone.List) != 0 || gone.Platform {
		t.Errorf("after deactivation = %+v, want nothing", gone)
	}
}

func TestMyOrganisationsOfAnAdministrator(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// The administrator is also an employee of B, which comes first.
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 'Admin', now(), now())`, orgB, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE organisations SET name = 'Alpha', is_active = false WHERE id = $1", orgA); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE organisations SET name = 'Beta' WHERE id = $1", orgB); err != nil {
		t.Fatal(err)
	}
	mine, err := MyOrganisations(ctx, pool, load(t, pool, admin, ""), "", today)
	if err != nil {
		t.Fatalf("MyOrganisations: %v", err)
	}
	if !mine.Platform || len(mine.List) != 2 {
		t.Fatalf("mine = %+v, want every organisation", mine)
	}
	if mine.List[0].ID != id(t, orgB) || !mine.List[0].Employee {
		t.Errorf("first = %+v, want their own B", mine.List[0])
	}
	if mine.List[1].ID != id(t, orgA) || mine.List[1].Active || mine.List[1].Employee {
		t.Errorf("second = %+v, want the deactivated A", mine.List[1])
	}
	found, _ := MyOrganisations(ctx, pool, load(t, pool, admin, ""), "alp", today)
	if len(found.List) != 1 || found.List[0].ID != id(t, orgA) {
		t.Errorf("search = %+v, want Alpha", found)
	}
	none, _ := MyOrganisations(ctx, pool, load(t, pool, admin, ""), "%", today)
	if len(none.List) != 0 {
		t.Errorf("a search of %% = %+v, want nothing", none)
	}
}

func TestEffectiveRights(t *testing.T) {
	pool := fixture(t)
	eff := load(t, pool, manager, orgA).Effective()
	var org []Right
	for _, e := range eff.Org {
		if e.ViaPlatformRole {
			t.Errorf("%s marked as from a platform role", e.Right)
		}
		org = append(org, e.Right)
	}
	if want := []Right{OrgStaffView, PointShiftsView}; !slices.Equal(org, want) {
		t.Errorf("org rights = %v, want %v", org, want)
	}

	baristaEff := load(t, pool, barista, orgA).Effective()
	if got := baristaEff.Points[id(t, pointA1)]; !slices.Equal(got, []Right{PointShiftsEdit, PointShiftsView}) {
		t.Errorf("point rights = %v, want shifts edit and view", got)
	}
	if len(baristaEff.Org) != 0 {
		t.Errorf("org rights = %v, want none", baristaEff.Org)
	}

	adminIn := load(t, pool, admin, orgB).Effective()
	if len(adminIn.Org) == 0 {
		t.Fatal("an administrator has no rights in an organisation")
	}
	for _, e := range adminIn.Org {
		if !e.ViaPlatformRole {
			t.Errorf("%s not marked as from a platform role", e.Right)
		}
		if level, _ := LevelOf(e.Right); level == Platform {
			t.Errorf("a platform right %s listed inside an organisation", e.Right)
		}
	}
	nobody := load(t, pool, barista, orgB).Effective()
	if len(nobody.Org) != 0 || len(nobody.Points) != 0 {
		t.Errorf("a stranger's rights = %+v", nobody)
	}
}

// An administrator who is also an employee: what the employee's role grants is theirs, the rest
// comes from the platform role.
func TestEffectiveRightsMixed(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO platform_assignments (id, user_id, role_id, created_at)
		SELECT gen_random_uuid(), $1, id, now() FROM roles WHERE level = 'platform' AND name = 'Administrator'`,
		manager); err != nil {
		t.Fatal(err)
	}
	via := map[Right]bool{}
	for _, e := range load(t, pool, manager, orgA).Effective().Org {
		via[e.Right] = e.ViaPlatformRole
	}
	if v, ok := via[OrgStaffView]; !ok || v {
		t.Errorf("org.staff.view: held %v, via platform %v; want the employee's own", ok, v)
	}
	if v, ok := via[OrgStaffEdit]; !ok || !v {
		t.Errorf("org.staff.edit: held %v, via platform %v; want from the platform role", ok, v)
	}
}
