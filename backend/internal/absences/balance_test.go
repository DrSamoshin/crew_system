package absences

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

const (
	orgID    = "00000000-0000-0000-0000-00000000af01"
	otherID  = "00000000-0000-0000-0000-00000000af02"
	viewer   = "00000000-0000-0000-0000-0000000000b1" // org.absences.view
	nobody   = "00000000-0000-0000-0000-0000000000b2" // org.staff.view only
	anna     = "00000000-0000-0000-0000-00000000ef01"
	stranger = "00000000-0000-0000-0000-00000000ef02"
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

func date(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

// fixture: a norm of 73 days a year (0.2 a day) from 2026-01-01 and 146 (0.4 a day) from
// 2026-07-01. Anna holds a role from 1 January to 31 March, a second one through February, and a
// third from 1 June on. She took a paid vacation 2-6 March, sick leave 10-11 June, unpaid vacation
// on 15 June, and a paid vacation 10-12 July.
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
	for _, o := range []string{orgID, otherID} {
		exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Org', now(), now())`, o)
	}
	exec(`INSERT INTO vacation_norms (id, org_id, days_per_year, starts_on, created_at, updated_at) VALUES
		(gen_random_uuid(), $1, 73, '2026-01-01', now(), now()),
		(gen_random_uuid(), $1, 146, '2026-07-01', now(), now())`, orgID)
	role := func(org string, rights ...string) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, gen_random_uuid()::text, now(), now()) RETURNING id::text`,
			org).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, id, r)
		}
		return id
	}
	employee := func(id, org string, user any) {
		t.Helper()
		exec(`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ($1, $2, $3, 'E', now(), now())`, id, org, user)
	}
	give := func(emp, roleID, from string, to any) {
		t.Helper()
		exec(`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, ends_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())`, emp, roleID, from, to)
	}
	for user, right := range map[string]string{viewer: "org.absences.view", nobody: "org.staff.view"} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		var emp string
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`, orgID, user).Scan(&emp); err != nil {
			t.Fatal(err)
		}
		give(emp, role(orgID, right), "2026-01-01", nil)
	}
	barista, baker := role(orgID), role(orgID)
	employee(anna, orgID, nil)
	give(anna, barista, "2026-01-01", "2026-03-31")
	give(anna, baker, "2026-02-01", "2026-02-28")
	give(anna, baker, "2026-06-01", nil)
	employee(stranger, otherID, nil)
	give(stranger, role(otherID), "2026-01-01", nil)
	exec(`INSERT INTO absences (id, employee_id, kind, starts_on, ends_on, calculated_amount, amount, created_by,
		created_at, updated_at) VALUES
		(gen_random_uuid(), $1, 'paid_vacation', '2026-03-02', '2026-03-06', 0, 0, $2, now(), now()),
		(gen_random_uuid(), $1, 'sick_leave', '2026-06-10', '2026-06-11', NULL, NULL, $2, now(), now()),
		(gen_random_uuid(), $1, 'unpaid_vacation', '2026-06-15', '2026-06-15', NULL, 0, $2, now(), now()),
		(gen_random_uuid(), $1, 'paid_vacation', '2026-07-10', '2026-07-12', 0, 0, $2, now(), now())`, anna, viewer)
	return pool
}

func subject(t *testing.T, pool *pgxpool.Pool, user string) *access.Subject {
	t.Helper()
	s, err := access.Load(context.Background(), pool, uuid(t, user), uuid(t, orgID), date("2026-07-10"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func TestTheBalanceOnADay(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, viewer)
	// Accrued to 10 July: 90 days to 31 March at 0.2 (the February overlap counts once), April and
	// May with no role, 30 June days at 0.2, 10 July days at 0.4 = 18 + 6 + 4 = 28. Used: the March
	// vacation, 5 days; the one starting on 10 July has not started before it, and sick leave and
	// unpaid vacation do not count.
	b, err := GetBalance(ctx, pool, s, uuid(t, anna), date("2026-07-10"), 0)
	if err != nil {
		t.Fatalf("GetBalance: %v", err)
	}
	if b.Accrued != 28 || b.Used != 5 || b.Balance != 23 || b.LeftAfter != nil {
		t.Errorf("balance on 10 July = %+v, want 28 accrued, 5 used, 23 left", b)
	}
	// The next day accrues 0.4 more and the July vacation, 3 days, has started.
	b, err = GetBalance(ctx, pool, s, uuid(t, anna), date("2026-07-11"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if b.Accrued != 28.4 || b.Used != 8 || b.Balance != 20.4 {
		t.Errorf("balance on 11 July = %+v, want 28.4 accrued, 8 used, 20.4 left", b)
	}
	if b, err := GetBalance(ctx, pool, s, uuid(t, anna), date("2025-12-31"), 0); err != nil || b.Accrued != 0 || b.Balance != 0 {
		t.Errorf("before any role: %+v, %v", b, err)
	}
}

func TestWhatIsLeftAfterAVacationMayBeNegative(t *testing.T) {
	pool := fixture(t)
	b, err := GetBalance(context.Background(), pool, subject(t, pool, viewer), uuid(t, anna), date("2026-07-10"), 30)
	if err != nil {
		t.Fatalf("GetBalance: %v", err)
	}
	if b.LeftAfter == nil || *b.LeftAfter != -7 {
		t.Errorf("left after 30 days = %v, want -7", b.LeftAfter)
	}
}

func TestTheBalanceNeedsAbsencesView(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	if _, err := GetBalance(ctx, pool, subject(t, pool, nobody), uuid(t, anna), date("2026-07-10"), 0); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.absences.view: error %v, want %v", err, access.ErrNotFound)
	}
	if _, err := GetBalance(ctx, pool, subject(t, pool, viewer), uuid(t, stranger), date("2026-07-10"), 0); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an employee of another organisation: error %v, want %v", err, access.ErrNotFound)
	}
}

// #335: an employee reads their own balance with no right, calculated as GetBalance.
func TestMyBalanceNeedsNoRight(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	const annaUser, outsider = "00000000-0000-0000-0000-0000000000b3", "00000000-0000-0000-0000-0000000000b4"
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + annaUser + `', 'Anna', now(), now()),
			('` + outsider + `', 'O', now(), now())`,
		`UPDATE employees SET user_id = '` + annaUser + `' WHERE id = '` + anna + `'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// Anna's roles carry no rights at all.
	b, err := MyBalance(ctx, pool, subject(t, pool, annaUser), date("2026-07-10"))
	if err != nil {
		t.Fatalf("MyBalance: %v", err)
	}
	want, err := GetBalance(ctx, pool, subject(t, pool, viewer), uuid(t, anna), date("2026-07-10"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if b.Accrued != 28 || b.Used != 5 || b.Balance != 23 || b.LeftAfter != nil || b != want {
		t.Errorf("my balance on 10 July = %+v, want %+v", b, want)
	}
	if _, err := MyBalance(ctx, pool, subject(t, pool, outsider), date("2026-07-10")); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a user with no employee: error %v, want %v", err, access.ErrNotFound)
	}
}
