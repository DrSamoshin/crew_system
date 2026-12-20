package platform

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func TestTheActionsAreThoseWithRecordsEachOnce(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	// Granting the first administrator (in admins) is a system command; two invitations record the
	// same action twice.
	inv := create(t, pool, admin, ttl, regNow)
	create(t, pool, admin, ttl, regNow)
	// "Other" accepts an invitation, acting in the organisation it creates.
	orgID, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, inv.Code, "Coffee", regNow)
	if err != nil {
		t.Fatal(err)
	}
	before := count(t, pool, `SELECT count(*) FROM audit_records`)

	all, err := ListAuditActions(ctx, pool, admin, pgtype.UUID{})
	if err != nil {
		t.Fatalf("ListAuditActions: %v", err)
	}
	want := []string{ActionAcceptRegistrationInvitation, ActionAdminGrant, ActionCreateRegistrationInvitation}
	if !slices.Equal(all, want) {
		t.Errorf("actions = %v, want %v", all, want)
	}
	in, err := ListAuditActions(ctx, pool, admin, orgID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(in, []string{ActionAcceptRegistrationInvitation}) {
		t.Errorf("actions in the organisation = %v, want %s only", in, ActionAcceptRegistrationInvitation)
	}
	// A list of actions, not a reading of the log: nothing is recorded.
	if n := count(t, pool, `SELECT count(*) FROM audit_records`); n != before {
		t.Errorf("records = %d after listing, want %d", n, before)
	}
}

func TestOnlyThePlatformReadsTheActions(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	if _, err := ListAuditActions(ctx, pool, nobody, pgtype.UUID{}); !errors.Is(err, access.ErrNotFound) {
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
	if _, err := ListAuditActions(ctx, pool, owner, orgID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the owner: error %v, want %v", err, access.ErrNotFound)
	}
}
