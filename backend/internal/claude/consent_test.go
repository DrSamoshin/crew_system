package claude

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/oauth"
)

var now = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

const (
	ann   = "00000000-0000-0000-0000-0000000000a1" // claude in Alpha and Beta, not in Gamma
	ben   = "00000000-0000-0000-0000-0000000000a2" // claude nowhere
	carl  = "00000000-0000-0000-0000-0000000000a3" // claude in Alpha
	alpha = "00000000-0000-0000-0000-00000000aa01"
	beta  = "00000000-0000-0000-0000-00000000aa02"
	gamma = "00000000-0000-0000-0000-00000000aa03"
	gone  = "00000000-0000-0000-0000-00000000aa04" // deactivated; Ann holds claude there

	claudeID     = "https://claude.ai/oauth/claude-client-metadata"
	codeID       = "https://claude.ai/oauth/claude-code-client-metadata"
	claudeReturn = "https://claude.ai/api/mcp/auth_callback"
	// A valid S256 challenge: 43 base64url characters.
	challengeS256 = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

// stub knows Claude and Claude Code and checks the return address as oauth does.
type stub struct{}

func (stub) Check(_ context.Context, clientID, redirectURI string) (oauth.Client, error) {
	clients := map[string]oauth.Client{
		claudeID: {ID: claudeID, Name: "Claude", RedirectURIs: []string{claudeReturn}},
		codeID:   {ID: codeID, Name: "Claude Code", RedirectURIs: []string{"http://localhost/callback"}},
	}
	c, ok := clients[clientID]
	if !ok {
		return oauth.Client{}, oauth.ErrUnknownClient
	}
	if err := c.Redirect(redirectURI); err != nil {
		return oauth.Client{}, err
	}
	return c, nil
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
	for id, name := range map[string]string{alpha: "Alpha", beta: "Beta", gamma: "Gamma", gone: "Gone"} {
		exec(`INSERT INTO organisations (id, name, is_active, created_at, updated_at) VALUES ($1, $2, $3, now(), now())`,
			id, name, id != gone)
	}
	for id, name := range map[string]string{ann: "Ann", ben: "Ben", carl: "Carl"} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, $2, now(), now())`, id, name)
	}
	give := func(user, org string, rights ...string) {
		t.Helper()
		var roleID, empID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, 'Role ' || gen_random_uuid(), false, now(), now()) RETURNING id::text`,
			org).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, r)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`, org, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now())`, empID, roleID)
	}
	give(ann, alpha, "org.claude.view", "org.staff.view")
	give(ann, beta, "point.claude.view") // a point right in an organisation role opens it too
	give(ann, gamma, "org.staff.view")
	give(ann, gone, "org.claude.view")
	give(ben, alpha, "org.staff.view")
	give(carl, alpha, "org.claude.view")
	return pool
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func request(clientID, redirectURI string) Request {
	return Request{ClientID: clientID, RedirectURI: redirectURI, ResponseType: "code",
		CodeChallenge: challengeS256, CodeChallengeMethod: "S256", State: "st-1"}
}

func TestTheConsentShowsWhatWillBeRead(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	c, err := Read(ctx, pool, stub{}, uuid(t, ann), request(claudeID, claudeReturn), now)
	if err != nil {
		t.Fatal(err)
	}
	if c.Application != "Claude" || c.ReturnHost != "claude.ai" || c.UserName != "Ann" {
		t.Errorf("consent = %+v", c)
	}
	var names []string
	for _, o := range c.Organisations {
		names = append(names, o.Name)
	}
	if !slices.Equal(names, []string{"Alpha", "Beta"}) {
		t.Errorf("organisations = %v, want Alpha and Beta: claude held now, organisation active", names)
	}
	c, err = Read(ctx, pool, stub{}, uuid(t, ben), request(claudeID, claudeReturn), now)
	if err != nil || len(c.Organisations) != 0 {
		t.Errorf("without claude: %+v %v, want nothing to allow", c, err)
	}
	// A role that has not started yet opens nothing.
	if c, _ := Read(ctx, pool, stub{}, uuid(t, ann), request(claudeID, claudeReturn),
		time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)); len(c.Organisations) != 0 {
		t.Errorf("before the roles start: %+v", c.Organisations)
	}
}

