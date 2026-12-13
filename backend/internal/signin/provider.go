package signin

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// The providers a person signs in with.
const (
	Google = "google"
	Apple  = "apple"
)

// Identity is who the provider says the person is.
type Identity struct {
	// Subject is what the provider calls them: with the provider, the only identity key.
	Subject string
	// Email is set only when the provider says it is verified. It is never used to match a user.
	Email string
	// Name is the person's name, when the provider gives one.
	Name string
}

// Provider is one OAuth provider in a server-side authorization-code flow with PKCE and a nonce.
type Provider interface {
	// AuthURL is where the browser is sent to sign in.
	AuthURL(state, verifier, nonce string) string
	// Identify exchanges the code with the PKCE verifier and verifies the ID token against the
	// provider's keys and the nonce.
	Identify(ctx context.Context, code, verifier, nonce string) (Identity, error)
}

// oidcProvider is the flow both providers share.
type oidcProvider struct {
	config   oauth2.Config
	verifier *oidc.IDTokenVerifier
	extra    []oauth2.AuthCodeOption
	// secret returns the client secret for one exchange; nil keeps config.ClientSecret.
	secret func(now time.Time) (string, error)
}

func (p *oidcProvider) AuthURL(state, verifier, nonce string) string {
	opts := append([]oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce)},
		p.extra...)
	return p.config.AuthCodeURL(state, opts...)
}

// claims are the ID token claims read from either provider. Apple sends email_verified as a
// string, Google as a boolean.
type claims struct {
	Email         string `json:"email"`
	EmailVerified any    `json:"email_verified"`
	Name          string `json:"name"`
}

func (c claims) verified() bool {
	switch v := c.EmailVerified.(type) {
	case bool:
		return v
	case string:
		return v == "true"
	}
	return false
}

func (p *oidcProvider) Identify(ctx context.Context, code, verifier, nonce string) (Identity, error) {
	config := p.config
	if p.secret != nil {
		secret, err := p.secret(time.Now())
		if err != nil {
			return Identity{}, err
		}
		config.ClientSecret = secret
	}
	tok, err := config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("signin: exchange the code: %w", err)
	}
	rawID, ok := tok.Extra("id_token").(string)
	if !ok || rawID == "" {
		return Identity{}, errors.New("signin: no ID token in the token response")
	}
	idToken, err := p.verifier.Verify(ctx, rawID)
	if err != nil {
		return Identity{}, fmt.Errorf("signin: verify the ID token: %w", err)
	}
	if idToken.Nonce != nonce {
		return Identity{}, errors.New("signin: the ID token's nonce does not match")
	}
	var c claims
	if err := idToken.Claims(&c); err != nil {
		return Identity{}, fmt.Errorf("signin: read the ID token: %w", err)
	}
	id := Identity{Subject: idToken.Subject, Name: c.Name}
	if c.verified() {
		id.Email = c.Email
	}
	return id, nil
}

const (
	googleIssuer      = "https://accounts.google.com"
	googleKeys        = "https://www.googleapis.com/oauth2/v3/certs"
	appleIssuer       = "https://appleid.apple.com"
	appleKeys         = "https://appleid.apple.com/auth/keys"
	appleAuth         = "https://appleid.apple.com/auth/authorize"
	appleCodeExchange = "https://appleid.apple.com/auth/token"
)

// NewGoogle returns Google sign-in. The provider's keys are fetched when first needed.
func NewGoogle(ctx context.Context, clientID, clientSecret, redirectURL string) Provider {
	return &oidcProvider{
		config: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Endpoint:     google.Endpoint,
			RedirectURL:  redirectURL,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier: oidc.NewVerifier(googleIssuer, oidc.NewRemoteKeySet(ctx, googleKeys),
			&oidc.Config{ClientID: clientID}),
	}
}

// AppleKey is what Apple's client secret is signed with: a key of the developer account.
type AppleKey struct {
	TeamID     string
	KeyID      string
	PrivateKey *ecdsa.PrivateKey
}

// ParseAppleKey reads the developer account's private key, in PEM as Apple gives it.
func ParseAppleKey(teamID, keyID, pem string) (AppleKey, error) {
	key, err := jwt.ParseECPrivateKeyFromPEM([]byte(pem))
	if err != nil {
		return AppleKey{}, fmt.Errorf("signin: Apple private key: %w", err)
	}
	return AppleKey{TeamID: teamID, KeyID: keyID, PrivateKey: key}, nil
}

// appleSecretTTL is how long one generated client secret is valid; one is made per exchange.
const appleSecretTTL = 5 * time.Minute

// clientSecret is Apple's client secret: a short-lived JWT signed with the account's key.
func (k AppleKey) clientSecret(clientID string, now time.Time) (string, error) {
	t := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.RegisteredClaims{
		Issuer:    k.TeamID,
		Subject:   clientID,
		Audience:  jwt.ClaimStrings{appleIssuer},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(appleSecretTTL)),
	})
	t.Header["kid"] = k.KeyID
	secret, err := t.SignedString(k.PrivateKey)
	if err != nil {
		return "", fmt.Errorf("signin: sign Apple's client secret: %w", err)
	}
	return secret, nil
}

// NewApple returns Sign in with Apple. Apple returns with a cross-site form_post, and sends the
// person's name only on the first sign-in, in the form rather than in the ID token.
func NewApple(ctx context.Context, clientID string, key AppleKey, redirectURL string) Provider {
	return &oidcProvider{
		config: oauth2.Config{
			ClientID:    clientID,
			Endpoint:    oauth2.Endpoint{AuthURL: appleAuth, TokenURL: appleCodeExchange, AuthStyle: oauth2.AuthStyleInParams},
			RedirectURL: redirectURL,
			Scopes:      []string{"name", "email"},
		},
		verifier: oidc.NewVerifier(appleIssuer, oidc.NewRemoteKeySet(ctx, appleKeys),
			&oidc.Config{ClientID: clientID}),
		extra: []oauth2.AuthCodeOption{oauth2.SetAuthURLParam("response_mode", "form_post")},
		secret: func(now time.Time) (string, error) {
			return key.clientSecret(clientID, now)
		},
	}
}

// AppleName reads the person's name from the `user` field Apple posts on the first sign-in.
func AppleName(user string) string {
	if user == "" {
		return ""
	}
	var u struct {
		Name struct {
			FirstName string `json:"firstName"`
			LastName  string `json:"lastName"`
		} `json:"name"`
	}
	if err := json.Unmarshal([]byte(user), &u); err != nil {
		return ""
	}
	name := u.Name.FirstName
	if u.Name.LastName != "" {
		if name != "" {
			name += " "
		}
		name += u.Name.LastName
	}
	return name
}
