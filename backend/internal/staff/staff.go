// Package staff holds an organisation's employees: created with only a name, renamed freely,
// listed with their roles, points and account to whoever holds staff in a scope their roles
// reach. Amounts are not part of staff.
//
// See docs/operations/access/employees.md and docs/web/staff.md.
package staff

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The operationIds of changing employees, recorded as their actions.
const (
	ActionCreateEmployee = "createEmployee"
	ActionRenameEmployee = "renameEmployee"
)

const maxName = 100

// ErrName is returned for an empty or too long name.
var ErrName = errors.New("staff: an employee needs a name of 1 to 100 characters")

// Account is where an employee's sign-in stands.
type Account string

// The account states of the list.
const (
	AccountLinked  Account = "linked"
	AccountInvited Account = "invited"
	AccountNone    Account = "none"
)

// levelOrg is an organisation role's level: it reaches every point.
const levelOrg = "org"

// Role is a role given to an employee, with its period and, for a point role, its points.
type Role struct {
	ID       pgtype.UUID // the employee_roles row
	RoleID   pgtype.UUID
	Name     string
	Level    string
	StartsOn time.Time
	EndsOn   *time.Time
	Points   []pgtype.UUID
}

// Employee is one row of the list: the roles that have not ended or, of a former employee, every
// role they held.
type Employee struct {
	ID      pgtype.UUID
	Name    string
	Account Account
	Roles   []Role
	// Former is an employee with no valid role left: they held roles and none is current or to
	// come. An employee who has never held a role is not former.
	Former bool
}

// Filter narrows the list. With Former it has only former employees, and the point and the role are
// looked for among the roles they held; without it, only the others.
type Filter struct {
	PointID pgtype.UUID
	RoleID  pgtype.UUID
	Former  bool
}

// day is the UTC day of t: an organisation has no timezone, and roles are checked on that day.
func day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// scope is where a right reaches: everybody in the organisation, or the employees whose roles
// reach the points listed.
type scope struct {
	everybody bool
	all       bool // every point: an organisation role or a platform role holds the point right
	points    []pgtype.UUID
}

// scopeOf finds where the subject holds a staff right: org is the organisation's, point the
// point's.
func scopeOf(s *access.Subject, org, point access.Right) (scope, access.Grant, error) {
	g, err := s.Can(org, access.OrgResource{ID: s.OrgID})
	if err == nil {
		return scope{everybody: true}, g, nil
	}
	if !errors.Is(err, access.ErrNotFound) {
		return scope{}, access.Grant{}, err
	}
	all, points, g := s.PointsWith(point)
	if !all && len(points) == 0 {
		return scope{}, access.Grant{}, access.ErrNotFound
	}
	return scope{all: all, points: points}, g, nil
}

// reaches says whether the scope reaches an employee with these roles, at any time, ended ones
// included: an organisation role reaches every point, a point role its points. An employee who
// has never held a role is reached by every point scope, so whoever created them can give the
// first role; once they hold one, only the scopes of their roles reach them.
// See docs/operations/access/employees.md#rules.
func (sc scope) reaches(roles []Role) bool {
	if sc.everybody || len(roles) == 0 {
		return true
	}
	for _, r := range roles {
		if r.Level == levelOrg || (sc.all && len(r.Points) > 0) {
			return true
		}
		for _, p := range r.Points {
			if slices.Contains(sc.points, p) {
				return true
			}
		}
	}
	return false
}

// load reads the organisation's employees, or one of them, with every role they were ever given.
func load(ctx context.Context, q *db.Queries, orgID, employeeID pgtype.UUID, now time.Time) ([]Employee, map[pgtype.UUID][]Role, error) {
	rows, err := q.OrgEmployees(ctx, db.OrgEmployeesParams{OrgID: orgID, EmployeeID: employeeID,
		Now: pgtype.Timestamptz{Time: now, Valid: true}})
	if err != nil {
		return nil, nil, fmt.Errorf("staff: list: %w", err)
	}
	roleRows, err := q.OrgEmployeeRoles(ctx, orgID)
	if err != nil {
		return nil, nil, fmt.Errorf("staff: read the roles: %w", err)
	}
	pointRows, err := q.OrgEmployeeRolePoints(ctx, orgID)
	if err != nil {
		return nil, nil, fmt.Errorf("staff: read the points: %w", err)
	}
	points := map[pgtype.UUID][]pgtype.UUID{}
	for _, p := range pointRows {
		points[p.EmployeeRoleID] = append(points[p.EmployeeRoleID], p.PointID)
	}
	ever := map[pgtype.UUID][]Role{}
	for _, r := range roleRows {
		role := Role{ID: r.ID, RoleID: r.RoleID, Name: r.Name, Level: r.Level, StartsOn: r.StartsOn.Time,
			Points: points[r.ID]}
		if r.EndsOn.Valid {
			ends := r.EndsOn.Time
			role.EndsOn = &ends
		}
		ever[r.EmployeeID] = append(ever[r.EmployeeID], role)
	}
	today := day(now)
	out := make([]Employee, 0, len(rows))
	for _, e := range rows {
		emp := Employee{ID: e.ID, Name: e.DisplayName, Account: AccountNone, Roles: []Role{}}
		switch {
		case e.Linked:
			emp.Account = AccountLinked
		case e.Invited:
			emp.Account = AccountInvited
		}
		// The roles shown are those not ended, current and to come; of a former employee, those held.
		for _, r := range ever[e.ID] {
			if r.EndsOn == nil || !r.EndsOn.Before(today) {
				emp.Roles = append(emp.Roles, r)
			}
		}
		if len(ever[e.ID]) > 0 && len(emp.Roles) == 0 {
			emp.Former = true
			emp.Roles = ever[e.ID]
		}
		out = append(out, emp)
	}
	return out, ever, nil
}

