package claude

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/staff"
)

// connected has Ann allow Claude and exchange the code at now; it returns the connection.
func connected(t *testing.T, pool *pgxpool.Pool) pgtype.UUID {
	t.Helper()
	code, id := allowed(t, pool)
	if _, err := Exchange(context.Background(), pool, signer(t), audience, claudeID, code, claudeReturn, verifierOK,
		now); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestMyClaudeListsTheLiveConnections(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	if list, err := Mine(ctx, pool, uuid(t, ann), now); err != nil || len(list) != 0 {
		t.Fatalf("before connecting: %v %v", list, err)
	}
	if _, err := Mine(ctx, pool, uuid(t, ben), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without claude anywhere: %v, want %v", err, access.ErrNotFound)
	}
	allowed(t, pool) // never exchanged: not a connection yet
	if list, _ := Mine(ctx, pool, uuid(t, ann), now); len(list) != 0 {
		t.Errorf("a connection never exchanged is shown: %+v", list)
	}
	id := connected(t, pool)
	list, err := Mine(ctx, pool, uuid(t, ann), now.Add(time.Minute))
	if err != nil || len(list) != 1 {
		t.Fatalf("connections = %+v %v", list, err)
	}
	c := list[0]
	if c.ID != id || c.Application != "Claude" || !c.Since.Equal(now) || c.LastUsedAt != nil ||
		len(c.Organisations) != 2 || c.Organisations[0].Name != "Alpha" || c.Organisations[1].Name != "Beta" {
		t.Errorf("connection = %+v", c)
	}
	if list, _ := Mine(ctx, pool, uuid(t, ann), now.Add(31*24*time.Hour)); len(list) != 0 {
		t.Errorf("an expired connection is shown: %+v", list)
	}
}

func TestTheUserDisconnectsTheirOwn(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	id := connected(t, pool)
	if err := DisconnectMine(ctx, pool, uuid(t, carl), id, "", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("another user's: %v, want %v", err, access.ErrNotFound)
	}
	later := now.Add(time.Hour)
	if err := DisconnectMine(ctx, pool, uuid(t, ann), id, "", later); err != nil {
		t.Fatal(err)
	}
	if at := revokedAt(t, pool, id); !at.Time.Equal(later) {
		t.Errorf("revoked_at = %v", at)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'disconnectMyClaude' AND user_id = $1
		AND target_id = $2 AND org_id IN ($3, $4)`, ann, id, alpha, beta); n != 2 {
		t.Errorf("records = %d, want one for each organisation it read", n)
	}
	if err := DisconnectMine(ctx, pool, uuid(t, ann), id, "", later); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("again: %v, want %v", err, access.ErrNotFound)
	}
	if list, _ := Mine(ctx, pool, uuid(t, ann), later); len(list) != 0 {
		t.Errorf("a disconnected connection is shown: %+v", list)
	}
}

func TestTheCardClosesTheOrganisationToTheEmployeesClaude(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	var annInAlpha pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM employees WHERE org_id = $1 AND user_id = $2`, alpha, ann).Scan(&annInAlpha); err != nil {
		t.Fatal(err)
	}
	viewer, err := access.Load(ctx, pool, uuid(t, ben), uuid(t, alpha), now) // org.staff.view
	if err != nil {
		t.Fatal(err)
	}
	if c, err := staff.GetEmployeeClaude(ctx, pool, viewer, annInAlpha, now); err != nil || c != nil {
		t.Errorf("before connecting: %+v %v", c, err)
	}
	id := connected(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE connections SET last_used_at = $1 WHERE id = $2`, now.Add(time.Hour), id); err != nil {
		t.Fatal(err)
	}
	c, err := staff.GetEmployeeClaude(ctx, pool, viewer, annInAlpha, now.Add(2*time.Hour))
	if err != nil || c == nil || !c.Since.Equal(now) || c.LastUsedAt == nil || !c.LastUsedAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("block = %+v %v", c, err)
	}
	// Viewing is not disconnecting.
	if err := staff.DisconnectEmployeeClaude(ctx, pool, viewer, annInAlpha, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with staff.view only: %v, want %v", err, access.ErrNotFound)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right")
		SELECT gen_random_uuid(), er.role_id, 'org.staff.edit' FROM employee_roles er JOIN employees e ON e.id = er.employee_id
		WHERE e.user_id = $1 AND e.org_id = $2`, ben, alpha); err != nil {
		t.Fatal(err)
	}
	editor, _ := access.Load(ctx, pool, uuid(t, ben), uuid(t, alpha), now)
	at := now.Add(3 * time.Hour)
	if err := staff.DisconnectEmployeeClaude(ctx, pool, editor, annInAlpha, at); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM connection_organisations WHERE connection_id = $1 AND org_id = $2`, id,
		beta); n != 1 {
		t.Error("Beta was closed too")
	}
	if n := count(t, pool, `SELECT count(*) FROM connection_organisations WHERE connection_id = $1 AND org_id = $2`, id,
		alpha); n != 0 {
		t.Error("Alpha is still open")
	}
	if revokedAt(t, pool, id).Valid {
		t.Error("the connection was revoked; it stays for Beta")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'disconnectEmployeeClaude'
		AND org_id = $1 AND target_id = $2`, alpha, annInAlpha); n != 1 {
		t.Errorf("records = %d, want one, Alpha's", n)
	}
	if c, _ := staff.GetEmployeeClaude(ctx, pool, viewer, annInAlpha, at); c != nil {
		t.Errorf("after the disconnect: %+v", c)
	}
	if err := staff.DisconnectEmployeeClaude(ctx, pool, editor, annInAlpha, at); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("nothing left to disconnect: %v, want %v", err, access.ErrNotFound)
	}
}

