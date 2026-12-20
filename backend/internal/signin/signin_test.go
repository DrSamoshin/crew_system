package signin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

var now = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

func signIn(t *testing.T, pool *pgxpool.Pool, provider string, id Identity) Session {
	t.Helper()
	s, err := SignIn(context.Background(), pool, "signInCallback", "req-1", provider, id, 0, now)
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	return s
}

func TestFirstSignInCreatesTheUserWithBase(t *testing.T) {
	pool := dbtest.New(t)
	s := signIn(t, pool, Google, Identity{Subject: "g-1", Email: "ann@example.com", Name: "Ann"})

	if n := count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND display_name = 'Ann'
		AND email = 'ann@example.com'`, s.UserID); n != 1 {
		t.Error("the user was not created from the identity")
	}
	if n := count(t, pool, `SELECT count(*) FROM oauth_accounts WHERE user_id = $1
		AND provider = 'google' AND subject = 'g-1'`, s.UserID); n != 1 {
		t.Error("the provider link was not created")
	}
	if n := count(t, pool, `SELECT count(*) FROM platform_assignments pa JOIN roles r
		ON r.id = pa.role_id WHERE pa.user_id = $1 AND r.level = 'platform' AND r.name = 'Base'`,
		s.UserID); n != 1 {
		t.Error("the user was not given Base")
	}
	if !s.ExpiresAt.Equal(now.Add(30 * 24 * time.Hour)) {
		t.Errorf("session expires %v, want 30 days on", s.ExpiresAt)
	}
	if n := count(t, pool, `SELECT count(*) FROM sessions WHERE user_id = $1 AND refresh_hash = $2`,
		s.UserID, HashRefreshToken(s.RefreshToken)); n != 1 {
		t.Error("the session does not hold the refresh token's hash")
	}
	if n := count(t, pool, `SELECT count(*) FROM sessions WHERE refresh_hash = $1`,
		s.RefreshToken); n != 0 {
		t.Error("the refresh token itself was stored")
	}

	var action, targetType string
	var payload []byte
	if err := pool.QueryRow(context.Background(), `SELECT action, target_type, payload
		FROM audit_records WHERE user_id = $1`, s.UserID).Scan(&action, &targetType,
		&payload); err != nil {
		t.Fatalf("audit record: %v", err)
	}
	if action != "signInCallback" || targetType != "sessions" {
		t.Errorf("action %q, target %q", action, targetType)
	}
	var p struct {
		Request map[string]any            `json:"request"`
		After   map[string]map[string]any `json:"after"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		t.Fatalf("payload: %v", err)
	}
	tables := map[string]int{}
	for k := range p.After {
		tables[strings.SplitN(k, "/", 2)[0]]++
	}
	for _, table := range []string{"users", "oauth_accounts", "platform_assignments", "sessions"} {
		if tables[table] != 1 {
			t.Errorf("after holds %d %s rows, want 1: %v", tables[table], table, p.After)
		}
	}
	if len(p.Request) != 1 || p.Request["provider"] != "google" {
		t.Errorf("request = %v, want the provider only", p.Request)
	}
	if strings.Contains(string(payload), s.RefreshToken) ||
		strings.Contains(string(payload), HashRefreshToken(s.RefreshToken)) {
		t.Error("the refresh token or its hash is in the audit log")
	}
}

