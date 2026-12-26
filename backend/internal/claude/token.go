package claude

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// RefreshLifetime is how long a connection lives after its code is exchanged and after every
// refresh: 30 days. An unused connection ends by itself.
// See docs/operations/access/claude.md#connecting.
const RefreshLifetime = 30 * 24 * time.Hour

// ErrInvalidGrant refuses a code or a refresh token: unknown, expired, used, for another
// application or return address, a verifier that does not match, or a connection that has ended.
// The token endpoint answers it as invalid_grant and says no more.
var ErrInvalidGrant = errors.New("claude: invalid grant")

// Issuer signs a connection's access token; *token.Signer is one.
type Issuer interface {
	IssueConnection(userID, connectionID, audience string, now time.Time) (string, error)
	TTL() time.Duration
}

// Tokens are what the token endpoint answers.
type Tokens struct {
	Access    string
	Refresh   string
	ExpiresIn time.Duration
}

// verifier is a PKCE code verifier: 43 to 128 unreserved characters (RFC 7636).
var verifier = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

// s256 reports whether the verifier's SHA-256, base64url without padding, is the challenge.
func s256(codeVerifier, challenge string) bool {
	sum := sha256.Sum256([]byte(codeVerifier))
	got := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(got), []byte(challenge)) == 1
}

// newRefresh returns a refresh token and the hash it is stored as.
func newRefresh() (string, pgtype.Text, error) {
	token, hash, err := newCode()
	if err != nil {
		return "", pgtype.Text{}, err
	}
	return token, pgtype.Text{String: hash, Valid: true}, nil
}