func TestAnUnknownApplicationOrReturnAddressIsRefusedFirst(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	user := uuid(t, ann)
	bad := request("https://evil.com/client", claudeReturn)
	bad.CodeChallengeMethod = "plain" // the application is refused before PKCE is read
	if _, err := Read(ctx, pool, stub{}, user, bad, now); !errors.Is(err, oauth.ErrUnknownClient) {
		t.Errorf("read: %v, want %v", err, oauth.ErrUnknownClient)
	}
	if _, err := Allow(ctx, pool, stub{}, user, bad, "", now); !errors.Is(err, oauth.ErrUnknownClient) {
		t.Errorf("allow: %v, want %v", err, oauth.ErrUnknownClient)
	}
	if _, err := Cancel(ctx, stub{}, bad.ClientID, bad.RedirectURI, "s"); !errors.Is(err, oauth.ErrUnknownClient) {
		t.Errorf("cancel: %v, want %v", err, oauth.ErrUnknownClient)
	}
	elsewhere := request(claudeID, "https://evil.com/cb")
	if _, err := Read(ctx, pool, stub{}, user, elsewhere, now); !errors.Is(err, oauth.ErrUnknownRedirect) {
		t.Errorf("read: %v, want %v", err, oauth.ErrUnknownRedirect)
	}
	if _, err := Allow(ctx, pool, stub{}, user, elsewhere, "", now); !errors.Is(err, oauth.ErrUnknownRedirect) {
		t.Errorf("allow: %v, want %v", err, oauth.ErrUnknownRedirect)
	}
	if _, err := Cancel(ctx, stub{}, claudeID, "https://evil.com/cb", "s"); !errors.Is(err, oauth.ErrUnknownRedirect) {
		t.Errorf("cancel: %v, want %v", err, oauth.ErrUnknownRedirect)
	}
	if n := count(t, pool, `SELECT count(*) FROM connections`); n != 0 {
		t.Errorf("connections = %d, want 0", n)
	}
}

