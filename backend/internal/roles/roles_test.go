package roles

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

var now = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

const (
	orgID   = "00000000-0000-0000-0000-00000000aa01"
	otherID = "00000000-0000-0000-0000-00000000bb01"
	owner   = "00000000-0000-0000-0000-0000000000c1" // holds Owner
	manager = "00000000-0000-0000-0000-0000000000c2" // org.roles.edit, org.staff.view, point.shifts.edit
	viewer  = "00000000-0000-0000-0000-0000000000c3" // org.roles.view only
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

// fixture: an organisation with Owner, Manager and Viewer roles, each held by one employee since
// 2026-01-01, and another organisation with a role of its own. It returns the id of that role.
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
	role := func(org, name string, isOwner bool, rights []access.Right) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, is_owner, default_salary,
			created_at, updated_at) VALUES (gen_random_uuid(), 'org', $1, $2, $3, 1500, now(), now())
			RETURNING id::text`, org, name, isOwner).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, id, string(r))
		}
		return id
	}
	give := func(user, roleID string) {
		t.Helper()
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
	give(owner, role(orgID, "Owner", true, access.OwnerRights()))
	give(manager, role(orgID, "Manager", false, []access.Right{access.OrgRolesEdit, access.OrgStaffView,
		access.PointShiftsEdit}))
	give(viewer, role(orgID, "Viewer", false, []access.Right{access.OrgRolesView}))
	foreign := role(otherID, "Theirs", false, nil)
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

func TestList(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	list, err := List(ctx, pool, subject(t, pool, viewer), now)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var names []string
	for _, r := range list {
		names = append(names, r.Name)
	}
	if want := []string{"Owner", "Manager", "Viewer"}; !slices.Equal(names, want) {
		t.Fatalf("roles = %v, want %v (Owner first, then by name)", names, want)
	}
	if !list[0].Owner || len(list[0].Rights) != len(access.OwnerRights()) || list[0].Employees != 1 ||
		list[0].DefaultSalary != "1500.00" || list[0].DefaultHourlyRate != "" || list[0].Level != LevelOrg {
		t.Errorf("Owner = %+v", list[0])
	}
	if want := []access.Right{access.OrgRolesEdit, access.OrgStaffView, access.PointShiftsEdit}; !slices.Equal(list[1].Rights, want) {
		t.Errorf("Manager rights = %v, want %v", list[1].Rights, want)
	}
	// Nobody holds a role on a day before the assignments start.
	before, err := List(ctx, pool, subject(t, pool, viewer), time.Date(2025, 12, 31, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if before[0].Employees != 0 {
		t.Errorf("employees before the assignments = %d, want 0", before[0].Employees)
	}
	if _, err := List(ctx, pool, subject(t, pool, manager), now); err != nil {
		t.Errorf("with org.roles.edit (edit includes view): %v", err)
	}
}

func TestListNeedsTheRight(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ('00000000-0000-0000-0000-0000000000c9', 'Admin-less', now(), now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '00000000-0000-0000-0000-0000000000c9', 'E', now(), now())`, orgID); err != nil {
		t.Fatal(err)
	}
	none := subject(t, pool, "00000000-0000-0000-0000-0000000000c9")
	if _, err := List(ctx, pool, none, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.roles.view: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestCreate(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	r, err := Create(ctx, pool, s, LevelPoint, Draft{Name: " Barista ",
		Rights: []string{"point.shifts.view", "point.shifts.edit", "point.shifts.view"}, DefaultHourlyRate: "9.5"}, now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if r.Name != "Barista" || r.Level != LevelPoint || r.Owner || r.Employees != 0 ||
		r.DefaultHourlyRate != "9.50" || r.DefaultSalary != "" ||
		!slices.Equal(r.Rights, []access.Right{access.PointShiftsEdit, access.PointShiftsView}) {
		t.Errorf("created = %+v", r)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'createRole' AND org_id = $1
		AND target_id = $2`, orgID, r.ID); n != 1 {
		t.Error("the creation was not recorded")
	}
	// The same name at another level is another role; at the same level, in any case, it is taken.
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "barista", Rights: []string{}}, now); err != nil {
		t.Errorf("the name at the other level: %v", err)
	}
	if _, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "BARISTA", Rights: []string{}}, now); !errors.Is(err, ErrNameTaken) {
		t.Errorf("the name taken: error %v, want %v", err, ErrNameTaken)
	}
	// A role may carry no pay and no rights at all.
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "Accountant", Rights: []string{"org.payroll.view"}}, now); err != nil {
		t.Errorf("an access-only role: %v", err)
	}
}

func TestCreateValidates(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	for _, c := range []struct {
		what  string
		level string
		d     Draft
		want  error
	}{
		{"a device role", "device", Draft{Name: "Till"}, ErrLevel},
		{"a platform role", "platform", Draft{Name: "Admin"}, ErrLevel},
		{"no name", LevelOrg, Draft{Name: "  "}, ErrName},
		{"a long name", LevelOrg, Draft{Name: strings.Repeat("a", 101)}, ErrName},
		{"an unknown right", LevelOrg, Draft{Name: "A", Rights: []string{"org.stock.view"}}, ErrRight},
		{"a platform right", LevelOrg, Draft{Name: "B", Rights: []string{"platform.orgs.view"}}, ErrRight},
		{"an org right in a point role", LevelPoint, Draft{Name: "C", Rights: []string{"org.staff.view"}}, ErrRight},
		{"a malformed salary", LevelOrg, Draft{Name: "D", DefaultSalary: "-5"}, ErrPay},
		{"three decimals", LevelOrg, Draft{Name: "E", DefaultHourlyRate: "9.505"}, ErrPay},
	} {
		if _, err := Create(ctx, pool, s, c.level, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM roles WHERE org_id = $1`, orgID); n != 3 {
		t.Errorf("roles = %d, want the three of the fixture", n)
	}
}

func TestNobodyAssemblesMoreThanTheyHold(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	m := subject(t, pool, manager)
	if _, err := Create(ctx, pool, m, LevelOrg, Draft{Name: "Payroll", Rights: []string{"org.payroll.view"}}, now); !errors.Is(err, ErrNotHeld) {
		t.Errorf("a right the author lacks: error %v, want %v", err, ErrNotHeld)
	}
	// point.shifts.edit held in an org role reaches every point, and edit includes view.
	if _, err := Create(ctx, pool, m, LevelPoint, Draft{Name: "Barista", Rights: []string{"point.shifts.view"}}, now); err != nil {
		t.Errorf("a right the author holds: %v", err)
	}
	if _, err := Create(ctx, pool, subject(t, pool, viewer), LevelOrg, Draft{Name: "X"}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.roles.edit: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestUpdate(t *testing.T) {
	pool, foreign := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	r, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Barista", Rights: []string{"point.shifts.view"},
		DefaultSalary: "1000"}, now)
	if err != nil {
		t.Fatal(err)
	}
	u, err := Update(ctx, pool, s, r.ID, Draft{Name: "Senior barista",
		Rights: []string{"point.shifts.edit", "point.staff.view"}, DefaultHourlyRate: "10"}, now)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if u.Name != "Senior barista" || u.Level != LevelPoint || u.DefaultSalary != "" || u.DefaultHourlyRate != "10.00" ||
		!slices.Equal(u.Rights, []access.Right{access.PointShiftsEdit, access.PointStaffView}) {
		t.Errorf("updated = %+v", u)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'updateRole' AND target_id = $1
		AND payload ? 'before' AND payload ? 'after'`, r.ID); n != 1 {
		t.Error("the change was not recorded")
	}
	// The level is fixed: a point role takes no org right.
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Senior barista", Rights: []string{"org.staff.view"}}, now); !errors.Is(err, ErrRight) {
		t.Errorf("an org right in a point role: error %v, want %v", err, ErrRight)
	}
	if _, err := Update(ctx, pool, s, foreign, Draft{Name: "Mine"}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a role of another organisation: error %v, want %v", err, access.ErrNotFound)
	}
	if _, err := Update(ctx, pool, subject(t, pool, manager), r.ID, Draft{Name: "Senior barista",
		Rights: []string{"point.payroll.view"}}, now); !errors.Is(err, ErrNotHeld) {
		t.Errorf("a right the author lacks: error %v, want %v", err, ErrNotHeld)
	}
}

func TestOwnersRightsDoNotChange(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	list, err := List(ctx, pool, s, now)
	if err != nil {
		t.Fatal(err)
	}
	ownerRole := list[0]
	all := make([]string, 0, len(ownerRole.Rights))
	for _, r := range ownerRole.Rights {
		all = append(all, string(r))
	}
	if _, err := Update(ctx, pool, s, ownerRole.ID, Draft{Name: "Owner", Rights: all[1:]}, now); !errors.Is(err, ErrOwnerRights) {
		t.Errorf("removing a right of Owner: error %v, want %v", err, ErrOwnerRights)
	}
	// Its name and default pay change, its rights resent unchanged — costs, claude and sales ones
	// included, from OwnerRights(), while those flags are off (Draft.Costs, Draft.Claude and
	// Draft.Sales false); the manager, who lacks most of its rights, may do it too.
	if !slices.Contains(all, string(access.PointSalesEdit)) {
		t.Fatalf("Owner rights %v lack %s", all, access.PointSalesEdit)
	}
	u, err := Update(ctx, pool, subject(t, pool, manager), ownerRole.ID, Draft{Name: "Founder", Rights: all,
		DefaultSalary: "2000"}, now)
	if err != nil {
		t.Fatalf("renaming Owner: %v", err)
	}
	if !u.Owner || u.Name != "Founder" || u.DefaultSalary != "2000.00" || len(u.Rights) != len(all) {
		t.Errorf("Owner after = %+v", u)
	}
}

func TestRemove(t *testing.T) {
	pool, foreign := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)

	// A role nobody has ever held is deleted, with its rights.
	fresh, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Barista", Rights: []string{"point.shifts.view"}}, now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if out, err := Remove(ctx, pool, s, fresh.ID, now); err != nil || out != Deleted {
		t.Fatalf("remove a role never held: %v, %v; want deleted", out, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM roles WHERE id = $1`, fresh.ID); n != 0 {
		t.Errorf("roles left = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM role_rights WHERE role_id = $1`, fresh.ID); n != 0 {
		t.Errorf("rights left = %d, want 0", n)
	}

	// A role with a history is archived; the assignment holding it runs on.
	list, err := List(ctx, pool, s, now)
	if err != nil {
		t.Fatal(err)
	}
	viewerRole := list[2]
	if out, err := Remove(ctx, pool, s, viewerRole.ID, now); err != nil || out != Archived {
		t.Fatalf("remove a role with a history: %v, %v; want archived", out, err)
	}
	list, err = List(ctx, pool, s, now)
	if err != nil {
		t.Fatal(err)
	}
	if !list[2].Archived || list[2].Employees != 1 || list[0].Archived {
		t.Errorf("roles = %+v, want Viewer archived and still held", list)
	}
	// Its rights still apply to the assignment holding it.
	if _, err := List(ctx, pool, subject(t, pool, viewer), now); err != nil {
		t.Errorf("org.roles.view through the archived role: %v", err)
	}
	if _, err := Remove(ctx, pool, s, viewerRole.ID, now); !errors.Is(err, ErrArchived) {
		t.Errorf("remove it again: error %v, want %v", err, ErrArchived)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionDeleteRole); n != 2 {
		t.Errorf("audit records = %d, want 2", n)
	}

	// Owner is never archived or deleted.
	if _, err := Remove(ctx, pool, s, list[0].ID, now); !errors.Is(err, ErrOwner) {
		t.Errorf("remove Owner: error %v, want %v", err, ErrOwner)
	}
	if _, err := Remove(ctx, pool, subject(t, pool, viewer), list[1].ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.roles.edit: error %v, want %v", err, access.ErrNotFound)
	}
	if _, err := Remove(ctx, pool, s, foreign, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("another organisation's role: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestARoleIsPaidOneWay(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	both := Draft{Name: "Both", DefaultSalary: "1000", DefaultHourlyRate: "10", OneWay: true}
	if _, err := Create(ctx, pool, s, LevelOrg, both, now); !errors.Is(err, ErrPayBoth) {
		t.Errorf("creating with both: error %v, want %v", err, ErrPayBoth)
	}
	for _, d := range []Draft{
		{Name: "Salaried", DefaultSalary: "1000", OneWay: true},
		{Name: "Hourly", DefaultHourlyRate: "10", OneWay: true},
		{Name: "Unpaid", OneWay: true},
	} {
		if _, err := Create(ctx, pool, s, LevelOrg, d, now); err != nil {
			t.Errorf("creating %s: %v", d.Name, err)
		}
	}
	r, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Barista", DefaultHourlyRate: "10", OneWay: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Barista", DefaultSalary: "900", DefaultHourlyRate: "10",
		OneWay: true}, now); !errors.Is(err, ErrPayBoth) {
		t.Errorf("changing to both: error %v, want %v", err, ErrPayBoth)
	}
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Barista", DefaultSalary: "900", OneWay: true}, now); err != nil {
		t.Errorf("changing to a salary alone: %v", err)
	}
}

func TestARoleTakesARatePerShift(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	r, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Runner", DefaultShiftRate: "60", OneWay: true}, now)
	if err != nil {
		t.Fatalf("creating with a rate per shift: %v", err)
	}
	if r.DefaultShiftRate != "60.00" || r.DefaultSalary != "" || r.DefaultHourlyRate != "" {
		t.Errorf("created %+v, want a rate per shift of 60.00 alone", r)
	}
	for _, d := range []Draft{
		{Name: "Salary and shift", DefaultSalary: "1000", DefaultShiftRate: "60"},
		{Name: "Hourly and shift", DefaultHourlyRate: "10", DefaultShiftRate: "60"},
		{Name: "Salary and hourly", DefaultSalary: "1000", DefaultHourlyRate: "10"},
	} {
		d.OneWay = true
		if _, err := Create(ctx, pool, s, LevelPoint, d, now); !errors.Is(err, ErrPayBoth) {
			t.Errorf("creating %s: error %v, want %v", d.Name, err, ErrPayBoth)
		}
	}
	if _, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Bad", DefaultShiftRate: "6.123"},
		now); !errors.Is(err, ErrPay) {
		t.Errorf("a malformed rate per shift: error %v, want %v", err, ErrPay)
	}
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Runner", DefaultSalary: "900", DefaultShiftRate: "60",
		OneWay: true}, now); !errors.Is(err, ErrPayBoth) {
		t.Errorf("changing to a salary and a rate per shift: error %v, want %v", err, ErrPayBoth)
	}
	u, err := Update(ctx, pool, s, r.ID, Draft{Name: "Runner", DefaultSalary: "900", OneWay: true}, now)
	if err != nil {
		t.Fatalf("changing to a salary alone: %v", err)
	}
	if u.DefaultSalary != "900.00" || u.DefaultShiftRate != "" {
		t.Errorf("changed %+v, want a salary of 900.00 alone", u)
	}
}

