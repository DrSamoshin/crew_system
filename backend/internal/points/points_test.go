package points

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// 22:30 UTC on 2026-12-13 is already 2026-12-14 in Vilnius.
var now = time.Date(2026, 12, 13, 22, 30, 0, 0, time.UTC)

const (
	orgID   = "00000000-0000-0000-0000-00000000ab01"
	editor  = "00000000-0000-0000-0000-0000000000e1" // org.points.edit
	viewer  = "00000000-0000-0000-0000-0000000000e2" // org.points.view
	barista = "00000000-0000-0000-0000-0000000000e3" // a point role at Mira, no points right
	nobody  = "00000000-0000-0000-0000-0000000000e4" // an organisation role with no points right
	mira    = "00000000-0000-0000-0000-00000000bb01"
	harbour = "00000000-0000-0000-0000-00000000bb02"
)

var weekdays = Hours{"monday": {Open: "08:00", Close: "20:00"}, "saturday": {Open: "09:00", Close: "18:00"}}

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

func date(s string) time.Time {
	d, _ := time.Parse(time.DateOnly, s)
	return d
}

// fixture: an organisation with two points — Mira working, Harbour opening in 2027 — and four
// users with employees.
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
	exec(`INSERT INTO points (id, org_id, name, timezone, address, opens_on, created_at, updated_at) VALUES
		($1, $3, 'Mira', 'Europe/Vilnius', 'Mira 1', '2026-01-01', now(), now()),
		($2, $3, 'Harbour', 'Europe/Vilnius', NULL, '2027-03-01', now(), now())`, mira, harbour, orgID)
	exec(`INSERT INTO point_hours (id, point_id, hours, starts_on, created_at, updated_at) VALUES
		(gen_random_uuid(), $1, '{"monday": {"open": "07:00", "close": "19:00"}}', '2026-01-01', now(), now()),
		(gen_random_uuid(), $1, '{"monday": {"open": "08:00", "close": "20:00"}}', '2026-12-14', now(), now()),
		(gen_random_uuid(), $1, '{"monday": {"open": "09:00", "close": "21:00"}}', '2027-01-01', now(), now()),
		(gen_random_uuid(), $2, '{"sunday": {"open": "10:00", "close": "16:00"}}', '2027-03-01', now(), now())`,
		mira, harbour)
	for user, role := range map[string]struct {
		level  string
		rights []string
	}{
		editor:  {"org", []string{"org.points.edit"}},
		viewer:  {"org", []string{"org.points.view"}},
		barista: {"point", []string{"point.shifts.view"}},
		nobody:  {"org", []string{"org.staff.view"}},
	} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		var roleID, empID, erID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, now(), now()) RETURNING id::text`,
			role.level, orgID, user).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, r := range role.rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, r)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`,
			orgID, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now())
			RETURNING id::text`, empID, roleID).Scan(&erID); err != nil {
			t.Fatal(err)
		}
		if role.level == "point" {
			exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
				VALUES (gen_random_uuid(), $1, $2, now())`, erID, mira)
		}
	}
	return pool
}

func load(t *testing.T, pool *pgxpool.Pool, user string) *access.Subject {
	t.Helper()
	s, err := access.Load(context.Background(), pool, uuid(t, user), uuid(t, orgID), now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func names(list []Point) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		out = append(out, p.Name)
	}
	return out
}

func TestWithPointsViewEveryPointIsListed(t *testing.T) {
	pool := fixture(t)
	for _, user := range []string{viewer, editor} {
		list, err := List(context.Background(), pool, load(t, pool, user), now)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if got := names(list); len(got) != 2 || got[0] != "Harbour" || got[1] != "Mira" {
			t.Fatalf("points = %v, want [Harbour Mira]", got)
		}
		harbourPoint, miraPoint := list[0], list[1]
		if harbourPoint.Status != StatusOpens || miraPoint.Status != StatusWorking {
			t.Errorf("statuses = %s, %s; want opens, working", harbourPoint.Status, miraPoint.Status)
		}
		if !miraPoint.Full || miraPoint.Address != "Mira 1" || miraPoint.Timezone != "Europe/Vilnius" {
			t.Errorf("Mira = %+v", miraPoint)
		}
		// Mira's today is 2026-12-14 in Vilnius: the row from that day is in force.
		if miraPoint.Hours["monday"].Open != "08:00" {
			t.Errorf("Mira's hours = %v, want those from 2026-12-14", miraPoint.Hours)
		}
		// A point that has not opened shows the hours of its opening day.
		if harbourPoint.Hours["sunday"].Open != "10:00" {
			t.Errorf("Harbour's hours = %v, want those from its opening", harbourPoint.Hours)
		}
	}
}

