package staff

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

var now = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

const (
	orgID  = "00000000-0000-0000-0000-00000000ad01"
	p1     = "00000000-0000-0000-0000-00000000bd01"
	p2     = "00000000-0000-0000-0000-00000000bd02"
	uView  = "00000000-0000-0000-0000-0000000000a1" // HR: org.staff.view
	uPoint = "00000000-0000-0000-0000-0000000000a2" // Lead: point.staff.edit at P1
	uEdit  = "00000000-0000-0000-0000-0000000000a3" // Admin: org.staff.edit
	uAnna  = "00000000-0000-0000-0000-0000000000a4"
	anna   = "00000000-0000-0000-0000-00000000ee01" // Barista at P1, linked
	boris  = "00000000-0000-0000-0000-00000000ee02" // Barista at P2
	dan    = "00000000-0000-0000-0000-00000000ee03" // Barista at P1 until 2026-06-30: former
	eve    = "00000000-0000-0000-0000-00000000ee04" // no role, an invitation out
	lead   = "00000000-0000-0000-0000-00000000ee05"
)

var barista pgtype.UUID

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

func fixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Coffee', now(), now())`, orgID)
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at) VALUES
		($1, $3, 'P1', 'Europe/Vilnius', '2026-01-01', now(), now()),
		($2, $3, 'P2', 'Europe/Vilnius', '2026-01-01', now(), now())`, p1, p2, orgID)
	for _, u := range []string{uView, uPoint, uEdit, uAnna} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, u)
	}
	role := func(level, name string, rights ...string) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, now(), now()) RETURNING id::text`, level, orgID, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, id, r)
		}
		return id
	}
	employee := func(id, name string, user any) {
		t.Helper()
		exec(`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ($1, $2, $3, $4, now(), now())`, id, orgID, user, name)
	}
	give := func(emp, roleID string, ends any, points ...string) {
		t.Helper()
		var erID string
		if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, ends_on,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, '2026-01-01', $3, now(), now())
			RETURNING id::text`, emp, roleID, ends).Scan(&erID); err != nil {
			t.Fatal(err)
		}
		for _, p := range points {
			exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
				VALUES (gen_random_uuid(), $1, $2, now())`, erID, p)
		}
	}
	b := role("point", "Barista")
	barista = uuid(t, b)
	employee("00000000-0000-0000-0000-00000000ee06", "HR", uView)
	give("00000000-0000-0000-0000-00000000ee06", role("org", "HR", "org.staff.view"), nil)
	employee(lead, "Lead", uPoint)
	give(lead, role("point", "Shift lead", "point.staff.edit"), nil, p1)
	employee("00000000-0000-0000-0000-00000000ee07", "Admin", uEdit)
	give("00000000-0000-0000-0000-00000000ee07", role("org", "Admin", "org.staff.edit"), nil)
	employee(anna, "Anna", uAnna)
	give(anna, b, nil, p1)
	employee(boris, "Boris", nil)
	give(boris, b, nil, p2)
	employee(dan, "Dan", nil)
	give(dan, b, "2026-06-30", p1)
	employee(eve, "Eve", nil)
	exec(`INSERT INTO invitations (id, employee_id, code, expires_at, created_by, created_at)
		VALUES (gen_random_uuid(), $1, 'EVE0000001', '2026-12-20', $2, now())`, eve, uEdit)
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

func names(t *testing.T, pool *pgxpool.Pool, user string, f Filter) []string {
	t.Helper()
	list, err := List(context.Background(), pool, subject(t, pool, user), f, now)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	out := []string{}
	for _, e := range list {
		out = append(out, e.Name)
	}
	return out
}

func TestOrgStaffViewSeesEveryEmployee(t *testing.T) {
	pool := fixture(t)
	// Eve has never held a role: she is not former and is listed.
	if got, want := names(t, pool, uView, Filter{}), []string{"Admin", "Anna", "Boris", "Eve", "HR", "Lead"}; !slices.Equal(got, want) {
		t.Errorf("list = %v, want %v (former hidden)", got, want)
	}
	if got, want := names(t, pool, uView, Filter{Former: true}), []string{"Dan"}; !slices.Equal(got, want) {
		t.Errorf("only former = %v, want %v", got, want)
	}
}

func TestTheListFiltersByPointAndRole(t *testing.T) {
	pool := fixture(t)
	// An organisation role reaches every point.
	if got, want := names(t, pool, uView, Filter{PointID: uuid(t, p2)}), []string{"Admin", "Boris", "HR"}; !slices.Equal(got, want) {
		t.Errorf("at P2 = %v, want %v", got, want)
	}
	if got, want := names(t, pool, uView, Filter{RoleID: barista}), []string{"Anna", "Boris"}; !slices.Equal(got, want) {
		t.Errorf("baristas = %v, want %v", got, want)
	}
	// Among former employees the filters look at the roles they held: Dan was a barista at P1.
	for _, c := range []struct {
		f    Filter
		want []string
	}{
		{Filter{Former: true, PointID: uuid(t, p1)}, []string{"Dan"}},
		{Filter{Former: true, PointID: uuid(t, p2)}, []string{}},
		{Filter{Former: true, RoleID: barista}, []string{"Dan"}},
		{Filter{Former: true, RoleID: uuid(t, p1)}, []string{}},
	} {
		if got := names(t, pool, uView, c.f); !slices.Equal(got, c.want) {
			t.Errorf("former, %+v = %v, want %v", c.f, got, c.want)
		}
	}
}

