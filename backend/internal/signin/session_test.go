package signin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

// refreshCookie is the cookie as the browser holds it.
func refreshCookie(value string) *http.Cookie {
	return &http.Cookie{Name: RefreshCookie, Value: value, Path: RefreshPath, HttpOnly: true,
		Secure: true, SameSite: http.SameSiteStrictMode}
}

func TestRefreshRotatesInTheSameRow(t *testing.T) {
	pool := dbtest.New(t)
	first := signIn(t, pool, Google, Identity{Subject: "g-1"})
	later := now.Add(24 * time.Hour)

	next, err := Refresh(context.Background(), pool, first.RefreshToken, 0, later)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if next.UserID != first.UserID || next.RefreshToken == first.RefreshToken {
		t.Errorf("refresh = %+v", next)
	}
	if n := count(t, pool, "SELECT count(*) FROM sessions"); n != 1 {
		t.Errorf("sessions = %d, want 1: no row is added", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM sessions WHERE refresh_hash = $1
		AND expires_at = $2`, HashRefreshToken(next.RefreshToken), later.Add(30*24*time.Hour)); n != 1 {
		t.Error("the row does not hold the new hash and 30 more days")
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_records"); n != 1 {
		t.Errorf("records = %d, want only the sign-in's: refreshing is not recorded", n)
	}
}

func TestRefreshRefusesUsedExpiredAndRevokedTokens(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	s := signIn(t, pool, Google, Identity{Subject: "g-1"})
	if _, err := Refresh(ctx, pool, s.RefreshToken, 0, now); err != nil {
		t.Fatalf("first refresh: %v", err)
	}
	if _, err := Refresh(ctx, pool, s.RefreshToken, 0, now); !errors.Is(err, ErrNoSession) {
		t.Errorf("a used token: error %v, want %v", err, ErrNoSession)
	}

	expired := signIn(t, pool, Google, Identity{Subject: "g-2"})
	if _, err := Refresh(ctx, pool, expired.RefreshToken, 0, now.Add(31*24*time.Hour)); !errors.Is(err, ErrNoSession) {
		t.Errorf("an expired token: error %v, want %v", err, ErrNoSession)
	}

	revoked := signIn(t, pool, Google, Identity{Subject: "g-3"})
	if err := SignOut(ctx, pool, "signOut", revoked.RefreshToken, now); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	if _, err := Refresh(ctx, pool, revoked.RefreshToken, 0, now); !errors.Is(err, ErrNoSession) {
		t.Errorf("a revoked token: error %v, want %v", err, ErrNoSession)
	}
	if _, err := Refresh(ctx, pool, "", 0, now); !errors.Is(err, ErrNoSession) {
		t.Errorf("no token: error %v, want %v", err, ErrNoSession)
	}
}

func TestSignOutRevokesAndIsRecorded(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	s := signIn(t, pool, Google, Identity{Subject: "g-1"})
	if err := SignOut(ctx, pool, "signOut", s.RefreshToken, now); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM sessions WHERE user_id = $1
		AND revoked_at = $2`, s.UserID, now); n != 1 {
		t.Error("revoked_at was not set")
	}
	var targetType string
	var payload []byte
	if err := pool.QueryRow(ctx, `SELECT target_type, payload FROM audit_records
		WHERE action = 'signOut' AND user_id = $1`, s.UserID).Scan(&targetType, &payload); err != nil {
		t.Fatalf("audit record: %v", err)
	}
	var p struct {
		Before map[string]map[string]any `json:"before"`
		After  map[string]map[string]any `json:"after"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if targetType != "sessions" || len(p.Before) != 1 || len(p.After) != 1 {
		t.Errorf("record: target %q, payload %s", targetType, payload)
	}
	if err := SignOut(ctx, pool, "signOut", s.RefreshToken, now); !errors.Is(err, ErrNoSession) {
		t.Errorf("signing out twice: error %v, want %v", err, ErrNoSession)
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_records WHERE action = 'signOut'"); n != 1 {
		t.Errorf("sign-out records = %d, want 1", n)
	}
}

func TestHandlerRefreshIssuesAnAccessTokenAndRotatesTheCookie(t *testing.T) {
	pool := dbtest.New(t)
	s := signIn(t, pool, Google, Identity{Subject: "g-1"})
	signer, err := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	h := NewHandler(pool, states(t), signer, nil, 0)
	h.now = func() time.Time { return now }

	r := httptest.NewRequest(http.MethodPost, RefreshPath, nil)
	r.AddCookie(refreshCookie(s.RefreshToken))
	rec := httptest.NewRecorder()
	h.Refresh(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var body api.AccessToken
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("body: %v", err)
	}
	user, err := signer.User(body.AccessToken, now)
	if err != nil || user != uuidString(s.UserID) || body.ExpiresIn != 3600 || body.TokenType != api.Bearer {
		t.Errorf("access token for %q (%v), body %+v", user, err, body)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Value == s.RefreshToken || cookies[0].Path != RefreshPath {
		t.Errorf("cookies = %+v, want the rotated refresh token", cookies)
	}

	// The old cookie is used now.
	rec = httptest.NewRecorder()
	h.Refresh(rec, r)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("a used token: status %d, want 401", rec.Code)
	}
}

func TestHandlerSignOutClearsTheCookie(t *testing.T) {
	pool := dbtest.New(t)
	s := signIn(t, pool, Google, Identity{Subject: "g-1"})
	h := NewHandler(pool, states(t), nil, nil, 0)
	r := httptest.NewRequest(http.MethodDelete, RefreshPath, nil)
	r.AddCookie(refreshCookie(s.RefreshToken))
	rec := httptest.NewRecorder()
	h.SignOut(rec, r, "signOut")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].MaxAge >= 0 {
		t.Errorf("cookies = %+v, want the refresh cookie cleared", cookies)
	}
	if n := count(t, pool, "SELECT count(*) FROM sessions WHERE revoked_at IS NOT NULL"); n != 1 {
		t.Error("the session was not revoked")
	}
	// Without a cookie there is nothing to end.
	rec = httptest.NewRecorder()
	h.SignOut(rec, httptest.NewRequest(http.MethodDelete, RefreshPath, nil), "signOut")
	if rec.Code != http.StatusNoContent {
		t.Errorf("no cookie: status %d, want 204", rec.Code)
	}
}

func TestSignOutOfAnExpiredSessionEndsNothing(t *testing.T) {
	pool := dbtest.New(t)
	s := signIn(t, pool, Google, Identity{Subject: "g-1"})
	err := SignOut(context.Background(), pool, "signOut", s.RefreshToken, now.Add(31*24*time.Hour))
	if !errors.Is(err, ErrNoSession) {
		t.Errorf("error %v, want %v", err, ErrNoSession)
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_records WHERE action = 'signOut'"); n != 0 {
		t.Error("signing out of an expired session was recorded")
	}
}