func TestCostsRightsFollowTheFlag(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	// With the flag off a role is not given a costs right.
	off := Draft{Name: "Accountant", Rights: []string{"org.costs.view"}}
	if _, err := Create(ctx, pool, s, LevelOrg, off, now); !errors.Is(err, ErrRight) {
		t.Errorf("a costs right with the flag off: error %v, want %v", err, ErrRight)
	}
	r, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Manager", Rights: []string{"point.shifts.view"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Manager", Rights: []string{"point.costs.edit"}}, now); !errors.Is(err, ErrRight) {
		t.Errorf("adding a costs right with the flag off: error %v, want %v", err, ErrRight)
	}
	// With the flag on it is given like any other right, by an author who holds it.
	on := Draft{Name: "Manager", Rights: []string{"point.costs.edit", "point.costs.view"}, Costs: true}
	u, err := Update(ctx, pool, s, r.ID, on, now)
	if err != nil {
		t.Fatalf("a costs right with the flag on: %v", err)
	}
	if !slices.Equal(u.Rights, []access.Right{access.PointCostsEdit, access.PointCostsView}) {
		t.Errorf("rights = %v", u.Rights)
	}
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "Accountant", Rights: []string{"org.costs.view"},
		Costs: true}, now); err != nil {
		t.Errorf("an org costs right with the flag on: %v", err)
	}
	if _, err := Create(ctx, pool, subject(t, pool, manager), LevelPoint, Draft{Name: "Buyer",
		Rights: []string{"point.costs.view"}, Costs: true}, now); !errors.Is(err, ErrNotHeld) {
		t.Errorf("a costs right the author lacks: error %v, want %v", err, ErrNotHeld)
	}
	// A role that already holds costs rights keeps them with the flag off.
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Point manager",
		Rights: []string{"point.costs.edit", "point.costs.view"}}, now); err != nil {
		t.Errorf("keeping costs rights with the flag off: %v", err)
	}
}

