package signin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestProvidersAreThoseConfigured(t *testing.T) {
	for _, tc := range []struct {
		configured map[string]Provider
		want       []string
	}{
		{map[string]Provider{Google: nil}, []string{Google}},
		{map[string]Provider{Apple: nil}, []string{Apple}},
		{map[string]Provider{Apple: nil, Google: nil}, []string{Google, Apple}},
	} {
		h := NewHandler(nil, nil, nil, tc.configured, 0)
		if got := h.Providers(); !slices.Equal(got, tc.want) {
			t.Errorf("Providers() = %v, want %v", got, tc.want)
		}
	}
}

func TestAProviderThatIsOffAnswersAsUnknown(t *testing.T) {
	h := NewHandler(nil, nil, nil, map[string]Provider{Google: nil}, 0)
	r := httptest.NewRequest(http.MethodGet, "/v1/auth/apple", nil)
	if h.Start(httptest.NewRecorder(), r, Apple, "/") {
		t.Error("Apple, which is off, was started")
	}
	if h.Callback(httptest.NewRecorder(), r, "signInCallbackForm", Apple, "c", "s", "") {
		t.Error("Apple, which is off, was called back")
	}
}

func TestRefreshWithoutASessionAnswersSignInAgain(t *testing.T) {
	h := NewHandler(nil, nil, nil, nil, 0)
	rec := httptest.NewRecorder()
	h.Refresh(rec, httptest.NewRequest(http.MethodPost, RefreshPath, nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status %d, want 401", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"code":"sign_in_again"}` {
		t.Errorf("body %s, want sign_in_again", got)
	}
}

// startedState starts a sign-in with Google from page and returns its state.
func startedState(t *testing.T, h *Handler, page string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	if !h.Start(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/google", nil), Google, page) {
		t.Fatal("Start did not know google")
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return loc.Query().Get("state")
}

func TestAFailedCallbackRedirectsWithACode(t *testing.T) {
	refused := &fakeProvider{err: errors.New("the code was not accepted")}
	nobody := &fakeProvider{} // no subject: recording the sign-in fails before the database
	confirms := &fakeProvider{id: Identity{Subject: "g-1"}}
	for _, tc := range []struct {
		name     string
		provider *fakeProvider
		page     string
		state    string
		code     string
		// late moves the callback past the state's lifetime.
		late bool
		want string
	}{
		{"an expired state", confirms, "/", "", "code", true, "/sign-in?error=sign_in_expired"},
		{"an expired state, from an invitation", confirms, "/invite/K7Q2M9", "", "code", true,
			"/invite/K7Q2M9?error=sign_in_expired"},
		{"cancelled at the provider: no code", confirms, "/register/R3G1", "", "", false,
			"/register/R3G1?error=sign_in_not_confirmed"},
		{"a state that is not valid", refused, "/invite/K7Q2M9", "forged",
			"code", false, "/sign-in?error=sign_in_expired"},
		{"the provider did not confirm", refused, "/", "",
			"code", false, "/sign-in?error=sign_in_not_confirmed"},
		{"the provider did not confirm, from an invitation", refused, "/invite/K7Q2M9", "",
			"code", false, "/invite/K7Q2M9?error=sign_in_not_confirmed"},
		{"recording failed, from a registration", nobody, "/register/R3G1", "",
			"code", false, "/register/R3G1?error=something_went_wrong"},
		{"recording failed", nobody, "/", "", "code", false, "/sign-in?error=something_went_wrong"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(nil, states(t), nil, map[string]Provider{Google: tc.provider}, 0)
			started := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
			h.now = func() time.Time { return started }
			state := tc.state
			if state == "" {
				state = startedState(t, h, tc.page)
			}
			if tc.late {
				h.now = func() time.Time { return started.Add(StateTTL + time.Minute) }
			}
			rec := httptest.NewRecorder()
			h.Callback(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/google/callback", nil),
				"signInCallback", Google, tc.code, state, "")
			if rec.Code != http.StatusFound || rec.Header().Get("Location") != tc.want {
				t.Errorf("%d to %q, want 302 to %q", rec.Code, rec.Header().Get("Location"), tc.want)
			}
			if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "json") {
				t.Errorf("the answer carries a body: %s %q", ct, rec.Body.String())
			}
			for _, c := range rec.Result().Cookies() {
				if c.Name == RefreshCookie && c.MaxAge >= 0 {
					t.Error("a failed sign-in set the refresh cookie")
				}
			}
		})
	}
}

func TestAPageThatCannotBeReturnedToAnswersItsCode(t *testing.T) {
	h := NewHandler(nil, states(t), nil, map[string]Provider{Google: &fakeProvider{}}, 0)
	rec := httptest.NewRecorder()
	h.Start(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/google", nil), Google, "https://evil.example")
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusBadRequest ||
		got != `{"code":"return_to_not_allowed"}` {
		t.Errorf("%d %s, want 400 return_to_not_allowed", rec.Code, got)
	}
}

func TestASignInFromTheConsentPageComesBackToIt(t *testing.T) {
	h := NewHandler(nil, states(t), nil, map[string]Provider{Google: &fakeProvider{}}, 0)
	rec := httptest.NewRecorder()
	h.Start(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/google", nil), Google, consent)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("claude off: %d, want 400 return_to_not_allowed", rec.Code)
	}

	h = NewHandler(nil, states(t), nil, map[string]Provider{Google: &fakeProvider{}}, 0).WithClaude()
	started := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return started }
	state := startedState(t, h, consent)
	// A failure goes back to the page with the code added to its query.
	h.now = func() time.Time { return started.Add(StateTTL + time.Minute) }
	rec = httptest.NewRecorder()
	h.Callback(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/google/callback", nil),
		"signInCallback", Google, "code", state, "")
	if want := consent + "&error=sign_in_expired"; rec.Code != http.StatusFound ||
		rec.Header().Get("Location") != want {
		t.Errorf("%d to %q, want 302 to %q", rec.Code, rec.Header().Get("Location"), want)
	}
}
