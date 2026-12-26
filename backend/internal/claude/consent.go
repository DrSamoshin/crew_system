// Package claude connects Claude to a user: the consent page's reading, Allow and Cancel, and the
// connection Allow creates with its one-time code. It is behind the claude flag: the server calls
// it only while the flag is on.
//
// See docs/operations/access/claude.md and docs/web/claude.md#consent.
package claude

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/oauth"
)

// The actions of the audit log. Allow is the operationId; a connection that ends without anyone
// disconnecting it — replaced by connecting again, or a token used twice — is recorded as
// disconnected under its own name. See docs/operations/access/claude.md#disconnecting.
const (
	ActionAllow        = "allowClaude"
	ActionDisconnected = "claudeDisconnected"
)

// CodeLifetime is how long a code lives: a minute.
// See docs/operations/access/claude.md#authorisation_codes.
const CodeLifetime = time.Minute

// Refusals of an authorisation, besides oauth.ErrUnknownClient and oauth.ErrUnknownRedirect. None
// is sent back to the application.
var (
	// ErrRequest is a response_type other than code, or a PKCE challenge that is missing or not
	// S256.
	ErrRequest = errors.New("claude: the authorisation request is not valid")
	// ErrNothingToAllow is a user who holds claude in no organisation.
	ErrNothingToAllow = errors.New("claude: nothing to allow")
)

// Checker checks an application and its return address; *oauth.Clients is one.
type Checker interface {
	Check(ctx context.Context, clientID, redirectURI string) (oauth.Client, error)
}

// Request is what Claude opened /oauth/authorize with.
type Request struct {
	ClientID            string
	RedirectURI         string
	ResponseType        string
	CodeChallenge       string
	CodeChallengeMethod string
	State               string
}

// Organisation is one organisation the connection reads, with the employee the user is there.
type Organisation struct {
	ID         pgtype.UUID
	Name       string
	EmployeeID pgtype.UUID
}

// Consent is what the consent page shows.
type Consent struct {
	Application string
	ReturnHost  string
	UserName    string
	// Organisations are those where the user holds claude now; empty, there is nothing to allow.
	Organisations []Organisation
}

// challenge is an S256 challenge: the SHA-256 of the verifier, base64url without padding.
var challenge = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// checkPKCE refuses an authorisation that is not the code flow with an S256 challenge.
func checkPKCE(req Request) error {
	if req.ResponseType != "code" || req.CodeChallengeMethod != "S256" || !challenge.MatchString(req.CodeChallenge) {
		return ErrRequest
	}
	return nil
}

