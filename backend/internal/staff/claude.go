package staff

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ActionDisconnectEmployeeClaude is the operationId of closing the organisation to an employee's
// Claude.
const ActionDisconnectEmployeeClaude = "disconnectEmployeeClaude"

// ActionClaudeDisconnected is claude.ActionDisconnected: a connection that ends without anyone
// disconnecting it, here one left with no organisation. staff does not import claude, whose tests
// import staff.
const ActionClaudeDisconnected = "claudeDisconnected"

// EmployeeClaude is the block on an employee's card while their Claude reads this organisation:
// one block however many applications, the earliest since and the latest last used.
type EmployeeClaude struct {
	Since      time.Time
	LastUsedAt *time.Time
}

// GetEmployeeClaude answers the block on the card, with staff.view in a scope of the employee as
// the card itself, or nil while no live connection of the employee reads this organisation.
// See docs/web/claude.md#on-an-employees-card.
func GetEmployeeClaude(ctx context.Context, conn db.DBTX, s *access.Subject, employeeID pgtype.UUID,
	now time.Time) (*EmployeeClaude, error) {
	sc, _, err := scopeOf(s, access.OrgStaffView, access.PointStaffView)
	if err != nil {
		return nil, err
	}
	q := db.New(conn)
	e, err := reachEmployee(ctx, q, s, sc, employeeID, now)
	if err != nil {
		return nil, err
	}
	if !e.UserID.Valid {
		return nil, nil
	}
	row, err := q.EmployeeClaude(ctx, db.EmployeeClaudeParams{OrgID: s.OrgID, UserID: e.UserID,
		Now: pgtype.Timestamptz{Time: now, Valid: true}, Day: pgtype.Date{Time: now.UTC(), Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("staff: the employee's Claude: %w", err)
	}
	if row.Connections == 0 {
		return nil, nil
	}
	out := &EmployeeClaude{Since: row.Since.Time}
	if row.LastUsedAt.Valid {
		t := row.LastUsedAt.Time
		out.LastUsedAt = &t
	}
	return out, nil
}

// DisconnectEmployeeClaude closes this organisation to every connection of the employee, the Claude
// application and Claude Code alike, with staff.edit in a scope of the employee; the connections
// stay for their other organisations. One record, this organisation's. A connection left with no
// organisation is revoked, recorded as claudeDisconnected in this organisation, the last it read.
// With no connection reading it, it is access.ErrNotFound. See docs/operations/access/claude.md#disconnecting.
func DisconnectEmployeeClaude(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID pgtype.UUID,
	now time.Time) error {
	sc, grant, err := scopeOf(s, access.OrgStaffEdit, access.PointStaffEdit)
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDisconnectEmployeeClaude, OrgID: s.OrgID, UserID: s.UserID,
		Actor: s.Actor(grant), Request: map[string]any{"employee_id": employeeID}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		e, err := reachEmployee(ctx, q, s, sc, employeeID, now)
		if err != nil {
			return err
		}
		if !e.UserID.Valid {
			return access.ErrNotFound
		}
		ids, err := q.ConnectionsOfUserReadingOrg(ctx, db.ConnectionsOfUserReadingOrgParams{OrgID: s.OrgID,
			UserID: e.UserID, Now: pgtype.Timestamptz{Time: now, Valid: true}})
		if err != nil {
			return fmt.Errorf("staff: the employee's connections: %w", err)
		}
		if len(ids) == 0 {
			return access.ErrNotFound
		}
		change.Target("employees", employeeID)
		for _, id := range ids {
			before, err := q.OrganisationsOfConnection(ctx, id)
			if err != nil {
				return fmt.Errorf("staff: organisations of a connection: %w", err)
			}
			if err := q.RemoveConnectionOrganisation(ctx, db.RemoveConnectionOrganisationParams{ConnectionID: id,
				OrgID: s.OrgID}); err != nil {
				return fmt.Errorf("staff: close the organisation to a connection: %w", err)
			}
			after := make([]pgtype.UUID, 0, len(before))
			for _, o := range before {
				if o != s.OrgID {
					after = append(after, o)
				}
			}
			if err := change.Updated("connections", id, audit.Fields{"organisations": before},
				audit.Fields{"organisations": after}); err != nil {
				return err
			}
			if len(after) == 0 {
				if err := endEmpty(ctx, q, change, op, id, now); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// endEmpty revokes a connection that reads no organisation any more, recorded as disconnected in the
// organisation it was closed in. The record carries whoever closed it, as the others carry the user
// whose act ended the connection (connecting again, a token used twice).
// See docs/operations/access/claude.md#disconnecting.
func endEmpty(ctx context.Context, q *db.Queries, change *audit.Change, op audit.Operation, id pgtype.UUID,
	now time.Time) error {
	at := pgtype.Timestamptz{Time: now, Valid: true}
	if err := q.RevokeConnection(ctx, db.RevokeConnectionParams{ID: id, Now: at}); err != nil {
		return fmt.Errorf("staff: revoke a connection that reads nothing: %w", err)
	}
	ended := change.Then(audit.Operation{Action: ActionClaudeDisconnected, OrgID: op.OrgID, UserID: op.UserID,
		Actor: op.Actor, RequestID: op.RequestID, Request: op.Request})
	ended.Target("connections", id)
	return ended.Updated("connections", id, audit.Fields{"revoked_at": nil}, audit.Fields{"revoked_at": now})
}
