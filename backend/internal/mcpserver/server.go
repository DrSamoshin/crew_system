// Package mcpserver is the MCP server inside the application, at /mcp: Claude asks about the
// organisation in plain words, under the user's rights. Every request carries a connection's access
// token, issued for /mcp; the connection is checked and the organisations open to it are loaded on
// every request, so a right taken away or a disconnection works from the next question. It only
// reads: every tool is marked read-only, none changes anything, and a question writes no audit
// record. It is behind the claude flag: the server mounts it only while the flag is on.
//
// Built with the official Go SDK, github.com/modelcontextprotocol/go-sdk.
// See docs/operations/access/claude.md.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Verifier checks a connection's access token; *token.Signer is one.
type Verifier interface {
	Connection(raw, audience string, now time.Time) (userID, connectionID string, err error)
}

// Config is what the MCP server needs.
type Config struct {
	Pool     db.DBTX
	Tokens   Verifier
	Audience string
	// ResourceMetadata is the address of the protected-resource metadata, named in every 401.
	ResourceMetadata string
	Now              func() time.Time
	Version          string
	// Reader answers the reading tools: the same code as the API's endpoints.
	Reader Reader
}

// Identity is who asks: the user and the connection their token names.
type Identity struct {
	UserID       pgtype.UUID
	ConnectionID pgtype.UUID
}

// Refusals of a request, as sentences Claude can explain to the user.
const (
	sentenceNotConnected = "Crew System is not connected. Connect Claude to Crew System to ask about your organisation."
	sentenceEnded        = "This connection to Crew System has ended. Connect Claude to Crew System again."
)

// Handler is /mcp: it authenticates every request, then serves the MCP protocol, stateless, one
// server per request bound to who asks.
func Handler(cfg Config) http.Handler {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	mcpHandler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		id, ok := r.Context().Value(identityKey{}).(Identity)
		if !ok {
			return nil
		}
		return newServer(cfg, id)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, sentence, err := authenticate(r, cfg)
		if err != nil {
			slog.ErrorContext(r.Context(), "mcp: authenticate", "error", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "server_error",
				"error_description": "Something went wrong in Crew System. Try again."})
			return
		}
		if sentence != "" {
			unauthorised(w, cfg, sentence)
			return
		}
		mcpHandler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, id)))
	})
}

type identityKey struct{}

// unauthorised answers 401 with the address of the protected-resource metadata, where Claude finds
// the authorisation server, and the sentence that says why.
func unauthorised(w http.ResponseWriter, cfg Config, sentence string) {
	challenge := `Bearer resource_metadata="` + cfg.ResourceMetadata + `"`
	if sentence == sentenceEnded {
		challenge += `, error="invalid_token", error_description="` + sentence + `"`
	}
	w.Header().Set("WWW-Authenticate", challenge)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_token", "error_description": sentence})
}

func parseUUID(s string) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		return pgtype.UUID{}, false
	}
	return id, true
}

// authenticate checks the token — issued for /mcp, naming a connection — and the connection: the
// user's, exchanged, neither revoked nor expired. A served request updates last_used_at. It returns
// the sentence of a refusal, or an error for a failure.
func authenticate(r *http.Request, cfg Config) (Identity, string, error) {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || raw == "" {
		return Identity{}, sentenceNotConnected, nil
	}
	now := cfg.Now()
	user, conn, err := cfg.Tokens.Connection(raw, cfg.Audience, now)
	if err != nil {
		return Identity{}, sentenceEnded, nil
	}
	userID, okUser := parseUUID(user)
	connID, okConn := parseUUID(conn)
	if !okUser || !okConn {
		return Identity{}, sentenceEnded, nil
	}
	q := db.New(cfg.Pool)
	c, err := q.ConnectionForRequest(r.Context(), connID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Identity{}, sentenceEnded, nil
	}
	if err != nil {
		return Identity{}, "", fmt.Errorf("mcp: the connection: %w", err)
	}
	if c.UserID != userID || c.RevokedAt.Valid || !c.RefreshHash.Valid || !now.Before(c.ExpiresAt.Time) {
		return Identity{}, sentenceEnded, nil
	}
	if err := q.TouchConnection(r.Context(), db.TouchConnectionParams{Now: pgtype.Timestamptz{Time: now, Valid: true},
		ID: connID}); err != nil {
		return Identity{}, "", fmt.Errorf("mcp: last used: %w", err)
	}
	return Identity{UserID: userID, ConnectionID: connID}, "", nil
}

// Organisation is one organisation open to the connection.
type Organisation struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Open returns the organisations open to the connection now: those it reads where the user holds
// claude now. Any other is not there, not even by name.
func Open(ctx context.Context, conn db.DBTX, id Identity, now time.Time) ([]Organisation, error) {
	rows, err := db.New(conn).OpenOrganisationsOfConnection(ctx, db.OpenOrganisationsOfConnectionParams{
		UserID: id.UserID, Day: pgtype.Date{Time: now.UTC(), Valid: true}, ConnectionID: id.ConnectionID,
	})
	if err != nil {
		return nil, fmt.Errorf("mcp: open organisations: %w", err)
	}
	out := make([]Organisation, 0, len(rows))
	for _, r := range rows {
		b := r.ID.Bytes
		out = append(out, Organisation{ID: fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]),
			Name: r.Name})
	}
	return out, nil
}

// readOnly marks a tool read-only: it changes nothing, and asking again has no other effect.
func readOnly(title string) *mcp.ToolAnnotations {
	closed := false
	return &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closed}
}

// Refuse is a tool's refusal: a sentence Claude can explain, not only a code.
func Refuse(sentence string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: sentence}}}
}

// failed is a tool's failure, logged; Claude is told a sentence.
func failed(ctx context.Context, err error) *mcp.CallToolResult {
	slog.ErrorContext(ctx, "mcp: tool failed", "error", err)
	return Refuse("Something went wrong in Crew System. Try again.")
}

// Organisations is the answer of list_organisations.
type Organisations struct {
	Organisations []Organisation `json:"organisations"`
}

// newServer is the MCP server for one request, bound to who asks.
func newServer(cfg Config, id Identity) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "crew-system", Title: "Crew System", Version: cfg.Version}, nil)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_organisations",
		Description: "The organisations open to this connection: those where the user holds the Claude right.",
		Annotations: readOnly("Organisations"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, Organisations, error) {
		orgs, err := Open(ctx, cfg.Pool, id, cfg.Now())
		if err != nil {
			return failed(ctx, err), Organisations{}, nil
		}
		if len(orgs) == 0 {
			return Refuse("No organisation is open to Claude: you do not hold the Claude right in any organisation " +
				"this connection reads. Ask the owner for the right; for an organisation this connection does not " +
				"read yet, connect Claude again once you hold it."), Organisations{}, nil
		}
		return nil, Organisations{Organisations: orgs}, nil
	})
	addReadingTools(s, cfg, id)
	addMoneyTools(s, cfg, id)
	return s
}
