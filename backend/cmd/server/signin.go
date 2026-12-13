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
// Without a required value the application refuses to start.
func newSignIn(ctx context.Context, conn audit.Beginner) (*signin.Handler, error) {
	cfg, err := config.LoadSignIn(os.Getenv)
	if err != nil {
		return nil, err
	}
	states, err := signin.NewStates(cfg.StateKey)
	if err != nil {
		return nil, err
	}
	tokens, err := token.NewSigner(cfg.TokenKey, cfg.AccessTTL)
	if err != nil {
		return nil, err
	}
	appleKey, err := signin.ParseAppleKey(cfg.AppleTeamID, cfg.AppleKeyID, cfg.ApplePrivateKey)
	if err != nil {
		return nil, err
	}
	callback := func(provider string) string {
		return cfg.PublicURL + "/v1/auth/" + provider + "/callback"
	}
	providers := map[string]signin.Provider{
		signin.Google: signin.NewGoogle(ctx, cfg.GoogleClientID, cfg.GoogleClientSecret,
			callback(signin.Google)),
		signin.Apple: signin.NewApple(ctx, cfg.AppleClientID, appleKey, callback(signin.Apple)),
	}
	return signin.NewHandler(conn, states, tokens, providers, cfg.RefreshTTL), nil
}
