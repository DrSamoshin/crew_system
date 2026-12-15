package staff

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
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
)

// The operationIds of the invitation operations, recorded as their actions.
const (
	ActionCreateInvitation = "createEmployeeInvitation"
	ActionRevokeInvitation = "revokeEmployeeInvitation"
	ActionAcceptInvitation = "acceptEmployeeInvitation"
	ActionUnlinkUser       = "unlinkEmployeeUser"
)

// What an invitation is, or why it cannot be used. The first four are the invitation's own; the
// others come from the employee, the organisation or the accepting user.
const (
	InvitationValid       = "valid"
	InvitationUsed        = "used"
	InvitationExpired     = "expired"
	InvitationRevoked     = "revoked"
	InvitationDeactivated = "deactivated"
	InvitationLinked      = "linked"
	// InvitationOtherEmployee is the accepting user being another employee of the organisation.
	InvitationOtherEmployee = "other_employee"
)

var (
	// ErrAlreadyLinked is returned when inviting an employee who already has a user.
	ErrAlreadyLinked = errors.New("staff: the employee already has a user")
	// ErrNotRevocable is returned when the invitation is no longer valid.
	ErrNotRevocable = errors.New("staff: only a valid invitation can be revoked")
	// ErrNotLinked is returned when unlinking an employee who has no user.
	ErrNotLinked = errors.New("staff: the employee has no user")
	// ErrLastOwnerUser is returned when unlinking would leave no employee holding Owner with a user.
	ErrLastOwnerUser = errors.New("staff: an organisation always keeps an employee holding Owner with a user linked")
)

// RefusedError says why an invitation cannot be accepted: one of the statuses above.
type RefusedError struct{ Status string }

func (e RefusedError) Error() string { return "staff: the invitation cannot be accepted: " + e.Status }

// Invitation is an invitation as its creator sees it; Code is shown once, to share.
type Invitation struct {
	ID        pgtype.UUID
	Code      string
	ExpiresAt time.Time
}

// InvitationInfo is what a code says before signing in: its status and, while it can be used,
// whom it is for.
type InvitationInfo struct {
	Status       string
	Organisation string
	Employee     string
}

func invitationStatus(usedAt, revokedAt pgtype.Timestamptz, expiresAt, now time.Time) string {
	switch {
	case usedAt.Valid:
		return InvitationUsed
	case revokedAt.Valid:
		return InvitationRevoked
	case !now.Before(expiresAt):
		return InvitationExpired
	}
	return InvitationValid
}

// reachEmployee locks the employee and checks the staff.edit scope reaches them; outside it they
// are not found.
func reachEmployee(ctx context.Context, q *db.Queries, s *access.Subject, sc scope, employeeID pgtype.UUID,
	now time.Time) (db.EmployeeForInvitationRow, error) {
	e, err := q.EmployeeForInvitation(ctx, db.EmployeeForInvitationParams{OrgID: s.OrgID, ID: employeeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return e, access.ErrNotFound
	}
	if err != nil {
		return e, fmt.Errorf("staff: find the employee: %w", err)
	}
	_, ever, err := load(ctx, q, s.OrgID, employeeID, now)
	if err != nil {
		return e, err
	}
	if !sc.reaches(ever[employeeID]) {
		return e, access.ErrNotFound
	}
	return e, nil
}

// CreateInvitation writes an invitation for an employee with no user, valid for ttl (7 days by
// default). The creator holds staff.edit in a scope of the employee and every right of every role
// the employee holds today or later, in that role's scope — otherwise a manager invites themselves into a
// richer employee — and it is not their own employee. The code is left out of the log.
// See docs/operations/access/memberships.md#invitations.
func CreateInvitation(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID pgtype.UUID,
	ttl time.Duration, now time.Time) (Invitation, error) {
	sc, grant, err := scopeOf(s, access.OrgStaffEdit, access.PointStaffEdit)
	if err != nil {
		return Invitation{}, err
	}
	if s.EmployeeID.Valid && s.EmployeeID == employeeID {
		return Invitation{}, ErrOwnEmployee
	}
	code, err := platform.NewCode()
	if err != nil {
		return Invitation{}, err
	}
	var out Invitation
	op := audit.Operation{Action: ActionCreateInvitation, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(grant),
		Request: map[string]any{"employee_id": employeeID}}
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		e, err := reachEmployee(ctx, q, s, sc, employeeID, now)
		if err != nil {
			return err
		}
		if e.Linked {
			return ErrAlreadyLinked
		}
		c := &checker{s: s}
		held, err := c.holdsEveryRole(ctx, q, employeeID, now)
		if err != nil {
			return err
		}
		if !held {
			return ErrNotHeld
		}
		if c.viaPlatform {
			change.ViaPlatformRole()
		}
		expires := now.Add(ttl)
		id, err := q.InsertInvitation(ctx, db.InsertInvitationParams{EmployeeID: employeeID, Code: code,
			ExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true}, CreatedBy: s.UserID,
			Now: pgtype.Timestamptz{Time: now, Valid: true}})
		if err != nil {
			return fmt.Errorf("staff: write the invitation: %w", err)
		}
		change.Target("invitations", id)
		// The code is a bearer credential: it is left out of the log.
		change.Created("invitations", id, audit.Fields{"employee_id": employeeID, "expires_at": expires,
			"created_by": s.UserID})
		out = Invitation{ID: id, Code: code, ExpiresAt: expires}
		return nil
	})
	if err != nil {
		return Invitation{}, err
	}
	return out, nil
}

