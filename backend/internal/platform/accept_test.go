package platform

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func TestAcceptRegistrationInvitationCreatesTheOrganisation(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	inv := create(t, pool, admin, ttl, regNow)
	if s, err := RegistrationInvitationStatus(ctx, pool, inv.Code, regNow); err != nil || s != StatusValid {
		t.Fatalf("status before = %q, %v", s, err)
	}

	orgID, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, inv.Code, "  Coffee on Mira ", regNow)
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM organisations WHERE id = $1 AND name = 'Coffee on Mira'
		AND is_active`, orgID); n != 1 {
		t.Error("the organisation was not created")
	}
	var roleID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM roles WHERE org_id = $1 AND is_owner
		AND name = 'Owner' AND level = 'org'`, orgID).Scan(&roleID); err != nil {
		t.Fatalf("Owner role: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM role_rights WHERE role_id = $1`, roleID); n != len(access.OwnerRights()) || n != 30 {
		t.Errorf("Owner rights = %d, want every org.* and point.* right (30)", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM role_rights WHERE role_id = $1 AND "right" IN
		('org.costs.view', 'org.costs.edit', 'point.costs.view', 'point.costs.edit')`, roleID); n != 4 {
		t.Errorf("Owner costs rights = %d, want 4", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM role_rights WHERE role_id = $1 AND "right" IN
		('org.claude.view', 'point.claude.view')`, roleID); n != 2 {
		t.Errorf("Owner claude rights = %d, want 2", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM role_rights WHERE role_id = $1 AND "right" IN
		('org.catalog.view', 'org.catalog.edit', 'point.prices.view', 'point.prices.edit')`, roleID); n != 4 {
		t.Errorf("Owner catalog and prices rights = %d, want 4", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM employees e JOIN employee_roles er ON er.employee_id = e.id
		WHERE e.org_id = $1 AND e.user_id = $2 AND e.created_by IS NULL AND er.role_id = $3
		AND er.starts_on = $4 AND er.ends_on IS NULL AND er.salary IS NULL AND er.created_by IS NULL`,
		orgID, nobody.UserID, roleID, regNow); n != 1 {
		t.Error("the owner's employee holding Owner from today was not created")
	}
	if n := count(t, pool, `SELECT count(*) FROM vacation_norms WHERE org_id = $1 AND days_per_year = 24
		AND starts_on = $2 AND created_by IS NULL`, orgID, regNow); n != 1 {
		t.Error("the vacation norm of 24 days from today was not created")
	}
	if n := count(t, pool, `SELECT count(*) FROM registration_invitations WHERE id = $1
		AND used_at IS NOT NULL AND org_id = $2`, inv.ID, orgID); n != 1 {
		t.Error("the invitation was not marked used with the organisation")
	}

	// The new owner holds every right in it.
	s, err := access.Load(ctx, pool, nobody.UserID, orgID, regNow)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if g, err := s.Can(access.OrgStaffEdit, access.OrgResource{ID: orgID}); err != nil || g.ViaPlatformRole {
		t.Errorf("the owner cannot edit staff: %+v, %v", g, err)
	}

	// One record holds every row created.
	var payload []byte
	if err := pool.QueryRow(ctx, `SELECT payload FROM audit_records WHERE org_id = $1
		AND action = 'acceptRegistrationInvitation' AND user_id = $2`, orgID, nobody.UserID).Scan(&payload); err != nil {
		t.Fatalf("audit record: %v", err)
	}
	var p struct {
		Actor map[string]any            `json:"actor"`
		After map[string]map[string]any `json:"after"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.Actor["kind"] != "user" || p.Actor["employee_id"] == nil {
		t.Errorf("actor = %v, want the user as the founder employee", p.Actor)
	}
	tables := map[string]int{}
	for k := range p.After {
		tables[strings.SplitN(k, "/", 2)[0]]++
	}
	want := map[string]int{"organisations": 1, "roles": 1, "role_rights": 30, "employees": 1,
		"employee_roles": 1, "vacation_norms": 1, "registration_invitations": 1}
	for table, n := range want {
		if tables[table] != n {
			t.Errorf("after holds %d %s rows, want %d", tables[table], table, n)
		}
	}

	if s, _ := RegistrationInvitationStatus(ctx, pool, inv.Code, regNow); s != StatusUsed {
		t.Errorf("status after = %q, want used", s)
	}
	if _, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, inv.Code, "Again", regNow); !errors.Is(err, ErrInvitationUnusable) {
		t.Errorf("accepting a used invitation: error %v, want %v", err, ErrInvitationUnusable)
	}
}

func TestAcceptRefusesAnUnusableInvitationOrName(t *testing.T) {
	pool, admin, nobody := admins(t)
	ctx := context.Background()
	expired := create(t, pool, admin, time.Hour, regNow.Add(-2*time.Hour))
	revoked := create(t, pool, admin, ttl, regNow)
	if err := RevokeRegistrationInvitation(ctx, pool, admin, revoked.ID, regNow); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{expired.Code, revoked.Code} {
		if _, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, code, "Coffee", regNow); !errors.Is(err, ErrInvitationUnusable) {
			t.Errorf("code %s: error %v, want %v", code, err, ErrInvitationUnusable)
		}
	}
	valid := create(t, pool, admin, ttl, regNow)
	for _, name := range []string{"", "   ", strings.Repeat("x", 101)} {
		if _, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, valid.Code, name, regNow); !errors.Is(err, ErrOrganisationName) {
			t.Errorf("name %q: error %v, want %v", name, err, ErrOrganisationName)
		}
	}
	if _, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, "NOSUCHCODE", "Coffee", regNow); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an unknown code: error %v", err)
	}
	if _, err := RegistrationInvitationStatus(ctx, pool, "NOSUCHCODE", regNow); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("reading an unknown code: error %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM organisations"); n != 0 {
		t.Errorf("organisations = %d after refusals, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM registration_invitations
		WHERE used_at IS NOT NULL OR org_id IS NOT NULL`); n != 0 {
		t.Error("a refused acceptance marked an invitation used")
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_records WHERE action = 'acceptRegistrationInvitation'"); n != 0 {
		t.Error("a refused acceptance was recorded")
	}
	var unusable UnusableError
	if _, err := AcceptRegistrationInvitation(ctx, pool, nobody.UserID, expired.Code, "Coffee", regNow); !errors.As(err, &unusable) || unusable.Status != StatusExpired {
		t.Errorf("refusal = %v, want it to say expired", err)
	}
}
