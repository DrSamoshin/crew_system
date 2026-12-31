package report

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

var now = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

const (
	orgID  = "00000000-0000-0000-0000-00000000aa01"
	pointA = "00000000-0000-0000-0000-00000000ab01" // open since 2026-01-01, Monday to Friday
	pointB = "00000000-0000-0000-0000-00000000ab02" // opens 2027-01-01
	owner  = "00000000-0000-0000-0000-0000000000a1" // holds Owner
	viewer = "00000000-0000-0000-0000-0000000000a2" // org.costs.view only
	nobody = "00000000-0000-0000-0000-0000000000a3" // org.staff.view only
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		t.Fatal(err)
	}
	return u
}

// fixture: an organisation with a point open on weekdays and one not open yet, a shared one-off cost
// in November and one in October 2025, a cost of the point not open yet, and a shared item written off
// at 100 a month from November.
func fixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Org', now(), now())`, orgID)
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'A', 'Europe/Vilnius', '2026-01-01', now(), now())`, pointA, orgID)
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'B', 'Europe/Vilnius', '2027-01-01', now(), now())`, pointB, orgID)
	exec(`INSERT INTO point_hours (id, point_id, hours, starts_on, created_at, updated_at) VALUES (gen_random_uuid(), $1,
		'{"monday":{"open":"08:00","close":"20:00"},"tuesday":{"open":"08:00","close":"20:00"},
		"wednesday":{"open":"08:00","close":"20:00"},"thursday":{"open":"08:00","close":"20:00"},
		"friday":{"open":"08:00","close":"20:00"}}', '2026-01-01', now(), now())`, pointA)
	give := func(user, name string, isOwner bool, rights []access.Right) {
		t.Helper()
		var roleID, empID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, $2, $3, now(), now()) RETURNING id::text`, orgID, name, isOwner).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, string(r))
		}
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`, orgID, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, '2025-01-01', now(), now())`, empID, roleID)
	}
	give(owner, "Owner", true, access.OwnerRights())
	give(viewer, "Accountant", false, []access.Right{access.OrgCostsView})
	give(nobody, "HR", false, []access.Right{access.OrgStaffView})

	var category string
	if err := pool.QueryRow(ctx, `INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Other', now(), now()) RETURNING id::text`, orgID).Scan(&category); err != nil {
		t.Fatal(err)
	}
	cost := func(point any, amount, on string) {
		t.Helper()
		exec(`INSERT INTO costs (id, org_id, point_id, category_id, name, kind, amount, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, 'X', 'one_off', $4, $5, now(), now())`, orgID, point, category, amount, on)
	}
	cost(nil, "100", "2026-11-10")
	cost(nil, "30", "2025-10-10")
	cost(pointB, "50", "2026-11-05")
	var item string
	if err := pool.QueryRow(ctx, `INSERT INTO equipment (id, org_id, name, bought_on, price, useful_life_months,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 'Laptop', '2026-11-01', 1200, 12, now(), now())
		RETURNING id::text`, orgID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO equipment_points (id, equipment_id, starts_on, created_at)
		VALUES (gen_random_uuid(), $1, '2026-11-01', now())`, item)
	return pool
}

func subject(t *testing.T, pool *pgxpool.Pool, user string) *access.Subject {
	t.Helper()
	s, err := access.Load(context.Background(), pool, uuid(t, user), uuid(t, orgID), now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

// By category (docs/web/costs.md#month-report): a row for each category with a cost in the month and the write-off of
// equipment last; a column for each point, the shared part and a total, and no labour.
func TestTheTableByCategory(t *testing.T) {
	pool := fixture(t)
	p, err := ReadProfit(context.Background(), pool, subject(t, pool, owner), 2026, time.November, false, false)
	if err != nil {
		t.Fatal(err)
	}
	// One category, Other: 50 at B and 100 shared; then the write-off, 100 of the shared laptop.
	if len(p.Categories) != 2 {
		t.Fatalf("categories = %+v", p.Categories)
	}
	other, equip := p.Categories[0], p.Categories[1]
	if other.Name != "Other" || other.Equipment || len(other.Points) != 2 || !other.Points[0].IsZero() ||
		other.Points[1].StringFixed(2) != "50.00" || other.Shared.StringFixed(2) != "100.00" ||
		other.Total.StringFixed(2) != "150.00" {
		t.Errorf("Other = %+v", other)
	}
	if !equip.Equipment || equip.Shared.StringFixed(2) != "100.00" || equip.Total.StringFixed(2) != "100.00" {
		t.Errorf("the write-off = %+v", equip)
	}
}

// In a month when no point works what is common stays with the organisation.
func TestCommonCostsStayWithTheOrganisationWhenNoPointWorks(t *testing.T) {
	pool := fixture(t)
	p, err := ReadProfit(context.Background(), pool, subject(t, pool, owner), 2025, time.October, false, false)
	if err != nil || p.Organisation == nil || len(p.Points) != 0 {
		t.Fatalf("October 2025 = %+v %v", p, err)
	}
	if p.Organisation.Common.StringFixed(2) != "30.00" || p.Organisation.Net.StringFixed(2) != "-30.00" {
		t.Errorf("the organisation in October 2025 = %+v", *p.Organisation)
	}
}