// RevokeInvitation revokes a valid invitation of the employee: revoked_at is set and the row
// stays. It needs staff.edit in a scope reaching the employee.
func RevokeInvitation(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID, id pgtype.UUID,
	now time.Time) error {
	sc, grant, err := scopeOf(s, access.OrgStaffEdit, access.PointStaffEdit)
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionRevokeInvitation, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(grant),
		Request: map[string]any{"employee_id": employeeID, "invitation_id": id}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := reachEmployee(ctx, q, s, sc, employeeID, now); err != nil {
			return err
		}
		inv, err := q.EmployeeInvitationForUpdate(ctx, db.EmployeeInvitationForUpdateParams{ID: id,
			EmployeeID: employeeID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("staff: find the invitation: %w", err)
		}
		if invitationStatus(inv.UsedAt, inv.RevokedAt, inv.ExpiresAt.Time, now) != InvitationValid {
			return ErrNotRevocable
		}
		if err := q.RevokeInvitation(ctx, db.RevokeInvitationParams{ID: id,
			Now: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
			return fmt.Errorf("staff: revoke the invitation: %w", err)
		}
		change.Target("invitations", id)
		return change.Updated("invitations", id, audit.Fields{"revoked_at": nil}, audit.Fields{"revoked_at": now})
	})
}

// refusal says why an invitation read by code cannot be used, or valid.
func refusal(used, revoked, expires pgtype.Timestamptz, active, linked bool, now time.Time) string {
	if st := invitationStatus(used, revoked, expires.Time, now); st != InvitationValid {
		return st
	}
	if !active {
		return InvitationDeactivated
	}
	if linked {
		return InvitationLinked
	}
	return InvitationValid
}

// InvitationByCode is what an invitation's code says before signing in: valid with the
// organisation and the employee it is for, or why it cannot be used. An unknown code is not found.
// See docs/web/sign-in.md#an-employees-invitation.
func InvitationByCode(ctx context.Context, conn db.DBTX, code string, now time.Time) (InvitationInfo, error) {
	r, err := db.New(conn).InvitationByCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return InvitationInfo{}, access.ErrNotFound
	}
	if err != nil {
		return InvitationInfo{}, fmt.Errorf("staff: find the invitation: %w", err)
	}
	info := InvitationInfo{Status: refusal(r.UsedAt, r.RevokedAt, r.ExpiresAt, r.IsActive, r.Linked, now)}
	if info.Status == InvitationValid {
		info.Organisation, info.Employee = r.OrgName, r.DisplayName
	}
	return info, nil
}

