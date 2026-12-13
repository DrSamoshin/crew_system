package token

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

var key = []byte("0123456789abcdef0123456789abcdef")

const userID = "00000000-0000-0000-0000-0000000000e1"

func TestIssueCarriesOnlyTheUserForSixtyMinutes(t *testing.T) {
	s, err := NewSigner(key, 0)
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	raw, err := s.Issue(userID, now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		t.Fatalf("token %q is not a JWT", raw)
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("claims: %v", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(body, &claims); err != nil {
		t.Fatalf("claims: %v", err)
	}
	want := map[string]any{"sub": userID, "iat": float64(now.Unix()),
		"exp": float64(now.Add(60 * time.Minute).Unix())}
	if len(claims) != len(want) {
		t.Errorf("claims = %v, want only %v", claims, want)
	}
	for k, v := range want {
		if claims[k] != v {
			t.Errorf("claim %s = %v, want %v", k, claims[k], v)
		}
	}
	if got, err := s.User(raw, now.Add(59*time.Minute)); err != nil || got != userID {
		t.Errorf("User() = %q, %v; want %q", got, err, userID)
	}
	if _, err := s.User(raw, now.Add(61*time.Minute)); !errors.Is(err, ErrInvalid) {
		t.Errorf("an expired token: error %v, want %v", err, ErrInvalid)
	}
}

func TestUserRefusesAnotherKey(t *testing.T) {
	s, _ := NewSigner(key, time.Minute)
	other, _ := NewSigner([]byte("another key, also 32 bytes long!"), time.Minute)
	now := time.Now()
	raw, err := other.Issue(userID, now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if _, err := s.User(raw, now); !errors.Is(err, ErrInvalid) {
		t.Errorf("a token signed with another key: error %v, want %v", err, ErrInvalid)
	}
}

func TestNewSignerRefusesAShortKey(t *testing.T) {
	if _, err := NewSigner([]byte("short"), time.Minute); err == nil {
		t.Error("a short key was accepted")
	}
}
