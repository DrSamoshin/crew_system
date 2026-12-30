// Package roles holds an organisation's roles: assembled from rights of the catalogue, with
// default pay, and the fixed Owner.
//
// See docs/operations/access/memberships.md#roles and docs/web/organisation.md#roles.
package roles

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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

// The operationIds of creating and changing a role, recorded as their actions.
const (
	ActionCreateRole = "createRole"
	ActionUpdateRole = "updateRole"
	ActionDeleteRole = "deleteRole"
)

// The levels an organisation's role is created at. device is reserved until devices are in
// scope.
const (
	LevelOrg   = "org"
	LevelPoint = "point"
)

const maxName = 100

var (
	// ErrName is returned for an empty or too long name.
	ErrName = errors.New("roles: a role needs a name of 1 to 100 characters")
	// ErrLevel is returned for a level other than org or point.
	ErrLevel = errors.New("roles: a role is an org or a point role")
	// ErrRight is returned for a right outside the catalogue or above the role's level.
	ErrRight = errors.New("roles: a right is not in the catalogue or sits above the role's level")
	// ErrPay is returned for a malformed amount.
	ErrPay = errors.New("roles: a pay is an amount of up to 8 digits and 2 decimals")
	// ErrPayBoth is returned for more than one of a salary, an hourly rate and a rate per shift: a
	// role is paid one way.
	ErrPayBoth = errors.New("roles: a role is paid one way, a salary, an hourly rate or a rate per shift, at most one")
	// ErrNotHeld is returned when the author does not hold every right of the role: nobody
	// grants more than they hold.
	ErrNotHeld = errors.New("roles: a role is assembled only from rights its author holds")
	// ErrNameTaken is returned when another role of that level has the name.
	ErrNameTaken = errors.New("roles: a role of that level already has the name")
	// ErrOwnerRights is returned when Owner's rights would change: they are fixed.
	ErrOwnerRights = errors.New("roles: Owner's rights do not change")
	// ErrOwner is returned for removing Owner: it is never archived or deleted.
	ErrOwner = errors.New("roles: Owner is never archived or deleted")
	// ErrArchived is returned for removing a role already archived.
	ErrArchived = errors.New("roles: the role is already archived")
)

// Role is one role of the organisation as the roles screen shows it. Pay is empty when there is
// none.
type Role struct {
	ID    pgtype.UUID
	Name  string
	Level string
	Owner bool
	// Archived is a role with a history that was removed: it is no longer offered when roles are
	// given, and assignments already holding it run on to their end.
	Archived          bool
	Rights            []access.Right
	DefaultSalary     string
	DefaultHourlyRate string
	DefaultShiftRate  string
	Employees         int64
}

// Draft is what a role is saved from: its name, rights and default pay. Pay is empty for none.
type Draft struct {
	Name              string
	Rights            []string
	DefaultSalary     string
	DefaultHourlyRate string
	// DefaultShiftRate is the rate per shift.
	DefaultShiftRate string
	// OneWay refuses a salary and an hourly rate together: the pay_one_way feature, given only
	// while its flag is on. See docs/operations/access/memberships.md#roles.
	OneWay bool
	// Costs offers the rights of the costs feature: given only while the costs flag is on. With it
	// off a role is not given a costs right it does not already hold.
	// See docs/operations/economics/costs.md#rights.
	Costs bool
	// Claude offers the rights of the claude feature: given only while the claude flag is on. With
	// it off a role is not given a claude right it does not already hold.
	// See docs/operations/access/claude.md#who-may-connect.
	Claude bool
	// Catalogue offers the rights of the catalog and prices features: given only while the catalogue
	// flag is on. With it off a role is not given such a right it does not already hold.
	// See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
	Catalogue bool
	// Stock offers the rights of the stock and inventory features: given only while the stock flag is
	// on. With it off a role is not given such a right it does not already hold.
	// See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
	Stock bool
	// StockLimits offers the rights of the purchasing feature: given only while the stock_limits flag
	// is on. With it off a role is not given such a right it does not already hold.
	// See docs/operations/supply/restocking.md#rights.
	StockLimits bool
	// Sales offers the rights of the sales feature: given only while the sales flag is on. With it off
	// a role is not given such a right it does not already hold.
	// See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
	Sales bool
}

