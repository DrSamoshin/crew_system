package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/oauth"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

const (
	consentUserID = "00000000-0000-0000-0000-0000000000d1"
	consentOrgID  = "00000000-0000-0000-0000-0000000000d2"
	consentClient = "https://claude.ai/oauth/claude-client-metadata"
	consentReturn = "https://claude.ai/api/mcp/auth_callback"
	consentPKCE   = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
)

// consentHandler is the handler of the last consentServer, for requests without the user's token.
var consentHandler http.Handler

// consentClients knows Claude only.
type consentClients struct{}

func (consentClients) Check(_ context.Context, clientID, redirectURI string) (oauth.Client, error) {
	if clientID != consentClient {
		return oauth.Client{}, oauth.ErrUnknownClient
	}
	c := oauth.Client{ID: consentClient, Name: "Claude", RedirectURIs: []string{consentReturn}}
	return c, c.Redirect(redirectURI)
}

// consentServer is a user holding claude in one organisation, signed in, against a server with the
// claude feature on or off.
func consentServer(t *testing.T, on bool) func(method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + consentUserID + `', 'Ann', now(), now())`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + consentOrgID + `', 'Alpha', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-0000000000d3', 'org', '` + consentOrgID + `', 'Asker', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), '00000000-0000-0000-0000-0000000000d3', 'org.claude.view')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-0000000000d4', '` + consentOrgID + `', '` + consentUserID + `', 'Ann', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-0000000000d4', '00000000-0000-0000-0000-0000000000d3', '2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(consentUserID, time.Now())
	s := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer, PublicURL: "https://app.crewservices.org"})
	if on {
		s.WithClaude()
		s.claudeClients = consentClients{}
	}
	h := Handler(s, web)
	consentHandler = h
	return func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
}

func consentQuery(clientID, redirectURI, method string) string {
	return "/v1/claude/consent?" + url.Values{"client_id": {clientID}, "redirect_uri": {redirectURI},
		"response_type": {"code"}, "code_challenge": {consentPKCE}, "code_challenge_method": {method}}.Encode()
}

func errorCodeOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var e api.Error
	if err := json.NewDecoder(rec.Body).Decode(&e); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return string(e.Code)
}

func TestTheConsentOverHTTP(t *testing.T) {
	do := consentServer(t, true)
	rec := do(http.MethodGet, consentQuery(consentClient, consentReturn, "S256"), "")
	var c api.ClaudeConsent
	if err := json.NewDecoder(rec.Body).Decode(&c); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("consent: %d %v", rec.Code, err)
	}
	if c.Application != "Claude" || c.ReturnHost != "claude.ai" || c.UserName != "Ann" ||
		len(c.Organisations) != 1 || c.Organisations[0].Name != "Alpha" {
		t.Errorf("consent = %+v", c)
	}

	body := `{"client_id":"` + consentClient + `","redirect_uri":"` + consentReturn + `","response_type":"code",
		"code_challenge":"` + consentPKCE + `","code_challenge_method":"S256","state":"xyz"}`
	rec = do(http.MethodPost, "/v1/claude/consent/allow", body)
	var back api.ClaudeReturn
	if err := json.NewDecoder(rec.Body).Decode(&back); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("allow: %d %v", rec.Code, err)
	}
	if u, _ := url.Parse(back.Redirect); !strings.HasPrefix(back.Redirect, consentReturn+"?") ||
		u.Query().Get("code") == "" || u.Query().Get("state") != "xyz" {
		t.Errorf("allow returns to %s", back.Redirect)
	}

	rec = do(http.MethodPost, "/v1/claude/consent/cancel", `{"client_id":"`+consentClient+`","redirect_uri":"`+
		consentReturn+`","state":"xyz"}`)
	if err := json.NewDecoder(rec.Body).Decode(&back); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("cancel: %d %v", rec.Code, err)
	}
	if u, _ := url.Parse(back.Redirect); u.Query().Get("error") != "access_denied" || u.Query().Get("state") != "xyz" {
		t.Errorf("cancel returns to %s", back.Redirect)
	}
}

func TestARefusedAuthorisationIsNeverSentBack(t *testing.T) {
	do := consentServer(t, true)
	for _, c := range []struct {
		name, method, target, body, code string
	}{
		{"unknown application", http.MethodGet, consentQuery("https://evil.com/c", consentReturn, "S256"), "",
			"claude_unknown_application"},
		{"unknown return address", http.MethodGet, consentQuery(consentClient, "https://evil.com/cb", "S256"), "",
			"claude_unknown_return_address"},
		{"plain", http.MethodGet, consentQuery(consentClient, consentReturn, "plain"), "", "claude_authorisation_request"},
		{"allow, unknown return address", http.MethodPost, "/v1/claude/consent/allow", `{"client_id":"` + consentClient +
			`","redirect_uri":"https://evil.com/cb","response_type":"code","code_challenge":"` + consentPKCE +
			`","code_challenge_method":"S256"}`, "claude_unknown_return_address"},
		{"allow, no challenge", http.MethodPost, "/v1/claude/consent/allow", `{"client_id":"` + consentClient +
			`","redirect_uri":"` + consentReturn + `","response_type":"code","code_challenge":"","code_challenge_method":"S256"}`,
			"claude_authorisation_request"},
		{"cancel, unknown application", http.MethodPost, "/v1/claude/consent/cancel",
			`{"client_id":"https://evil.com/c","redirect_uri":"https://evil.com/cb"}`, "claude_unknown_application"},
	} {
		rec := do(c.method, c.target, c.body)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Location") != "" {
			t.Errorf("%s: status %d, location %q; want 422 and no redirect", c.name, rec.Code, rec.Header().Get("Location"))
			continue
		}
		if code := errorCodeOf(t, rec); code != c.code {
			t.Errorf("%s: code %s, want %s", c.name, code, c.code)
		}
		if strings.Contains(rec.Body.String(), "evil.com") {
			t.Errorf("%s: the refusal names the address: %s", c.name, rec.Body.String())
		}
	}
}