// organisations are the active organisations where the user holds claude on the day.
func organisations(ctx context.Context, conn db.DBTX, userID pgtype.UUID, now time.Time) ([]Organisation, error) {
	rows, err := db.New(conn).ClaudeOrganisationsOfUser(ctx, db.ClaudeOrganisationsOfUserParams{
		Day: pgtype.Date{Time: now.UTC(), Valid: true}, UserID: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("claude: organisations: %w", err)
	}
	out := make([]Organisation, 0, len(rows))
	for _, r := range rows {
		out = append(out, Organisation{ID: r.ID, Name: r.Name, EmployeeID: r.EmployeeID})
	}
	return out, nil
}

// check runs the checks every step of an authorisation starts with: the application and its
// return address first, so that nothing is ever sent to an address nobody vouched for, then PKCE.
func check(ctx context.Context, clients Checker, req Request) (oauth.Client, *url.URL, error) {
	client, err := clients.Check(ctx, req.ClientID, req.RedirectURI)
	if err != nil {
		return oauth.Client{}, nil, err
	}
	back, err := url.Parse(req.RedirectURI)
	if err != nil {
		return oauth.Client{}, nil, oauth.ErrUnknownRedirect
	}
	if err := checkPKCE(req); err != nil {
		return oauth.Client{}, nil, err
	}
	return client, back, nil
}

// Read answers what the consent page shows the user.
func Read(ctx context.Context, conn db.DBTX, clients Checker, userID pgtype.UUID, req Request,
	now time.Time) (Consent, error) {
	client, back, err := check(ctx, clients, req)
	if err != nil {
		return Consent{}, err
	}
	name, err := db.New(conn).UserDisplayName(ctx, userID)
	if err != nil {
		return Consent{}, fmt.Errorf("claude: the user: %w", err)
	}
	orgs, err := organisations(ctx, conn, userID, now)
	if err != nil {
		return Consent{}, err
	}
	return Consent{Application: client.Name, ReturnHost: back.Host, UserName: name, Organisations: orgs}, nil
}

// returnTo is the return address with the parameters added to its query.
func returnTo(back *url.URL, params map[string]string) string {
	u := *back
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// Cancel answers where the browser returns after Cancel: the application's return address with
// access_denied and the state. Nothing is written.
func Cancel(ctx context.Context, clients Checker, clientID, redirectURI, state string) (string, error) {
	if _, err := clients.Check(ctx, clientID, redirectURI); err != nil {
		return "", err
	}
	back, err := url.Parse(redirectURI)
	if err != nil {
		return "", oauth.ErrUnknownRedirect
	}
	return returnTo(back, map[string]string{"error": "access_denied", "state": state}), nil
}

// newCode returns a one-time code and the hash it is stored as.
func newCode() (code, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("claude: a code: %w", err)
	}
	code = base64.RawURLEncoding.EncodeToString(b)
	return code, HashCode(code), nil
}

// HashCode is how a code is stored: SHA-256, hex.
func HashCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// Allow connects the application: in one transaction it revokes the user's earlier connections of
// the same application, creates the connection, which reads the organisations where the user holds
// claude now and expires with its code, and the code itself, stored as a hash, which lives a
// minute. Connecting is recorded once for each organisation; each connection it replaced is
// recorded as disconnected the same way. It answers where the browser returns: the return address
// with the code and the state.
func Allow(ctx context.Context, conn audit.Beginner, clients Checker, userID pgtype.UUID, req Request,
	requestID string, now time.Time) (string, error) {
	client, back, err := check(ctx, clients, req)
	if err != nil {
		return "", err
	}
	code, hash, err := newCode()
	if err != nil {
		return "", err
	}
	expires := now.Add(CodeLifetime)
	ts := pgtype.Timestamptz{Time: now, Valid: true}
	op := audit.Operation{
		Action:    ActionAllow,
		UserID:    userID,
		Actor:     audit.Actor{Kind: audit.ActorUser},
		RequestID: requestID,
		// The challenge and the state are not recorded: they belong to one sign-in, not to the log.
		Request: map[string]any{"client_id": req.ClientID, "redirect_uri": req.RedirectURI},
	}
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		orgs, err := organisations(ctx, tx, userID, now)
		if err != nil {
			return err
		}
		if len(orgs) == 0 {
			return ErrNothingToAllow
		}
		employees := map[pgtype.UUID]pgtype.UUID{}
		in := make([]audit.In, 0, len(orgs))
		ids := make([]pgtype.UUID, 0, len(orgs))
		for _, o := range orgs {
			employees[o.ID] = o.EmployeeID
			in = append(in, audit.In{OrgID: o.ID, EmployeeID: o.EmployeeID})
			ids = append(ids, o.ID)
		}

		if err := replace(ctx, q, change, op, userID, req.ClientID, employees, ts); err != nil {
			return err
		}

		id, err := q.InsertConnection(ctx, db.InsertConnectionParams{UserID: userID, ClientID: client.ID,
			ClientName: client.Name, ExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true}, Now: ts})
		if err != nil {
			return fmt.Errorf("claude: create the connection: %w", err)
		}
		for _, o := range orgs {
			if err := q.InsertConnectionOrganisation(ctx, db.InsertConnectionOrganisationParams{
				ConnectionID: id, OrgID: o.ID, Now: ts}); err != nil {
				return fmt.Errorf("claude: open %s to the connection: %w", o.Name, err)
			}
		}
		if err := q.InsertAuthorisationCode(ctx, db.InsertAuthorisationCodeParams{CodeHash: hash,
			ConnectionID: id, RedirectUri: req.RedirectURI, CodeChallenge: req.CodeChallenge,
			ExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true}}); err != nil {
			return fmt.Errorf("claude: store the code: %w", err)
		}
		change.Target("connections", id)
		change.Created("connections", id, audit.Fields{"user_id": userID, "client_id": client.ID,
			"client_name": client.Name, "expires_at": expires, "organisations": ids})
		change.Each(in)
		return nil
	})
	if err != nil {
		return "", err
	}
	return returnTo(back, map[string]string{"code": code, "state": req.State}), nil
}

// replace revokes the user's connections of the application that have not ended, each recorded as
// disconnected once for each organisation it read.
func replace(ctx context.Context, q *db.Queries, change *audit.Change, op audit.Operation,
	userID pgtype.UUID, clientID string, employees map[pgtype.UUID]pgtype.UUID, now pgtype.Timestamptz) error {
	earlier, err := q.LiveConnectionsOfClient(ctx, db.LiveConnectionsOfClientParams{UserID: userID,
		ClientID: clientID, Now: now})
	if err != nil {
		return fmt.Errorf("claude: earlier connections: %w", err)
	}
	for _, id := range earlier {
		ended := change.Then(audit.Operation{Action: ActionDisconnected, UserID: userID, Actor: op.Actor,
			RequestID: op.RequestID, Request: op.Request})
		if err := end(ctx, q, ended, id, userID, employees, now); err != nil {
			return err
		}
	}
	return nil
}

// end revokes a connection and describes it in change, recorded once for each organisation it read
// with the employee the user is there: from employees, else the one they were, if any.
func end(ctx context.Context, q *db.Queries, change *audit.Change, id, userID pgtype.UUID,
	employees map[pgtype.UUID]pgtype.UUID, now pgtype.Timestamptz) error {
	if err := q.RevokeConnection(ctx, db.RevokeConnectionParams{ID: id, Now: now}); err != nil {
		return fmt.Errorf("claude: revoke a connection: %w", err)
	}
	orgIDs, err := q.OrganisationsOfConnection(ctx, id)
	if err != nil {
		return fmt.Errorf("claude: organisations of a connection: %w", err)
	}
	in := make([]audit.In, 0, len(orgIDs))
	for _, orgID := range orgIDs {
		employee, ok := employees[orgID]
		if !ok {
			employee, err = q.EmployeeOfUser(ctx, db.EmployeeOfUserParams{OrgID: orgID, UserID: userID})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("claude: the employee: %w", err)
			}
		}
		in = append(in, audit.In{OrgID: orgID, EmployeeID: employee})
	}
	change.Target("connections", id)
	if err := change.Updated("connections", id, audit.Fields{"revoked_at": nil},
		audit.Fields{"revoked_at": now.Time}); err != nil {
		return err
	}
	// A connection every organisation was closed to on employees' cards reads nothing: its end is
	// still recorded, once, with no organisation.
	if len(in) > 0 {
		change.Each(in)
	}
	return nil
}
