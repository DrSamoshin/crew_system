package staff

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func card(t *testing.T, pool *pgxpool.Pool, user, employee string) (Card, error) {
	t.Helper()
	return GetCard(context.Background(), pool, subject(t, pool, user), uuid(t, employee), now)
}

func givableNamed(c Card, name string) (GivableRole, bool) {
	i := slices.IndexFunc(c.Givable, func(g GivableRole) bool { return g.Name == name })
	if i < 0 {
		return GivableRole{}, false
	}
	return c.Givable[i], true
}

func TestTheCardShowsEveryRowPastOnesIncluded(t *testing.T) {
	pool := fixture(t)
	c, err := card(t, pool, uView, dan)
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	// Dan's only role ended on 30 June: the row is on the card and he is former.
	if c.Name != "Dan" || !c.Former || len(c.Roles) != 1 || c.Roles[0].EndsOn == nil ||
		c.Roles[0].Name != "Barista" || !slices.Equal(c.Roles[0].Points, []pgtype.UUID{uuid(t, p1)}) {
		t.Errorf("card = %+v", c)
	}
	// Without payroll.view no amounts; without staff.edit no invitation and nothing to give.
	if c.Roles[0].Pay != nil || c.Invitation != nil || len(c.Givable) != 0 {
		t.Errorf("view only: pay %+v, invitation %+v, givable %+v", c.Roles[0].Pay, c.Invitation, c.Givable)
	}
}

func TestTheCardIsReachedWithTheScopeOfTheList(t *testing.T) {
	pool := fixture(t)
	if _, err := card(t, pool, uView, "00000000-0000-0000-0000-00000000eeff"); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("no such employee: %v, want not found", err)
	}
	// Anna has no staff right at all.
	if _, err := card(t, pool, uAnna, boris); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("no right: %v, want not found", err)
	}
	// point.staff.view at P1 reaches Dan, whose ended role was at P1, and not Boris at P2.
	grantRole(t, pool, "Shift lead", "point.staff.view")
	if _, err := card(t, pool, uPoint, dan); err != nil {
		t.Errorf("a former employee of the point: %v", err)
	}
	if _, err := card(t, pool, uPoint, boris); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an employee of another point: %v, want not found", err)
	}
	// Eve, who has never held a role, is reached by any point scope.
	if _, err := card(t, pool, uPoint, eve); err != nil {
		t.Errorf("an employee with no role: %v", err)
	}
}