var amount = regexp.MustCompile(`^[0-9]{1,8}(\.[0-9]{1,2})?$`)

// Amount reads a pay amount of up to 8 digits and 2 decimals and writes it as the database keeps
// it; false when it is malformed.
func Amount(a string) (string, bool) {
	if !amount.MatchString(a) {
		return "", false
	}
	return twoDecimals(a), true
}

// twoDecimals writes a valid amount as the database keeps it: 1200 and 1200.5 are 1200.00 and
// 1200.50.
func twoDecimals(a string) string {
	whole, frac, _ := strings.Cut(a, ".")
	return whole + "." + (frac + "00")[:2]
}

func day(t time.Time) pgtype.Date {
	y, m, d := t.UTC().Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

func pay(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// List lists the organisation's roles, Owner first, with the employees holding
// each on the day of now. It needs org.roles.view.
func List(ctx context.Context, conn db.DBTX, s *access.Subject, now time.Time) ([]Role, error) {
	if _, err := s.Can(access.OrgRolesView, access.OrgResource{ID: s.OrgID}); err != nil {
		return nil, err
	}
	return load(ctx, db.New(conn), s.OrgID, pgtype.UUID{}, now)
}

func load(ctx context.Context, q *db.Queries, orgID, roleID pgtype.UUID, now time.Time) ([]Role, error) {
	rows, err := q.OrgRoles(ctx, db.OrgRolesParams{Day: day(now), OrgID: orgID, RoleID: roleID})
	if err != nil {
		return nil, fmt.Errorf("roles: list: %w", err)
	}
	out := make([]Role, 0, len(rows))
	ids := make([]pgtype.UUID, 0, len(rows))
	byID := map[pgtype.UUID]int{}
	for i, r := range rows {
		out = append(out, Role{ID: r.ID, Name: r.Name, Level: r.Level, Owner: r.IsOwner, Archived: r.Archived,
			Rights: []access.Right{}, DefaultSalary: r.DefaultSalary,
			DefaultHourlyRate: r.DefaultHourlyRate, DefaultShiftRate: r.DefaultShiftRate, Employees: r.Employees})
		ids = append(ids, r.ID)
		byID[r.ID] = i
	}
	rights, err := q.RightsOfRoles(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("roles: rights: %w", err)
	}
	for _, r := range rights {
		i := byID[r.RoleID]
		out[i].Rights = append(out[i].Rights, access.Right(r.Right))
	}
	return out, nil
}

// check validates a draft for a role at level and returns its rights, sorted and without
// repeats. Every right must be in the catalogue and not above the level: an org role holds
// org.* and point.* rights, a point role point.* only.
func check(d *Draft, level string) ([]access.Right, error) {
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" || utf8.RuneCountInString(d.Name) > maxName {
		return nil, ErrName
	}
	for _, p := range []*string{&d.DefaultSalary, &d.DefaultHourlyRate, &d.DefaultShiftRate} {
		if *p == "" {
			continue
		}
		if !amount.MatchString(*p) {
			return nil, ErrPay
		}
		*p = twoDecimals(*p)
	}
	if d.OneWay && d.DefaultSalary != "" && d.DefaultHourlyRate != "" {
		return nil, ErrPayBoth
	}
	// A role carries one form of pay at most. See docs/operations/access/memberships.md#roles.
	if forms(d.DefaultSalary, d.DefaultHourlyRate, d.DefaultShiftRate) > 1 {
		return nil, ErrPayBoth
	}
	rights := make([]access.Right, 0, len(d.Rights))
	for _, raw := range d.Rights {
		r := access.Right(raw)
		l, ok := access.LevelOf(r)
		if !ok || l == access.Platform || (level == LevelPoint && l != access.Point) {
			return nil, ErrRight
		}
		rights = append(rights, r)
	}
	slices.Sort(rights)
	return slices.Compact(rights), nil
}

// offered refuses a right of a feature whose flag is off — costs, claude, catalog and prices of the
// catalogue, stock and inventory, purchasing, or sales — unless the role already holds it: with the flag off a role is
// not given such a right, while a role that holds one (Owner of an organisation registered with the
// catalogue's rights) keeps it unchanged.
func offered(d *Draft, rights []access.Right, stored map[access.Right]pgtype.UUID) error {
	off := map[string]bool{access.FeatureCosts: !d.Costs, access.FeatureClaude: !d.Claude,
		access.FeatureCatalog: !d.Catalogue, access.FeaturePrices: !d.Catalogue,
		access.FeatureStock: !d.Stock, access.FeatureInventory: !d.Stock,
		access.FeaturePurchasing: !d.StockLimits, access.FeatureSales: !d.Sales}
	for _, r := range rights {
		if _, ok := stored[r]; !ok && off[access.FeatureOf(r)] {
			return ErrRight
		}
	}
	return nil
}

// forms counts the forms of pay given.
func forms(amounts ...string) int {
	n := 0
	for _, a := range amounts {
		if a != "" {
			n++
		}
	}
	return n
}

// held checks that the author holds every right in the organisation: a role is assembled only
// from rights its author holds.
// See docs/operations/access/rights-and-roles.md#nobody-grants-more-than-they-hold.
func held(s *access.Subject, rights []access.Right) error {
	for _, r := range rights {
		if _, err := s.Can(r, access.OrgResource{ID: s.OrgID}); err != nil {
			return ErrNotHeld
		}
	}
	return nil
}

func request(d Draft, level string) map[string]any {
	req := map[string]any{"name": d.Name, "rights": d.Rights}
	if level != "" {
		req["level"] = level
	}
	if d.DefaultSalary != "" {
		req["default_salary"] = d.DefaultSalary
	}
	if d.DefaultHourlyRate != "" {
		req["default_hourly_rate"] = d.DefaultHourlyRate
	}
	if d.DefaultShiftRate != "" {
		req["default_shift_rate"] = d.DefaultShiftRate
	}
	return req
}

// lockOrganisation serialises changes to the organisation's roles, so two roles cannot take one
// name at once.
func lockOrganisation(ctx context.Context, q *db.Queries, orgID pgtype.UUID) error {
	_, err := q.LockOrganisationRoles(ctx, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("roles: find the organisation: %w", err)
	}
	return nil
}

// Create creates a role of the organisation at level org or point, with rights and default pay.
// It needs org.roles.edit, and the author must hold every right of the role. It is recorded.
func Create(ctx context.Context, conn audit.Beginner, s *access.Subject, level string, d Draft,
	now time.Time) (Role, error) {
	g, err := s.Can(access.OrgRolesEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Role{}, err
	}
	if level != LevelOrg && level != LevelPoint {
		return Role{}, ErrLevel
	}
	rights, err := check(&d, level)
	if err != nil {
		return Role{}, err
	}
	if err := offered(&d, rights, nil); err != nil {
		return Role{}, err
	}
	if err := held(s, rights); err != nil {
		return Role{}, err
	}
	op := audit.Operation{Action: ActionCreateRole, OrgID: s.OrgID, UserID: s.UserID,
		Actor: s.Actor(g), Request: request(d, level)}
	var created Role
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		taken, err := q.RoleNameTaken(ctx, db.RoleNameTakenParams{OrgID: s.OrgID, Level: level, Name: d.Name})
		if err != nil {
			return fmt.Errorf("roles: check the name: %w", err)
		}
		if taken {
			return ErrNameTaken
		}
		ts := pgtype.Timestamptz{Time: now, Valid: true}
		id, err := q.InsertRole(ctx, db.InsertRoleParams{Level: level, OrgID: s.OrgID, Name: d.Name,
			DefaultSalary: pay(d.DefaultSalary), DefaultHourlyRate: pay(d.DefaultHourlyRate),
			DefaultShiftRate: pay(d.DefaultShiftRate), Now: ts})
		if err != nil {
			return fmt.Errorf("roles: create: %w", err)
		}
		change.Target("roles", id)
		fields := audit.Fields{"level": level, "org_id": s.OrgID, "name": d.Name,
			"default_salary": pay(d.DefaultSalary), "default_hourly_rate": pay(d.DefaultHourlyRate),
			"default_shift_rate": pay(d.DefaultShiftRate)}
		change.Created("roles", id, fields)
		for _, r := range rights {
			rowID, err := q.InsertRoleRight(ctx, db.InsertRoleRightParams{RoleID: id, Right: string(r)})
			if err != nil {
				return fmt.Errorf("roles: add a right: %w", err)
			}
			change.Created("role_rights", rowID, audit.Fields{"role_id": id, "right": string(r)})
		}
		list, err := load(ctx, q, s.OrgID, id, now)
		if err != nil {
			return err
		}
		if len(list) != 1 {
			return fmt.Errorf("roles: the created role %v is not found", id)
		}
		created = list[0]
		return nil
	})
	if err != nil {
		return Role{}, err
	}
	return created, nil
}