// AcceptInvitation links the signed-in user to the invitation's employee and uses the
// invitation; the person then enters the organisation as after an ordinary sign-in. Refused when
// the invitation is expired, used or revoked, the organisation is deactivated, the employee
// already has a user, or the user is already another employee of the organisation. Recorded,
// acting as the employee just linked. See docs/operations/access/employees.md#linking-and-unlinking-a-user.
func AcceptInvitation(ctx context.Context, conn audit.Beginner, userID pgtype.UUID, code string,
	now time.Time) (orgID, employeeID pgtype.UUID, err error) {
	op := audit.Operation{Action: ActionAcceptInvitation, UserID: userID, Actor: audit.Actor{Kind: audit.ActorUser}}
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		r, err := q.InvitationByCodeForUpdate(ctx, code)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("staff: find the invitation: %w", err)
		}
		if st := refusal(r.UsedAt, r.RevokedAt, r.ExpiresAt, r.IsActive, r.Linked, now); st != InvitationValid {
			return RefusedError{Status: st}
		}
		if _, err := q.EmployeeOfUser(ctx, db.EmployeeOfUserParams{OrgID: r.OrgID, UserID: userID}); err == nil {
			return RefusedError{Status: InvitationOtherEmployee}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("staff: find the user's employee: %w", err)
		}
		at := pgtype.Timestamptz{Time: now, Valid: true}
		if err := q.UseInvitation(ctx, db.UseInvitationParams{ID: r.ID, Now: at}); err != nil {
			return fmt.Errorf("staff: use the invitation: %w", err)
		}
		if err := q.SetEmployeeUser(ctx, db.SetEmployeeUserParams{ID: r.EmployeeID, UserID: userID, Now: at}); err != nil {
			return fmt.Errorf("staff: link the user: %w", err)
		}
		change.ActedIn(r.OrgID)
		change.ActedAs(r.EmployeeID)
		change.Target("employees", r.EmployeeID)
		if err := change.Updated("invitations", r.ID, audit.Fields{"used_at": nil}, audit.Fields{"used_at": now}); err != nil {
			return err
		}
		if err := change.Updated("employees", r.EmployeeID, audit.Fields{"user_id": nil},
			audit.Fields{"user_id": userID}); err != nil {
			return err
		}
		orgID, employeeID = r.OrgID, r.EmployeeID
		return nil
	})
	return orgID, employeeID, err
}

// UnlinkUser sets the employee's user back to null — a wrong person was linked, or somebody lost
// access to their account; the employee, their pay and their history stay. It needs staff.edit
// in a scope reaching the employee, and an organisation keeps an employee holding Owner with a
// user linked. See docs/operations/access/employees.md#linking-and-unlinking-a-user.
func UnlinkUser(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID pgtype.UUID,
	now time.Time) error {
	sc, grant, err := scopeOf(s, access.OrgStaffEdit, access.PointStaffEdit)
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionUnlinkUser, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(grant),
		Request: map[string]any{"employee_id": employeeID}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		e, err := reachEmployee(ctx, q, s, sc, employeeID, now)
		if err != nil {
			return err
		}
		if !e.Linked {
			return ErrNotLinked
		}
		today := pgtype.Date{Time: day(now), Valid: true}
		owner, err := q.HoldsOwner(ctx, db.HoldsOwnerParams{EmployeeID: employeeID, Day: today})
		if err != nil {
			return fmt.Errorf("staff: read the employee's Owner role: %w", err)
		}
		if owner {
			others, err := q.OtherOwnersWithUser(ctx, db.OtherOwnersWithUserParams{OrgID: s.OrgID,
				EmployeeID: employeeID, Day: today})
			if err != nil {
				return fmt.Errorf("staff: count the owners: %w", err)
			}
			if others == 0 {
				return ErrLastOwnerUser
			}
		}
		if err := q.SetEmployeeUser(ctx, db.SetEmployeeUserParams{ID: employeeID,
			Now: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
			return fmt.Errorf("staff: unlink the user: %w", err)
		}
		change.Target("employees", employeeID)
		return change.Updated("employees", employeeID, audit.Fields{"user_id": e.UserID}, audit.Fields{"user_id": nil})
	})
}

// holdsEveryRole says whether the subject holds staff.edit and every right of every role the
// employee holds today or later, in that role's scope: what writing an invitation for them needs.
// See docs/operations/access/memberships.md#invitations.
func (c *checker) holdsEveryRole(ctx context.Context, q *db.Queries, employeeID pgtype.UUID,
	now time.Time) (bool, error) {
	roles, err := q.InvitedEmployeeRoles(ctx, db.InvitedEmployeeRolesParams{EmployeeID: employeeID,
		Day: pgtype.Date{Time: day(now), Valid: true}})
	if err != nil {
		return false, fmt.Errorf("staff: read the employee's roles: %w", err)
	}
	for _, r := range roles {
		points, err := q.InvitedRolePoints(ctx, r.ID)
		if err != nil {
			return false, fmt.Errorf("staff: read the role's points: %w", err)
		}
		on := targets(c.s, r.Level, points)
		if !c.staffEdit(r.Level, on) {
			return false, nil
		}
		rights, err := q.RightsOfRoles(ctx, []pgtype.UUID{r.RoleID})
		if err != nil {
			return false, fmt.Errorf("staff: read the role's rights: %w", err)
		}
		for _, right := range rights {
			if !c.holds(access.Right(right.Right), on) {
				return false, nil
			}
		}
	}
	return true, nil
}