func TestClaudeRightsFollowTheFlag(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	// With the flag off a role is not given a claude right.
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "Analyst", Rights: []string{"org.claude.view"}}, now); !errors.Is(err, ErrRight) {
		t.Errorf("a claude right with the flag off: error %v, want %v", err, ErrRight)
	}
	r, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Manager", Rights: []string{"point.shifts.view"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Manager", Rights: []string{"point.claude.view"}}, now); !errors.Is(err, ErrRight) {
		t.Errorf("adding a claude right with the flag off: error %v, want %v", err, ErrRight)
	}
	// With the flag on it is given like any other right, by an author who holds it.
	u, err := Update(ctx, pool, s, r.ID, Draft{Name: "Manager", Rights: []string{"point.claude.view"}, Claude: true}, now)
	if err != nil {
		t.Fatalf("a claude right with the flag on: %v", err)
	}
	if !slices.Equal(u.Rights, []access.Right{access.PointClaudeView}) {
		t.Errorf("rights = %v", u.Rights)
	}
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "Analyst", Rights: []string{"org.claude.view"},
		Claude: true}, now); err != nil {
		t.Errorf("an org claude right with the flag on: %v", err)
	}
	if _, err := Create(ctx, pool, subject(t, pool, manager), LevelPoint, Draft{Name: "Asker",
		Rights: []string{"point.claude.view"}, Claude: true}, now); !errors.Is(err, ErrNotHeld) {
		t.Errorf("a claude right the author lacks: error %v, want %v", err, ErrNotHeld)
	}
	// claude has view only: an edit right is not a right.
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "Editor", Rights: []string{"org.claude.edit"},
		Claude: true}, now); !errors.Is(err, ErrRight) {
		t.Errorf("org.claude.edit: error %v, want %v", err, ErrRight)
	}
	// A role that already holds a claude right keeps it with the flag off.
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Point manager", Rights: []string{"point.claude.view"}}, now); err != nil {
		t.Errorf("keeping a claude right with the flag off: %v", err)
	}
}

