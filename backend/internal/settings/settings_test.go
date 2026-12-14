package settings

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

var now = time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)

const (
	orgID  = "00000000-0000-0000-0000-00000000aa01"
	editor = "00000000-0000-0000-0000-0000000000c1" // org.settings.edit
	viewer = "00000000-0000-0000-0000-0000000000c2" // org.settings.view
	nobody = "00000000-0000-0000-0000-0000000000c3" // an employee with no settings right
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

// fixture: an organisation "Coffee" with a norm of 24 days from 2026-01-01 and three employees.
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
	exec(`INSERT INTO vacation_norms (id, org_id, days_per_year, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 24, '2026-01-01', now(), now())`, orgID)
	for user, rights := range map[string][]string{
		editor: {"org.settings.edit"},
		viewer: {"org.settings.view"},
		nobody: {"org.staff.view"},
	} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		var roleID, empID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, $2, now(), now()) RETURNING id::text`, orgID, user).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, r)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`,
			orgID, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now())`, empID, roleID)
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

func date(s string) time.Time {
	d, _ := time.Parse(time.DateOnly, s)
	return d
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func TestGetSettings(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	got, err := Get(ctx, pool, load(t, pool, viewer), now)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Coffee" || got.Current == nil || got.Current.DaysPerYear != 24 || len(got.Norms) != 1 {
		t.Errorf("settings = %+v, want Coffee with 24 days", got)
	}
	// editing includes viewing
	if _, err := Get(ctx, pool, load(t, pool, editor), now); err != nil {
		t.Errorf("with org.settings.edit: %v", err)
	}
	if _, err := Get(ctx, pool, load(t, pool, nobody), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.settings.view: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestTheNormInForceIsTheLatestNotAfterToday(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	// A UTC day: at 22:00 UTC it is still 2026-12-13.
	if _, err := ChangeNorm(ctx, pool, s, 28, date("2026-12-13"), now); err != nil {
		t.Fatalf("from today: %v", err)
	}
	if _, err := ChangeNorm(ctx, pool, s, 30, date("2027-01-01"), now); err != nil {
		t.Fatalf("from a later day: %v", err)
	}
	got, err := Get(ctx, pool, s, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Current == nil || got.Current.DaysPerYear != 28 {
		t.Errorf("in force today = %+v, want 28", got.Current)
	}
	if len(got.Norms) != 3 || got.Norms[0].DaysPerYear != 30 || got.Norms[2].DaysPerYear != 24 {
		t.Errorf("history = %+v, want 30, 28, 24", got.Norms)
	}
	later, err := Get(ctx, pool, s, date("2027-01-01"))
	if err != nil {
		t.Fatal(err)
	}
	if later.Current == nil || later.Current.DaysPerYear != 30 {
		t.Errorf("in force on 2027-01-01 = %+v, want 30", later.Current)
	}
}

func TestChangeNormRefusals(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	if _, err := ChangeNorm(ctx, pool, s, 28, date("2026-12-12"), now); !errors.Is(err, ErrPast) {
		t.Errorf("from yesterday: error %v, want %v", err, ErrPast)
	}
	if _, err := ChangeNorm(ctx, pool, s, -1, date("2026-12-14"), now); !errors.Is(err, ErrDays) {
		t.Errorf("negative days: error %v, want %v", err, ErrDays)
	}
	if _, err := ChangeNorm(ctx, pool, s, 28, date("2026-12-13"), now); err != nil {
		t.Fatalf("from today: %v", err)
	}
	// A norm from today is in force: a second one from today is refused.
	if _, err := ChangeNorm(ctx, pool, s, 30, date("2026-12-13"), now); !errors.Is(err, ErrNormExists) {
		t.Errorf("a second norm from today: error %v, want %v", err, ErrNormExists)
	}
	if _, err := ChangeNorm(ctx, pool, load(t, pool, viewer), 28, date("2026-12-20"), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.settings.edit: error %v, want %v", err, access.ErrNotFound)
	}
	// Rows already there are untouched, and every change is recorded.
	if n := count(t, pool, `SELECT count(*) FROM vacation_norms WHERE org_id = $1 AND starts_on = '2026-01-01'
		AND days_per_year = 24`, orgID); n != 1 {
		t.Error("the norm from the past was changed")
	}
	if n := count(t, pool, `SELECT count(*) FROM vacation_norms WHERE org_id = $1 AND starts_on = '2026-12-13'
		AND days_per_year = 28`, orgID); n != 1 {
		t.Error("the norm from today was changed")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'createVacationNorm'
		AND org_id = $1`, orgID); n != 1 {
		t.Errorf("records = %d, want 1", n)
	}
}

func TestRename(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	if err := Rename(ctx, pool, load(t, pool, viewer), "Tea", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.settings.edit: error %v, want %v", err, access.ErrNotFound)
	}
	s := load(t, pool, editor)
	for _, bad := range []string{"", "   ", string(make([]rune, 101))} {
		if err := Rename(ctx, pool, s, bad, now); !errors.Is(err, ErrName) {
			t.Errorf("name %q: error %v, want %v", bad, err, ErrName)
		}
	}
	if err := Rename(ctx, pool, s, "  Coffee on Mira ", now); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM organisations WHERE id = $1 AND name = 'Coffee on Mira'`, orgID); n != 1 {
		t.Error("the name did not change")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'renameOrganisation'
		AND org_id = $1 AND payload->'before'->('organisations/' || $2)->>'name' = 'Coffee'`, orgID, orgID); n != 1 {
		t.Error("the rename was not recorded with the name before")
	}
}

// A norm from a later day is not yet in force: a new norm from that day replaces it (the owner's
// answer in #109).
func TestAFutureNormIsReplaced(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	first, err := ChangeNorm(ctx, pool, s, 28, date("2027-01-01"), now)
	if err != nil {
		t.Fatalf("from a later day: %v", err)
	}
	second, err := ChangeNorm(ctx, pool, s, 30, date("2027-01-01"), now)
	if err != nil {
		t.Fatalf("again from that day: %v", err)
	}
	if second.ID != first.ID || second.DaysPerYear != 30 {
		t.Errorf("replaced = %+v, want the same row with 30 days", second)
	}
	if n := count(t, pool, `SELECT count(*) FROM vacation_norms WHERE org_id = $1 AND starts_on = '2027-01-01'
		AND days_per_year = 30`, orgID); n != 1 {
		t.Error("the norm from 2027-01-01 was not replaced")
	}
	if n := count(t, pool, `SELECT count(*) FROM vacation_norms WHERE org_id = $1`, orgID); n != 2 {
		t.Errorf("norms = %d, want 2", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records a JOIN vacation_norms n ON n.org_id = a.org_id
		AND n.starts_on = '2027-01-01' WHERE a.action = 'createVacationNorm' AND a.org_id = $1
		AND a.payload->'before'->('vacation_norms/' || n.id::text)->>'days_per_year' = '28'
		AND a.payload->'after'->('vacation_norms/' || n.id::text)->>'days_per_year' = '30'`,
		orgID); n != 1 {
		t.Error("the replacement was not recorded with the days before and after")
	}
}