// matches says whether an employee passes the filter.
func (f Filter) matches(e Employee) bool {
	if e.Former != f.Former {
		return false
	}
	if f.RoleID.Valid && !slices.ContainsFunc(e.Roles, func(r Role) bool { return r.RoleID == f.RoleID }) {
		return false
	}
	if f.PointID.Valid && !slices.ContainsFunc(e.Roles, func(r Role) bool {
		return r.Level == levelOrg || slices.Contains(r.Points, f.PointID)
	}) {
		return false
	}
	return true
}

// List lists the employees the subject may see, by name: with org.staff.view all of them, with
// point.staff.view those whose roles reach a point it is held at. Former employees — with no
// valid role left — are listed alone when the filter asks for them, and left out otherwise. Amounts
// are not part of it. See docs/web/staff.md#the-list and docs/operations/staff/calendar.md#who-sees-it.
func List(ctx context.Context, conn db.DBTX, s *access.Subject, f Filter, now time.Time) ([]Employee, error) {
	sc, _, err := scopeOf(s, access.OrgStaffView, access.PointStaffView)
	if err != nil {
		return nil, err
	}
	all, ever, err := load(ctx, db.New(conn), s.OrgID, pgtype.UUID{}, now)
	if err != nil {
		return nil, err
	}
	out := []Employee{}
	for _, e := range all {
		if sc.reaches(ever[e.ID]) && f.matches(e) {
			out = append(out, e)
		}
	}
	return out, nil
}

func checkName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxName {
		return "", ErrName
	}
	return name, nil
}

// Create creates an employee with only a name; roles are given on the card. It needs staff.edit
// in a scope of the organisation — org.staff.edit, or point.staff.edit at one of its points — and
// is recorded. See docs/operations/access/employees.md#rules.
func Create(ctx context.Context, conn audit.Beginner, s *access.Subject, name string, now time.Time) (Employee, error) {
	_, g, err := scopeOf(s, access.OrgStaffEdit, access.PointStaffEdit)
	if err != nil {
		return Employee{}, err
	}
	if name, err = checkName(name); err != nil {
		return Employee{}, err
	}
	op := audit.Operation{Action: ActionCreateEmployee, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"name": name}}
	var created Employee
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		id, err := db.New(tx).InsertEmployee(ctx, db.InsertEmployeeParams{OrgID: s.OrgID, DisplayName: name,
			CreatedBy: s.UserID, Now: pgtype.Timestamptz{Time: now, Valid: true}})
		if err != nil {
			return fmt.Errorf("staff: create: %w", err)
		}
		change.Target("employees", id)
		change.Created("employees", id, audit.Fields{"org_id": s.OrgID, "display_name": name,
			"created_by": s.UserID})
		created = Employee{ID: id, Name: name, Account: AccountNone, Roles: []Role{}}
		return nil
	})
	if err != nil {
		return Employee{}, err
	}
	return created, nil
}

// Rename changes an employee's name, which changes freely. It needs staff.edit in a scope the
// employee's roles reach — any point scope for an employee who has never held a role — and is
// recorded. An employee outside it is not found.
func Rename(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID pgtype.UUID, name string,
	now time.Time) (Employee, error) {
	sc, g, err := scopeOf(s, access.OrgStaffEdit, access.PointStaffEdit)
	if err != nil {
		return Employee{}, err
	}
	if name, err = checkName(name); err != nil {
		return Employee{}, err
	}
	op := audit.Operation{Action: ActionRenameEmployee, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"employee_id": employeeID, "name": name}}
	var renamed Employee
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		before, err := q.LockEmployee(ctx, db.LockEmployeeParams{OrgID: s.OrgID, ID: employeeID})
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
		if err := q.RenameEmployee(ctx, db.RenameEmployeeParams{ID: employeeID, DisplayName: name,
			Now: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
			return fmt.Errorf("staff: rename: %w", err)
		}
		change.Target("employees", employeeID)
		if err := change.Updated("employees", employeeID, audit.Fields{"display_name": before.DisplayName},
			audit.Fields{"display_name": name}); err != nil {
			return err
		}
		list, _, err := load(ctx, q, s.OrgID, employeeID, now)
		if err != nil {
			return err
		}
		if len(list) != 1 {
			return fmt.Errorf("staff: the renamed employee %v is not found", employeeID)
		}
		renamed = list[0]
		return nil
	})
	if err != nil {
		return Employee{}, err
	}
	return renamed, nil
}