func TestCatalogAndPricesRightsFollowTheFlag(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	// With the flag off a role is given neither a catalog nor a prices right.
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "Chef", Rights: []string{"org.catalog.edit"}}, now); !errors.Is(err, ErrRight) {
		t.Errorf("a catalog right with the flag off: error %v, want %v", err, ErrRight)
	}
	r, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Manager", Rights: []string{"point.shifts.view"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Manager", Rights: []string{"point.prices.view"}}, now); !errors.Is(err, ErrRight) {
		t.Errorf("adding a prices right with the flag off: error %v, want %v", err, ErrRight)
	}
	// With the flag on they are given like any other right, by an author who holds them.
	on := Draft{Name: "Manager", Rights: []string{"point.prices.edit", "point.prices.view"}, Catalogue: true}
	u, err := Update(ctx, pool, s, r.ID, on, now)
	if err != nil {
		t.Fatalf("a prices right with the flag on: %v", err)
	}
	if !slices.Equal(u.Rights, []access.Right{access.PointPricesEdit, access.PointPricesView}) {
		t.Errorf("rights = %v", u.Rights)
	}
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "Chef", Rights: []string{"org.catalog.edit",
		"point.prices.view"}, Catalogue: true}, now); err != nil {
		t.Errorf("catalog and prices rights in an organisation role with the flag on: %v", err)
	}
	if _, err := Create(ctx, pool, subject(t, pool, manager), LevelPoint, Draft{Name: "Pricer",
		Rights: []string{"point.prices.view"}, Catalogue: true}, now); !errors.Is(err, ErrNotHeld) {
		t.Errorf("a prices right the author lacks: error %v, want %v", err, ErrNotHeld)
	}
	// catalog is an organisation feature: a point role cannot hold it.
	if _, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Cook", Rights: []string{"org.catalog.view"},
		Catalogue: true}, now); err == nil {
		t.Error("a point role was given org.catalog.view")
	}
	// A role that already holds a prices right keeps it with the flag off.
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Point manager",
		Rights: []string{"point.prices.edit", "point.prices.view"}}, now); err != nil {
		t.Errorf("keeping prices rights with the flag off: %v", err)
	}
}

