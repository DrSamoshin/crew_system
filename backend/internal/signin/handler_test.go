package signin

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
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
