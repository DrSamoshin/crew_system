package platform

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func TestListAuditRecords(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	// The log so far: the grant of the first Administrator (a system action), an invitation
	// created by the administrator, and the organisation its acceptance created.
	inv := create(t, pool, admin, ttl, regNow)
	orgID, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, inv.Code, "Coffee", regNow)
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}

	all, err := ListAuditRecords(ctx, pool, admin, AuditFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) != 3 || all[0].Action != ActionAcceptRegistrationInvitation ||
		all[2].Action != ActionAdminGrant {
		t.Fatalf("all = %+v, want three records, newest first", all)
	}
	accepted := all[0]
	if accepted.OrgID != orgID || accepted.UserID != nobody.UserID ||
		accepted.TargetType != "organisations" || accepted.TargetID != orgID {
		t.Errorf("accept record = %+v", accepted)
	}
	if accepted.Payload.Actor["kind"] != "user" || accepted.Payload.Request == nil ||
		len(accepted.Payload.After) == 0 ||
		accepted.Payload.Before["registration_invitations/"+uuidText(inv.ID)] == nil {
		t.Errorf("accept payload = %+v, want its actor, request, the rows created and the invitation before",
			accepted.Payload)
	}

	byOrg, err := ListAuditRecords(ctx, pool, admin, AuditFilter{OrgID: orgID})
	if err != nil {
		t.Fatal(err)
	}
	if len(byOrg) != 1 || byOrg[0].Action != ActionAcceptRegistrationInvitation {
		t.Errorf("by organisation = %+v", byOrg)
	}
	byUser, err := ListAuditRecords(ctx, pool, admin, AuditFilter{UserID: admin.UserID,
		Action: ActionCreateRegistrationInvitation})
	if err != nil {
		t.Fatal(err)
	}
	if len(byUser) != 1 || byUser[0].TargetID != inv.ID {
		t.Errorf("by user and action = %+v", byUser)
	}
	byTarget, err := ListAuditRecords(ctx, pool, admin, AuditFilter{TargetType: "registration_invitations",
		TargetID: inv.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(byTarget) != 1 || byTarget[0].Action != ActionCreateRegistrationInvitation {
		t.Errorf("by target = %+v", byTarget)
	}
	future := time.Now().Add(time.Hour)
	if later, err := ListAuditRecords(ctx, pool, admin, AuditFilter{From: future}); err != nil || len(later) != 0 {
		t.Errorf("from the future = %+v, want none", later)
	}
	if before, err := ListAuditRecords(ctx, pool, admin, AuditFilter{To: future,
		Action: ActionAdminGrant}); err != nil || len(before) != 1 {
		t.Errorf("until now = %+v, want the grant", before)
	}
	if one, err := ListAuditRecords(ctx, pool, admin, AuditFilter{Limit: 1}); err != nil || len(one) != 1 {
		t.Errorf("limit 1 = %d records", len(one))
	}
}

func TestReadingTheAuditLogIsRecorded(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	inv := create(t, pool, admin, ttl, regNow)
	orgID, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, inv.Code, "Coffee", regNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ListAuditRecords(ctx, pool, admin, AuditFilter{}); err != nil {
		t.Fatal(err)
	}
	if _, err := ListAuditRecords(ctx, pool, admin, AuditFilter{OrgID: orgID}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'listAuditRecords'
		AND user_id = $1 AND payload->'actor'->>'via_platform_role' = 'true'`, admin.UserID); n != 2 {
		t.Errorf("reads recorded = %d, want 2", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'listAuditRecords'
		AND org_id IS NULL AND payload->'request'->>'org_id' = ($1::uuid)::text`, orgID); n != 1 {
		t.Error("the read of one organisation's log is not recorded as a platform action with its filter")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'listAuditRecords'
		AND payload->'request' ? 'limit'`); n != 0 {
		t.Error("a limit nobody asked for is recorded as asked")
	}
	// The next read sees the earlier ones.
	reads, err := ListAuditRecords(ctx, pool, admin, AuditFilter{Action: ActionListAuditRecords})
	if err != nil {
		t.Fatal(err)
	}
	if len(reads) != 2 {
		t.Errorf("reads = %d, want 2", len(reads))
	}
}

func TestOnlyThePlatformReadsTheAuditLog(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	if _, err := ListAuditRecords(ctx, pool, nobody, AuditFilter{}); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without platform.audit.view: error %v, want %v", err, access.ErrNotFound)
	}
	// The owner of an organisation holds every org.* and point.* right there, and still not the log.
	inv := create(t, pool, admin, ttl, regNow)
	orgID, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, inv.Code, "Coffee", regNow)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := access.Load(ctx, pool, nobody.UserID, orgID, regNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ListAuditRecords(ctx, pool, owner, AuditFilter{OrgID: orgID}); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the owner: error %v, want %v", err, access.ErrNotFound)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'listAuditRecords'`); n != 0 {
		t.Errorf("refused reads recorded = %d, want 0", n)
	}
	if _, err := ListAuditRecords(ctx, pool, admin, AuditFilter{Limit: MaxAuditLimit + 1}); !errors.Is(err, ErrAuditLimit) {
		t.Errorf("limit %d: error %v, want %v", MaxAuditLimit+1, err, ErrAuditLimit)
	}
}

// uuidText is the form of an id in the keys of before and after.
func uuidText(id pgtype.UUID) string {
	b := id.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