func TestStockAndInventoryRightsFollowTheFlag(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	for _, right := range []string{"point.stock.edit", "point.inventory.view"} {
		if _, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Barista " + right, Rights: []string{right}}, now); !errors.Is(err, ErrRight) {
			t.Errorf("%s with the flag off: error %v, want %v", right, err, ErrRight)
		}
	}
	r, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Storekeeper", Rights: []string{"point.stock.edit",
		"point.inventory.edit"}, Stock: true}, now)
	if err != nil {
		t.Fatalf("stock and inventory rights with the flag on: %v", err)
	}
	if !slices.Equal(r.Rights, []access.Right{access.PointInventoryEdit, access.PointStockEdit}) {
		t.Errorf("rights = %v", r.Rights)
	}
	// Stock is a point feature: an organisation role holds it too, reaching every point.
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "Buyer", Rights: []string{"point.stock.view"},
		Stock: true}, now); err != nil {
		t.Errorf("point.stock.view in an organisation role: %v", err)
	}
	// A role that already holds them keeps them with the flag off.
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Store", Rights: []string{"point.stock.edit",
		"point.inventory.edit"}}, now); err != nil {
		t.Errorf("keeping stock rights with the flag off: %v", err)
	}
}

// The purchasing rights are given only while the stock_limits flag is on, at a point role and at an
// organisation role; a role that holds them keeps them with the flag off (#1015). See
// docs/operations/supply/restocking.md#rights.
func TestPurchasingRightsFollowTheFlag(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	// The stock flag is on and stock_limits off: only stock_limits gates purchasing.
	for _, right := range []string{"point.purchasing.edit", "point.purchasing.view"} {
		if _, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Buyer " + right, Rights: []string{right},
			Stock: true}, now); !errors.Is(err, ErrRight) {
			t.Errorf("%s with the flag off: error %v, want %v", right, err, ErrRight)
		}
	}
	r, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Buyer", Rights: []string{"point.purchasing.edit"},
		StockLimits: true}, now)
	if err != nil {
		t.Fatalf("purchasing rights with the flag on: %v", err)
	}
	if !slices.Equal(r.Rights, []access.Right{access.PointPurchasingEdit}) {
		t.Errorf("rights = %v", r.Rights)
	}
	// Purchasing is a point feature: an organisation role holds it too, reaching every point.
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "Head buyer", Rights: []string{"point.purchasing.edit"},
		StockLimits: true}, now); err != nil {
		t.Errorf("point.purchasing.edit in an organisation role: %v", err)
	}
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Purchasing", Rights: []string{"point.purchasing.edit"}},
		now); err != nil {
		t.Errorf("keeping purchasing rights with the flag off: %v", err)
	}
}

