package platform

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The statuses of a registration invitation.
const (
	StatusValid   = "valid"
	StatusUsed    = "used"
	StatusExpired = "expired"
	StatusRevoked = "revoked"
)

// ErrNotRevocable is returned when an invitation is no longer valid: used, expired or revoked.
var ErrNotRevocable = errors.New("platform: only a valid invitation can be revoked")

// RegistrationInvitation is an invitation to register an organisation, as the platform sees it.
type RegistrationInvitation struct {
	ID        pgtype.UUID
	Code      string
	Status    string
	ExpiresAt time.Time
	CreatedAt time.Time
	// OrgID and OrgName are the organisation a used invitation created.
	OrgID   pgtype.UUID
	OrgName string
}

// status is what an invitation is at a moment: used and revoked are kept, expiry is read from
// the time.
func status(usedAt, revokedAt pgtype.Timestamptz, expiresAt, now time.Time) string {
	switch {
	case usedAt.Valid:
		return StatusUsed
	case revokedAt.Valid:
		return StatusRevoked
	case !now.Before(expiresAt):
		return StatusExpired
	}
	return StatusValid
}

// codeAlphabet leaves out letters and digits that are mistaken for one another when typed.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// codeLength gives 32^10 codes, enough that a code is not guessed within 14 days.
const codeLength = 10

// NewCode is a new invitation code: the same alphabet and length serve an employee's invitation.
func NewCode() (string, error) { return newCode() }

func newCode() (string, error) {
	b := make([]byte, codeLength)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("platform: random: %w", err)
	}
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b), nil
}

// The operationIds of the registration invitation operations, recorded as their actions.
const (
	ActionCreateRegistrationInvitation = "createRegistrationInvitation"
	ActionRevokeRegistrationInvitation = "revokeRegistrationInvitation"
)

// CreateRegistrationInvitation creates an invitation to register an organisation, valid for ttl
// (configuration, 14 days by default). It needs platform.orgs.edit.
func CreateRegistrationInvitation(ctx context.Context, conn audit.Beginner, s *access.Subject,
	ttl time.Duration, now time.Time) (RegistrationInvitation, error) {
	g, err := s.Can(access.PlatformOrgsEdit, access.PlatformResource{})
	if err != nil {
		return RegistrationInvitation{}, err
	}
	if ttl <= 0 {
		return RegistrationInvitation{}, errors.New("platform: an invitation needs a lifetime")
	}
	code, err := newCode()
	if err != nil {
		return RegistrationInvitation{}, err
	}
	var out RegistrationInvitation
	op := audit.Operation{Action: ActionCreateRegistrationInvitation, UserID: s.UserID, Actor: s.Actor(g)}
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		row, err := db.New(tx).InsertRegistrationInvitation(ctx, db.InsertRegistrationInvitationParams{
			Code:      code,
			ExpiresAt: pgtype.Timestamptz{Time: now.Add(ttl), Valid: true},
			CreatedBy: s.UserID,
			CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
		})
		if err != nil {
			return fmt.Errorf("platform: create the invitation: %w", err)
		}
		change.Target("registration_invitations", row.ID)
		// The code is a bearer credential: it is left out of the log.
		change.Created("registration_invitations", row.ID, audit.Fields{
			"expires_at": row.ExpiresAt.Time,
			"created_by": s.UserID,
		})
		out = RegistrationInvitation{ID: row.ID, Code: row.Code, Status: StatusValid,
			ExpiresAt: row.ExpiresAt.Time, CreatedAt: row.CreatedAt.Time}
		return nil
	})
	return out, err
}

// ListRegistrationInvitations lists every registration invitation with its status, newest first.
// Registration invitations are the platform's orgs.edit.
func ListRegistrationInvitations(ctx context.Context, conn db.DBTX, s *access.Subject,
	now time.Time) ([]RegistrationInvitation, error) {
	if _, err := s.Can(access.PlatformOrgsEdit, access.PlatformResource{}); err != nil {
		return nil, err
	}
	rows, err := db.New(conn).ListRegistrationInvitations(ctx)
	if err != nil {
		return nil, fmt.Errorf("platform: list invitations: %w", err)
	}
	out := make([]RegistrationInvitation, 0, len(rows))
	for _, r := range rows {
		out = append(out, RegistrationInvitation{
			ID:        r.ID,
			Code:      r.Code,
			Status:    status(r.UsedAt, r.RevokedAt, r.ExpiresAt.Time, now),
			ExpiresAt: r.ExpiresAt.Time,
			CreatedAt: r.CreatedAt.Time,
			OrgID:     r.OrgID,
			OrgName:   r.OrgName.String,
		})
	}
	return out, nil
}

// RevokeRegistrationInvitation revokes a valid invitation: revoked_at is set and the row stays,
// so the list shows it as revoked. It needs platform.orgs.edit.
func RevokeRegistrationInvitation(ctx context.Context, conn audit.Beginner, s *access.Subject,
	id pgtype.UUID, now time.Time) error {
	g, err := s.Can(access.PlatformOrgsEdit, access.PlatformResource{})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionRevokeRegistrationInvitation, UserID: s.UserID, Actor: s.Actor(g)}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		row, err := q.RegistrationInvitationForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("platform: find the invitation: %w", err)
		}
		if status(row.UsedAt, row.RevokedAt, row.ExpiresAt.Time, now) != StatusValid {
			return ErrNotRevocable
		}
		revokedAt := pgtype.Timestamptz{Time: now, Valid: true}
		if err := q.RevokeRegistrationInvitation(ctx, db.RevokeRegistrationInvitationParams{
			ID: id, RevokedAt: revokedAt,
		}); err != nil {
			return fmt.Errorf("platform: revoke the invitation: %w", err)
		}
		change.Target("registration_invitations", id)
		return change.Updated("registration_invitations", id, audit.Fields{"revoked_at": nil},
			audit.Fields{"revoked_at": now})
	})
}
