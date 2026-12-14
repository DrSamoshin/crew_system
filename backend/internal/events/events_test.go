package events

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

var now = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

const (
	orgID   = "00000000-0000-0000-0000-00000000ac01"
	otherID = "00000000-0000-0000-0000-00000000ac02"
	editor  = "00000000-0000-0000-0000-0000000000f1" // org.events.edit
	viewer  = "00000000-0000-0000-0000-0000000000f2" // org.events.view
	// Employees: anna's role runs all year; boris's ends on 2026-12-31; the stranger works for
	// another organisation; vera has no role at all.
	anna     = "00000000-0000-0000-0000-00000000ec01"
	boris    = "00000000-0000-0000-0000-00000000ec02"
	stranger = "00000000-0000-0000-0000-00000000ec03"
	vera     = "00000000-0000-0000-0000-00000000ec04"
)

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
	for _, o := range []string{orgID, otherID} {
		exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Org', now(), now())`, o)
	}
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
	employee := func(id, org string, user any, roleID string, ends any) {
		t.Helper()
		exec(`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ($1, $2, $3, 'E', now(), now())`, id, org, user)
		if roleID != "" {
			exec(`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, ends_on, created_at, updated_at)
				VALUES (gen_random_uuid(), $1, $2, '2026-01-01', $3, now(), now())`, id, roleID, ends)
		}
	}
	for _, u := range []string{editor, viewer} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, u)
	}
	employee("00000000-0000-0000-0000-00000000ed01", orgID, editor, role(orgID, "org.events.edit"), nil)
	employee("00000000-0000-0000-0000-00000000ed02", orgID, viewer, role(orgID, "org.events.view"), nil)
	barista := role(orgID)
	employee(anna, orgID, nil, barista, nil)
	employee(boris, orgID, nil, barista, "2026-12-31")
	employee(stranger, otherID, nil, role(otherID), nil)
	employee(vera, orgID, nil, "", nil)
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

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func tasting(t *testing.T, participants ...string) Draft {
	t.Helper()
	d := Draft{Name: " Tasting ", StartsAt: at("2026-12-20T10:00:00Z"), EndsAt: at("2026-12-20T12:00:00Z"),
		Address: "Roastery, Mill st. 4"}
	for _, p := range participants {
		d.Participants = append(d.Participants, uuid(t, p))
	}
	return d
}

func TestCreateAnEvent(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	e, err := Create(ctx, pool, load(t, pool, editor), tasting(t, boris, anna, anna), now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if e.Name != "Tasting" || len(e.Participants) != 2 || e.Address != "Roastery, Mill st. 4" {
		t.Errorf("event = %+v", e)
	}
	if n := count(t, pool, `SELECT count(*) FROM event_participants WHERE event_id = $1`, e.ID); n != 2 {
		t.Errorf("participants = %d, want 2", n)
	}
	// No participants is allowed: it may be planned before employees are chosen.
	if _, err := Create(ctx, pool, load(t, pool, editor), tasting(t), now); err != nil {
		t.Errorf("with no participants: %v", err)
	}
	// It blocks nothing: another event at the same time is fine.
	if _, err := Create(ctx, pool, load(t, pool, editor), tasting(t, anna), now); err != nil {
		t.Errorf("overlapping another event: %v", err)
	}
	// It is not bound to the period rule: an event in a past month is written too.
	past := tasting(t, anna)
	past.StartsAt, past.EndsAt = at("2026-10-05T10:00:00Z"), at("2026-10-05T12:00:00Z")
	if _, err := Create(ctx, pool, load(t, pool, editor), past, now); err != nil {
		t.Errorf("in a past month: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionCreateEvent); n != 4 {
		t.Errorf("audit records = %d, want 4", n)
	}
}

func TestCreateRefuses(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	in2027 := tasting(t, boris)
	in2027.StartsAt, in2027.EndsAt = at("2027-01-05T10:00:00Z"), at("2027-01-05T12:00:00Z")
	backwards := tasting(t)
	backwards.EndsAt = backwards.StartsAt
	for name, c := range map[string]struct {
		user string
		d    Draft
		want error
	}{
		"without org.events.edit":             {viewer, tasting(t), access.ErrNotFound},
		"no name":                             {editor, Draft{Name: " ", StartsAt: at("2026-12-20T10:00:00Z"), EndsAt: at("2026-12-20T11:00:00Z")}, ErrName},
		"ending when it starts":               {editor, backwards, ErrTimes},
		"an employee of another organisation": {editor, tasting(t, anna, stranger), ErrParticipant},
		"an employee with no role":            {editor, tasting(t, vera), ErrParticipant},
		"a role ended before the start":       {editor, in2027, ErrParticipant},
	} {
		if _, err := Create(ctx, pool, load(t, pool, c.user), c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM events`); n != 0 {
		t.Errorf("events = %d, want none", n)
	}
}

func TestUpdateAddsAndRemovesParticipants(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	e, err := Create(ctx, pool, s, tasting(t, anna, boris), now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	d := tasting(t, anna)
	d.Name = "Cupping"
	d.Address = ""
	got, err := Update(ctx, pool, s, e.ID, d, now)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.Name != "Cupping" || got.Address != "" || len(got.Participants) != 1 {
		t.Errorf("event = %+v", got)
	}
	if n := count(t, pool, `SELECT count(*) FROM event_participants WHERE event_id = $1 AND employee_id = $2`,
		e.ID, anna); n != 1 {
		t.Errorf("anna's rows = %d, want 1: a kept participant is not re-added", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM event_participants WHERE event_id = $1`, e.ID); n != 1 {
		t.Errorf("participants = %d, want 1", n)
	}
	// Moving the start checks every participant on the new day: boris's role has ended by then.
	moved := tasting(t, anna, boris)
	moved.StartsAt, moved.EndsAt = at("2027-01-05T10:00:00Z"), at("2027-01-05T12:00:00Z")
	if _, err := Update(ctx, pool, s, e.ID, moved, now); !errors.Is(err, ErrParticipant) {
		t.Errorf("moved past a participant's role: error %v, want %v", err, ErrParticipant)
	}
	// A participant kept is not checked again while the day stays: boris's role ending later does
	// not stop a rename of an event after it.
	late := tasting(t, boris)
	late.StartsAt, late.EndsAt = at("2026-12-30T10:00:00Z"), at("2026-12-30T12:00:00Z")
	kept, err := Create(ctx, pool, s, late, now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE employee_roles SET ends_on = '2026-12-25' WHERE employee_id = $1`, boris); err != nil {
		t.Fatal(err)
	}
	late.Name = "Year-end tasting"
	if _, err := Update(ctx, pool, s, kept.ID, late, now); err != nil {
		t.Errorf("renaming with a kept participant: %v", err)
	}
	if _, err := Update(ctx, pool, s, uuid(t, "00000000-0000-0000-0000-0000000000ff"), d, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("no such event: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestDeleteAnEventWithItsParticipants(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	e, err := Create(ctx, pool, s, tasting(t, anna, boris), now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := Delete(ctx, pool, load(t, pool, viewer), e.ID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.events.edit: error %v, want %v", err, access.ErrNotFound)
	}
	if err := Delete(ctx, pool, s, e.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM events`) + count(t, pool, `SELECT count(*) FROM event_participants`); n != 0 {
		t.Errorf("rows left = %d, want none", n)
	}
	if err := Delete(ctx, pool, s, e.ID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleted again: error %v, want %v", err, access.ErrNotFound)
	}
}