// The sales rights are given only while the sales flag is on, at a point role and at an organisation
// role, and without the stock flag; a role that holds them keeps them with the flag off (#1116). See
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
func TestSalesRightsFollowTheFlag(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	for _, right := range []string{"point.sales.edit", "point.sales.view"} {
		if _, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Cashier " + right, Rights: []string{right},
			Stock: true}, now); !errors.Is(err, ErrRight) {
			t.Errorf("%s with the flag off: error %v, want %v", right, err, ErrRight)
		}
	}
	// Selling is apart from stock: the stock flag off does not stop it.
	r, err := Create(ctx, pool, s, LevelPoint, Draft{Name: "Barista", Rights: []string{"point.sales.edit"},
		Sales: true}, now)
	if err != nil {
		t.Fatalf("sales rights with the flag on: %v", err)
	}
	if !slices.Equal(r.Rights, []access.Right{access.PointSalesEdit}) {
		t.Errorf("rights = %v", r.Rights)
	}
	if _, err := Create(ctx, pool, s, LevelOrg, Draft{Name: "Head of sales", Rights: []string{"point.sales.view"},
		Sales: true}, now); err != nil {
		t.Errorf("point.sales.view in an organisation role: %v", err)
	}
	if _, err := Update(ctx, pool, s, r.ID, Draft{Name: "Cashier", Rights: []string{"point.sales.edit"}},
		now); err != nil {
		t.Errorf("keeping sales rights with the flag off: %v", err)
	}
}
