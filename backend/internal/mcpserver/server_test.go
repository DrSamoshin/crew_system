package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

var now = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

const (
	audience = "https://app.crewservices.org/mcp"
	ann      = "00000000-0000-0000-0000-0000000000a1"
	ben      = "00000000-0000-0000-0000-0000000000a2"
	alpha    = "00000000-0000-0000-0000-00000000aa01"
	beta     = "00000000-0000-0000-0000-00000000aa02"
	gamma    = "00000000-0000-0000-0000-00000000aa03"
	live     = "00000000-0000-0000-0000-0000000000c1" // Ann's, reads Alpha and Beta
	revoked  = "00000000-0000-0000-0000-0000000000c2"
	expired  = "00000000-0000-0000-0000-0000000000c3"
	fresh    = "00000000-0000-0000-0000-0000000000c4" // its code never exchanged
	bens     = "00000000-0000-0000-0000-0000000000c5"
	betaRole = "00000000-0000-0000-0000-0000000000b2" // Ann's role in Beta, holding point.claude.view
)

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
	for id, name := range map[string]string{alpha: "Alpha", beta: "Beta", gamma: "Gamma"} {
		exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, $2, now(), now())`, id, name)
	}
	for _, u := range []string{ann, ben} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, u)
	}
	give := func(roleID, user, org, right string) {
		t.Helper()
		exec(`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ($1, 'org', $2, 'R ' || $1::text, now(), now())`, roleID, org)
		exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, right)
		exec(`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) ON CONFLICT DO NOTHING`, org, user)
		exec(`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), id, $3, '2026-01-01', now(), now() FROM employees WHERE org_id = $1 AND user_id = $2`,
			org, user, roleID)
	}
	give("00000000-0000-0000-0000-0000000000b1", ann, alpha, "org.claude.view")
	give(betaRole, ann, beta, "point.claude.view")
	give("00000000-0000-0000-0000-0000000000b3", ann, gamma, "org.claude.view") // not read by the connection
	give("00000000-0000-0000-0000-0000000000b4", ben, alpha, "org.claude.view")
	connection := func(id, user, refresh string, expires time.Time, revokedAt any, orgs ...string) {
		t.Helper()
		exec(`INSERT INTO connections (id, user_id, client_id, client_name, refresh_hash, expires_at, revoked_at, created_at)
			VALUES ($1, $2, 'https://claude.ai/c', 'Claude', NULLIF($3, ''), $4, $5, now())`, id, user, refresh, expires, revokedAt)
		for _, o := range orgs {
			exec(`INSERT INTO connection_organisations (connection_id, org_id, created_at) VALUES ($1, $2, now())`, id, o)
		}
	}
	connection(live, ann, "h1", now.Add(24*time.Hour), nil, alpha, beta)
	connection(revoked, ann, "h2", now.Add(24*time.Hour), now.Add(-time.Hour), alpha)
	connection(expired, ann, "h3", now.Add(-time.Second), nil, alpha)
	connection(fresh, ann, "", now.Add(time.Minute), nil, alpha)
	connection(bens, ben, "h5", now.Add(24*time.Hour), nil, alpha)
	return pool
}

func signer(t *testing.T) *token.Signer {
	t.Helper()
	s, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	return s
}

func serve(t *testing.T, pool *pgxpool.Pool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(Handler(Config{Pool: pool, Tokens: signer(t), Audience: audience,
		ResourceMetadata: "https://app.crewservices.org/.well-known/oauth-protected-resource",
		Now:              func() time.Time { return now }, Version: "test"}))
	t.Cleanup(srv.Close)
	return srv
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

// session connects an MCP client with the token of a connection.
func session(t *testing.T, srv *httptest.Server, raw string) (*mcp.ClientSession, error) {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	return client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: srv.URL,
		HTTPClient: &http.Client{Transport: bearer{raw}}, MaxRetries: -1}, nil)
}

func connectionToken(t *testing.T, user, conn string) string {
	t.Helper()
	raw, err := signer(t).IssueConnection(user, conn, audience, now)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func listOrganisations(t *testing.T, cs *mcp.ClientSession) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_organisations"})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	return res
}

func names(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	b, _ := json.Marshal(res.StructuredContent)
	var out Organisations
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("answer %s: %v", b, err)
	}
	var n []string
	for _, o := range out.Organisations {
		n = append(n, o.Name)
	}
	return strings.Join(n, ",")
}

func TestListOrganisationsAnswersWhatIsOpen(t *testing.T) {
	pool := fixture(t)
	srv := serve(t, pool)
	cs, err := session(t, srv, connectionToken(t, ann, live))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) == 0 {
		t.Fatal("no tools")
	}
	for _, tool := range tools.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked read-only", tool.Name)
		}
	}
	res := listOrganisations(t, cs)
	if res.IsError || names(t, res) != "Alpha,Beta" {
		t.Errorf("organisations = %q (error %v), want Alpha and Beta: read by the connection, claude held, not Gamma",
			names(t, res), res.IsError)
	}
	// A right taken away works from the next question.
	if _, err := pool.Exec(context.Background(), `DELETE FROM role_rights WHERE role_id = $1`, betaRole); err != nil {
		t.Fatal(err)
	}
	if res := listOrganisations(t, cs); names(t, res) != "Alpha" {
		t.Errorf("after the right was taken away: %q, want Alpha", names(t, res))
	}
	var used pgtype.Timestamptz
	_ = pool.QueryRow(context.Background(), `SELECT last_used_at FROM connections WHERE id = $1`, live).Scan(&used)
	if !used.Valid || !used.Time.Equal(now) {
		t.Errorf("last_used_at = %v, want the question's time", used)
	}
	var records int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_records`).Scan(&records)
	if records != 0 {
		t.Errorf("questions wrote %d audit records", records)
	}
}