func TestAClosedPointIsListedAsClosed(t *testing.T) {
	pool := fixture(t)
	if _, err := pool.Exec(context.Background(), `UPDATE points SET closes_on = '2026-12-14' WHERE id = $1`, mira); err != nil {
		t.Fatal(err)
	}
	list, err := List(context.Background(), pool, load(t, pool, viewer), now)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if list[1].Name != "Mira" || list[1].Status != StatusClosed || list[1].ClosesOn == nil {
		t.Errorf("Mira = %+v, want closed since 2026-12-14", list[1])
	}
}

func TestAnEmployeeSeesThePointsTheirRolesAreHeldAt(t *testing.T) {
	pool := fixture(t)
	list, err := List(context.Background(), pool, load(t, pool, barista), now)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got := names(list); len(got) != 1 || got[0] != "Mira" || list[0].Address != "Mira 1" ||
		list[0].Hours["monday"].Open != "08:00" {
		t.Errorf("points = %+v, want Mira with its address and hours", list)
	}
	// Without org.points.view they are shown its name, address and hours only.
	if list[0].Full {
		t.Error("an employee without org.points.view sees the full point")
	}
	list, err = List(context.Background(), pool, load(t, pool, nobody), now)
	if err != nil || len(list) != 0 {
		t.Errorf("an employee with no point role: %v, %v; want none", list, err)
	}
}

func TestTheHoursInForceAreTheLatestNotAfterTheDay(t *testing.T) {
	rows := []db.PointHoursOfRow{
		{Hours: []byte(`"c"`), StartsOn: pgtype.Date{Time: date("2027-01-01"), Valid: true}},
		{Hours: []byte(`"b"`), StartsOn: pgtype.Date{Time: date("2026-12-14"), Valid: true}},
		{Hours: []byte(`"a"`), StartsOn: pgtype.Date{Time: date("2026-01-01"), Valid: true}},
	}
	for day, want := range map[string]string{"2026-06-01": `"a"`, "2026-12-14": `"b"`, "2026-12-31": `"b"`,
		"2027-05-01": `"c"`} {
		got, ok := InForce(rows, date(day))
		if !ok || string(got.Hours) != want {
			t.Errorf("on %s: %s, want %s", day, got.Hours, want)
		}
	}
	if _, ok := InForce(rows, date("2025-12-31")); ok {
		t.Error("before the first row: some hours, want none")
	}
}

func TestCreateAPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	p, err := Create(ctx, pool, load(t, pool, editor), Draft{Name: " Station ", Address: "Station sq. 2",
		Timezone: "Europe/Vilnius", OpensOn: date("2027-02-01"), Hours: weekdays}, now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if p.Name != "Station" || p.Address != "Station sq. 2" || p.Status != StatusOpens ||
		p.Hours["saturday"].Close != "18:00" || !p.Full {
		t.Errorf("point = %+v", p)
	}
	var address string
	if err := pool.QueryRow(ctx, `SELECT address FROM points WHERE id = $1`, p.ID).Scan(&address); err != nil ||
		address != "Station sq. 2" {
		t.Errorf("stored address = %q, %v", address, err)
	}
	var starts time.Time
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*), min(starts_on) FROM point_hours WHERE point_id = $1`,
		p.ID).Scan(&n, &starts); err != nil {
		t.Fatal(err)
	}
	if n != 1 || !starts.Equal(date("2027-02-01")) {
		t.Errorf("hours rows = %d from %v, want one from the opening date", n, starts)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action = $1`,
		ActionCreatePoint).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("audit records = %d, want 1", n)
	}
}

func TestCreateRefuses(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	ok := Draft{Name: "Station", Timezone: "Europe/Vilnius", OpensOn: date("2027-02-01"), Hours: weekdays}
	for name, c := range map[string]struct {
		user string
		edit func(d *Draft)
		want error
	}{
		"without org.points.edit": {viewer, func(*Draft) {}, access.ErrNotFound},
		"an empty name":           {editor, func(d *Draft) { d.Name = "  " }, ErrName},
		"a name taken":            {editor, func(d *Draft) { d.Name = "mira" }, ErrNameTaken},
		"no timezone":             {editor, func(d *Draft) { d.Timezone = "" }, ErrTimezone},
		"not an IANA timezone":    {editor, func(d *Draft) { d.Timezone = "Mars/Olympus" }, ErrTimezone},
		"an unknown weekday":      {editor, func(d *Draft) { d.Hours = Hours{"funday": {Open: "08:00", Close: "20:00"}} }, ErrHours},
		"a time not HH:MM":        {editor, func(d *Draft) { d.Hours = Hours{"monday": {Open: "8", Close: "20:00"}} }, ErrHours},
	} {
		d := ok
		c.edit(&d)
		if _, err := Create(ctx, pool, load(t, pool, c.user), d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
}
