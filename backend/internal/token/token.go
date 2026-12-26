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

// connectionClaims are the claims of a token issued to a connection: the user, the connection it
// names, and the audience it is checked at.
type connectionClaims struct {
	jwt.RegisteredClaims
	Connection string `json:"cid,omitempty"`
}

// parse checks a token's signature and expiry at the given time and returns its claims.
func (s *Signer) parse(raw string, now time.Time, opts ...jwt.ParserOption) (connectionClaims, error) {
	var claims connectionClaims
	opts = append([]jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(func() time.Time { return now }),
		jwt.WithExpirationRequired(),
	}, opts...)
	_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) { return s.key, nil }, opts...)
	if err != nil || claims.Subject == "" {
		return connectionClaims{}, ErrInvalid
	}
	return claims, nil
}

// User checks a token of the web at the given time and returns the user it carries. A token issued
// to a connection — it has an audience and names a connection — is refused: it reaches only the
// MCP server. See docs/operations/access/claude.md#connecting.
func (s *Signer) User(raw string, now time.Time) (string, error) {
	claims, err := s.parse(raw, now)
	if err != nil || len(claims.Audience) > 0 || claims.Connection != "" {
		return "", ErrInvalid
	}
	return claims.Subject, nil
}

// IssueConnection signs an access token for a connection: the user, the connection it names, and
// the audience it is checked at — the address of the MCP server — valid from now for the signer's
// lifetime, as the web's. See docs/operations/access/claude.md#connecting.
func (s *Signer) IssueConnection(userID, connectionID, audience string, now time.Time) (string, error) {
	if connectionID == "" || audience == "" {
		return "", errors.New("token: a connection token needs its connection and its audience")
	}
	claims := connectionClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Audience:  jwt.ClaimStrings{audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
		},
		Connection: connectionID,
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.key)
	if err != nil {
		return "", fmt.Errorf("token: sign: %w", err)
	}
	return signed, nil
}

// Connection checks a connection's token at the given time, issued for the audience, and returns
// the user and the connection it names. A token of the web, which has neither, is refused.
func (s *Signer) Connection(raw, audience string, now time.Time) (userID, connectionID string, err error) {
	claims, err := s.parse(raw, now, jwt.WithAudience(audience))
	if err != nil || claims.Connection == "" {
		return "", "", ErrInvalid
	}
	return claims.Subject, claims.Connection, nil
}