func TestPointStaffSeesTheEmployeesWhoseRolesReachIt(t *testing.T) {
	pool := fixture(t)
	if got, want := names(t, pool, uPoint, Filter{}), []string{"Admin", "Anna", "Eve", "HR", "Lead"}; !slices.Equal(got, want) {
		t.Errorf("at P1 = %v, want %v", got, want)
	}
	if got, want := names(t, pool, uPoint, Filter{Former: true}), []string{"Dan"}; !slices.Equal(got, want) {
		t.Errorf("only former at P1 = %v, want %v", got, want)
	}
	if _, err := List(context.Background(), pool, subject(t, pool, uAnna), Filter{}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without staff: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestTheListShowsRolesPointsAndAccount(t *testing.T) {
	pool := fixture(t)
	by := map[string]Employee{}
	for _, former := range []bool{false, true} {
		list, err := List(context.Background(), pool, subject(t, pool, uView), Filter{Former: former}, now)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range list {
			by[e.Name] = e
		}
	}
	if a := by["Anna"]; a.Account != AccountLinked || len(a.Roles) != 1 || a.Roles[0].Name != "Barista" ||
		!slices.Equal(a.Roles[0].Points, []pgtype.UUID{uuid(t, p1)}) || a.Former {
		t.Errorf("Anna = %+v", a)
	}
	if e := by["Eve"]; e.Account != AccountInvited || e.Former {
		t.Errorf("Eve = %+v, want invited and, never having held a role, not former", e)
	}
	if b := by["Boris"]; b.Account != AccountNone {
		t.Errorf("Boris = %+v, want no account", b)
	}
	if d := by["Dan"]; !d.Former || len(d.Roles) != 1 || d.Roles[0].Name != "Barista" ||
		!slices.Equal(d.Roles[0].Points, []pgtype.UUID{uuid(t, p1)}) || d.Roles[0].EndsOn == nil ||
		d.Roles[0].EndsOn.Format("2006-01-02") != "2026-06-30" {
		t.Errorf("Dan = %+v, want former with the role he held at P1 until 2026-06-30", d)
	}
}

func TestCreateAnEmployeeWithOnlyAName(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// point.staff.edit at a point is staff.edit in a scope of the organisation.
	e, err := Create(ctx, pool, subject(t, pool, uPoint), "  Fiona ", now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if e.Name != "Fiona" || e.Account != AccountNone || len(e.Roles) != 0 {
		t.Errorf("employee = %+v", e)
	}
	if _, err := Create(ctx, pool, subject(t, pool, uView), "Gleb", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with view only: error %v, want %v", err, access.ErrNotFound)
	}
	if _, err := Create(ctx, pool, subject(t, pool, uEdit), " ", now); !errors.Is(err, ErrName) {
		t.Errorf("no name: error %v, want %v", err, ErrName)
	}
}

func TestRenameInAScopeTheRolesReach(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	e, err := Rename(ctx, pool, subject(t, pool, uPoint), uuid(t, anna), "Anna K.", now)
	if err != nil || e.Name != "Anna K." {
		t.Fatalf("rename at the lead's point: %+v, %v", e, err)
	}
	if _, err := Rename(ctx, pool, subject(t, pool, uPoint), uuid(t, boris), "Boris B.", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("rename at another point: error %v, want %v", err, access.ErrNotFound)
	}
	if _, err := Rename(ctx, pool, subject(t, pool, uEdit), uuid(t, boris), "Boris B.", now); err != nil {
		t.Errorf("rename with org.staff.edit: %v", err)
	}
	// A former employee of the lead's point stays reachable, ended roles included.
	if _, err := Rename(ctx, pool, subject(t, pool, uPoint), uuid(t, dan), "Dan D.", now); err != nil {
		t.Errorf("rename a former employee of the point: %v", err)
	}
	// An employee the lead created, with no role yet, is reachable to give the first one.
	fresh, err := Create(ctx, pool, subject(t, pool, uPoint), "Fiona", now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := Rename(ctx, pool, subject(t, pool, uPoint), fresh.ID, "Fiona F.", now); err != nil {
		t.Errorf("rename an employee with no role: %v", err)
	}
}

func TestTheFiltersApplyInsideAPointScope(t *testing.T) {
	pool := fixture(t)
	if got, want := names(t, pool, uPoint, Filter{RoleID: barista}), []string{"Anna"}; !slices.Equal(got, want) {
		t.Errorf("baristas the lead sees = %v, want %v", got, want)
	}
	if got := names(t, pool, uPoint, Filter{PointID: uuid(t, p2)}); !slices.Equal(got, []string{"Admin", "HR"}) {
		t.Errorf("at P2 inside the lead's scope = %v, want [Admin HR]", got)
	}
}

func TestAnOrgRoleHoldingPointStaffReachesEveryPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	const uArea = "00000000-0000-0000-0000-0000000000a5"
	var roleID string
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, []any{uArea}},
		{`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000ee08', $1, $2, 'Area', now(), now())`, []any{orgID, uArea}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), 'org', $1, 'Area manager', now(), now()) RETURNING id::text`, orgID).Scan(&roleID); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), '` + roleID + `', 'point.staff.view')`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000ee08', '` + roleID + `', '2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	// Every employee whose roles reach a point, and Eve, who has never held a role.
	if got, want := names(t, pool, uArea, Filter{}), []string{"Admin", "Anna", "Area", "Boris", "Eve", "HR", "Lead"}; !slices.Equal(got, want) {
		t.Errorf("list = %v, want %v", got, want)
	}
	if got, want := names(t, pool, uArea, Filter{Former: true}), []string{"Dan"}; !slices.Equal(got, want) {
		t.Errorf("former = %v, want %v", got, want)
	}
}
