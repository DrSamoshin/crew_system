// Package signin signs a person in with Google or Apple: a server-side authorization-code flow
// with a signed state, PKCE and an OIDC nonce. Signing in finds the user by (provider, subject)
// or creates them, gives a new user the Base platform role, opens a session and sets its refresh
// token as a cookie. No access token is issued here: the refresh endpoint is the only place one
// is.
//
// See docs/operations/access/authentication.md#the-sign-in-flow.
package signin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
)

// DefaultRefreshTTL is how long a refresh token is valid when nothing else is configured.
const DefaultRefreshTTL = 30 * 24 * time.Hour

// The lengths of users.display_name, users.email and oauth_accounts.subject.
const (
	maxDisplayName = 100
	maxEmail       = 255
	maxSubject     = 255
)

// Session is what a sign-in opens: the user and the refresh token, given to the browser once and
// stored only as a hash.
type Session struct {
	UserID       pgtype.UUID
	RefreshToken string
	ExpiresAt    time.Time
}

// newRefreshToken returns a random refresh token and the hash stored in its place.
func newRefreshToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("signin: random: %w", err)
	}
	token = b64.EncodeToString(b)
	return token, HashRefreshToken(token), nil
}

// HashRefreshToken is what sessions.refresh_hash holds for a token: no table stores a token.
func HashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// SignIn records one sign-in of the identity with the provider, as one audited operation: action
// is the operation's operationId, and a first sign-in also records the user, the provider link
// and the Base role it creates. The request recorded holds the provider only, never a credential.
func SignIn(ctx context.Context, conn audit.Beginner, action, requestID, provider string,
	id Identity, refreshTTL time.Duration, now time.Time) (Session, error) {
	if id.Subject == "" || len(id.Subject) > maxSubject {
		return Session{}, errors.New("signin: the provider gave no usable subject")
	}
	if len(id.Email) > maxEmail {
		id.Email = "" // optional, and never an identity key
	}
	if refreshTTL <= 0 {
		refreshTTL = DefaultRefreshTTL
	}
	token, hash, err := newRefreshToken()
	if err != nil {
		return Session{}, err
	}
	session := Session{RefreshToken: token, ExpiresAt: now.Add(refreshTTL)}

	op := audit.Operation{
		Action:    action,
		Actor:     audit.Actor{Kind: audit.ActorUser},
		RequestID: requestID,
		Request:   map[string]any{"provider": provider},
	}
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		userID, err := q.UserByOAuthAccount(ctx, db.UserByOAuthAccountParams{
			Provider: provider, Subject: id.Subject,
		})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			userID, err = firstSignIn(ctx, q, change, provider, id)
			if err != nil {
				return err
			}
		case err != nil:
			return fmt.Errorf("signin: find the user: %w", err)
		}
		session.UserID = userID
		change.ActedBy(userID)

		sessionID, err := q.InsertSession(ctx, db.InsertSessionParams{
			UserID:      userID,
			RefreshHash: hash,
			ExpiresAt:   pgtype.Timestamptz{Time: session.ExpiresAt, Valid: true},
		})
		if err != nil {
			return fmt.Errorf("signin: open the session: %w", err)
		}
		change.Target("sessions", sessionID)
		// The refresh hash is left out of the log, like every token.
		change.Created("sessions", sessionID, audit.Fields{
			"user_id":    userID,
			"expires_at": session.ExpiresAt,
		})
		return nil
	})
	if err != nil {
		return Session{}, err
	}
	return session, nil
}

// firstSignIn creates the user, their link to the provider and their Base role.
func firstSignIn(ctx context.Context, q *db.Queries, change *audit.Change, provider string,
	id Identity) (pgtype.UUID, error) {
	name := truncate(id.Name, maxDisplayName)
	email := pgtype.Text{String: id.Email, Valid: id.Email != ""}
	userID, err := q.InsertUser(ctx, db.InsertUserParams{DisplayName: name, Email: email})
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("signin: create the user: %w", err)
	}
	change.Created("users", userID, audit.Fields{"display_name": name, "email": email})

	accountID, err := q.InsertOAuthAccount(ctx, db.InsertOAuthAccountParams{
		UserID: userID, Provider: provider, Subject: id.Subject,
	})
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("signin: link the provider: %w", err)
	}
	change.Created("oauth_accounts", accountID, audit.Fields{
		"user_id": userID, "provider": provider, "subject": id.Subject,
	})

	baseID, err := q.PlatformRoleID(ctx, platform.RoleBase)
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("signin: find the Base role: %w", err)
	}
	assignmentID, err := q.InsertPlatformAssignment(ctx, db.InsertPlatformAssignmentParams{
		UserID: userID, RoleID: baseID,
	})
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("signin: give Base: %w", err)
	}
	change.Created("platform_assignments", assignmentID, audit.Fields{
		"user_id": userID, "role_id": baseID,
	})
	return userID, nil
}
