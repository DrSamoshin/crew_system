package config

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// SignIn is the configuration of signing in with Google and Apple (the sign_in feature). It is
// read only while that feature is on. Credentials, the signing keys and the public address have
// no default; lifetimes do.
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
	var missing []string
	for name, value := range map[string]string{
		"PUBLIC_URL":           cfg.PublicURL,
		"GOOGLE_CLIENT_ID":     cfg.GoogleClientID,
		"GOOGLE_CLIENT_SECRET": cfg.GoogleClientSecret,
		"APPLE_CLIENT_ID":      cfg.AppleClientID,
		"APPLE_TEAM_ID":        cfg.AppleTeamID,
		"APPLE_KEY_ID":         cfg.AppleKeyID,
		"APPLE_PRIVATE_KEY":    cfg.ApplePrivateKey,
		"TOKEN_SIGNING_KEY":    string(cfg.TokenKey),
		"OAUTH_STATE_KEY":      string(cfg.StateKey),
	} {
		if value == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return SignIn{}, fmt.Errorf("required and not set: %s", strings.Join(missing, ", "))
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
