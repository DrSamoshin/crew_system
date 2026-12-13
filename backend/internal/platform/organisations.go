package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Organisation is one organisation as the platform's list shows it.
type Organisation struct {
	ID        pgtype.UUID
	Name      string
	CreatedAt time.Time
	Active    bool
	Employees int64
}

// ErrNoChange is returned when an organisation already is what was asked: active or deactivated.
var ErrNoChange = errors.New("platform: the organisation already is so")

// The operationIds of deactivating and reactivating, recorded as their actions.
const (
	ActionDeactivateOrganisation = "deactivateOrganisation"
	ActionReactivateOrganisation = "reactivateOrganisation"
)

// ListOrganisations lists every organisation of the platform matching the search, with its
// status and number of employees on the day. It needs platform.orgs.view.
func ListOrganisations(ctx context.Context, conn db.DBTX, s *access.Subject, search string,
	day time.Time) ([]Organisation, error) {
	if _, err := s.Can(access.PlatformOrgsView, access.PlatformResource{}); err != nil {
		return nil, err
	}
	rows, err := db.New(conn).PlatformOrganisations(ctx, db.PlatformOrganisationsParams{
		Search: access.EscapeLike(strings.TrimSpace(search)),
		Day:    pgtype.Date{Time: day, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("platform: list organisations: %w", err)
	}
	out := make([]Organisation, 0, len(rows))
	for _, r := range rows {
		out = append(out, Organisation{ID: r.ID, Name: r.Name, CreatedAt: r.CreatedAt.Time,
			Active: r.IsActive, Employees: r.Employees})
	}
	return out, nil
}

// SetOrganisationActive deactivates (active false) or reactivates an organisation. Nothing is
// removed either way: a deactivated organisation disappears for its employees and comes back
// as it was. It needs platform.orgs.edit and is recorded.
// See docs/operations/organisation/organisations.md#rules.
func SetOrganisationActive(ctx context.Context, conn audit.Beginner, s *access.Subject,
	orgID pgtype.UUID, active bool, now time.Time) error {
	g, err := s.Can(access.PlatformOrgsEdit, access.PlatformResource{})
	if err != nil {
		return err
	}
	action := ActionDeactivateOrganisation
	if active {
		action = ActionReactivateOrganisation
	}
	op := audit.Operation{Action: action, OrgID: orgID, UserID: s.UserID, Actor: s.Actor(g)}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		o, err := q.OrganisationForUpdate(ctx, orgID)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("platform: find the organisation: %w", err)
		}
		if o.IsActive == active {
			return ErrNoChange
		}
		if err := q.SetOrganisationActive(ctx, db.SetOrganisationActiveParams{
			ID: orgID, IsActive: active, UpdatedAt: pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return fmt.Errorf("platform: change the organisation: %w", err)
		}
		change.Target("organisations", orgID)
		return change.Updated("organisations", orgID, audit.Fields{"is_active": o.IsActive},
			audit.Fields{"is_active": active})
	})
}