func uuidString(id pgtype.UUID) string {
	b := id.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// issue signs the access token of a connection and puts the tokens together.
func issue(issuer Issuer, audience string, userID, connectionID pgtype.UUID, refresh string,
	now time.Time) (Tokens, error) {
	access, err := issuer.IssueConnection(uuidString(userID), uuidString(connectionID), audience, now)
	if err != nil {
		return Tokens{}, err
	}
	return Tokens{Access: access, Refresh: refresh, ExpiresIn: issuer.TTL()}, nil
}

// Exchange exchanges a code, once, for an access token whose audience is the MCP server and which
// names the connection, and a first refresh token, stored as a hash; the connection then lives 30
// days. The code must be within its minute, for the same application and return address, with the
// verifier of its S256 challenge, and its connection neither revoked nor expired; otherwise it is
// ErrInvalidGrant. A code presented a second time is refused and revokes its connection, recorded
// as disconnected. See docs/operations/access/claude.md#authorisation_codes.
func Exchange(ctx context.Context, conn audit.Beginner, issuer Issuer, audience, clientID, code,
	redirectURI, codeVerifier string, now time.Time) (Tokens, error) {
	if code == "" {
		return Tokens{}, ErrInvalidGrant
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return Tokens{}, fmt.Errorf("claude: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	row, err := q.CodeForExchange(ctx, HashCode(code))
	if errors.Is(err, pgx.ErrNoRows) {
		return Tokens{}, ErrInvalidGrant
	}
	if err != nil {
		return Tokens{}, fmt.Errorf("claude: the code: %w", err)
	}
	if row.UsedAt.Valid {
		_ = tx.Rollback(ctx)
		if err := revoke(ctx, conn, row.ConnectionID, row.UserID, now); err != nil {
			return Tokens{}, err
		}
		return Tokens{}, ErrInvalidGrant
	}
	// Checked only after a used code has revoked its connection: a replay revokes whatever verifier
	// comes with it.
	if !verifier.MatchString(codeVerifier) || !now.Before(row.ExpiresAt.Time) || row.ClientID != clientID || row.RedirectUri != redirectURI ||
		!s256(codeVerifier, row.CodeChallenge) || row.RevokedAt.Valid || !now.Before(row.ConnectionExpiresAt.Time) {
		return Tokens{}, ErrInvalidGrant
	}
	ts := pgtype.Timestamptz{Time: now, Valid: true}
	if err := q.UseCode(ctx, db.UseCodeParams{Now: ts, CodeHash: HashCode(code)}); err != nil {
		return Tokens{}, fmt.Errorf("claude: use the code: %w", err)
	}
	refresh, hash, err := newRefresh()
	if err != nil {
		return Tokens{}, err
	}
	if err := q.StartConnection(ctx, db.StartConnectionParams{RefreshHash: hash,
		ExpiresAt: pgtype.Timestamptz{Time: now.Add(RefreshLifetime), Valid: true}, ID: row.ConnectionID}); err != nil {
		return Tokens{}, fmt.Errorf("claude: start the connection: %w", err)
	}
	tokens, err := issue(issuer, audience, row.UserID, row.ConnectionID, refresh, now)
	if err != nil {
		return Tokens{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Tokens{}, fmt.Errorf("claude: commit: %w", err)
	}
	return tokens, nil
}

// Refresh issues new tokens for a refresh token and rotates it: the hash moves to the previous
// one, the new token's takes its place, and the connection lives 30 days on. A revoked or expired
// connection, or another application, is ErrInvalidGrant. The previous token presented again —
// stolen, or refreshed twice at once — revokes the connection, recorded as disconnected.
// See docs/operations/access/claude.md#connecting.
func Refresh(ctx context.Context, conn audit.Beginner, issuer Issuer, audience, clientID, refreshToken string,
	now time.Time) (Tokens, error) {
	if refreshToken == "" {
		return Tokens{}, ErrInvalidGrant
	}
	hash := pgtype.Text{String: HashCode(refreshToken), Valid: true}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return Tokens{}, fmt.Errorf("claude: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	row, err := q.ConnectionByRefresh(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		previous, err := q.ConnectionByPreviousRefresh(ctx, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return Tokens{}, ErrInvalidGrant
		}
		if err != nil {
			return Tokens{}, fmt.Errorf("claude: the previous token: %w", err)
		}
		_ = tx.Rollback(ctx)
		if err := revoke(ctx, conn, previous.ID, previous.UserID, now); err != nil {
			return Tokens{}, err
		}
		return Tokens{}, ErrInvalidGrant
	}
	if err != nil {
		return Tokens{}, fmt.Errorf("claude: the connection: %w", err)
	}
	if row.RevokedAt.Valid || !now.Before(row.ExpiresAt.Time) || row.ClientID != clientID {
		return Tokens{}, ErrInvalidGrant
	}
	refresh, next, err := newRefresh()
	if err != nil {
		return Tokens{}, err
	}
	if err := q.RotateRefresh(ctx, db.RotateRefreshParams{RefreshHash: next,
		ExpiresAt: pgtype.Timestamptz{Time: now.Add(RefreshLifetime), Valid: true}, ID: row.ID}); err != nil {
		return Tokens{}, fmt.Errorf("claude: rotate the token: %w", err)
	}
	tokens, err := issue(issuer, audience, row.UserID, row.ID, refresh, now)
	if err != nil {
		return Tokens{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Tokens{}, fmt.Errorf("claude: commit: %w", err)
	}
	return tokens, nil
}

// errEnded stops revoke for a connection already revoked: nothing to change, nothing to record.
var errEnded = errors.New("claude: the connection has already ended")

// revoke revokes a connection whose code or previous refresh token was presented again, recorded
// as disconnected once for each organisation it read. A connection already revoked is left as it is.
func revoke(ctx context.Context, conn audit.Beginner, id, userID pgtype.UUID, now time.Time) error {
	op := audit.Operation{Action: ActionDisconnected, UserID: userID, Actor: audit.Actor{Kind: audit.ActorUser}}
	err := audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		revokedAt, err := q.ConnectionRevokedAt(ctx, id)
		if err != nil {
			return fmt.Errorf("claude: the connection: %w", err)
		}
		if revokedAt.Valid {
			return errEnded
		}
		return end(ctx, q, change, id, userID, nil, pgtype.Timestamptz{Time: now, Valid: true})
	})
	if errors.Is(err, errEnded) {
		return nil
	}
	return err
}