func TestAuthorisationRequiresS256(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	for name, change := range map[string]func(*Request){
		"no challenge":         func(r *Request) { r.CodeChallenge = "" },
		"no method":            func(r *Request) { r.CodeChallengeMethod = "" },
		"plain":                func(r *Request) { r.CodeChallengeMethod = "plain" },
		"s256 in lower case":   func(r *Request) { r.CodeChallengeMethod = "s256" },
		"a short challenge":    func(r *Request) { r.CodeChallenge = challengeS256[:42] },
		"a challenge too long": func(r *Request) { r.CodeChallenge = challengeS256 + "A" },
		"not base64url":        func(r *Request) { r.CodeChallenge = challengeS256[:42] + "=" },
		"not the code flow":    func(r *Request) { r.ResponseType = "token" },
	} {
		req := request(claudeID, claudeReturn)
		change(&req)
		if _, err := Read(ctx, pool, stub{}, uuid(t, ann), req, now); !errors.Is(err, ErrRequest) {
			t.Errorf("%s: read %v, want %v", name, err, ErrRequest)
		}
		if _, err := Allow(ctx, pool, stub{}, uuid(t, ann), req, "", now); !errors.Is(err, ErrRequest) {
			t.Errorf("%s: allow %v, want %v", name, err, ErrRequest)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM connections`); n != 0 {
		t.Errorf("connections = %d, want 0", n)
	}
}

func TestCancelReturnsAccessDenied(t *testing.T) {
	back, err := Cancel(context.Background(), stub{}, claudeID, claudeReturn, "st 1&x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(back)
	if u.Scheme+"://"+u.Host+u.Path != claudeReturn || u.Query().Get("error") != "access_denied" ||
		u.Query().Get("state") != "st 1&x" || u.Query().Has("code") {
		t.Errorf("cancel returns to %s", back)
	}
}

func TestAllowCreatesTheConnectionAndAOneMinuteCode(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	back, err := Allow(ctx, pool, stub{}, uuid(t, ann), request(claudeID, claudeReturn), "req-1", now)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(back)
	code := u.Query().Get("code")
	if u.Scheme+"://"+u.Host+u.Path != claudeReturn || code == "" || u.Query().Get("state") != "st-1" {
		t.Fatalf("allow returns to %s", back)
	}
	var connID pgtype.UUID
	var clientName string
	var expires time.Time
	var refresh pgtype.Text
	if err := pool.QueryRow(ctx, `SELECT id, client_name, expires_at, refresh_hash FROM connections
		WHERE user_id = $1 AND client_id = $2 AND revoked_at IS NULL`, ann, claudeID).Scan(&connID, &clientName,
		&expires, &refresh); err != nil {
		t.Fatal(err)
	}
	if clientName != "Claude" || !expires.Equal(now.Add(time.Minute)) || refresh.Valid {
		t.Errorf("connection: %s, expires %v, refresh %v; want the code's expiry and no refresh token yet",
			clientName, expires, refresh)
	}
	rows, _ := pool.Query(ctx, `SELECT org_id::text FROM connection_organisations WHERE connection_id = $1
		ORDER BY org_id`, connID)
	var orgs []string
	for rows.Next() {
		var o string
		_ = rows.Scan(&o)
		orgs = append(orgs, o)
	}
	rows.Close()
	if !slices.Equal(orgs, []string{alpha, beta}) {
		t.Errorf("organisations = %v, want exactly those shown", orgs)
	}
	var redirect, challenge string
	var codeExpires time.Time
	var used pgtype.Timestamptz
	if err := pool.QueryRow(ctx, `SELECT redirect_uri, code_challenge, expires_at, used_at FROM authorisation_codes
		WHERE code_hash = $1 AND connection_id = $2`, HashCode(code), connID).Scan(&redirect, &challenge,
		&codeExpires, &used); err != nil {
		t.Fatalf("the code is not stored by its hash: %v", err)
	}
	if redirect != claudeReturn || challenge != challengeS256 || !codeExpires.Equal(now.Add(time.Minute)) || used.Valid {
		t.Errorf("code: %s %s %v %v", redirect, challenge, codeExpires, used)
	}
	if n := count(t, pool, `SELECT count(*) FROM authorisation_codes WHERE code_hash = $1`, code); n != 0 {
		t.Error("the code is stored as it is")
	}
	// One record for each organisation, each with its org_id and the user's employee there.
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'allowClaude' AND user_id = $1
		AND target_id = $2 AND org_id IN ($3, $4) AND payload->'actor'->>'employee_id' = (
			SELECT id::text FROM employees WHERE org_id = audit_records.org_id AND user_id = $1)`,
		ann, connID, alpha, beta); n != 2 {
		t.Errorf("allow records = %d, want one for Alpha and one for Beta", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE payload::text LIKE '%' || $1 || '%'
		OR payload::text LIKE '%' || $2 || '%' OR payload::text LIKE '%st-1%'`, code, challengeS256); n != 0 {
		t.Error("the code, the challenge or the state is in the audit log")
	}
}

func TestNothingToAllowWritesNothing(t *testing.T) {
	pool := fixture(t)
	if _, err := Allow(context.Background(), pool, stub{}, uuid(t, ben), request(claudeID, claudeReturn), "",
		now); !errors.Is(err, ErrNothingToAllow) {
		t.Errorf("error %v, want %v", err, ErrNothingToAllow)
	}
	if n := count(t, pool, `SELECT (SELECT count(*) FROM connections) + (SELECT count(*) FROM audit_records)
		+ (SELECT count(*) FROM authorisation_codes)`); n != 0 {
		t.Errorf("rows written = %d, want none", n)
	}
}

func TestConnectingAgainReplacesTheEarlierConnection(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	user := uuid(t, ann)
	if _, err := Allow(ctx, pool, stub{}, user, request(claudeID, claudeReturn), "", now); err != nil {
		t.Fatal(err)
	}
	if _, err := Allow(ctx, pool, stub{}, user, request(codeID, "http://localhost:4567/callback"), "", now); err != nil {
		t.Fatal(err)
	}
	if _, err := Allow(ctx, pool, stub{}, uuid(t, carl), request(claudeID, claudeReturn), "", now); err != nil {
		t.Fatal(err)
	}
	later := now.Add(10 * time.Second)
	if _, err := Allow(ctx, pool, stub{}, user, request(claudeID, claudeReturn), "", later); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM connections WHERE user_id = $1 AND client_id = $2
		AND revoked_at = $3`, ann, claudeID, later); n != 1 {
		t.Errorf("revoked = %d, want Ann's earlier Claude", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM connections WHERE revoked_at IS NULL`); n != 3 {
		t.Errorf("live connections = %d, want Ann's new Claude, her Claude Code and Carl's Claude", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'claudeDisconnected'
		AND user_id = $1 AND org_id IN ($2, $3)`, ann, alpha, beta); n != 2 {
		t.Errorf("disconnected records = %d, want one for each organisation it read", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'allowClaude'`); n != 2+2+1+2 {
		t.Errorf("allow records = %d, want 7", n)
	}
	// A connection whose code was never exchanged ends with its code: once it expired, it is not
	// replaced, and not recorded as disconnected.
	muchLater := now.Add(5 * time.Minute)
	if _, err := Allow(ctx, pool, stub{}, user, request(claudeID, claudeReturn), "", muchLater); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM connections WHERE revoked_at = $1`, muchLater); n != 0 {
		t.Errorf("revoked an expired connection: %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'claudeDisconnected'`); n != 2 {
		t.Errorf("disconnected records = %d, want still 2", n)
	}
}
