package platform

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

func withUser(t *testing.T) (*pgxpool.Pool, pgtype.UUID) {
	t.Helper()
	pool := dbtest.New(t)
	userID := uuid(t, "00000000-0000-0000-0000-0000000000c1")
	if _, err := pool.Exec(context.Background(), `INSERT INTO users (id, display_name, created_at,
		updated_at) VALUES ($1, 'Owner', now(), now())`, userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return pool, userID
}

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

const administrators = `SELECT count(*) FROM platform_assignments pa JOIN roles r ON r.id = pa.role_id
	WHERE r.level = 'platform' AND r.name = 'Administrator' AND pa.user_id = $1`

func TestGrantAdministratorGivesTheRoleAndRecordsASystemAction(t *testing.T) {
	pool, userID := withUser(t)
	if err := GrantAdministrator(context.Background(), pool, userID); err != nil {
		t.Fatalf("GrantAdministrator: %v", err)
	}
	if n := count(t, pool, administrators, userID); n != 1 {
		t.Fatalf("Administrator assignments = %d, want 1", n)
	}

	var action string
	var orgID, recordUserID, targetID pgtype.UUID
	var targetType pgtype.Text
	var payload []byte
	err := pool.QueryRow(context.Background(), `SELECT action, org_id, user_id, target_type,
		target_id, payload FROM audit_records`).Scan(&action, &orgID, &recordUserID, &targetType,
		&targetID, &payload)
	if err != nil {
		t.Fatalf("audit record: %v", err)
	}
	if action != ActionAdminGrant {
		t.Errorf("action = %q, want %q", action, ActionAdminGrant)
	}
	if orgID.Valid || recordUserID.Valid {
		t.Errorf("org %v, user %v: a system action has neither", orgID, recordUserID)
	}
	var assignmentID string
	if err := pool.QueryRow(context.Background(), `SELECT id::text FROM platform_assignments
		WHERE user_id = $1`, userID).Scan(&assignmentID); err != nil {
		t.Fatalf("assignment: %v", err)
	}
	if targetType.String != "platform_assignments" || targetID != uuid(t, assignmentID) {
		t.Errorf("target = %s/%v, want platform_assignments/%s", targetType.String, targetID,
			assignmentID)
	}
	var p struct {
		Actor map[string]any            `json:"actor"`
		After map[string]map[string]any `json:"after"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if p.Actor["kind"] != "system" {
		t.Errorf("actor = %v, want kind system", p.Actor)
	}
	after, ok := p.After["platform_assignments/"+assignmentID]
	if !ok {
		t.Fatalf("after = %v, want platform_assignments/%s", p.After, assignmentID)
	}
	if after["user_id"] != "00000000-0000-0000-0000-0000000000c1" || after["role_id"] == nil {
		t.Errorf("after = %v, want the user and the Administrator role", after)
	}
}

func TestGrantAdministratorRefusesAUserWhoHasNotSignedIn(t *testing.T) {
	pool := dbtest.New(t)
	err := GrantAdministrator(context.Background(), pool, uuid(t, "00000000-0000-0000-0000-0000000000c9"))
	if !errors.Is(err, ErrNoUser) {
		t.Fatalf("GrantAdministrator() error = %v, want %v", err, ErrNoUser)
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_records"); n != 0 {
		t.Errorf("records = %d after a refused grant, want 0", n)
	}
}

// The command grants only the first Administrator: a second grant is refused, to the same user
// or to another.
func TestGrantAdministratorOnlyTheFirst(t *testing.T) {
	pool, userID := withUser(t)
	ctx := context.Background()
	otherID := uuid(t, "00000000-0000-0000-0000-0000000000c2")
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'Other', now(), now())`, otherID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := GrantAdministrator(ctx, pool, userID); err != nil {
		t.Fatalf("first grant: %v", err)
	}
	for _, id := range []pgtype.UUID{userID, otherID} {
		if err := GrantAdministrator(ctx, pool, id); !errors.Is(err, ErrAdministratorExists) {
			t.Errorf("grant to %v error = %v, want %v", id, err, ErrAdministratorExists)
		}
	}
	if n := count(t, pool, administrators, otherID); n != 0 {
		t.Error("a second Administrator was granted")
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_records"); n != 1 {
		t.Errorf("records = %d, want 1: a refused grant leaves none", n)
	}
}
