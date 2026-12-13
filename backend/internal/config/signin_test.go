package config

import (
	"strings"
	"testing"
	"time"
)

func signInEnv() map[string]string {
	return map[string]string{
		"PUBLIC_URL":           "https://crew.example/",
		"GOOGLE_CLIENT_ID":     "google-id",
		"GOOGLE_CLIENT_SECRET": "google-secret",
		"APPLE_CLIENT_ID":      "apple-id",
		"APPLE_TEAM_ID":        "TEAM",
		"APPLE_KEY_ID":         "KEY",
		"APPLE_PRIVATE_KEY":    "-----BEGIN PRIVATE KEY-----",
		"TOKEN_SIGNING_KEY":    strings.Repeat("t", 32),
		"OAUTH_STATE_KEY":      strings.Repeat("s", 32),
	}
}

func TestLoadSignInDefaults(t *testing.T) {
	cfg, err := LoadSignIn(env(signInEnv()))
	if err != nil {
		t.Fatalf("LoadSignIn: %v", err)
	}
	if cfg.AccessTTL != 60*time.Minute || cfg.RefreshTTL != 30*24*time.Hour {
		t.Errorf("lifetimes = %v, %v; want 60m and 30 days", cfg.AccessTTL, cfg.RefreshTTL)
	}
	if cfg.PublicURL != "https://crew.example" {
		t.Errorf("PublicURL = %q", cfg.PublicURL)
	}
}

func TestLoadSignInRefusesWithoutARequiredValue(t *testing.T) {
	for name := range signInEnv() {
		values := signInEnv()
		delete(values, name)
		_, err := LoadSignIn(env(values))
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: error %v, want it named", name, err)
		}
	}
}

func TestLoadSignInRefusesAShortKey(t *testing.T) {
	values := signInEnv()
	values["TOKEN_SIGNING_KEY"] = "short"
	if _, err := LoadSignIn(env(values)); err == nil {
		t.Error("a short token signing key was accepted")
	}
}

func TestLoadSignInOverridesLifetimes(t *testing.T) {
	values := signInEnv()
	values["ACCESS_TOKEN_TTL"] = "15m"
	values["REFRESH_TOKEN_TTL"] = "168h"
	cfg, err := LoadSignIn(env(values))
	if err != nil {
		t.Fatalf("LoadSignIn: %v", err)
	}
	if cfg.AccessTTL != 15*time.Minute || cfg.RefreshTTL != 168*time.Hour {
		t.Errorf("lifetimes = %v, %v", cfg.AccessTTL, cfg.RefreshTTL)
	}
	values["ACCESS_TOKEN_TTL"] = "soon"
	if _, err := LoadSignIn(env(values)); err == nil {
		t.Error("a bad lifetime was accepted")
	}
}
