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

const (
	connectionID = "00000000-0000-0000-0000-0000000000f1"
	mcpAudience  = "https://app.crewservices.org/mcp"
)

func TestAConnectionTokenReachesOnlyItsAudience(t *testing.T) {
	s, _ := NewSigner(key, 0)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	raw, err := s.IssueConnection(userID, connectionID, mcpAudience, now)
	if err != nil {
		t.Fatal(err)
	}
	user, conn, err := s.Connection(raw, mcpAudience, now.Add(59*time.Minute))
	if err != nil || user != userID || conn != connectionID {
		t.Errorf("Connection() = %q %q %v", user, conn, err)
	}
	if _, _, err := s.Connection(raw, mcpAudience, now.Add(61*time.Minute)); !errors.Is(err, ErrInvalid) {
		t.Errorf("after 60 minutes: %v, want %v", err, ErrInvalid)
	}
	if _, _, err := s.Connection(raw, "https://app.crewservices.org/v1", now); !errors.Is(err, ErrInvalid) {
		t.Errorf("another audience: %v, want %v", err, ErrInvalid)
	}
	// The web refuses it, and the MCP server refuses a token of the web.
	if _, err := s.User(raw, now); !errors.Is(err, ErrInvalid) {
		t.Errorf("a connection token as the web's: %v, want %v", err, ErrInvalid)
	}
	web, _ := s.Issue(userID, now)
	if _, _, err := s.Connection(web, mcpAudience, now); !errors.Is(err, ErrInvalid) {
		t.Errorf("a web token as a connection's: %v, want %v", err, ErrInvalid)
	}
	if _, err := s.IssueConnection(userID, "", mcpAudience, now); err == nil {
		t.Error("a connection token without its connection was issued")
	}
}
