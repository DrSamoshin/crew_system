package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// fakeSignIn records what the server passes on.
type fakeSignIn struct {
	started, action, provider, code, state, appleUser string
	refreshed                                         bool
	// on is the providers that are on; none means both.
	on []string
}

func (f *fakeSignIn) Providers() []string {
	if f.on == nil {
		return []string{"google", "apple"}
	}
	return f.on
}

func (f *fakeSignIn) Refresh(w http.ResponseWriter, _ *http.Request) {
	f.refreshed = true
	w.WriteHeader(http.StatusOK)
}

func (f *fakeSignIn) SignOut(w http.ResponseWriter, _ *http.Request, action string) {
	f.action = action
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeSignIn) Start(w http.ResponseWriter, _ *http.Request, provider, returnTo string) bool {
	if !slices.Contains(f.Providers(), provider) {
		return false
	}
	f.started = provider + " " + returnTo
	w.WriteHeader(http.StatusFound)
	return true
}

func (f *fakeSignIn) Callback(w http.ResponseWriter, _ *http.Request, action, provider, code, state,
	appleUser string) bool {
	if !slices.Contains(f.Providers(), provider) {
		return false
	}
	f.action, f.provider, f.code, f.state, f.appleUser = action, provider, code, state, appleUser
	w.WriteHeader(http.StatusFound)
	return true
}

func TestSignInEndpointsAnswer404WhileOff(t *testing.T) {
	h := Handler(New(pinger{}, "abc"), web)
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/auth/providers", nil),
		httptest.NewRequest(http.MethodGet, "/v1/auth/google", nil),
		httptest.NewRequest(http.MethodGet, "/v1/auth/google/callback?code=c&state=s", nil),
		form("/v1/auth/apple/callback", url.Values{"code": {"c"}, "state": {"s"}}),
		httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", nil),
		httptest.NewRequest(http.MethodDelete, "/v1/auth/refresh", nil),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func form(target string, values url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func TestSignInEndpointsPassOn(t *testing.T) {
	f := &fakeSignIn{}
	h := Handler(New(pinger{}, "abc").WithSignIn(f), web)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/google?return_to=/invite/AB12", nil))
	if rec.Code != http.StatusFound || f.started != "google /invite/AB12" {
		t.Errorf("start: %d, %q", rec.Code, f.started)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/google/callback?code=c1&state=s1", nil))
	if rec.Code != http.StatusFound || f.action != "signInCallback" || f.provider != "google" ||
		f.code != "c1" || f.state != "s1" {
		t.Errorf("Google callback: %d, %+v", rec.Code, f)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, form("/v1/auth/apple/callback",
		url.Values{"code": {"c2"}, "state": {"s2"}, "user": {`{"name":{}}`}}))
	if rec.Code != http.StatusFound || f.action != "signInCallbackForm" || f.provider != "apple" ||
		f.code != "c2" || f.state != "s2" || f.appleUser != `{"name":{}}` {
		t.Errorf("Apple callback: %d, %+v", rec.Code, f)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/github", nil))
	if rec.Code == http.StatusFound {
		t.Error("an unknown provider was started")
	}
}

func TestRefreshAndSignOutPassOn(t *testing.T) {
	f := &fakeSignIn{}
	h := Handler(New(pinger{}, "abc").WithSignIn(f), web)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", nil))
	if rec.Code != http.StatusOK || !f.refreshed {
		t.Errorf("refresh: %d, refreshed %v", rec.Code, f.refreshed)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/v1/auth/refresh", nil))
	if rec.Code != http.StatusNoContent || f.action != "signOut" {
		t.Errorf("sign out: %d, action %q", rec.Code, f.action)
	}
}

func TestSignInProvidersAreThoseOn(t *testing.T) {
	f := &fakeSignIn{on: []string{"google"}}
	h := Handler(New(pinger{}, "abc").WithSignIn(f), web)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/providers", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `["google"]` {
		t.Errorf("providers: %d, %s", rec.Code, rec.Body)
	}

	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/auth/apple", nil),
		httptest.NewRequest(http.MethodGet, "/v1/auth/apple/callback?code=c&state=s", nil),
		form("/v1/auth/apple/callback", url.Values{"code": {"c"}, "state": {"s"}}),
	} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s with Apple off = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}
