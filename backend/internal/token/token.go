// Package token signs and checks the access token: a short-lived JWT carrying only the user. It
// holds no organisation and no rights; those are loaded on every request.
//
// See docs/operations/access/authentication.md#a-person.
package token

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// DefaultAccessTTL is how long an access token is valid when nothing else is configured.
const DefaultAccessTTL = 60 * time.Minute

// ErrInvalid is returned for a token that is not ours, is altered or has expired.
var ErrInvalid = errors.New("token: invalid access token")

// Signer signs and checks access tokens with one HMAC key.
type Signer struct {
	key []byte
	ttl time.Duration
}

// NewSigner returns a signer. The key is required configuration with no default.
func NewSigner(key []byte, ttl time.Duration) (*Signer, error) {
	if len(key) < 32 {
		return nil, errors.New("token: the signing key must be at least 32 bytes")
	}
	if ttl <= 0 {
		ttl = DefaultAccessTTL
	}
	return &Signer{key: key, ttl: ttl}, nil
}

// TTL is how long an access token is valid.
func (s *Signer) TTL() time.Duration {
	return s.ttl
}

// Issue signs an access token for the user, valid from now for the signer's lifetime.
func (s *Signer) Issue(userID string, now time.Time) (string, error) {
	claims := jwt.RegisteredClaims{
		Subject:   userID,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.key)
	if err != nil {
		return "", fmt.Errorf("token: sign: %w", err)
	}
	return signed, nil
}

// User checks a token at the given time and returns the user it carries.
func (s *Signer) User(raw string, now time.Time) (string, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) { return s.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(func() time.Time { return now }),
		jwt.WithExpirationRequired())
	if err != nil || claims.Subject == "" {
		return "", ErrInvalid
	}
	return claims.Subject, nil
}