func TestTheAccountShowsTheUserOrTheInvitation(t *testing.T) {
	pool, ids := giveFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE users SET display_name = 'Anna K.', email = 'anna@example.com'
		WHERE id = $1`, uAnna); err != nil {
		t.Fatal(err)
	}
	grantAdmin(t, pool, "org.staff.view")
	c, err := card(t, pool, uEdit, anna)
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	if c.Account != AccountLinked || c.User == nil || c.User.Name != "Anna K." || c.User.Email != "anna@example.com" {
		t.Errorf("linked: %+v %+v", c.Account, c.User)
	}
	// A linked employee shows no invitation, even one still valid.
	if _, err := pool.Exec(ctx, `INSERT INTO invitations (id, employee_id, code, expires_at, created_by, created_at)
		VALUES (gen_random_uuid(), $1, 'ANNA000001', '2026-12-20', $2, now())`, anna, uEdit); err != nil {
		t.Fatal(err)
	}
	if c, err = card(t, pool, uEdit, anna); err != nil || c.Account != AccountLinked || c.Invitation != nil {
		t.Errorf("linked with an invitation out: %+v %+v, %v", c.Account, c.Invitation, err)
	}

	c, err = card(t, pool, uEdit, eve)
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	if c.Account != AccountInvited || c.User != nil || c.Invitation == nil || c.Invitation.Code != "EVE0000001" {
		t.Errorf("invited: %+v %+v %+v", c.Account, c.User, c.Invitation)
	}
	// With staff.view only the state is shown, not the code.
	c, err = card(t, pool, uView, eve)
	if err != nil || c.Account != AccountInvited || c.Invitation != nil {
		t.Errorf("view only: %+v, %v", c.Invitation, err)
	}
	// Once Eve holds a role with rights the reader lacks, the reader could not have created the
	// invitation, so the code is not shown to them.
	var row string
	if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now()) RETURNING id::text`,
		eve, ids["Supervisor"]).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		VALUES (gen_random_uuid(), $1, $2, now())`, row, p1); err != nil {
		t.Fatal(err)
	}
	c, err = card(t, pool, uEdit, eve)
	if err != nil || c.Account != AccountInvited || c.Invitation != nil {
		t.Errorf("a richer employee: %+v %+v, %v", c.Account, c.Invitation, err)
	}
}

func TestPayIsShownWithPayrollViewReachingTheRow(t *testing.T) {
	pool, ids := giveFixture(t)
	// Boris: Barista at P2 (no pay), Cook at P1 and P2 (12.50), Accountant (1500, Mondays).
	if _, err := give(t, pool, uEdit, boris, Assignment{RoleID: ids["Cook"], StartsOn: past,
		Points: []pgtype.UUID{uuid(t, p1), uuid(t, p2)}}); err != nil {
		t.Fatalf("give Cook: %v", err)
	}
	if _, err := give(t, pool, uEdit, boris, Assignment{RoleID: ids["Accountant"], StartsOn: past,
		Schedule: []ScheduleDay{{Weekday: 1, StartsAt: "09:00", EndsAt: "17:00"}}}); err != nil {
		t.Fatalf("give Accountant: %v", err)
	}
	row := func(c Card, name string) RoleRow {
		t.Helper()
		i := slices.IndexFunc(c.Roles, func(r RoleRow) bool { return r.Name == name })
		if i < 0 {
			t.Fatalf("no %s row in %+v", name, c.Roles)
		}
		return c.Roles[i]
	}

	grantAdmin(t, pool, "org.staff.view")
	c, err := card(t, pool, uEdit, boris)
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	for _, name := range []string{"Barista", "Cook", "Accountant"} {
		if row(c, name).Pay != nil {
			t.Errorf("%s pay shown without payroll.view", name)
		}
	}
	if acc := row(c, "Accountant"); !acc.Salaried || len(acc.Schedule) != 1 || acc.Schedule[0].StartsAt != "09:00" {
		t.Errorf("Accountant = %+v, want salaried with Monday's hours", acc)
	}

	// point.payroll.view at P1 reaches the Cook row (at P1 and P2) and the org row, not the
	// Barista row at P2.
	grantRole(t, pool, "Shift lead", "point.staff.view", "point.payroll.view")
	if c, err = card(t, pool, uPoint, boris); err != nil {
		t.Fatalf("card from P1: %v", err)
	}
	if cook := row(c, "Cook"); cook.Pay == nil || cook.Pay.HourlyRate != "12.50" || cook.Pay.Salary != "" {
		t.Errorf("Cook from P1 = %+v", cook.Pay)
	}
	if acc := row(c, "Accountant"); acc.Pay == nil || acc.Pay.Salary != "1500.00" {
		t.Errorf("Accountant from P1 = %+v", acc.Pay)
	}
	if row(c, "Barista").Pay != nil {
		t.Errorf("the Barista row at P2 is shown from P1")
	}

	// org.payroll.view shows every row.
	grantAdmin(t, pool, "org.payroll.view")
	if c, err = card(t, pool, uEdit, boris); err != nil {
		t.Fatalf("card: %v", err)
	}
	for _, name := range []string{"Barista", "Cook", "Accountant"} {
		if row(c, name).Pay == nil {
			t.Errorf("%s pay hidden with org.payroll.view", name)
		}
	}
}

func TestTheRolesThatMayBeGiven(t *testing.T) {
	pool, _ := giveFixture(t)
	grantAdmin(t, pool, "org.staff.view")
	// The roles are read with staff.edit alone: Admin does not hold org.roles.view.
	if _, err := subject(t, pool, uEdit).Can(access.OrgRolesView, access.OrgResource{ID: uuid(t, orgID)}); !errors.Is(err, access.ErrNotFound) {
		t.Fatalf("Admin holds org.roles.view: %v", err)
	}
	c, err := card(t, pool, uEdit, eve)
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	// Admin holds org.staff.edit: a role with no rights is given anywhere, with no amounts shown.
	cook, ok := givableNamed(c, "Cook")
	if !ok || cook.Level != "point" || !slices.Equal(cook.Points, []pgtype.UUID{uuid(t, p1), uuid(t, p2)}) ||
		cook.DefaultPay != nil || cook.Salaried {
		t.Errorf("Cook = %+v, %v", cook, ok)
	}
	if acc, ok := givableNamed(c, "Accountant"); !ok || !acc.Salaried || len(acc.Points) != 0 || acc.DefaultPay != nil {
		t.Errorf("Accountant = %+v, %v", acc, ok)
	}
	// A role with rights the giver does not hold, and an archived one, are not offered.
	for _, name := range []string{"Supervisor", "Old"} {
		if _, ok := givableNamed(c, name); ok {
			t.Errorf("%s is offered", name)
		}
	}
	// Default pay with payroll.view.
	grantAdmin(t, pool, "org.payroll.view")
	if c, err = card(t, pool, uEdit, eve); err != nil {
		t.Fatalf("card: %v", err)
	}
	if cook, _ := givableNamed(c, "Cook"); cook.DefaultPay == nil || cook.DefaultPay.HourlyRate != "12.50" {
		t.Errorf("Cook's default pay = %+v", cook.DefaultPay)
	}
	if acc, _ := givableNamed(c, "Accountant"); acc.DefaultPay == nil || acc.DefaultPay.Salary != "1500.00" {
		t.Errorf("Accountant's default pay = %+v", acc.DefaultPay)
	}

	// A point.staff.edit at P1 offers a point role at P1 only, and no org role.
	grantRole(t, pool, "Shift lead", "point.staff.view")
	if c, err = card(t, pool, uPoint, eve); err != nil {
		t.Fatalf("card: %v", err)
	}
	if cook, ok := givableNamed(c, "Cook"); !ok || !slices.Equal(cook.Points, []pgtype.UUID{uuid(t, p1)}) {
		t.Errorf("Cook from P1 = %+v, %v", cook, ok)
	}
	if _, ok := givableNamed(c, "Accountant"); ok {
		t.Errorf("an org role is offered with point.staff.edit")
	}

	// Nothing is given on one's own card.
	if c, err = card(t, pool, uEdit, "00000000-0000-0000-0000-00000000ee07"); err != nil || len(c.Givable) != 0 {
		t.Errorf("own card: %+v, %v", c.Givable, err)
	}
}

// grantRole adds rights to a role of the fixture's organisation.
func grantRole(t *testing.T, pool *pgxpool.Pool, role string, rights ...string) {
	t.Helper()
	for _, r := range rights {
		if _, err := pool.Exec(context.Background(), `INSERT INTO role_rights (id, role_id, "right")
			SELECT gen_random_uuid(), id, $1 FROM roles WHERE org_id = $2 AND name = $3`, r, orgID, role); err != nil {
			t.Fatal(err)
		}
	}
}
