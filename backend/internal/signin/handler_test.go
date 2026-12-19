package signin

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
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
	for _, tc := range []struct {
		codes bool
		want  string
	}{
		{true, `{"code":"sign_in_again"}`},
		{false, `{"error":"the session has ended: sign in again"}`},
	} {
		var serve http.Handler = http.HandlerFunc(h.Refresh)
		if tc.codes {
			serve = apierror.Codes(serve)
		}
		rec := httptest.NewRecorder()
		serve.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, RefreshPath, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("codes %v: status %d, want 401", tc.codes, rec.Code)
		}
		if got := strings.TrimSpace(rec.Body.String()); got != tc.want {
			t.Errorf("codes %v: body %s, want %s", tc.codes, got, tc.want)
		}
	}
}