func TestTheConsentIsNotServedWithTheFlagOff(t *testing.T) {
	do := consentServer(t, false)
	for _, c := range []struct{ method, target, body string }{
		{http.MethodGet, consentQuery(consentClient, consentReturn, "S256"), ""},
		{http.MethodPost, "/v1/claude/consent/allow", `{}`},
		{http.MethodPost, "/v1/claude/consent/cancel", `{}`},
		{http.MethodGet, "/v1/me/claude", ""},
		{http.MethodDelete, "/v1/me/claude/00000000-0000-0000-0000-0000000000ff", ""},
		{http.MethodGet, "/v1/orgs/" + consentOrgID + "/employees/00000000-0000-0000-0000-0000000000d4/claude", ""},
		{http.MethodDelete, "/v1/orgs/" + consentOrgID + "/employees/00000000-0000-0000-0000-0000000000d4/claude", ""},
	} {
		if rec := do(c.method, c.target, c.body); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: status %d, want 404", c.method, c.target, rec.Code)
		}
	}
}

func TestTheTokenEndpoint(t *testing.T) {
	do := consentServer(t, true)
	body := `{"client_id":"` + consentClient + `","redirect_uri":"` + consentReturn + `","response_type":"code",
		"code_challenge":"` + consentPKCE + `","code_challenge_method":"S256","state":"xyz"}`
	rec := do(http.MethodPost, "/v1/claude/consent/allow", body)
	var back api.ClaudeReturn
	if err := json.NewDecoder(rec.Body).Decode(&back); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("allow: %d %v", rec.Code, err)
	}
	u, _ := url.Parse(back.Redirect)
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {consentClient}, "code": {u.Query().Get("code")},
		"redirect_uri": {consentReturn}, "code_verifier": {"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"}}
	post := func(form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		consentHandler.ServeHTTP(rec, r)
		return rec
	}
	rec = post(form)
	var tokens struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int    `json:"expires_in"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&tokens); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("exchange: %d %v", rec.Code, err)
	}
	if tokens.TokenType != "Bearer" || tokens.ExpiresIn != 3600 || tokens.AccessToken == "" || tokens.RefreshToken == "" ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("tokens = %+v, cache %q", tokens, rec.Header().Get("Cache-Control"))
	}
	// The access token is refused by the API.
	r := httptest.NewRequest(http.MethodGet, "/v1/me/organisations", nil)
	r.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	api401 := httptest.NewRecorder()
	consentHandler.ServeHTTP(api401, r)
	if api401.Code != http.StatusUnauthorized {
		t.Errorf("the API with a connection's token: status %d, want 401", api401.Code)
	}
	// The code again is invalid_grant.
	if rec := post(form); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"invalid_grant"`) {
		t.Errorf("the code again: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range []struct {
		form url.Values
		code string
	}{
		{url.Values{"grant_type": {"password"}}, "unsupported_grant_type"},
		{url.Values{}, "invalid_request"},
		{url.Values{"grant_type": {"refresh_token"}, "resource": {"https://evil.com/mcp"}}, "invalid_target"},
		{url.Values{"grant_type": {"refresh_token"}, "client_id": {consentClient}, "refresh_token": {"nope"}}, "invalid_grant"},
	} {
		if rec := post(c.form); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"`+c.code+`"`) {
			t.Errorf("%v: %d %s, want %s", c.form, rec.Code, rec.Body.String(), c.code)
		}
	}
	if rec := do(http.MethodGet, "/oauth/token", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /oauth/token: %d, want 405", rec.Code)
	}
}

func TestMyClaudeOverHTTP(t *testing.T) {
	do := consentServer(t, true)
	rec := do(http.MethodGet, "/v1/me/claude", "")
	var list []api.ClaudeConnection
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil || rec.Code != http.StatusOK || len(list) != 0 {
		t.Fatalf("my claude: %d %v %v", rec.Code, list, err)
	}
	if rec := do(http.MethodDelete, "/v1/me/claude/00000000-0000-0000-0000-0000000000ff", ""); rec.Code != http.StatusNotFound {
		t.Errorf("disconnecting a connection that is not there: %d, want 404", rec.Code)
	}
}
