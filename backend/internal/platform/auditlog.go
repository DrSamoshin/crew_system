package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ActionListAuditRecords is the operationId of reading the log, recorded as its action: reading
// the log crosses the tenant boundary like any other administrator action.
const ActionListAuditRecords = "listAuditRecords"

// The number of records a read returns when no limit is given, and at most.
const (
	DefaultAuditLimit = 100
	MaxAuditLimit     = 500
)

// ErrAuditLimit is returned for a limit outside 1 to MaxAuditLimit.
var ErrAuditLimit = fmt.Errorf("platform: the limit must be 1 to %d", MaxAuditLimit)

// AuditFilter narrows a read of the log. A zero field matches everything; the period is From
// (inclusive) to To (exclusive). A zero Limit means DefaultAuditLimit.
type AuditFilter struct {
	OrgID      pgtype.UUID
	UserID     pgtype.UUID
	Action     string
	TargetType string
	TargetID   pgtype.UUID
	From, To   time.Time
	Limit      int
}

// AuditPayload is everything about a record that is not a column: who acted, at which point,
// what was asked for, and the changed rows before and after, keyed by <table>/<id>.
// See docs/operations/access/audit.md#the-payload.
type AuditPayload struct {
	Actor     map[string]any            `json:"actor"`
	PointID   pgtype.UUID               `json:"point_id"`
	RequestID string                    `json:"request_id"`
	Request   any                       `json:"request"`
	Before    map[string]map[string]any `json:"before"`
	After     map[string]map[string]any `json:"after"`
}

// AuditRecord is one record of the log as an administrator reads it.
type AuditRecord struct {
	ID         pgtype.UUID
	OccurredAt time.Time
	OrgID      pgtype.UUID
	UserID     pgtype.UUID
	Action     string
	TargetType string
	TargetID   pgtype.UUID
	Payload    AuditPayload
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: !t.IsZero()}
}

// ListAuditRecords reads the log of every organisation with the filter, newest first. Only
// platform.audit.view reads it — no organisation role does, the owner's included — and the read
// is itself recorded, as a platform action.
// See docs/operations/access/audit.md#who-reads-it and docs/web/platform.md#audit-log.
func ListAuditRecords(ctx context.Context, conn audit.Beginner, s *access.Subject,
	f AuditFilter) ([]AuditRecord, error) {
	g, err := s.Can(access.PlatformAuditView, access.PlatformResource{})
	if err != nil {
		return nil, err
	}
	// What was asked for is recorded, before the default limit is filled in. Reading the log is
	// a platform action, whichever organisation it is filtered by: the filter is in the request.
	op := audit.Operation{Action: ActionListAuditRecords, UserID: s.UserID, Actor: s.Actor(g),
		Request: auditRequest(f)}
	if f.Limit == 0 {
		f.Limit = DefaultAuditLimit
	}
	if f.Limit < 1 || f.Limit > MaxAuditLimit {
		return nil, ErrAuditLimit
	}
	var out []AuditRecord
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, _ *audit.Change) error {
		rows, err := db.New(tx).AuditRecords(ctx, db.AuditRecordsParams{
			OrgID:      f.OrgID,
			UserID:     f.UserID,
			Action:     text(f.Action),
			TargetType: text(f.TargetType),
			TargetID:   f.TargetID,
			PeriodFrom: timestamp(f.From),
			PeriodTo:   timestamp(f.To),
			RowLimit:   int32(f.Limit), //nolint:gosec // checked to be 1 to MaxAuditLimit above
		})
		if err != nil {
			return fmt.Errorf("platform: read the audit log: %w", err)
		}
		out = make([]AuditRecord, 0, len(rows))
		for _, r := range rows {
			rec := AuditRecord{ID: r.ID, OccurredAt: r.OccurredAt.Time, OrgID: r.OrgID,
				UserID: r.UserID, Action: r.Action, TargetType: r.TargetType.String,
				TargetID: r.TargetID}
			if err := json.Unmarshal(r.Payload, &rec.Payload); err != nil {
				return fmt.Errorf("platform: read the payload of %s: %w", r.ID, err)
			}
			out = append(out, rec)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// auditRequest is the filter as the record of the read keeps it: what was asked for.
func auditRequest(f AuditFilter) map[string]any {
	req := map[string]any{}
	if f.Limit != 0 {
		req["limit"] = f.Limit
	}
	if f.OrgID.Valid {
		req["org_id"] = f.OrgID
	}
	if f.UserID.Valid {
		req["user_id"] = f.UserID
	}
	if f.Action != "" {
		req["action"] = f.Action
	}
	if f.TargetType != "" {
		req["target_type"] = f.TargetType
	}
	if f.TargetID.Valid {
		req["target_id"] = f.TargetID
	}
	if !f.From.IsZero() {
		req["from"] = f.From
	}
	if !f.To.IsZero() {
		req["to"] = f.To
	}
	return req
}

// AuditActor is a user who has records in the log.
type AuditActor struct {
	ID   pgtype.UUID
	Name string
}

// ListAuditActors lists who acted in the log: the users with at least one record, within the
// organisation when one is given, by name — the list the log's "who acted" filter chooses from.
// Only platform.audit.view reads it. It is a list of users, not a reading of the log's records,
// so it is not recorded. See docs/operations/access/audit.md#audit_records and
// docs/web/platform.md#audit-log.
func ListAuditActors(ctx context.Context, conn db.DBTX, s *access.Subject, orgID pgtype.UUID) ([]AuditActor, error) {
	if _, err := s.Can(access.PlatformAuditView, access.PlatformResource{}); err != nil {
		return nil, err
	}
	rows, err := db.New(conn).AuditActors(ctx, orgID)
	if err != nil {
		return nil, fmt.Errorf("platform: list who acted: %w", err)
	}
	out := make([]AuditActor, 0, len(rows))
	for _, r := range rows {
		out = append(out, AuditActor{ID: r.ID, Name: r.DisplayName})
	}
	return out, nil
}

// ListAuditActions lists the actions in the log: each operationId or system command with at least
// one record, within the organisation when one is given, once and in alphabetical order — the list
// the log's action filter chooses from. Only platform.audit.view reads it. It is a list of actions,
// not a reading of the log's records, so it is not recorded. See
// docs/operations/access/audit.md#audit_records and docs/web/platform.md#audit-log.
func ListAuditActions(ctx context.Context, conn db.DBTX, s *access.Subject, orgID pgtype.UUID) ([]string, error) {
	if _, err := s.Can(access.PlatformAuditView, access.PlatformResource{}); err != nil {
		return nil, err
	}
	actions, err := db.New(conn).AuditActions(ctx, orgID)
	if err != nil {
		return nil, fmt.Errorf("platform: list actions: %w", err)
	}
	if actions == nil {
		actions = []string{}
	}
	return actions, nil
}
