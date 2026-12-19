package signin

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var stateKey = []byte("state key of thirty-two bytes!!!")

func states(t *testing.T) *States {
	t.Helper()
	s, err := NewStates(stateKey)
	if err != nil {
		t.Fatalf("NewStates: %v", err)
	}
	return s
}

func TestStateRoundTrip(t *testing.T) {
	s := states(t)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	state, err := s.New("apple", "/invite/K7Q2M9", now)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	got, err := s.Verify(state, "apple", now.Add(9*time.Minute))
	if err != nil || got != "/invite/K7Q2M9" {
		t.Errorf("Verify() = %q, %v; want /invite/K7Q2M9", got, err)
	}
}

func TestStateRefused(t *testing.T) {
	s := states(t)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	state, _ := s.New("google", "/", now)
	other, _ := NewStates([]byte("another key of thirty-two bytes!"))
	foreign, _ := other.New("google", "/", now)
	altered := strings.Replace(state, "google", "apple", 1)
	for name, c := range map[string]struct {
		state, provider string
		at              time.Time
	}{
		"expired":          {state, "google", now.Add(11 * time.Minute)},
		"another provider": {state, "apple", now},
		"altered":          {altered, "apple", now},
		"another key":      {foreign, "google", now},
		"garbage":          {"not-a-state", "google", now},
	} {
		if _, err := s.Verify(c.state, c.provider, c.at); !errors.Is(err, ErrState) {
			t.Errorf("%s: error %v, want %v", name, err, ErrState)
		}
	}
}

func TestVerifierAndNonceDerivedFromTheState(t *testing.T) {
	s := states(t)
	now := time.Now()
	a, _ := s.New("google", "/", now)
	b, _ := s.New("google", "/", now)
	if a == b {
		t.Fatal("two states are equal: the random value is missing")
	}
	again, _ := NewStates(stateKey)
	if s.Verifier(a) != again.Verifier(a) || s.Nonce(a) != again.Nonce(a) {
		t.Error("the verifier or the nonce is not recomputed the same")
	}
	if s.Verifier(a) == s.Verifier(b) || s.Nonce(a) == s.Nonce(b) || s.Verifier(a) == s.Nonce(a) {
		t.Error("verifiers and nonces are not distinct")
	}
	if n := len(s.Verifier(a)); n < 43 || n > 128 {
		t.Errorf("PKCE verifier length = %d, want 43 to 128", n)
	}
}

func TestReturnTo(t *testing.T) {
	for page, want := range map[string]string{
		"":                 "/",
		"/":                "/",
		"/invite/K7Q2M9":   "/invite/K7Q2M9",
		"/register/AB12cd": "/register/AB12cd",
	} {
		if got, ok := ReturnTo(page); !ok || got != want {
			t.Errorf("ReturnTo(%q) = %q, %v; want %q", page, got, ok, want)
		}
	}
	for _, page := range []string{"//evil.example", "https://evil.example/", "/invite/", "/invite/a/b",
		"/orgs", "/invite/%2F%2Fevil", "/register/x?y=1"} {
		if _, ok := ReturnTo(page); ok {
			t.Errorf("ReturnTo(%q) accepted", page)
		}
	}
}

func TestAnExpiredStateKeepsItsPage(t *testing.T) {
	s := states(t)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	state, err := s.New("google", "/register/R3G1", now)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	page, err := s.Verify(state, "google", now.Add(StateTTL+time.Second))
	if !errors.Is(err, ErrState) || page != "/register/R3G1" {
		t.Errorf("Verify() = %q, %v; want /register/R3G1 with %v", page, err, ErrState)
	}
	if page, _ := s.Verify(state+"x", "google", now); page != "" {
		t.Errorf("a forged state gave the page %q", page)
	}
}