func TestLaterSignInFindsTheUserBySubjectOnly(t *testing.T) {
	pool := dbtest.New(t)
	first := signIn(t, pool, Google, Identity{Subject: "g-1", Email: "ann@example.com", Name: "Ann"})
	again := signIn(t, pool, Google, Identity{Subject: "g-1", Name: "Ann"})
	if again.UserID != first.UserID {
		t.Error("the same subject signed in as another user")
	}
	// The same email with another provider is another user: nothing is matched by email.
	apple := signIn(t, pool, Apple, Identity{Subject: "a-1", Email: "ann@example.com"})
	if apple.UserID == first.UserID {
		t.Error("a user was matched by email")
	}
	if n := count(t, pool, "SELECT count(*) FROM users"); n != 2 {
		t.Errorf("users = %d, want 2", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM sessions"); n != 3 {
		t.Errorf("sessions = %d, want one per sign-in", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_records"); n != 3 {
		t.Errorf("records = %d, want one per sign-in", n)
	}
	// A later sign-in creates nothing but its session.
	var payload []byte
	if err := pool.QueryRow(context.Background(), `SELECT payload FROM audit_records
		WHERE user_id = $1 ORDER BY occurred_at DESC, id LIMIT 1`, first.UserID).Scan(&payload); err != nil {
		t.Fatalf("record: %v", err)
	}
	if strings.Contains(string(payload), `"users/`) {
		t.Errorf("a later sign-in recorded a user: %s", payload)
	}
}

func TestUnverifiedEmailIsNotStored(t *testing.T) {
	c := claims{Email: "x@example.com", EmailVerified: "false"}
	if c.verified() {
		t.Error("an unverified email counted")
	}
	for _, v := range []any{true, "true"} {
		if !(claims{EmailVerified: v}).verified() {
			t.Errorf("email_verified %v did not count", v)
		}
	}
}

func TestAppleName(t *testing.T) {
	for user, want := range map[string]string{
		`{"name":{"firstName":"Anna","lastName":"Petrova"},"email":"a@example.com"}`: "Anna Petrova",
		`{"name":{"firstName":"Anna"}}`:                                              "Anna",
		``:                                                                           "",
		`not json`:                                                                   "",
	} {
		if got := AppleName(user); got != want {
			t.Errorf("AppleName(%q) = %q, want %q", user, got, want)
		}
	}
}

// fakeProvider stands in for Google or Apple.
type fakeProvider struct {
	id                    Identity
	err                   error
	gotVerifier, gotNonce string
}

func (f *fakeProvider) AuthURL(state, verifier, nonce string) string {
	return "https://provider.example/auth?state=" + url.QueryEscape(state)
}

func (f *fakeProvider) Identify(_ context.Context, _, verifier, nonce string) (Identity, error) {
	f.gotVerifier, f.gotNonce = verifier, nonce
	return f.id, f.err
}

func TestHandlerSignsInAndSetsTheRefreshCookie(t *testing.T) {
	pool := dbtest.New(t)
	st := states(t)
	apple := &fakeProvider{id: Identity{Subject: "a-7"}}
	h := NewHandler(pool, st, nil, map[string]Provider{Apple: apple}, 0)
	h.now = func() time.Time { return now }

	rec := httptest.NewRecorder()
	if !h.Start(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/apple", nil), Apple,
		"/invite/K7Q2M9") {
		t.Fatal("Start did not know apple")
	}
	if rec.Code != http.StatusFound {
		t.Fatalf("start status = %d, want 302", rec.Code)
	}
	loc, _ := url.Parse(rec.Header().Get("Location"))
	state := loc.Query().Get("state")

	rec = httptest.NewRecorder()
	user := `{"name":{"firstName":"Anna","lastName":"Petrova"}}`
	if !h.Callback(rec, httptest.NewRequest(http.MethodPost, "/v1/auth/apple/callback", nil),
		"signInCallbackForm", Apple, "code", state, user) {
		t.Fatal("Callback did not know apple")
	}
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/invite/K7Q2M9" {
		t.Fatalf("callback = %d to %q, want 302 to /invite/K7Q2M9", rec.Code,
			rec.Header().Get("Location"))
	}
	if apple.gotVerifier != st.Verifier(state) || apple.gotNonce != st.Nonce(state) {
		t.Error("the provider did not get the verifier and nonce derived from the state")
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %v, want the refresh cookie", cookies)
	}
	c := cookies[0]
	if c.Name != RefreshCookie || c.Path != RefreshPath || !c.HttpOnly || !c.Secure ||
		c.SameSite != http.SameSiteStrictMode || c.MaxAge != int((30*24*time.Hour).Seconds()) {
		t.Errorf("cookie = %+v", c)
	}
	if n := count(t, pool, `SELECT count(*) FROM sessions WHERE refresh_hash = $1`,
		HashRefreshToken(c.Value)); n != 1 {
		t.Error("the cookie does not carry the session's refresh token")
	}
	if n := count(t, pool, `SELECT count(*) FROM users WHERE display_name = 'Anna Petrova'`); n != 1 {
		t.Error("Apple's name from the first sign-in was not stored")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records
		WHERE action = 'signInCallbackForm'`); n != 1 {
		t.Error("the sign-in was not recorded under the callback's operationId")
	}
	for _, cookie := range rec.Result().Cookies() {
		if strings.Contains(rec.Header().Get("Location"), cookie.Value) {
			t.Error("a token travels in the redirect")
		}
	}
}

func TestHandlerRefusesABadState(t *testing.T) {
	pool := dbtest.New(t)
	h := NewHandler(pool, states(t), nil, map[string]Provider{Google: &fakeProvider{id: Identity{Subject: "g"}}}, 0)
	rec := httptest.NewRecorder()
	h.Callback(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/google/callback", nil),
		"signInCallback", Google, "code", "forged", "")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/sign-in?error=sign_in_expired" {
		t.Errorf("%d to %q, want 302 to /sign-in?error=sign_in_expired", rec.Code, rec.Header().Get("Location"))
	}
	if n := count(t, pool, "SELECT count(*) FROM users"); n != 0 {
		t.Error("a user was created from a forged state")
	}
}

func TestHandlerUnknownProviderAndPage(t *testing.T) {
	h := NewHandler(nil, states(t), nil, map[string]Provider{Google: &fakeProvider{}}, 0)
	if h.Start(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil), "github", "/") {
		t.Error("an unknown provider was started")
	}
	rec := httptest.NewRecorder()
	h.Start(rec, httptest.NewRequest(http.MethodGet, "/", nil), Google, "https://evil.example")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("a foreign page to return to: status %d, want 400", rec.Code)
	}
}

func TestTooLongValuesFromTheProvider(t *testing.T) {
	pool := dbtest.New(t)
	long := strings.Repeat("x", 300)
	if _, err := SignIn(context.Background(), pool, "signInCallback", "", Google,
		Identity{Subject: long}, 0, now); err == nil {
		t.Error("a subject longer than the column was accepted")
	}
	s := signIn(t, pool, Google, Identity{Subject: "g-2", Email: long + "@example.com", Name: long})
	if n := count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND email IS NULL
		AND length(display_name) = 100`, s.UserID); n != 1 {
		t.Error("a too long email was stored, or the name was not cut to the column")
	}
}
