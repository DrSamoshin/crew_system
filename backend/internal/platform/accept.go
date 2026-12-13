package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// DefaultVacationDays is the vacation norm a new organisation starts with: 24 calendar days a
// year, changed later like any other value. See docs/operations/organisation/organisations.md.
const DefaultVacationDays = 24

// ActionAcceptRegistrationInvitation is the operationId of accepting, recorded as its action.
const ActionAcceptRegistrationInvitation = "acceptRegistrationInvitation"

// maxOrganisationName is the length of organisations.name.
const maxOrganisationName = 100

// ErrInvitationUnusable is returned, inside an UnusableError, for an invitation that is
// expired, used or revoked.
var ErrInvitationUnusable = errors.New("platform: the invitation cannot be used")

// UnusableError says why an invitation was refused: its status when it was read.
type UnusableError struct{ Status string }

func (e UnusableError) Error() string { return ErrInvitationUnusable.Error() + ": " + e.Status }

// Unwrap lets errors.Is find ErrInvitationUnusable.
func (e UnusableError) Unwrap() error { return ErrInvitationUnusable }

var (
	// ErrOrganisationName is returned for an empty or too long name.
	ErrOrganisationName = errors.New("platform: the organisation needs a name of 1 to 100 characters")
)

// RegistrationInvitationStatus is what the code of an invitation says before signing in: valid,
// or why it cannot be used. An unknown code is not found.
func RegistrationInvitationStatus(ctx context.Context, conn db.DBTX, code string, now time.Time) (string, error) {
	row, err := db.New(conn).RegistrationInvitationByCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", access.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("platform: find the invitation: %w", err)
	}
	return status(row.UsedAt, row.RevokedAt, row.ExpiresAt.Time, now), nil
}

// AcceptRegistrationInvitation creates, in one transaction, the organisation with its Owner role
// (every org.* and point.* right), an employee linked to the accepting user holding Owner from
// today, and the organisation's first vacation norm; the invitation is marked used with the
// organisation it created. One audit record holds every row created.
// See docs/operations/access/employees.md#the-owner-is-an-employee.
func AcceptRegistrationInvitation(ctx context.Context, conn audit.Beginner, userID pgtype.UUID,
	code, name string, now time.Time) (pgtype.UUID, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxOrganisationName {
		return pgtype.UUID{}, ErrOrganisationName
	}
	ts := pgtype.Timestamptz{Time: now, Valid: true}
	// An organisation has no timezone (organisations.md#no-timezone-here): its first day is the
	// UTC day it is created.
	today := pgtype.Date{Time: now.UTC(), Valid: true}
	var orgID pgtype.UUID
	op := audit.Operation{
		Action:  ActionAcceptRegistrationInvitation,
		UserID:  userID,
		Actor:   audit.Actor{Kind: audit.ActorUser},
		Request: map[string]any{"name": name},
	}
	err := audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		inv, err := q.RegistrationInvitationByCodeForUpdate(ctx, code)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("platform: find the invitation: %w", err)
		}
		if st := status(inv.UsedAt, inv.RevokedAt, inv.ExpiresAt.Time, now); st != StatusValid {
			return UnusableError{Status: st}
		}

		orgID, err = q.InsertOrganisation(ctx, db.InsertOrganisationParams{Name: name, Now: ts})
		if err != nil {
			return fmt.Errorf("platform: create the organisation: %w", err)
		}
		change.Created("organisations", orgID, audit.Fields{"name": name, "is_active": true})

		roleID, err := q.InsertOwnerRole(ctx, db.InsertOwnerRoleParams{OrgID: orgID, Now: ts})
		if err != nil {
			return fmt.Errorf("platform: create the Owner role: %w", err)
		}
		change.Created("roles", roleID, audit.Fields{"level": "org", "org_id": orgID, "name": "Owner",
			"is_owner": true})
		for _, r := range access.OwnerRights() {
			rightID, err := q.InsertRoleRight(ctx, db.InsertRoleRightParams{RoleID: roleID, Right: string(r)})
			if err != nil {
				return fmt.Errorf("platform: give Owner %s: %w", r, err)
			}
			change.Created("role_rights", rightID, audit.Fields{"role_id": roleID, "right": string(r)})
		}

		displayName, err := q.UserDisplayName(ctx, userID)
		if err != nil {
			return fmt.Errorf("platform: find the user: %w", err)
		}
		employeeID, err := q.InsertFounder(ctx, db.InsertFounderParams{OrgID: orgID, UserID: userID,
			DisplayName: displayName, Now: ts})
		if err != nil {
			return fmt.Errorf("platform: create the owner's employee: %w", err)
		}
		change.ActedAs(employeeID)
		change.Created("employees", employeeID, audit.Fields{"org_id": orgID, "user_id": userID,
			"display_name": displayName})

		employeeRoleID, err := q.InsertFounderRole(ctx, db.InsertFounderRoleParams{EmployeeID: employeeID,
			RoleID: roleID, StartsOn: today, Now: ts})
		if err != nil {
			return fmt.Errorf("platform: give the owner Owner: %w", err)
		}
		change.Created("employee_roles", employeeRoleID, audit.Fields{"employee_id": employeeID,
			"role_id": roleID, "starts_on": today.Time.Format(time.DateOnly)})

		normID, err := q.InsertFirstVacationNorm(ctx, db.InsertFirstVacationNormParams{OrgID: orgID,
			DaysPerYear: DefaultVacationDays, StartsOn: today, Now: ts})
		if err != nil {
			return fmt.Errorf("platform: create the vacation norm: %w", err)
		}
		change.Created("vacation_norms", normID, audit.Fields{"org_id": orgID,
			"days_per_year": DefaultVacationDays, "starts_on": today.Time.Format(time.DateOnly)})

		if err := q.UseRegistrationInvitation(ctx, db.UseRegistrationInvitationParams{
			ID: inv.ID, UsedAt: ts, OrgID: orgID,
		}); err != nil {
			return fmt.Errorf("platform: use the invitation: %w", err)
		}
		if err := change.Updated("registration_invitations", inv.ID,
			audit.Fields{"used_at": nil, "org_id": nil},
			audit.Fields{"used_at": now, "org_id": orgID}); err != nil {
			return err
		}
		change.Target("organisations", orgID)
		change.ActedIn(orgID)
		return nil
	})
	if err != nil {
		return pgtype.UUID{}, err
	}
	return orgID, nil
}