// Update changes a role's name, rights and default pay; its level never changes. New rights
// apply at once to everybody holding it, and default pay changes nobody's current pay. It needs
// org.roles.edit, and the author must hold every right of the changed role. Owner's rights are
// refused any change. A role of another organisation is not found. It is recorded.
func Update(ctx context.Context, conn audit.Beginner, s *access.Subject, roleID pgtype.UUID, d Draft,
	now time.Time) (Role, error) {
	g, err := s.Can(access.OrgRolesEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Role{}, err
	}
	op := audit.Operation{Action: ActionUpdateRole, OrgID: s.OrgID, UserID: s.UserID,
		Actor: s.Actor(g), Request: request(d, "")}
	var updated Role
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		role, err := q.OrgRoleForUpdate(ctx, db.OrgRoleForUpdateParams{ID: roleID, OrgID: s.OrgID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("roles: find the role: %w", err)
		}
		rights, err := check(&d, role.Level)
		if err != nil {
			return err
		}
		rows, err := q.RoleRightRows(ctx, roleID)
		if err != nil {
			return fmt.Errorf("roles: read the rights: %w", err)
		}
		current := map[access.Right]pgtype.UUID{}
		for _, r := range rows {
			current[access.Right(r.Right)] = r.ID
		}
		if err := offered(&d, rights, current); err != nil {
			return err
		}
		if role.IsOwner {
			// Owner's rights are fixed: nothing is assembled, so only the rights it holds now, unchanged,
			// are accepted.
			stored := make([]access.Right, 0, len(current))
			for r := range current {
				stored = append(stored, r)
			}
			slices.Sort(stored)
			if !slices.Equal(rights, stored) {
				return ErrOwnerRights
			}
		} else if err := held(s, rights); err != nil {
			return err
		}
		taken, err := q.RoleNameTaken(ctx, db.RoleNameTakenParams{OrgID: s.OrgID, Level: role.Level,
			Name: d.Name, ExceptID: roleID})
		if err != nil {
			return fmt.Errorf("roles: check the name: %w", err)
		}
		if taken {
			return ErrNameTaken
		}
		if err := q.UpdateRole(ctx, db.UpdateRoleParams{ID: roleID, Name: d.Name,
			DefaultSalary: pay(d.DefaultSalary), DefaultHourlyRate: pay(d.DefaultHourlyRate),
			DefaultShiftRate: pay(d.DefaultShiftRate), Now: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
			return fmt.Errorf("roles: change: %w", err)
		}
		change.Target("roles", roleID)
		before := audit.Fields{"name": role.Name, "default_salary": pay(role.DefaultSalary),
			"default_hourly_rate": pay(role.DefaultHourlyRate), "default_shift_rate": pay(role.DefaultShiftRate)}
		after := audit.Fields{"name": d.Name, "default_salary": pay(d.DefaultSalary),
			"default_hourly_rate": pay(d.DefaultHourlyRate), "default_shift_rate": pay(d.DefaultShiftRate)}
		if err := change.Updated("roles", roleID, before, after); err != nil {
			return err
		}
		for _, r := range rights {
			if _, ok := current[r]; ok {
				delete(current, r)
				continue
			}
			rowID, err := q.InsertRoleRight(ctx, db.InsertRoleRightParams{RoleID: roleID, Right: string(r)})
			if err != nil {
				return fmt.Errorf("roles: add a right: %w", err)
			}
			change.Created("role_rights", rowID, audit.Fields{"role_id": roleID, "right": string(r)})
		}
		// What is left in current was removed.
		for r, rowID := range current {
			if err := q.DeleteRoleRight(ctx, rowID); err != nil {
				return fmt.Errorf("roles: remove a right: %w", err)
			}
			change.Deleted("role_rights", rowID, audit.Fields{"role_id": roleID, "right": string(r)})
		}
		list, err := load(ctx, q, s.OrgID, roleID, now)
		if err != nil {
			return err
		}
		if len(list) != 1 {
			return fmt.Errorf("roles: the changed role %v is not found", roleID)
		}
		updated = list[0]
		return nil
	})
	if err != nil {
		return Role{}, err
	}
	return updated, nil
}

