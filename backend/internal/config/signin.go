package config

import (
	"fmt"
	"strings"
	"time"
)

// SignIn is the configuration of signing in with Google and Apple (the sign_in feature). It is
// read only while that feature is on. Credentials, the signing keys and the public address have
// no default; lifetimes do. A provider is on when its credentials are set; at least one must be.
type SignIn struct {
	// PublicURL is the address the web and the API are reached at; the providers return to it.
	PublicURL string

	GoogleClientID     string
	GoogleClientSecret string

	// AppleClientID is the Services ID; the client secret is signed with the account's key.
	AppleClientID   string
	AppleTeamID     string
	AppleKeyID      string
	ApplePrivateKey string

	// TokenKey signs access tokens; StateKey signs the OAuth state. At least 32 bytes each.
	TokenKey []byte
	StateKey []byte

	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// The default lifetimes of a person's tokens.
const (
	DefaultAccessTTL  = 60 * time.Minute
	DefaultRefreshTTL = 30 * 24 * time.Hour
)

// minKeyLength is the shortest signing key accepted, in bytes.
const minKeyLength = 32

// LoadSignIn reads the sign-in configuration through getenv. Without any required value the
// application refuses to start.
func LoadSignIn(getenv func(string) string) (SignIn, error) {
	cfg := SignIn{
		PublicURL:          strings.TrimRight(getenv("PUBLIC_URL"), "/"),
		GoogleClientID:     getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: getenv("GOOGLE_CLIENT_SECRET"),
		AppleClientID:      getenv("APPLE_CLIENT_ID"),
		AppleTeamID:        getenv("APPLE_TEAM_ID"),
		AppleKeyID:         getenv("APPLE_KEY_ID"),
		ApplePrivateKey:    getenv("APPLE_PRIVATE_KEY"),
		TokenKey:           []byte(getenv("TOKEN_SIGNING_KEY")),
		StateKey:           []byte(getenv("OAUTH_STATE_KEY")),
		AccessTTL:          DefaultAccessTTL,
		RefreshTTL:         DefaultRefreshTTL,
	}
	google := []setting{
		{"GOOGLE_CLIENT_ID", cfg.GoogleClientID},
		{"GOOGLE_CLIENT_SECRET", cfg.GoogleClientSecret},
	}
	apple := []setting{
		{"APPLE_CLIENT_ID", cfg.AppleClientID},
		{"APPLE_TEAM_ID", cfg.AppleTeamID},
		{"APPLE_KEY_ID", cfg.AppleKeyID},
		{"APPLE_PRIVATE_KEY", cfg.ApplePrivateKey},
	}
	missing := unset([]setting{
		{"PUBLIC_URL", cfg.PublicURL},
		{"TOKEN_SIGNING_KEY", string(cfg.TokenKey)},
		{"OAUTH_STATE_KEY", string(cfg.StateKey)},
	})
	if len(missing) > 0 {
		return SignIn{}, fmt.Errorf("required and not set: %s", strings.Join(missing, ", "))
	}
	for _, provider := range []struct {
		name     string
		settings []setting
	}{{"Google", google}, {"Apple", apple}} {
		if m := unset(provider.settings); len(m) > 0 && len(m) < len(provider.settings) {
			return SignIn{}, fmt.Errorf("%s sign-in is set only in part; not set: %s",
				provider.name, strings.Join(m, ", "))
		}
	}
	if !cfg.GoogleOn() && !cfg.AppleOn() {
		return SignIn{}, fmt.Errorf("no sign-in provider is set: set GOOGLE_CLIENT_ID and " +
			"GOOGLE_CLIENT_SECRET, or the four APPLE_* values, or both")
	}
	for name, key := range map[string][]byte{"TOKEN_SIGNING_KEY": cfg.TokenKey, "OAUTH_STATE_KEY": cfg.StateKey} {
		if len(key) < minKeyLength {
			return SignIn{}, fmt.Errorf("%s must be at least %d bytes", name, minKeyLength)
		}
	}
	for name, target := range map[string]*time.Duration{
		"ACCESS_TOKEN_TTL":  &cfg.AccessTTL,
		"REFRESH_TOKEN_TTL": &cfg.RefreshTTL,
	} {
		if v := getenv(name); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil || d <= 0 {
				return SignIn{}, fmt.Errorf("%s: %q is not a positive duration", name, v)
			}
			*target = d
		}
	}
	return cfg, nil
}

// GoogleOn reports whether signing in with Google is on: its credentials are set.
func (c SignIn) GoogleOn() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != ""
}

// AppleOn reports whether signing in with Apple is on: all four of its values are set.
func (c SignIn) AppleOn() bool {
	return c.AppleClientID != "" && c.AppleTeamID != "" && c.AppleKeyID != "" &&
		c.ApplePrivateKey != ""
}

// setting is one environment variable and its value.
type setting struct {
	name, value string
}

// unset returns the names of the settings with no value, in the order given.
func unset(settings []setting) []string {
	var names []string
	for _, s := range settings {
		if s.value == "" {
			names = append(names, s.name)
		}
	}
	return names
}
