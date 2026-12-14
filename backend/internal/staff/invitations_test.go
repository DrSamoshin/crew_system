package staff

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

const week = 7 * 24 * time.Hour

const uNew = "00000000-0000-0000-0000-0000000000a9"

func addUser(t *testing.T, pool *pgxpool.Pool, id string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'New', now(), now())`, id); err != nil {
		t.Fatal(err)
	}
}

func TestCreatingAnInvitation(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	inv, err := CreateInvitation(ctx, pool, subject(t, pool, uEdit), uuid(t, boris), week, now)
	if err != nil {
		t.Fatalf("CreateInvitation: %v", err)
	}
	if len(inv.Code) != 10 || !inv.ExpiresAt.Equal(now.Add(week)) {
		t.Errorf("invitation = %+v, want a 10-letter code for 7 days", inv)
	}
	// The code is a bearer credential: not in the log.
	var logged bool
	if err := pool.QueryRow(ctx, `SELECT payload::text LIKE '%' || $1 || '%' FROM audit_records
		WHERE action = $2`, inv.Code, ActionCreateInvitation).Scan(&logged); err != nil || logged {
		t.Errorf("code in the log %v, %v", logged, err)
	}
	if _, err := CreateInvitation(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), week, now); !errors.Is(err, ErrAlreadyLinked) {
		t.Errorf("an employee with a user: error %v, want %v", err, ErrAlreadyLinked)
	}
	if _, err := CreateInvitation(ctx, pool, subject(t, pool, uPoint), uuid(t, lead), week, now); !errors.Is(err, ErrOwnEmployee) {
		t.Errorf("one's own employee: error %v, want %v", err, ErrOwnEmployee)
	}
	// The lead holds point.staff.edit at P1; Boris works at P2.
	if _, err := CreateInvitation(ctx, pool, subject(t, pool, uPoint), uuid(t, boris), week, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("outside the scope: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestTheCreatorHoldsEveryRightOfTheEmployeesRoles(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// Dan, former, is given the lead's role from today: point.staff.edit at P1, which Admin lacks.
	if _, err := pool.Exec(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), $1, id, '2026-12-01', now(), now() FROM roles WHERE org_id = $2 AND name = 'Shift lead'`,
		dan, orgID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		SELECT gen_random_uuid(), er.id, $2, now() FROM employee_roles er JOIN roles r ON r.id = er.role_id
		WHERE er.employee_id = $1 AND r.name = 'Shift lead'`, dan, p1); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateInvitation(ctx, pool, subject(t, pool, uEdit), uuid(t, dan), week, now); !errors.Is(err, ErrNotHeld) {
		t.Errorf("a richer employee: error %v, want %v", err, ErrNotHeld)
	}
	// The lead holds every right of the lead's role at P1.
	if _, err := CreateInvitation(ctx, pool, subject(t, pool, uPoint), uuid(t, dan), week, now); err != nil {
		t.Errorf("by the lead: %v", err)
	}
}

func TestRevokingAValidInvitationKeepsTheRow(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	inv, err := CreateInvitation(ctx, pool, subject(t, pool, uEdit), uuid(t, boris), week, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := RevokeInvitation(ctx, pool, subject(t, pool, uEdit), uuid(t, boris), inv.ID, now); err != nil {
		t.Fatalf("RevokeInvitation: %v", err)
	}
	var revokedAt pgtype.Timestamptz
	if err := pool.QueryRow(ctx, `SELECT revoked_at FROM invitations WHERE id = $1`, inv.ID).Scan(&revokedAt); err != nil ||
		!revokedAt.Time.Equal(now) {
		t.Errorf("the row: revoked_at %v, %v; want it kept with %v", revokedAt, err, now)
	}
	addUser(t, pool, uNew)
	var refused RefusedError
	if _, _, err := AcceptInvitation(ctx, pool, uuid(t, uNew), inv.Code, now); !errors.As(err, &refused) ||
		refused.Status != InvitationRevoked {
		t.Errorf("accepting a revoked one: error %v", err)
	}
	info, err := InvitationByCode(ctx, pool, inv.Code, now)
	if err != nil || info.Status != InvitationRevoked || info.Employee != "" {
		t.Errorf("read after revoking = %+v, %v; want revoked, no names", info, err)
	}
	if err := RevokeInvitation(ctx, pool, subject(t, pool, uEdit), uuid(t, boris), inv.ID, now); !errors.Is(err, ErrNotRevocable) {
		t.Errorf("revoked twice: error %v, want %v", err, ErrNotRevocable)
	}
}

func TestThePublicReadSaysWhomItIsForOrWhyNot(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	inv, err := CreateInvitation(ctx, pool, subject(t, pool, uEdit), uuid(t, boris), week, now)
	if err != nil {
		t.Fatal(err)
	}
	info, err := InvitationByCode(ctx, pool, inv.Code, now)
	if err != nil || info.Status != InvitationValid || info.Organisation != "Coffee" || info.Employee != "Boris" {
		t.Errorf("valid = %+v, %v", info, err)
	}
	if info, _ := InvitationByCode(ctx, pool, inv.Code, now.Add(week)); info.Status != InvitationExpired {
		t.Errorf("after a week = %+v, want expired", info)
	}
	if _, err := InvitationByCode(ctx, pool, "NOSUCHCODE", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("unknown code: error %v, want %v", err, access.ErrNotFound)
	}
	if _, err := pool.Exec(ctx, `UPDATE organisations SET is_active = false WHERE id = $1`, orgID); err != nil {
		t.Fatal(err)
	}
	if info, _ := InvitationByCode(ctx, pool, inv.Code, now); info.Status != InvitationDeactivated {
		t.Errorf("organisation deactivated = %+v", info)
	}
	addUser(t, pool, uNew)
	var refused RefusedError
	if _, _, err := AcceptInvitation(ctx, pool, uuid(t, uNew), inv.Code, now); !errors.As(err, &refused) ||
		refused.Status != InvitationDeactivated {
		t.Errorf("accepting in a deactivated organisation: error %v", err)
	}
}

func TestAcceptingLinksTheUserOnce(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	addUser(t, pool, uNew)
	inv, err := CreateInvitation(ctx, pool, subject(t, pool, uEdit), uuid(t, boris), week, now)
	if err != nil {
		t.Fatal(err)
	}
	// A user who is already another employee of the organisation is refused.
	_, _, err = AcceptInvitation(ctx, pool, uuid(t, uAnna), inv.Code, now)
	var refused RefusedError
	if !errors.As(err, &refused) || refused.Status != InvitationOtherEmployee {
		t.Errorf("Anna's user: error %v, want %s", err, InvitationOtherEmployee)
	}
	if _, _, err := AcceptInvitation(ctx, pool, uuid(t, uNew), inv.Code, now.Add(week)); !errors.As(err, &refused) ||
		refused.Status != InvitationExpired {
		t.Errorf("expired: error %v", err)
	}
	org, employee, err := AcceptInvitation(ctx, pool, uuid(t, uNew), inv.Code, now)
	if err != nil || org != uuid(t, orgID) || employee != uuid(t, boris) {
		t.Fatalf("AcceptInvitation: %v, %v, %v", org, employee, err)
	}
	var user pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT user_id FROM employees WHERE id = $1`, boris).Scan(&user); err != nil ||
		user != uuid(t, uNew) {
		t.Errorf("Boris's user %v, %v", user, err)
	}
	var acted pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT org_id FROM audit_records WHERE action = $1`, ActionAcceptInvitation).Scan(&acted); err != nil ||
		acted != uuid(t, orgID) {
		t.Errorf("recorded in %v, %v", acted, err)
	}
	if _, _, err := AcceptInvitation(ctx, pool, uuid(t, uNew), inv.Code, now); !errors.As(err, &refused) ||
		refused.Status != InvitationUsed {
		t.Errorf("used twice: error %v", err)
	}
}

func TestAnInvitationForALinkedEmployeeIsRefused(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	addUser(t, pool, uNew)
	inv, err := CreateInvitation(ctx, pool, subject(t, pool, uEdit), uuid(t, boris), week, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE employees SET user_id = $1 WHERE id = $2`, uNew, boris); err != nil {
		t.Fatal(err)
	}
	var refused RefusedError
	if _, _, err := AcceptInvitation(ctx, pool, uuid(t, uNew), inv.Code, now); !errors.As(err, &refused) ||
		refused.Status != InvitationLinked {
		t.Errorf("error %v, want %s", err, InvitationLinked)
	}
}

