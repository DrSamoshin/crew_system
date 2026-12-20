package staff

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// RoleRow is a row of an employee's roles on the card: its period, points, schedule and, when the
// reader may see amounts, its pay.
type RoleRow struct {
	Role
	Salaried bool
	Schedule []ScheduleDay
	// Pay is nil without payroll.view in the row's scope.
	Pay *Pay
}

// User is the user linked to an employee.
type User struct {
	Name  string
	Email string
}

// GivableRole is a role the reader may give the employee: an org role on the organisation, a
// point role at the points listed.
type GivableRole struct {
	ID       pgtype.UUID
	Name     string
	Level    string
	Salaried bool
	Points   []pgtype.UUID
	// DefaultPay is nil without payroll.view where the role may be given.
	DefaultPay *Pay
}

// Card is everything an employee's card shows. See docs/web/staff.md#an-employees-card.
type Card struct {
	ID      pgtype.UUID
	Name    string
	Account Account
	// User is nil when none is linked.
	User *User
	// Invitation is nil when none is out, the employee is linked, or the reader could not have
	// created it: its code is a bearer credential.
	Invitation *Invitation
	Former     bool
	Roles      []RoleRow
	Givable    []GivableRole
}

// GetCard reads an employee's card. It is reached with the scope of the list — org.staff.view, or
// point.staff.view at a point the employee's roles reach at any time — and anything else is not
// found. Amounts need payroll.view reaching them; the invitation's code needs what creating it
// needs; the roles that may be given need staff.edit reaching the employee, never on one's own card.
// See docs/web/staff.md#an-employees-card and docs/web/staff.md#rights-on-this-screen.
func GetCard(ctx context.Context, conn db.DBTX, s *access.Subject, employeeID pgtype.UUID, now time.Time) (Card, error) {
	view, _, err := scopeOf(s, access.OrgStaffView, access.PointStaffView)
	if err != nil {
		return Card{}, err
	}
	q := db.New(conn)
	e, err := q.EmployeeCardAccount(ctx, db.EmployeeCardAccountParams{OrgID: s.OrgID, ID: employeeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Card{}, access.ErrNotFound
	}
	if err != nil {
		return Card{}, fmt.Errorf("staff: find the employee: %w", err)
	}
	rows, err := roleRows(ctx, q, employeeID)
	if err != nil {
		return Card{}, err
	}
	ever := make([]Role, 0, len(rows))
	for _, r := range rows {
		ever = append(ever, r.Role)
	}
	if !view.reaches(ever) {
		return Card{}, access.ErrNotFound
	}

	card := Card{ID: e.ID, Name: e.DisplayName, Account: AccountNone, Roles: rows, Givable: []GivableRole{}}
	today := day(now)
	current := false
	for i := range card.Roles {
		r := &card.Roles[i]
		if r.EndsOn == nil || !r.EndsOn.Before(today) {
			current = true
		}
		if !payrollView(s, r.Level, r.Points) {
			r.Pay = nil
		}
	}
	card.Former = len(rows) > 0 && !current

	edit, _, editErr := scopeOf(s, access.OrgStaffEdit, access.PointStaffEdit)
	if editErr != nil && !errors.Is(editErr, access.ErrNotFound) {
		return Card{}, editErr
	}
	canEdit := editErr == nil && edit.reaches(ever)

	inv, err := q.EmployeeValidInvitation(ctx, db.EmployeeValidInvitationParams{EmployeeID: employeeID,
		Now: pgtype.Timestamptz{Time: now, Valid: true}})
	invited := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Card{}, fmt.Errorf("staff: read the invitation: %w", err)
	}
	switch {
	case e.Linked:
		card.Account = AccountLinked
		card.User = &User{Name: e.UserName, Email: e.UserEmail}
	case invited:
		card.Account = AccountInvited
		// The code is shown only to whoever could have created the invitation, so nobody takes over
		// an employee richer than they are.
		may := false
		if canEdit && !own(s, employeeID) {
			if may, err = (&checker{s: s}).holdsEveryRole(ctx, q, employeeID, now); err != nil {
				return Card{}, err
			}
		}
		if may {
			card.Invitation = &Invitation{ID: inv.ID, Code: inv.Code, ExpiresAt: inv.ExpiresAt.Time}
		}
	}

	if canEdit && !own(s, employeeID) {
		if card.Givable, err = givable(ctx, q, s, now); err != nil {
			return Card{}, err
		}
	}
	return card, nil
}

// own says whether the employee is the subject's own.
func own(s *access.Subject, employeeID pgtype.UUID) bool {
	return s.EmployeeID.Valid && s.EmployeeID == employeeID
}

