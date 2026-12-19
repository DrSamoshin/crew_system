package config

import (
	"errors"
	"testing"
	"time"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadRefusesWithoutDatabaseURL(t *testing.T) {
	_, err := Load(env(nil))
	if !errors.Is(err, ErrNoDatabaseURL) {
		t.Fatalf("Load() error = %v, want %v", err, ErrNoDatabaseURL)
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://localhost/crew"}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPAddr != DefaultHTTPAddr {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, DefaultHTTPAddr)
	}
	if cfg.DatabaseURL != "postgres://localhost/crew" {
		t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
	}
}

func TestLoadOverridesDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DATABASE_URL": "postgres://localhost/crew",
		"HTTP_ADDR":    ":9090",
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPAddr != ":9090" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":9090")
	}
}

func TestLoadRegistrationInvitationTTL(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://localhost/crew"}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.RegistrationInvitationTTL != 14*24*time.Hour {
		t.Errorf("RegistrationInvitationTTL = %v, want 14 days", cfg.RegistrationInvitationTTL)
	}
	cfg, err = Load(env(map[string]string{"DATABASE_URL": "x", "REGISTRATION_INVITATION_TTL": "48h"}))
	if err != nil || cfg.RegistrationInvitationTTL != 48*time.Hour {
		t.Errorf("override: %v, %v", cfg.RegistrationInvitationTTL, err)
	}
	if _, err := Load(env(map[string]string{"DATABASE_URL": "x", "REGISTRATION_INVITATION_TTL": "soon"})); err == nil {
		t.Error("a bad lifetime was accepted")
	}
}

func TestLoadInvitationTTL(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "x"}))
	if err != nil || cfg.InvitationTTL != 7*24*time.Hour {
		t.Errorf("InvitationTTL = %v, %v; want 7 days", cfg.InvitationTTL, err)
	}
	cfg, err = Load(env(map[string]string{"DATABASE_URL": "x", "INVITATION_TTL": "24h"}))
	if err != nil || cfg.InvitationTTL != 24*time.Hour {
		t.Errorf("override: %v, %v", cfg.InvitationTTL, err)
	}
	if _, err := Load(env(map[string]string{"DATABASE_URL": "x", "INVITATION_TTL": "-1h"})); err == nil {
		t.Error("a bad lifetime was accepted")
	}
}

func TestTheCurrencyIsEURByDefaultAndAnISOCode(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://localhost/crew"}))
	if err != nil || cfg.Currency != "EUR" {
		t.Fatalf("default Currency = %q, %v; want EUR", cfg.Currency, err)
	}
	cfg, err = Load(env(map[string]string{"DATABASE_URL": "postgres://localhost/crew", "CURRENCY": "PLN"}))
	if err != nil || cfg.Currency != "PLN" {
		t.Errorf("CURRENCY=PLN: %q, %v", cfg.Currency, err)
	}
	for _, bad := range []string{"eur", "EURO", "€", "E1R"} {
		if _, err := Load(env(map[string]string{"DATABASE_URL": "postgres://localhost/crew", "CURRENCY": bad})); err == nil {
			t.Errorf("CURRENCY=%q accepted", bad)
		}
	}
}
