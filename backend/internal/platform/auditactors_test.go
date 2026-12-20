package platform

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func TestWhoActedIsTheUsersWithRecordsByName(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	// A user with no record in the log is not listed, though their name comes first.
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ('00000000-0000-0000-0000-0000000000c3', 'Alice', now(), now())`); err != nil {
		t.Fatal(err)
	}
	// The administrator ("Owner") creates an invitation, a platform action; "Other" accepts it,
	// acting in the organisation it creates.
	inv := create(t, pool, admin, ttl, regNow)
	orgID, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, inv.Code, "Coffee", regNow)
	if err != nil {
		t.Fatal(err)
	}
	before := count(t, pool, `SELECT count(*) FROM audit_records`)

	all, err := ListAuditActors(ctx, pool, admin, pgtype.UUID{})
	if err != nil {
		t.Fatalf("ListAuditActors: %v", err)
	}
	if len(all) != 2 || all[0].Name != "Other" || all[0].ID != nobody.UserID || all[1].Name != "Owner" ||
		all[1].ID != admin.UserID {
		t.Errorf("who acted = %+v, want Other and Owner by name", all)
	}
	in, err := ListAuditActors(ctx, pool, admin, orgID)
	if err != nil {
		t.Fatal(err)
	}
	if len(in) != 1 || in[0].ID != nobody.UserID {
		t.Errorf("who acted in the organisation = %+v, want Other only", in)
	}
	// A list of users, not a reading of the log: nothing is recorded.
	if n := count(t, pool, `SELECT count(*) FROM audit_records`); n != before {
		t.Errorf("records = %d after listing, want %d", n, before)
	}
}

func TestOnlyThePlatformReadsWhoActed(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	if _, err := ListAuditActors(ctx, pool, nobody, pgtype.UUID{}); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without platform.audit.view: error %v, want %v", err, access.ErrNotFound)
	}
	// The owner of an organisation holds every org.* right there, and still not the log.
	inv := create(t, pool, admin, ttl, regNow)
	orgID, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, inv.Code, "Coffee", regNow)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := access.Load(ctx, pool, nobody.UserID, orgID, regNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ListAuditActors(ctx, pool, owner, orgID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the owner: error %v, want %v", err, access.ErrNotFound)
	}
}
