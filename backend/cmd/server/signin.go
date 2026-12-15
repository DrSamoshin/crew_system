package main

import (
	"context"
	"os"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/config"
	"github.com/DrSamoshin/crew_system/backend/internal/signin"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

// newSignIn builds the sign-in endpoints from their configuration (the sign_in feature).
// Without a required value, or with no provider configured, the application refuses to start.
// It also returns the signer that checks access tokens and the sign-in configuration.
func newSignIn(ctx context.Context, conn audit.Beginner) (*signin.Handler, *token.Signer,
	config.SignIn, error) {
	cfg, err := config.LoadSignIn(os.Getenv)
	if err != nil {
		return nil, nil, config.SignIn{}, err
	}
	states, err := signin.NewStates(cfg.StateKey)
	if err != nil {
		return nil, nil, config.SignIn{}, err
	}
	tokens, err := token.NewSigner(cfg.TokenKey, cfg.AccessTTL)
	if err != nil {
		return nil, nil, config.SignIn{}, err
	}
	callback := func(provider string) string {
		return cfg.PublicURL + "/v1/auth/" + provider + "/callback"
	}
	// Only the providers whose credentials are set are on; another answers as an unknown one.
	providers := map[string]signin.Provider{}
	if cfg.GoogleOn() {
		providers[signin.Google] = signin.NewGoogle(ctx, cfg.GoogleClientID, cfg.GoogleClientSecret,
			callback(signin.Google))
	}
	if cfg.AppleOn() {
		appleKey, err := signin.ParseAppleKey(cfg.AppleTeamID, cfg.AppleKeyID, cfg.ApplePrivateKey)
		if err != nil {
			return nil, nil, config.SignIn{}, err
		}
		providers[signin.Apple] = signin.NewApple(ctx, cfg.AppleClientID, appleKey,
			callback(signin.Apple))
	}
	return signin.NewHandler(conn, states, tokens, providers, cfg.RefreshTTL), tokens, cfg, nil
}
