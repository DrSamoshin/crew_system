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
)

// ActionDeleteEmployee is the operationId of deleting an employee, recorded as its action.
const ActionDeleteEmployee = "deleteEmployee"

// ErrHeldRole is returned for deleting an employee who has ever held a role: they are dismissed
// instead.
var ErrHeldRole = errors.New("staff: an employee who has ever held a role is dismissed, not deleted")

// Delete deletes an employee who has never held a role — one created by mistake — with every
// invitation of theirs, in any state, in one operation and one audit record; an open invitation
// stops working, and a linked user stays a user who no longer belongs to the organisation. An
// employee who has ever held a role, even one ended at once, is refused with ErrHeldRole. It needs
// staff.edit in a scope reaching the employee, as creating does; outside it the employee is not
// found. The invitations' codes are credentials and stay out of the log.
// See docs/operations/access/employees.md#rules.
func Delete(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID pgtype.UUID, now time.Time) error {
	sc, g, err := scopeOf(s, access.OrgStaffEdit, access.PointStaffEdit)
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDeleteEmployee, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"employee_id": employeeID}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		e, err := q.EmployeeForDelete(ctx, db.EmployeeForDeleteParams{OrgID: s.OrgID, ID: employeeID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("staff: find the employee: %w", err)
		}
		_, ever, err := load(ctx, q, s.OrgID, employeeID, now)
		if err != nil {
			return err
		}
		if !sc.reaches(ever[employeeID]) {
			return access.ErrNotFound
		}
		if len(ever[employeeID]) > 0 {
			return ErrHeldRole
		}
		change.Target("employees", employeeID)
		invitations, err := q.DeleteEmployeeInvitations(ctx, employeeID)
		if err != nil {
			return fmt.Errorf("staff: delete the invitations: %w", err)
		}
		for _, inv := range invitations {
			change.Deleted("invitations", inv.ID, audit.Fields{"employee_id": employeeID,
				"expires_at": inv.ExpiresAt, "used_at": inv.UsedAt, "revoked_at": inv.RevokedAt,
				"created_by": inv.CreatedBy, "created_at": inv.CreatedAt})
		}
		if err := q.DeleteEmployee(ctx, employeeID); err != nil {
			return fmt.Errorf("staff: delete the employee: %w", err)
		}
		change.Deleted("employees", employeeID, audit.Fields{"org_id": s.OrgID, "user_id": e.UserID,
			"display_name": e.DisplayName, "created_by": e.CreatedBy, "created_at": e.CreatedAt,
			"updated_at": e.UpdatedAt})
		return nil
	})
}
