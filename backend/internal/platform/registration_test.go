package platform

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/config"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

var regNow = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

const ttl = config.DefaultRegistrationInvitationTTL

// create makes an invitation at the given time and fails the test if it cannot.
func create(t *testing.T, pool *pgxpool.Pool, s *access.Subject, life time.Duration, at time.Time) RegistrationInvitation {
	t.Helper()
	i, err := CreateRegistrationInvitation(context.Background(), pool, s, life, at)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return i
}

// admins returns a pool with an Administrator and a user with no platform right.
func admins(t *testing.T) (pool *pgxpool.Pool, admin, nobody *access.Subject) {
	t.Helper()
	pool, adminID := withUser(t)
	ctx := context.Background()
	if err := GrantAdministrator(ctx, pool, adminID); err != nil {
		t.Fatalf("grant: %v", err)
	}
	otherID := uuid(t, "00000000-0000-0000-0000-0000000000c2")
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'Other', now(), now())`, otherID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	load := func(id pgtype.UUID) *access.Subject {
		s, err := access.Load(ctx, pool, id, pgtype.UUID{}, regNow)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		return s
	}
	return pool, load(adminID), load(otherID)
}

func TestCreateRegistrationInvitation(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	i := create(t, pool, admin, ttl, regNow)
	if len(i.Code) != codeLength || i.Status != StatusValid || !i.ExpiresAt.Equal(regNow.Add(14*24*time.Hour)) {
		t.Errorf("invitation = %+v, want a code valid 14 days", i)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records
		WHERE action = 'createRegistrationInvitation'`); n != 1 {
		t.Error("the creation was not recorded")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records
		WHERE payload::text LIKE '%' || $1 || '%'`, i.Code); n != 0 {
		t.Error("the code is in the audit log")
	}
	if _, err := CreateRegistrationInvitation(ctx, pool, nobody, ttl, regNow); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without platform.orgs.edit: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestRegistrationInvitationStatuses(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	expired := create(t, pool, admin, time.Hour, regNow.Add(-2*time.Hour))
	valid := create(t, pool, admin, ttl, regNow)
	revoked := create(t, pool, admin, ttl, regNow)
	used := create(t, pool, admin, ttl, regNow)
	if err := RevokeRegistrationInvitation(ctx, pool, admin, revoked.ID, regNow); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	orgID := uuid(t, "00000000-0000-0000-0000-0000000000f1")
	if _, err := pool.Exec(ctx, `INSERT INTO organisations (id, name, created_at, updated_at)
		VALUES ($1, 'Coffee on Mira', now(), now())`, orgID); err != nil {
		t.Fatalf("organisation: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE registration_invitations SET used_at = now(), org_id = $2
		WHERE id = $1`, used.ID, orgID); err != nil {
		t.Fatalf("use: %v", err)
	}

	list, err := ListRegistrationInvitations(ctx, pool, admin, regNow)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	got := map[pgtype.UUID]RegistrationInvitation{}
	for _, i := range list {
		got[i.ID] = i
	}
	for id, want := range map[pgtype.UUID]string{valid.ID: StatusValid, expired.ID: StatusExpired,
		revoked.ID: StatusRevoked, used.ID: StatusUsed} {
		if got[id].Status != want {
			t.Errorf("status = %q, want %q", got[id].Status, want)
		}
	}
	if got[used.ID].OrgID != orgID || got[used.ID].OrgName != "Coffee on Mira" {
		t.Errorf("used invitation = %+v, want the organisation it created", got[used.ID])
	}
	if _, err := ListRegistrationInvitations(ctx, pool, nobody, regNow); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("list without the right: error %v", err)
	}
}

func TestRevokeOnlyAValidInvitation(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	i := create(t, pool, admin, ttl, regNow)
	if err := RevokeRegistrationInvitation(ctx, pool, nobody, i.ID, regNow); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without the right: error %v", err)
	}
	if err := RevokeRegistrationInvitation(ctx, pool, admin, i.ID, regNow); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM registration_invitations WHERE id = $1
		AND revoked_at IS NOT NULL`, i.ID); n != 1 {
		t.Error("revoked_at was not set, or the row is gone")
	}
	if err := RevokeRegistrationInvitation(ctx, pool, admin, i.ID, regNow); !errors.Is(err, ErrNotRevocable) {
		t.Errorf("revoking twice: error %v, want %v", err, ErrNotRevocable)
	}
	expired := create(t, pool, admin, time.Hour, regNow.Add(-2*time.Hour))
	if err := RevokeRegistrationInvitation(ctx, pool, admin, expired.ID, regNow); !errors.Is(err, ErrNotRevocable) {
		t.Errorf("revoking an expired one: error %v, want %v", err, ErrNotRevocable)
	}
	used := create(t, pool, admin, ttl, regNow)
	if _, err := pool.Exec(ctx, "UPDATE registration_invitations SET used_at = now() WHERE id = $1",
		used.ID); err != nil {
		t.Fatalf("use: %v", err)
	}
	if err := RevokeRegistrationInvitation(ctx, pool, admin, used.ID, regNow); !errors.Is(err, ErrNotRevocable) {
		t.Errorf("revoking a used one: error %v, want %v", err, ErrNotRevocable)
	}
	missing := uuid(t, "00000000-0000-0000-0000-00000000dead")
	if err := RevokeRegistrationInvitation(ctx, pool, admin, missing, regNow); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an unknown invitation: error %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records
		WHERE action = 'revokeRegistrationInvitation'`); n != 1 {
		t.Errorf("revocations recorded = %d, want 1", n)
	}
}

func TestCodesAreReadable(t *testing.T) {
	for range 50 {
		c, err := newCode()
		if err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(c, "01IO") || len(c) != codeLength {
			t.Errorf("code %q", c)
		}
	}
}
