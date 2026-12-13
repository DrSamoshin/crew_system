package signin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ErrNoSession is returned for a refresh token that is used, expired or revoked, or unknown: the
// person signs in again.
var ErrNoSession = errors.New("signin: no live session for this refresh token")

// Refresh rotates a session: the new token's hash is written over the old one in the same row
// and the session moves refreshTTL on; no row is added. A used, expired or revoked token is
// refused. Refreshing changes no data of the business and is not recorded in the audit log.
// See docs/operations/access/sessions.md#sessions.
func Refresh(ctx context.Context, conn audit.Beginner, oldToken string, refreshTTL time.Duration,
	now time.Time) (Session, error) {
	if oldToken == "" {
		return Session{}, ErrNoSession
	}
	if refreshTTL <= 0 {
		refreshTTL = DefaultRefreshTTL
	}
	token, hash, err := newRefreshToken()
	if err != nil {
		return Session{}, err
	}
	expires := now.Add(refreshTTL)

	tx, err := conn.Begin(ctx)
	if err != nil {
		return Session{}, fmt.Errorf("signin: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := db.New(tx).RotateSession(ctx, db.RotateSessionParams{
		NewHash:   hash,
		ExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true},
		OldHash:   HashRefreshToken(oldToken),
		Now:       pgtype.Timestamptz{Time: now, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("signin: rotate the session: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Session{}, fmt.Errorf("signin: commit: %w", err)
	}
	return Session{UserID: row.UserID, RefreshToken: token, ExpiresAt: expires}, nil
}

// SignOut revokes the session of a refresh token and records it in the audit log. A token with no
// live session leaves nothing to end and nothing to record; it answers ErrNoSession.
func SignOut(ctx context.Context, conn audit.Beginner, action, token string, now time.Time) error {
	if token == "" {
		return ErrNoSession
	}
	op := audit.Operation{Action: action, Actor: audit.Actor{Kind: audit.ActorUser}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		s, err := q.SessionToRevoke(ctx, db.SessionToRevokeParams{
			Hash: HashRefreshToken(token),
			Now:  pgtype.Timestamptz{Time: now, Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSession
		}
		if err != nil {
			return fmt.Errorf("signin: find the session: %w", err)
		}
		revokedAt := pgtype.Timestamptz{Time: now, Valid: true}
		if err := q.RevokeSession(ctx, db.RevokeSessionParams{ID: s.ID, RevokedAt: revokedAt}); err != nil {
			return fmt.Errorf("signin: revoke the session: %w", err)
		}
		change.ActedBy(s.UserID)
		change.Target("sessions", s.ID)
		return change.Updated("sessions", s.ID, audit.Fields{"revoked_at": nil},
			audit.Fields{"revoked_at": now})
	})
}

// uuidString writes a UUID in its usual form, as the access token's subject.
func uuidString(id pgtype.UUID) string {
	b := id.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
