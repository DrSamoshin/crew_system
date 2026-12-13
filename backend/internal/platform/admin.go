// Package platform holds what belongs to the platform above every organisation: its roles,
// Base and Administrator, and who holds them.
//
// See docs/operations/access/rights-and-roles.md#the-platform.
package platform

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The platform roles of the product, seeded with the installation.
const (
	RoleBase          = "Base"
	RoleAdministrator = "Administrator"
)

// ActionAdminGrant is the name of the command that grants the first Administrator, recorded as
// the action of its audit record.
const ActionAdminGrant = "admin grant"

var (
	// ErrNoUser is returned when the user has not signed in yet, so does not exist.
	ErrNoUser = errors.New("no such user: they must sign in once first")
	// ErrAdministratorExists is returned once an Administrator exists: the command grants only
	// the first one, and every later one is appointed by an administrator.
	ErrAdministratorExists = errors.New("an Administrator already exists: " +
		"later ones are appointed by an administrator")
)

// GrantAdministrator gives an existing user the Administrator role, as a system action recorded
// in the audit log. It is the one-time setup of the first Administrator, after the owner has
// signed in once, and is refused once any Administrator exists: every later one is appointed by
// an administrator.
//
// See docs/deployment.md#one-time-setup.
func GrantAdministrator(ctx context.Context, conn audit.Beginner, userID pgtype.UUID) error {
	op := audit.Operation{
		Action: ActionAdminGrant,
		Actor:  audit.Actor{Kind: audit.ActorSystem},
		Request: map[string]any{
			"user_id": userID,
		},
	}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		exists, err := q.UserExists(ctx, userID)
		if err != nil {
			return fmt.Errorf("find user: %w", err)
		}
		if !exists {
			return ErrNoUser
		}
		holders, err := q.PlatformRoleHolders(ctx, RoleAdministrator)
		if err != nil {
			return fmt.Errorf("count Administrators: %w", err)
		}
		if holders > 0 {
			return ErrAdministratorExists
		}
		roleID, err := q.PlatformRoleID(ctx, RoleAdministrator)
		if err != nil {
			return fmt.Errorf("find the Administrator role: %w", err)
		}
		n, err := q.InsertPlatformAssignment(ctx, db.InsertPlatformAssignmentParams{
			UserID: userID,
			RoleID: roleID,
		})
		if err != nil {
			return fmt.Errorf("grant Administrator: %w", err)
		}
		if n == 0 {
			return ErrAdministratorExists
		}
		change.Target("users", userID)
		// platform_assignments has no id of its own: the row is keyed by its user, and its
		// role is in the fields.
		change.Created("platform_assignments", userID, audit.Fields{
			"user_id": userID,
			"role_id": roleID,
		})
		return nil
	})
}