// roleRows reads every row ever given to the employee with its points and schedule, by start.
func roleRows(ctx context.Context, q *db.Queries, employeeID pgtype.UUID) ([]RoleRow, error) {
	rows, err := q.EmployeeRoleRows(ctx, employeeID)
	if err != nil {
		return nil, fmt.Errorf("staff: read the roles: %w", err)
	}
	out := make([]RoleRow, 0, len(rows))
	for _, r := range rows {
		row := RoleRow{Role: Role{ID: r.ID, RoleID: r.RoleID, Name: r.Name, Level: r.Level,
			StartsOn: r.StartsOn.Time}, Salaried: r.Salary != "", Schedule: []ScheduleDay{},
			Pay: &Pay{Salary: r.Salary, HourlyRate: r.HourlyRate, ShiftRate: r.ShiftRate}}
		if r.EndsOn.Valid {
			ends := r.EndsOn.Time
			row.EndsOn = &ends
		}
		if row.Points, err = q.EmployeeRolePointIDs(ctx, r.ID); err != nil {
			return nil, fmt.Errorf("staff: read the role's points: %w", err)
		}
		if row.Points == nil {
			row.Points = []pgtype.UUID{}
		}
		days, err := q.EmployeeRoleScheduleDays(ctx, r.ID)
		if err != nil {
			return nil, fmt.Errorf("staff: read the schedule: %w", err)
		}
		for _, d := range days {
			row.Schedule = append(row.Schedule, ScheduleDay{Weekday: int(d.Weekday), StartsAt: d.StartsAt,
				EndsAt: d.EndsAt})
		}
		out = append(out, row)
	}
	return out, nil
}

// payrollView says whether amounts of a row are shown: with org.payroll.view, or point.payroll.view
// at a point the row reaches — any of its points, every point for an org role. "payroll at a point
// shows the pay of employees whose roles reach it".
// See docs/operations/access/rights-and-roles.md#features-of-the-first-release.
func payrollView(s *access.Subject, level string, points []pgtype.UUID) bool {
	if _, err := s.Can(access.OrgPayrollView, access.OrgResource{ID: s.OrgID}); err == nil {
		return true
	}
	all, held, _ := s.PointsWith(access.PointPayrollView)
	if all || (level == levelOrg && len(held) > 0) {
		return true
	}
	for _, p := range points {
		if slices.Contains(held, p) {
			return true
		}
	}
	return false
}

// givable lists the roles the subject may give: not archived, with staff.edit and every right of
// the role in the scope — the organisation for an org role, each point for a point role.
// See docs/operations/access/memberships.md#writing-an-assignment-checks-the-assigner.
func givable(ctx context.Context, q *db.Queries, s *access.Subject, now time.Time) ([]GivableRole, error) {
	roleRows, err := q.OrgRoles(ctx, db.OrgRolesParams{OrgID: s.OrgID, Day: pgtype.Date{Time: day(now), Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("staff: read the roles: %w", err)
	}
	ids := make([]pgtype.UUID, 0, len(roleRows))
	for _, r := range roleRows {
		ids = append(ids, r.ID)
	}
	rightRows, err := q.RightsOfRoles(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("staff: read the roles' rights: %w", err)
	}
	rights := map[pgtype.UUID][]access.Right{}
	for _, r := range rightRows {
		rights[r.RoleID] = append(rights[r.RoleID], access.Right(r.Right))
	}
	pointRows, err := q.ListPoints(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("staff: read the points: %w", err)
	}

	// holdsAll says whether the subject holds staff.edit and every right of the role on the targets.
	holdsAll := func(roleID pgtype.UUID, level string, on []access.Resource) bool {
		c := &checker{s: s}
		if !c.staffEdit(level, on) {
			return false
		}
		for _, r := range rights[roleID] {
			if !c.holds(r, on) {
				return false
			}
		}
		return true
	}

	out := []GivableRole{}
	for _, r := range roleRows {
		if r.Archived || (r.Level != levelOrg && r.Level != "point") {
			continue
		}
		g := GivableRole{ID: r.ID, Name: r.Name, Level: r.Level, Salaried: r.DefaultSalary != "",
			Points: []pgtype.UUID{}}
		seeAmounts := false
		if r.Level == levelOrg {
			if !holdsAll(r.ID, r.Level, targets(s, r.Level, nil)) {
				continue
			}
			seeAmounts = payrollView(s, r.Level, nil)
		} else {
			for _, p := range pointRows {
				if holdsAll(r.ID, r.Level, targets(s, r.Level, []pgtype.UUID{p.ID})) {
					g.Points = append(g.Points, p.ID)
					seeAmounts = seeAmounts || payrollView(s, r.Level, []pgtype.UUID{p.ID})
				}
			}
			if len(g.Points) == 0 {
				continue
			}
		}
		if seeAmounts {
			g.DefaultPay = &Pay{Salary: r.DefaultSalary, HourlyRate: r.DefaultHourlyRate, ShiftRate: r.DefaultShiftRate}
		}
		out = append(out, g)
	}
	return out, nil
}

// CalendarReached refuses, as not found, somebody else's calendar unless the subject holds
// staff.view in a scope the employee's roles reach at any time, as the card does. An employee who
// never held a role has no scope to be reached in but the organisation's. The caller has found the
// employee in the organisation. See docs/operations/staff/calendar.md#who-sees-it.
func CalendarReached(ctx context.Context, conn db.DBTX, s *access.Subject, employeeID pgtype.UUID) error {
	view, _, err := scopeOf(s, access.OrgStaffView, access.PointStaffView)
	if err != nil {
		return err
	}
	rows, err := roleRows(ctx, db.New(conn), employeeID)
	if err != nil {
		return err
	}
	ever := make([]Role, 0, len(rows))
	for _, r := range rows {
		ever = append(ever, r.Role)
	}
	if (len(ever) == 0 && !view.everybody) || !view.reaches(ever) {
		return access.ErrNotFound
	}
	return nil
}