func TestTwoApplicationsAreOneBlockAndOneDisconnect(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	first := connected(t, pool)
	later := now.Add(time.Hour)
	back, err := Allow(ctx, pool, stub{}, uuid(t, ann), request(codeID, "http://localhost:4567/callback"), "", later)
	if err != nil {
		t.Fatal(err)
	}
	code := back[strings.Index(back, "code=")+5:]
	code = code[:strings.Index(code, "&")]
	if _, err := Exchange(ctx, pool, signer(t), audience, codeID, code, "http://localhost:4567/callback", verifierOK,
		later); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE connections SET last_used_at = $1 WHERE id = $2`, later.Add(time.Minute), first); err != nil {
		t.Fatal(err)
	}
	var annInAlpha pgtype.UUID
	_ = pool.QueryRow(ctx, `SELECT id FROM employees WHERE org_id = $1 AND user_id = $2`, alpha, ann).Scan(&annInAlpha)
	viewer, _ := access.Load(ctx, pool, uuid(t, ben), uuid(t, alpha), now)
	c, err := staff.GetEmployeeClaude(ctx, pool, viewer, annInAlpha, later.Add(time.Hour))
	if err != nil || c == nil || !c.Since.Equal(now) || c.LastUsedAt == nil || !c.LastUsedAt.Equal(later.Add(time.Minute)) {
		t.Fatalf("block = %+v %v, want the earliest since and the latest last used", c, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right")
		SELECT gen_random_uuid(), er.role_id, 'org.staff.edit' FROM employee_roles er JOIN employees e ON e.id = er.employee_id
		WHERE e.user_id = $1 AND e.org_id = $2`, ben, alpha); err != nil {
		t.Fatal(err)
	}
	editor, _ := access.Load(ctx, pool, uuid(t, ben), uuid(t, alpha), now)
	if err := staff.DisconnectEmployeeClaude(ctx, pool, editor, annInAlpha, later.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM connection_organisations WHERE org_id = $1`, alpha); n != 0 {
		t.Errorf("%d connections still read Alpha, want none", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM connection_organisations WHERE org_id = $1`, beta); n != 2 {
		t.Errorf("%d connections read Beta, want both", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'disconnectEmployeeClaude'`); n != 1 {
		t.Errorf("records = %d, want one", n)
	}
}

func TestARightTakenAwayLeavesTheListAndTheCard(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	connected(t, pool)
	// Ann loses claude in Alpha; she keeps it in Beta.
	if _, err := pool.Exec(ctx, `DELETE FROM role_rights WHERE "right" = 'org.claude.view' AND role_id IN (
		SELECT er.role_id FROM employee_roles er JOIN employees e ON e.id = er.employee_id WHERE e.user_id = $1 AND e.org_id = $2)`,
		ann, alpha); err != nil {
		t.Fatal(err)
	}
	list, err := Mine(ctx, pool, uuid(t, ann), now)
	if err != nil || len(list) != 1 || len(list[0].Organisations) != 1 || list[0].Organisations[0].Name != "Beta" {
		t.Errorf("my claude = %+v %v, want the connection reading Beta alone", list, err)
	}
	var annInAlpha pgtype.UUID
	_ = pool.QueryRow(ctx, `SELECT id FROM employees WHERE org_id = $1 AND user_id = $2`, alpha, ann).Scan(&annInAlpha)
	viewer, _ := access.Load(ctx, pool, uuid(t, ben), uuid(t, alpha), now)
	if c, err := staff.GetEmployeeClaude(ctx, pool, viewer, annInAlpha, now); err != nil || c != nil {
		t.Errorf("Alpha's card = %+v %v, want not connected: her Claude no longer reads Alpha", c, err)
	}
}

func TestAConnectionThatReadsNothingIsStillDisconnected(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	id := connected(t, pool)
	if _, err := pool.Exec(ctx, `DELETE FROM connection_organisations WHERE connection_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := DisconnectMine(ctx, pool, uuid(t, ann), id, "", now); err != nil {
		t.Fatalf("disconnecting a connection that reads nothing: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'disconnectMyClaude' AND org_id IS NULL
		AND target_id = $1`, id); n != 1 {
		t.Errorf("records = %d, want one with no organisation", n)
	}
	// Connecting again replaces an earlier connection that reads nothing too.
	other := connected(t, pool)
	if _, err := pool.Exec(ctx, `DELETE FROM connection_organisations WHERE connection_id = $1`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := Allow(ctx, pool, stub{}, uuid(t, ann), request(claudeID, claudeReturn), "", now.Add(time.Second)); err != nil {
		t.Errorf("connecting again: %v", err)
	}
}

func TestAConnectionLeftWithNoOrganisationIsRevoked(t *testing.T) {
	if staff.ActionClaudeDisconnected != ActionDisconnected {
		t.Fatalf("staff records %q, claude %q: one action", staff.ActionClaudeDisconnected, ActionDisconnected)
	}
	pool := fixture(t)
	ctx := context.Background()
	id := connected(t, pool)
	// The connection reads Alpha alone.
	if _, err := pool.Exec(ctx, `DELETE FROM connection_organisations WHERE connection_id = $1 AND org_id = $2`, id,
		beta); err != nil {
		t.Fatal(err)
	}
	var annInAlpha pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM employees WHERE org_id = $1 AND user_id = $2`, alpha, ann).Scan(&annInAlpha); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right")
		SELECT gen_random_uuid(), er.role_id, 'org.staff.edit' FROM employee_roles er JOIN employees e ON e.id = er.employee_id
		WHERE e.user_id = $1 AND e.org_id = $2`, ben, alpha); err != nil {
		t.Fatal(err)
	}
	editor, err := access.Load(ctx, pool, uuid(t, ben), uuid(t, alpha), now)
	if err != nil {
		t.Fatal(err)
	}
	at := now.Add(time.Hour)
	if err := staff.DisconnectEmployeeClaude(ctx, pool, editor, annInAlpha, at); err != nil {
		t.Fatal(err)
	}
	if got := revokedAt(t, pool, id); !got.Valid || !got.Time.Equal(at) {
		t.Errorf("revoked_at = %v, want %v: it reads nothing", got, at)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'claudeDisconnected'
		AND org_id = $1 AND user_id = $2 AND target_id = $3`, alpha, ben, id); n != 1 {
		t.Errorf("claudeDisconnected records = %d, want one, Alpha's, by who closed it", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'disconnectEmployeeClaude'
		AND org_id = $1 AND target_id = $2`, alpha, annInAlpha); n != 1 {
		t.Errorf("disconnectEmployeeClaude records = %d, want one", n)
	}
	if list, _ := Mine(ctx, pool, uuid(t, ann), at); len(list) != 0 {
		t.Errorf("a revoked connection is shown in My Claude: %+v", list)
	}
}
