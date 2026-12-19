package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

// languagesServer is a server with the languages feature on, sign-in faked, the organisation
// endpoints on without a database (nothing below reaches it) and GET /v1/me on.
// It also returns an access token for a user that expired yesterday.
func languagesServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	signer, err := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	if err != nil {
		t.Fatal(err)
	}
	expired, err := signer.Issue("7f8a1c2e-0000-4000-8000-000000000002", time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	s := New(pinger{}, "abc").WithSignIn(&fakeSignIn{}).WithOrgs(&Orgs{Tokens: signer}).WithMe().
		WithLanguages()
	return Handler(s, web), expired
}

// errorBody decodes an answer that is not a success.
func errorBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type %q, body %q", ct, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return body
}

func TestLanguagesAnswersGenericCodes(t *testing.T) {
	h, expired := languagesServer(t)
	withExpired := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	withExpired.Header.Set("Authorization", "Bearer "+expired)
	form := httptest.NewRequest(http.MethodPost, "/v1/auth/apple/callback", strings.NewReader("code=%zz"))
	form.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, tc := range []struct {
		name   string
		req    *http.Request
		status int
		code   string
	}{
		{"unknown path", httptest.NewRequest(http.MethodGet, "/v1/nothing-here", nil),
			http.StatusNotFound, "not_found"},
		{"unknown health path", httptest.NewRequest(http.MethodGet, "/health/nothing", nil),
			http.StatusNotFound, "not_found"},
		{"a feature that is off", httptest.NewRequest(http.MethodGet,
			"/v1/orgs/7f8a1c2e-0000-4000-8000-000000000001/me/vacation-balance", nil),
			http.StatusNotFound, "not_found"},
		{"no access token", httptest.NewRequest(http.MethodGet, "/v1/me", nil),
			http.StatusUnauthorized, "sign_in_again"},
		{"an expired access token", withExpired,
			http.StatusUnauthorized, "sign_in_again"},
		{"a parameter that does not fit the contract",
			httptest.NewRequest(http.MethodGet, "/v1/orgs/not-a-uuid/settings", nil),
			http.StatusBadRequest, "invalid_request"},
		{"an unreadable form", form, http.StatusBadRequest, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, tc.req)
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d (body %q)", rec.Code, tc.status, rec.Body.String())
			}
			body := errorBody(t, rec)
			if body["code"] != tc.code {
				t.Errorf("code %v, want %s", body["code"], tc.code)
			}
			if _, ok := body["error"]; ok {
				t.Errorf("body %v carries text", body)
			}
			if _, ok := body["params"]; ok {
				t.Errorf("body %v carries params the code does not need", body)
			}
		})
	}
}

func TestWithoutLanguagesErrorsAnswerText(t *testing.T) {
	rec := serve(t, pinger{}, "/v1/nothing-here")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
	if body := errorBody(t, rec); body["error"] != "not found" || body["code"] != nil {
		t.Errorf("body %v, want the text answer as before", body)
	}
}

func TestWithLanguagesTheFormCallbackLeavesAnIncompleteSignInToTheCallback(t *testing.T) {
	f := &fakeSignIn{}
	h := Handler(New(pinger{}, "abc").WithSignIn(f).WithLanguages(), web)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, form("/v1/auth/apple/callback", url.Values{"state": {"s"}}))
	if rec.Code != http.StatusFound || f.action != "signInCallbackForm" || f.code != "" || f.state != "s" {
		t.Errorf("%d, %+v: want the callback to answer with its redirect", rec.Code, f)
	}
}

func TestTheGoogleCallbackWithoutACode(t *testing.T) {
	target := "/v1/auth/google/callback?error=access_denied&state=s"

	f := &fakeSignIn{}
	rec := httptest.NewRecorder()
	Handler(New(pinger{}, "abc").WithSignIn(f).WithLanguages(), web).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusFound || f.action != "signInCallback" || f.code != "" || f.state != "s" {
		t.Errorf("codes on: %d, %+v: want the callback to answer with its redirect", rec.Code, f)
	}

	f = &fakeSignIn{}
	rec = httptest.NewRecorder()
	Handler(New(pinger{}, "abc").WithSignIn(f), web).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusBadRequest || f.action != "" {
		t.Errorf("codes off: %d, %+v: want 400 as before", rec.Code, f)
	}
}
