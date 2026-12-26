package claude

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ActionDisconnectMine is the operationId of the user disconnecting their own Claude.
const ActionDisconnectMine = "disconnectMyClaude"

// Connection is one of the user's live connections, as My Claude shows it.
type Connection struct {
	ID          pgtype.UUID
	Application string
	Since       time.Time
	LastUsedAt  *time.Time
	// Organisations are those it reads.
	Organisations []Organisation
}

// Mine lists the user's live connections — exchanged, neither revoked nor expired — with the
// organisations each reads. It is read by whoever holds claude in some organisation; otherwise it
// is access.ErrNotFound. See docs/web/claude.md#my-claude.
func Mine(ctx context.Context, conn db.DBTX, userID pgtype.UUID, now time.Time) ([]Connection, error) {
	held, err := organisations(ctx, conn, userID, now)
	if err != nil {
		return nil, err
	}
	if len(held) == 0 {
		return nil, access.ErrNotFound
	}
	q := db.New(conn)
	rows, err := q.LiveConnectionsOfUser(ctx, db.LiveConnectionsOfUserParams{UserID: userID,
		Now: pgtype.Timestamptz{Time: now, Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("claude: my connections: %w", err)
	}
	out := make([]Connection, 0, len(rows))
	ids := make([]pgtype.UUID, 0, len(rows))
	index := map[pgtype.UUID]int{}
	for _, r := range rows {
		c := Connection{ID: r.ID, Application: r.ClientName, Since: r.CreatedAt.Time, Organisations: []Organisation{}}
		if r.LastUsedAt.Valid {
			t := r.LastUsedAt.Time
			c.LastUsedAt = &t
		}
		index[r.ID] = len(out)
		out = append(out, c)
		ids = append(ids, r.ID)
	}
	if len(ids) == 0 {
		return out, nil
	}
	orgs, err := q.OrganisationNamesOfConnections(ctx, db.OrganisationNamesOfConnectionsParams{Ids: ids,
		UserID: userID, Day: pgtype.Date{Time: now.UTC(), Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("claude: organisations of my connections: %w", err)
	}
	for _, o := range orgs {
		i := index[o.ConnectionID]
		out[i].Organisations = append(out[i].Organisations, Organisation{ID: o.ID, Name: o.Name})
	}
	return out, nil
}

// DisconnectMine revokes one of the user's connections: the next question is refused. It is
// recorded once for each organisation it read. Another user's connection, or one that has ended,
// is access.ErrNotFound. See docs/operations/access/claude.md#disconnecting.
func DisconnectMine(ctx context.Context, conn audit.Beginner, userID, connectionID pgtype.UUID, requestID string,
	now time.Time) error {
	ts := pgtype.Timestamptz{Time: now, Valid: true}
	op := audit.Operation{Action: ActionDisconnectMine, UserID: userID, Actor: audit.Actor{Kind: audit.ActorUser},
		RequestID: requestID, Request: map[string]any{"connection_id": connectionID}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := q.LiveConnectionOfUser(ctx, db.LiveConnectionOfUserParams{ID: connectionID, UserID: userID,
			Now: ts}); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		} else if err != nil {
			return fmt.Errorf("claude: the connection: %w", err)
		}
		return end(ctx, q, change, connectionID, userID, nil, ts)
	})
}
