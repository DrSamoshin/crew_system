package report

import (
	"context"
	"errors"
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

func TestTheMonthReport(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()

	m, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November)
	if err != nil {
		t.Fatal(err)
	}
	if !m.WithLabour || len(m.Points) != 2 {
		t.Fatalf("report = %+v", m)
	}
	// A works 21 weekdays and carries all the shared costs: 100 of the organisation and 100 written
	// off the shared laptop.
	a, b := m.Points[0], m.Points[1]
	if a.Name != "A" || a.Labour == nil || !a.Labour.IsZero() || !a.Before.IsZero() || a.WorkingDays != 21 ||
		a.Share.StringFixed(2) != "200.00" || a.After.StringFixed(2) != "200.00" {
		t.Errorf("A = %+v", a)
	}
	// B is not open yet: its own costs, no working days, no share.
	if b.Name != "B" || b.Costs.StringFixed(2) != "50.00" || b.Before.StringFixed(2) != "50.00" || b.WorkingDays != 0 ||
		!b.Share.IsZero() || b.After.StringFixed(2) != "50.00" {
		t.Errorf("B = %+v", b)
	}
	if m.Totals.Own.StringFixed(2) != "50.00" || m.Totals.Shared.StringFixed(2) != "200.00" ||
		m.Totals.Total.StringFixed(2) != "250.00" || !m.Totals.Undistributed.IsZero() {
		t.Errorf("totals = %+v", m.Totals)
	}

	// No point works in October 2025: the shared costs stay on the organisation.
	oct, err := Read(ctx, pool, subject(t, pool, owner), 2025, time.October)
	if err != nil || len(oct.Points) != 0 || oct.Totals.Undistributed.StringFixed(2) != "30.00" ||
		oct.Totals.Total.StringFixed(2) != "30.00" {
		t.Errorf("october 2025: %+v %v", oct, err)
	}

	// Without payroll.view there is no labour line.
	v, err := Read(ctx, pool, subject(t, pool, viewer), 2026, time.November)
	if err != nil || v.WithLabour || len(v.Points) != 2 || v.Points[0].Labour != nil ||
		v.Totals.Total.StringFixed(2) != "250.00" {
		t.Errorf("without labour: %+v %v", v, err)
	}
	if _, err := Read(ctx, pool, subject(t, pool, nobody), 2026, time.November); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without costs.view: %v", err)
	}
}

func TestTheMonthReportAddsUp(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// A second point working on weekdays, so the shared costs split with a cent left; a salary at A
	// and one of an organisation role, which is shared; an item at A; and a shared cost of 0.01.
	const pointC = "00000000-0000-0000-0000-00000000ab03"
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'C', 'Europe/Vilnius', '2026-01-01', now(), now())`, pointC, orgID)
	exec(`INSERT INTO point_hours (id, point_id, hours, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), $1, hours, starts_on, now(), now() FROM point_hours WHERE point_id = $2`, pointC, pointA)
	for _, r := range []struct{ level, point, salary string }{{"point", pointA, "1500"}, {"org", "", "301"}} {
		var roleID, empID, erID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, now(), now()) RETURNING id::text`, r.level, orgID, "Paid "+r.level).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Paid', now(), now()) RETURNING id::text`, orgID).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, $3, '2025-01-01', now(), now()) RETURNING id::text`,
			empID, roleID, r.salary).Scan(&erID); err != nil {
			t.Fatal(err)
		}
		if r.point != "" {
			exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
				VALUES (gen_random_uuid(), $1, $2, now())`, erID, r.point)
		}
	}
	var item string
	if err := pool.QueryRow(ctx, `INSERT INTO equipment (id, org_id, name, bought_on, price, useful_life_months,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 'Grinder', '2026-11-01', 2400, 24, now(), now())
		RETURNING id::text`, orgID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO equipment_points (id, equipment_id, point_id, starts_on, created_at)
		VALUES (gen_random_uuid(), $1, $2, '2026-11-01', now())`, item, pointA)
	exec(`INSERT INTO costs (id, org_id, category_id, name, kind, amount, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), $1, id, 'Cent', 'one_off', 0.01, '2026-11-11', now(), now()
		FROM cost_categories WHERE org_id = $1`, orgID)

	m, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November)
	if err != nil {
		t.Fatal(err)
	}
	v, err := Read(ctx, pool, subject(t, pool, viewer), 2026, time.November)
	if err != nil {
		t.Fatal(err)
	}
	pay, err := payrollMonth(ctx, pool, subject(t, pool, owner))
	if err != nil {
		t.Fatal(err)
	}
	if pay.shared.IsZero() || pay.labour[pointA].IsZero() {
		t.Fatalf("the fixture has no pay: %+v", pay)
	}
	// The shared part of payroll joins the shared costs; without payroll.view it is not there.
	if !m.Totals.Shared.Sub(v.Totals.Shared).Equal(pay.shared) {
		t.Errorf("shared %s with payroll, %s without, payroll's shared part %s", m.Totals.Shared, v.Totals.Shared,
			pay.shared)
	}
	for _, r := range []Month{m, v} {
		own, shares, after := r.Totals.Undistributed.Sub(r.Totals.Undistributed), r.Totals.Undistributed,
			r.Totals.Undistributed
		for _, p := range r.Points {
			before := p.Costs.Add(p.WriteOff)
			if p.Labour != nil {
				before = before.Add(*p.Labour)
			}
			if !p.Before.Equal(before) || !p.After.Equal(p.Before.Add(p.Share)) {
				t.Errorf("%s does not add up: %+v", p.Name, p)
			}
			own, shares, after = own.Add(p.Before), shares.Add(p.Share), after.Add(p.After)
			if p.Name == "A" {
				if p.WriteOff.StringFixed(2) != "100.00" {
					t.Errorf("A writes off %s, want 100.00", p.WriteOff)
				}
				if p.Labour != nil && !p.Labour.Equal(pay.labour[pointA]) {
					t.Errorf("A's labour %s, payroll's %s", p.Labour, pay.labour[pointA])
				}
			}
		}
		if !own.Equal(r.Totals.Own) || !shares.Equal(r.Totals.Shared) || !after.Equal(r.Totals.Total) ||
			!r.Totals.Total.Equal(r.Totals.Own.Add(r.Totals.Shared)) {
			t.Errorf("totals do not add up: %+v (own %s, shares %s, after %s)", r.Totals, own, shares, after)
		}
	}
	// A and C work the same days: the cent left goes to A, created first.
	var a, c Point
	for _, p := range m.Points {
		switch p.Name {
		case "A":
			a = p
		case "C":
			c = p
		}
	}
	if !a.Share.Sub(c.Share).Equal(decimalCent) && !a.Share.Equal(c.Share) {
		t.Errorf("shares A %s, C %s", a.Share, c.Share)
	}
}
