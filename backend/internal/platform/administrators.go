package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// User is a user as the platform's screens show them: to list administrators and to find one to
// appoint.
type User struct {
	ID    pgtype.UUID
	Name  string
	Email string // empty when the provider gave none
}

// The operationIds of appointing and removing an administrator, recorded as their actions.
const (
	ActionAppointAdministrator = "appointAdministrator"
	ActionRemoveAdministrator  = "removeAdministrator"
)

var (
	// ErrAlreadyAdministrator is returned when the user to appoint already is an administrator.
	ErrAlreadyAdministrator = errors.New("platform: the user already is an administrator")
	// ErrRemoveSelf is returned when an administrator tries to remove themselves.
	ErrRemoveSelf = errors.New("platform: an administrator cannot remove themselves")
	// ErrLastAdministrator is returned when removing would leave the platform with nobody to
	// run it.
	ErrLastAdministrator = errors.New("platform: the last administrator cannot be removed")
)

func user(id pgtype.UUID, name string, email pgtype.Text) User {
	return User{ID: id, Name: name, Email: email.String}
}

// ListAdministrators lists the active users holding Administrator, by name. It needs
// platform.admins.view. See docs/web/platform.md#administrators.
func ListAdministrators(ctx context.Context, conn db.DBTX, s *access.Subject) ([]User, error) {
	if _, err := s.Can(access.PlatformAdminsView, access.PlatformResource{}); err != nil {
		return nil, err
	}
	rows, err := db.New(conn).Administrators(ctx)
	if err != nil {
		return nil, fmt.Errorf("platform: list administrators: %w", err)
	}
	out := make([]User, 0, len(rows))
	for _, r := range rows {
		out = append(out, user(r.ID, r.DisplayName, r.Email))
	}
	return out, nil
}

// SearchUsers finds active users by part of their name or email, to appoint one: a user exists
// only after signing in once. It needs platform.admins.edit.
func SearchUsers(ctx context.Context, conn db.DBTX, s *access.Subject, search string) ([]User, error) {
	if _, err := s.Can(access.PlatformAdminsEdit, access.PlatformResource{}); err != nil {
		return nil, err
	}
	search = strings.TrimSpace(search)
	if search == "" {
		return []User{}, nil
	}
	rows, err := db.New(conn).SearchUsers(ctx, access.EscapeLike(search))
	if err != nil {
		return nil, fmt.Errorf("platform: search users: %w", err)
	}
	out := make([]User, 0, len(rows))
	for _, r := range rows {
		out = append(out, user(r.ID, r.DisplayName, r.Email))
	}
	return out, nil
}

// AppointAdministrator gives an active user the Administrator role. It needs
// platform.admins.edit and is recorded. A user who does not exist, or is not active, is not
// found.
func AppointAdministrator(ctx context.Context, conn audit.Beginner, s *access.Subject,
	userID pgtype.UUID) (User, error) {
	g, err := s.Can(access.PlatformAdminsEdit, access.PlatformResource{})
	if err != nil {
		return User{}, err
	}
	var appointed User
	op := audit.Operation{Action: ActionAppointAdministrator, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"user_id": userID}}
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		u, err := q.ActiveUser(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("platform: find the user: %w", err)
		}
		// Locked first, so appointing and removing run one at a time.
		roleID, err := q.LockPlatformRole(ctx, RoleAdministrator)
		if err != nil {
			return fmt.Errorf("platform: find the Administrator role: %w", err)
		}
		_, err = q.PlatformAssignment(ctx, db.PlatformAssignmentParams{UserID: userID, RoleID: roleID})
		if err == nil {
			return ErrAlreadyAdministrator
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("platform: find the assignment: %w", err)
		}
		assignmentID, err := q.InsertPlatformAssignment(ctx, db.InsertPlatformAssignmentParams{
			UserID: userID,
			RoleID: roleID,
		})
		if err != nil {
			return fmt.Errorf("platform: appoint: %w", err)
		}
		change.Target("platform_assignments", assignmentID)
		change.Created("platform_assignments", assignmentID, audit.Fields{
			"user_id": userID,
			"role_id": roleID,
		})
		appointed = user(u.ID, u.DisplayName, u.Email)
		return nil
	})
	if err != nil {
		return User{}, err
	}
	return appointed, nil
}

// RemoveAdministrator takes the Administrator role from a user. It needs platform.admins.edit
// and is recorded. It is refused for oneself and for the last active administrator, or the platform is
// left with nobody to run it; a user who is not an administrator is not found.
// See docs/operations/access/rights-and-roles.md#features-of-the-first-release.
func RemoveAdministrator(ctx context.Context, conn audit.Beginner, s *access.Subject,
	userID pgtype.UUID) error {
	g, err := s.Can(access.PlatformAdminsEdit, access.PlatformResource{})
	if err != nil {
		return err
	}
	if userID == s.UserID {
		return ErrRemoveSelf
	}
	op := audit.Operation{Action: ActionRemoveAdministrator, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"user_id": userID}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		// Locked first, so two removals at once cannot both leave somebody else as the last.
		roleID, err := q.LockPlatformRole(ctx, RoleAdministrator)
		if err != nil {
			return fmt.Errorf("platform: find the Administrator role: %w", err)
		}
		assignmentID, err := q.PlatformAssignment(ctx, db.PlatformAssignmentParams{UserID: userID, RoleID: roleID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("platform: find the assignment: %w", err)
		}
		// A deactivated user runs nothing: only active administrators keep the platform run.
		others, err := q.OtherActiveAdministrators(ctx, userID)
		if err != nil {
			return fmt.Errorf("platform: count administrators: %w", err)
		}
		if others == 0 {
			return ErrLastAdministrator
		}
		if err := q.DeletePlatformAssignment(ctx, assignmentID); err != nil {
			return fmt.Errorf("platform: remove: %w", err)
		}
		change.Target("platform_assignments", assignmentID)
		change.Deleted("platform_assignments", assignmentID, audit.Fields{
			"user_id": userID,
			"role_id": roleID,
		})
		return nil
	})
}