func TestNoOrganisationOpenIsASentence(t *testing.T) {
	pool := fixture(t)
	srv := serve(t, pool)
	if _, err := pool.Exec(context.Background(), `DELETE FROM role_rights WHERE "right" IN ('org.claude.view', 'point.claude.view')
		AND role_id IN (SELECT er.role_id FROM employee_roles er JOIN employees e ON e.id = er.employee_id WHERE e.user_id = $1)`,
		ann); err != nil {
		t.Fatal(err)
	}
	cs, err := session(t, srv, connectionToken(t, ann, live))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	res := listOrganisations(t, cs)
	if !res.IsError || len(res.Content) == 0 {
		t.Fatalf("result = %+v, want a refusal", res)
	}
	if text, ok := res.Content[0].(*mcp.TextContent); !ok || !strings.Contains(text.Text, "Claude right") ||
		strings.Contains(text.Text, "Alpha") {
		t.Errorf("refusal = %+v, want a sentence that names no organisation", res.Content[0])
	}
}

func TestOnlyALiveConnectionsTokenIsAccepted(t *testing.T) {
	pool := fixture(t)
	srv := serve(t, pool)
	web, _ := signer(t).Issue(ann, now)
	otherAudience, _ := signer(t).IssueConnection(ann, live, "https://app.crewservices.org/v1", now)
	for name, raw := range map[string]string{
		"no token":                 "",
		"a web token":              web,
		"another audience":         otherAudience,
		"a revoked connection":     connectionToken(t, ann, revoked),
		"an expired connection":    connectionToken(t, ann, expired),
		"never exchanged":          connectionToken(t, ann, fresh),
		"another user's":           connectionToken(t, ann, bens),
		"a connection not there":   connectionToken(t, ann, "00000000-0000-0000-0000-0000000000ff"),
		"not a token":              "abc",
		"a token for another user": connectionToken(t, ben, live),
	} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(
			`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_organisations","arguments":{}}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if raw != "" {
			req.Header.Set("Authorization", "Bearer "+raw)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]string
		_ = json.NewDecoder(resp.Body).Decode(&body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized ||
			!strings.Contains(resp.Header.Get("WWW-Authenticate"), `resource_metadata="https://app.crewservices.org/.well-known/oauth-protected-resource"`) {
			t.Errorf("%s: status %d, %q; want 401 naming the resource metadata", name, resp.StatusCode,
				resp.Header.Get("WWW-Authenticate"))
		}
		if !strings.Contains(body["error_description"], "Connect Claude to Crew System") {
			t.Errorf("%s: refusal %v, want a sentence", name, body)
		}
	}
	var touched int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM connections WHERE last_used_at IS NOT NULL`).Scan(&touched)
	if touched != 0 {
		t.Errorf("a refused request touched %d connections", touched)
	}
}