// Removal says what removing a role did.
type Removal string

// The outcomes of removing a role.
const (
	Deleted  Removal = "deleted"
	Archived Removal = "archived"
)

// Remove removes a role of the organisation. A role nobody has ever held is deleted, with its
// rights. A role with a history is archived: it is no longer offered when roles are given,
// assignments already holding it run on to their end, and past assignments and payroll keep
// referring to it. Owner is never archived or deleted. It needs org.roles.edit and is recorded.
// See docs/operations/access/memberships.md#roles.
func Remove(ctx context.Context, conn audit.Beginner, s *access.Subject, roleID pgtype.UUID,
	now time.Time) (Removal, error) {
	g, err := s.Can(access.OrgRolesEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return "", err
	}
	op := audit.Operation{Action: ActionDeleteRole, OrgID: s.OrgID, UserID: s.UserID,
		Actor: s.Actor(g), Request: map[string]any{"role_id": roleID}}
	var out Removal
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		// Locked first, so a role cannot be given while it is being removed.
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		role, err := q.OrgRoleForUpdate(ctx, db.OrgRoleForUpdateParams{ID: roleID, OrgID: s.OrgID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("roles: find the role: %w", err)
		}
		if role.IsOwner {
			return ErrOwner
		}
		if role.Archived {
			return ErrArchived
		}
		held, err := q.RoleEverHeld(ctx, roleID)
		if err != nil {
			return fmt.Errorf("roles: check the history: %w", err)
		}
		change.Target("roles", roleID)
		ts := pgtype.Timestamptz{Time: now, Valid: true}
		if held {
			if err := q.ArchiveRole(ctx, db.ArchiveRoleParams{ID: roleID, Now: ts}); err != nil {
				return fmt.Errorf("roles: archive: %w", err)
			}
			out = Archived
			return change.Updated("roles", roleID, audit.Fields{"archived_at": nil}, audit.Fields{"archived_at": ts})
		}
		rows, err := q.RoleRightRows(ctx, roleID)
		if err != nil {
			return fmt.Errorf("roles: read the rights: %w", err)
		}
		for _, r := range rows {
			change.Deleted("role_rights", r.ID, audit.Fields{"role_id": roleID, "right": r.Right})
		}
		if err := q.DeleteRole(ctx, roleID); err != nil {
			return fmt.Errorf("roles: delete: %w", err)
		}
		fields := audit.Fields{"level": role.Level, "org_id": s.OrgID, "name": role.Name,
			"default_salary": pay(role.DefaultSalary), "default_hourly_rate": pay(role.DefaultHourlyRate)}
		if role.DefaultShiftRate != "" {
			fields["default_shift_rate"] = pay(role.DefaultShiftRate)
		}
		change.Deleted("roles", roleID, fields)
		out = Deleted
		return nil
	})
	if err != nil {
		return "", err
	}
	return out, nil
}