func TestUnlinkingKeepsTheEmployee(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	rowsOf := func() string {
		var rows string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(string_agg(er::text, ';' ORDER BY er.id), '')
			FROM employee_roles er WHERE employee_id = $1`, anna).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	before := rowsOf()
	if err := UnlinkUser(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), now); err != nil {
		t.Fatalf("UnlinkUser: %v", err)
	}
	var user pgtype.UUID
	var name string
	if err := pool.QueryRow(ctx, `SELECT user_id, display_name FROM employees WHERE id = $1`, anna).Scan(&user,
		&name); err != nil || user.Valid || name != "Anna" {
		t.Errorf("after unlinking: user %v, name %q, %v", user, name, err)
	}
	// Roles, with their pay and periods, stay as they were.
	if after := rowsOf(); after == "" || after != before {
		t.Errorf("roles changed: %q, was %q", after, before)
	}
	// The log is the whole history of links.
	var was, is string
	if err := pool.QueryRow(ctx, `SELECT payload->'before'->('employees/' || $2)->>'user_id',
		COALESCE(payload->'after'->('employees/' || $2)->>'user_id', 'null')
		FROM audit_records WHERE action = $1`, ActionUnlinkUser, anna).Scan(&was, &is); err != nil ||
		was != uAnna || is != "null" {
		t.Errorf("recorded user %q → %q, %v; want %s → null", was, is, err, uAnna)
	}
	if err := UnlinkUser(ctx, pool, subject(t, pool, uEdit), uuid(t, anna), now); !errors.Is(err, ErrNotLinked) {
		t.Errorf("twice: error %v, want %v", err, ErrNotLinked)
	}
}

func TestTheLastOwnerWithAUserIsNotUnlinked(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	const owner = "00000000-0000-0000-0000-00000000ee21"
	addUser(t, pool, uNew)
	for _, q := range []string{
		`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000c021', 'org', '` + orgID + `', 'Owner', true, now(), now())`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ('` + owner + `', '` + orgID + `', '` + uNew + `', 'Owner', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + owner + `', '00000000-0000-0000-0000-00000000c021', '2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := UnlinkUser(ctx, pool, subject(t, pool, uEdit), uuid(t, owner), now); !errors.Is(err, ErrLastOwnerUser) {
		t.Errorf("error %v, want %v", err, ErrLastOwnerUser)
	}
}
