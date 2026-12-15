package config

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var (
	googleNames = []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET"}
	appleNames  = []string{"APPLE_CLIENT_ID", "APPLE_TEAM_ID", "APPLE_KEY_ID", "APPLE_PRIVATE_KEY"}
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
	for _, name := range []string{"PUBLIC_URL", "TOKEN_SIGNING_KEY", "OAUTH_STATE_KEY"} {
		values := signInEnv()
		delete(values, name)
		_, err := LoadSignIn(env(values))
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: error %v, want it named", name, err)
		}
	}
}

func TestLoadSignInTurnsOnEachConfiguredProvider(t *testing.T) {
	cfg, err := LoadSignIn(env(signInEnv()))
	if err != nil || !cfg.GoogleOn() || !cfg.AppleOn() {
		t.Errorf("both set: google %v, apple %v, error %v", cfg.GoogleOn(), cfg.AppleOn(), err)
	}

	googleOnly := signInEnv()
	for _, name := range appleNames {
		delete(googleOnly, name)
	}
	cfg, err = LoadSignIn(env(googleOnly))
	if err != nil || !cfg.GoogleOn() || cfg.AppleOn() {
		t.Errorf("Google alone: google %v, apple %v, error %v", cfg.GoogleOn(), cfg.AppleOn(), err)
	}

	appleOnly := signInEnv()
	for _, name := range googleNames {
		delete(appleOnly, name)
	}
	cfg, err = LoadSignIn(env(appleOnly))
	if err != nil || cfg.GoogleOn() || !cfg.AppleOn() {
		t.Errorf("Apple alone: google %v, apple %v, error %v", cfg.GoogleOn(), cfg.AppleOn(), err)
	}
}

func TestLoadSignInRefusesWithNoProvider(t *testing.T) {
	values := signInEnv()
	for _, name := range slices.Concat(googleNames, appleNames) {
		delete(values, name)
	}
	if _, err := LoadSignIn(env(values)); err == nil {
		t.Error("no provider was accepted")
	}
}

func TestLoadSignInRefusesAProviderSetInPart(t *testing.T) {
	for _, name := range slices.Concat(googleNames, appleNames) {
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
