// Package config reads the configuration once at start, from environment variables only.
//
// Every value has a default here, and the environment only overrides it. Secrets and values
// tied to an environment have no default: without them the application refuses to start.
package config

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// Config is the configuration of one process.
type Config struct {
	// DatabaseURL is the PostgreSQL connection string. Tied to an environment: no default.
	DatabaseURL string
	// HTTPAddr is the address the server listens on.
	HTTPAddr string
	// RegistrationInvitationTTL is how long an invitation to register an organisation is valid.
	RegistrationInvitationTTL time.Duration
	// InvitationTTL is how long an employee's invitation is valid.
	InvitationTTL time.Duration
}

// DefaultInvitationTTL is 7 days: an employee's invitation is accepted by a person, and a short
// life limits a leaked link. See docs/configuration.md#what-is-configured-so-far.
const DefaultInvitationTTL = 7 * 24 * time.Hour

// DefaultRegistrationInvitationTTL is 14 days: a single-use link with nobody bound to it, so a
// short life is what limits a leak.
const DefaultRegistrationInvitationTTL = 14 * 24 * time.Hour

// DefaultHTTPAddr is the listen address when HTTP_ADDR is not set.
const DefaultHTTPAddr = ":8080"

// ErrNoDatabaseURL is returned when DATABASE_URL is not set.
var ErrNoDatabaseURL = errors.New("DATABASE_URL is not set")

// Load reads the configuration through getenv, normally os.Getenv.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL: getenv("DATABASE_URL"),
		HTTPAddr:    DefaultHTTPAddr,

		RegistrationInvitationTTL: DefaultRegistrationInvitationTTL,
		InvitationTTL:             DefaultInvitationTTL,
	}
	if v := getenv("HTTP_ADDR"); v != "" {
		cfg.HTTPAddr = v
	}
	if v := getenv("REGISTRATION_INVITATION_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("REGISTRATION_INVITATION_TTL: %q is not a positive duration", v)
		}
		cfg.RegistrationInvitationTTL = d
	}
	if v := getenv("INVITATION_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("INVITATION_TTL: %q is not a positive duration", v)
		}
		cfg.InvitationTTL = d
	}
	if cfg.DatabaseURL == "" {
		return Config{}, ErrNoDatabaseURL
	}
	return cfg, nil
}

// FromEnv reads the configuration from the process environment.
func FromEnv() (Config, error) {
	return Load(os.Getenv)
}
