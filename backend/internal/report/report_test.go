package report

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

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

	m, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !m.WithLabour || len(m.Points) != 2 {
		t.Fatalf("report = %+v", m)
	}
	// A works 21 weekdays and carries all the shared costs: 100 of the organisation and 100 written
	// off the shared laptop.
	a, b := m.Points[0], m.Points[1]
	if a.Name != "A" || a.Labour == nil || !a.Labour.IsZero() || !a.Before.IsZero() || *a.WorkingDays != 21 ||
		a.Share.StringFixed(2) != "200.00" || a.After.StringFixed(2) != "200.00" {
		t.Errorf("A = %+v", a)
	}
	// B is not open yet: its own costs, no working days, no share.
	if b.Name != "B" || b.Costs.StringFixed(2) != "50.00" || b.Before.StringFixed(2) != "50.00" || *b.WorkingDays != 0 ||
		!b.Share.IsZero() || b.After.StringFixed(2) != "50.00" {
		t.Errorf("B = %+v", b)
	}
	if m.Totals.Own.StringFixed(2) != "50.00" || m.Totals.Shared.StringFixed(2) != "200.00" ||
		m.Totals.Total.StringFixed(2) != "250.00" || !m.Totals.Undistributed.IsZero() {
		t.Errorf("totals = %+v", m.Totals)
	}

	// No point works in October 2025: the shared costs stay on the organisation.
	oct, err := Read(ctx, pool, subject(t, pool, owner), 2025, time.October, false, false)
	if err != nil || len(oct.Points) != 0 || oct.Totals.Undistributed.StringFixed(2) != "30.00" ||
		oct.Totals.Total.StringFixed(2) != "30.00" {
		t.Errorf("october 2025: %+v %v", oct, err)
	}

	// Without payroll.view there is no labour line.
	v, err := Read(ctx, pool, subject(t, pool, viewer), 2026, time.November, false, false)
	if err != nil || v.WithLabour || len(v.Points) != 2 || v.Points[0].Labour != nil ||
		v.Totals.Total.StringFixed(2) != "250.00" {
		t.Errorf("without labour: %+v %v", v, err)
	}
	if _, err := Read(ctx, pool, subject(t, pool, nobody), 2026, time.November, false, false); !errors.Is(err, access.ErrNotFound) {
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

	m, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, false)
	if err != nil {
		t.Fatal(err)
	}
	v, err := Read(ctx, pool, subject(t, pool, viewer), 2026, time.November, false, false)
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
	if !m.Totals.Shared.Sub(*v.Totals.Shared).Equal(pay.shared) {
		t.Errorf("shared %s with payroll, %s without, payroll's shared part %s", m.Totals.Shared, v.Totals.Shared,
			pay.shared)
	}
	for _, r := range []Month{m, v} {
		own, shares, after := decimal.Zero, *r.Totals.Undistributed, *r.Totals.Undistributed
		for _, p := range r.Points {
			before := p.Costs.Add(p.WriteOff)
			if p.Labour != nil {
				before = before.Add(*p.Labour)
			}
			if !p.Before.Equal(before) || !p.After.Equal(p.Before.Add(*p.Share)) {
				t.Errorf("%s does not add up: %+v", p.Name, p)
			}
			own, shares, after = own.Add(p.Before), shares.Add(*p.Share), after.Add(*p.After)
			if p.Name == "A" {
				if p.WriteOff.StringFixed(2) != "100.00" {
					t.Errorf("A writes off %s, want 100.00", p.WriteOff)
				}
				if p.Labour != nil && !p.Labour.Equal(pay.labour[pointA]) {
					t.Errorf("A's labour %s, payroll's %s", p.Labour, pay.labour[pointA])
				}
			}
		}
		if !own.Equal(r.Totals.Own) || !shares.Equal(*r.Totals.Shared) || !after.Equal(r.Totals.Total) ||
			!r.Totals.Total.Equal(r.Totals.Own.Add(*r.Totals.Shared)) {
			t.Errorf("totals do not add up: %+v (own %s, shares %s, after %s)", r.Totals, own, shares, after)
		}
	}
	// Labour is not in the table by category: its rows add up to the costs and the write-off.
	for _, r := range []Month{m, v} {
		rows, lines := decimal.Zero, decimal.Zero
		for _, c := range r.Categories {
			rows = rows.Add(c.Total)
		}
		for _, p := range r.Points {
			lines = lines.Add(p.Costs).Add(p.WriteOff)
		}
		sharedNotPay := *r.Totals.Shared
		if r.WithLabour {
			sharedNotPay = sharedNotPay.Sub(pay.shared)
		}
		if !rows.Equal(lines.Add(sharedNotPay)) {
			t.Errorf("by category %s, costs and write-off %s and shared without payroll %s", rows, lines, sharedNotPay)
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
	if !a.Share.Sub(*c.Share).Equal(decimalCent) && !a.Share.Equal(*c.Share) {
		t.Errorf("shares A %s, C %s", a.Share, c.Share)
	}
}

func TestTheTableByCategory(t *testing.T) {
	pool := fixture(t)
	m, err := Read(context.Background(), pool, subject(t, pool, owner), 2026, time.November, false, false)
	if err != nil {
		t.Fatal(err)
	}
	// One category, Other: 50 at B and 100 shared; then the write-off, 100 of the shared laptop.
	if len(m.Categories) != 2 {
		t.Fatalf("categories = %+v", m.Categories)
	}
	other, equip := m.Categories[0], m.Categories[1]
	if other.Name != "Other" || other.Equipment || len(other.Points) != 2 || !other.Points[0].IsZero() ||
		other.Points[1].StringFixed(2) != "50.00" || other.Shared.StringFixed(2) != "100.00" ||
		other.Total.StringFixed(2) != "150.00" {
		t.Errorf("Other = %+v", other)
	}
	if !equip.Equipment || equip.Shared.StringFixed(2) != "100.00" || equip.Total.StringFixed(2) != "100.00" {
		t.Errorf("the write-off = %+v", equip)
	}
}

func TestAReaderOfOnePoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	const reader = "00000000-0000-0000-0000-0000000000a4"
	var roleID, empID, erID string
	if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), 'point', $1, 'Manager', now(), now()) RETURNING id::text`, orgID).Scan(&roleID); err != nil {
		t.Fatal(err)
	}
	for _, r := range []access.Right{access.PointCostsView} {
		if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`,
			roleID, string(r)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'M', now(), now())`,
		reader); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 'M', now(), now()) RETURNING id::text`, orgID, reader).Scan(&empID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, '2025-01-01', now(), now()) RETURNING id::text`, empID, roleID).Scan(&erID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		VALUES (gen_random_uuid(), $1, $2, now())`, erID, pointB); err != nil {
		t.Fatal(err)
	}

	m, err := Read(ctx, pool, subject(t, pool, reader), 2026, time.November, false, false)
	if err != nil {
		t.Fatal(err)
	}
	// B only, without labour (no payroll.view at B), and nothing shared.
	if m.WithLabour || len(m.Points) != 1 || m.Points[0].Name != "B" || m.Points[0].Labour != nil ||
		m.Points[0].Share != nil || m.Points[0].WorkingDays != nil || m.Points[0].After != nil ||
		m.Totals.Shared != nil || m.Totals.Undistributed != nil || m.Totals.Total.StringFixed(2) != "50.00" {
		t.Errorf("a reader of B: %+v", m)
	}
	if len(m.Categories) != 2 || m.Categories[0].Shared != nil || len(m.Categories[0].Points) != 1 ||
		m.Categories[0].Total.StringFixed(2) != "50.00" || !m.Categories[1].Equipment ||
		!m.Categories[1].Total.IsZero() {
		t.Errorf("by category: %+v", m.Categories)
	}

	// Costs at A too, and payroll.view at B only: payroll.view does not reach every point, so no labour.
	var payRole, payER string
	if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), 'point', $1, 'Payroll at B', now(), now()) RETURNING id::text`, orgID).Scan(&payRole); err != nil {
		t.Fatal(err)
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'point.payroll.view')`, []any{payRole}},
		{`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
			VALUES (gen_random_uuid(), $1, $2, now())`, []any{erID, pointA}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, '2025-01-01', now(), now()) RETURNING id::text`, empID, payRole).Scan(&payER); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		VALUES (gen_random_uuid(), $1, $2, now())`, payER, pointB); err != nil {
		t.Fatal(err)
	}
	if m, err := Read(ctx, pool, subject(t, pool, reader), 2026, time.November, false, false); err != nil || m.WithLabour {
		t.Errorf("payroll.view at B of A and B: %+v %v", m, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM employee_role_points WHERE employee_role_id = $1 AND point_id = $2`,
		erID, pointA); err != nil {
		t.Fatal(err)
	}

	// With point.payroll.view at B as well, labour is in it.
	if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`,
		roleID, string(access.PointPayrollView)); err != nil {
		t.Fatal(err)
	}
	if m, err := Read(ctx, pool, subject(t, pool, reader), 2026, time.November, false, false); err != nil || !m.WithLabour ||
		m.Points[0].Labour == nil {
		t.Errorf("with payroll.view at B: %+v %v", m, err)
	}
}

// Taxes on pay in November 2026: a list of one tax paid on top, 10%. Kai, a manager at A with a salary
// of 600, is A's labour: 600 and 60 of taxes. Lea, an accountant of 1000 in an organisation role, is a
// shared cost: 1000 and 100 of taxes, distributed with the other shared costs onto A, the only point
// with working days.
func TestTheMonthReportWithTaxes(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	paid := func(name, level string, salary int, point any) {
		t.Helper()
		var roleID, empID, rowID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, now(), now()) RETURNING id::text`, level, orgID, name).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, now(), now()) RETURNING id::text`, orgID, name).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, $3, '2025-01-01', now(), now()) RETURNING id::text`,
			empID, roleID, salary).Scan(&rowID); err != nil {
			t.Fatal(err)
		}
		if point != nil {
			exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
				VALUES (gen_random_uuid(), $1, $2, now())`, rowID, point)
		}
	}
	paid("Kai", "point", 600, pointA)
	paid("Lea", "org", 1000, nil)

	// No list yet: as without taxes.
	m, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if m.Points[0].Labour.StringFixed(2) != "600.00" || m.Points[0].LabourTaxes != nil ||
		m.Totals.LabourTaxes != nil || m.Totals.Shared.StringFixed(2) != "1200.00" {
		t.Errorf("with no list: A %+v, totals %+v", m.Points[0], m.Totals)
	}

	exec(`WITH l AS (INSERT INTO pay_tax_lists (id, org_id, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2026-11-01', now(), now()) RETURNING id)
		INSERT INTO pay_tax_rates (id, list_id, name, kind, percent, position)
		SELECT gen_random_uuid(), id, 'Social fund', 'on_top', 10, 1 FROM l`, orgID)

	// The flag off: as before.
	off, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, false)
	if err != nil || off.Points[0].Labour.StringFixed(2) != "600.00" || off.Points[0].LabourTaxes != nil ||
		off.Totals.Total.StringFixed(2) != "1850.00" {
		t.Errorf("pay_taxes off: %+v %v", off, err)
	}

	m, err = Read(ctx, pool, subject(t, pool, owner), 2026, time.November, true, false)
	if err != nil {
		t.Fatal(err)
	}
	a, b := m.Points[0], m.Points[1]
	if a.Labour.StringFixed(2) != "660.00" || a.LabourTakeHome == nil || a.LabourTakeHome.StringFixed(2) != "600.00" ||
		a.LabourTaxes.StringFixed(2) != "60.00" || a.Before.StringFixed(2) != "660.00" ||
		a.Share.StringFixed(2) != "1300.00" || a.After.StringFixed(2) != "1960.00" {
		t.Errorf("A with taxes = %+v", a)
	}
	if b.Labour == nil || !b.Labour.IsZero() || b.LabourTaxes == nil || !b.LabourTaxes.IsZero() {
		t.Errorf("B with taxes = %+v", b)
	}
	// Shared: 100 of costs, 100 written off, Lea's 1000 and its 100 of taxes.
	if m.Totals.Shared.StringFixed(2) != "1300.00" || m.Totals.Own.StringFixed(2) != "710.00" ||
		m.Totals.Total.StringFixed(2) != "2010.00" || m.Totals.LabourTakeHome == nil ||
		m.Totals.LabourTakeHome.StringFixed(2) != "1600.00" || m.Totals.LabourTaxes.StringFixed(2) != "160.00" {
		t.Errorf("totals with taxes = %+v", m.Totals)
	}

	// Without payroll.view: no labour, and nothing of the taxes.
	v, err := Read(ctx, pool, subject(t, pool, viewer), 2026, time.November, true, false)
	if err != nil || v.WithLabour || v.Points[0].LabourTaxes != nil || v.Totals.LabourTaxes != nil ||
		v.Totals.Total.StringFixed(2) != "250.00" {
		t.Errorf("without labour, with taxes: %+v %v", v, err)
	}

	// A reader of A with point.costs.view and point.payroll.view: A's labour opened, and the totals of
	// A alone, with nothing shared.
	const reader = "00000000-0000-0000-0000-0000000000a5"
	var roleID, empID, erID string
	if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), 'point', $1, 'Point manager', now(), now()) RETURNING id::text`, orgID).Scan(&roleID); err != nil {
		t.Fatal(err)
	}
	for _, r := range []access.Right{access.PointCostsView, access.PointPayrollView} {
		exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, string(r))
	}
	exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'M', now(), now())`, reader)
	if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 'M', now(), now()) RETURNING id::text`, orgID, reader).Scan(&empID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, '2025-01-01', now(), now()) RETURNING id::text`, empID, roleID).Scan(&erID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at) VALUES (gen_random_uuid(), $1, $2, now())`,
		erID, pointA)
	pr, err := Read(ctx, pool, subject(t, pool, reader), 2026, time.November, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !pr.WithLabour || len(pr.Points) != 1 || pr.Points[0].Name != "A" || pr.Points[0].Labour.StringFixed(2) != "660.00" ||
		pr.Points[0].LabourTakeHome == nil || pr.Points[0].LabourTakeHome.StringFixed(2) != "600.00" ||
		pr.Points[0].LabourTaxes.StringFixed(2) != "60.00" || pr.Totals.Shared != nil ||
		pr.Totals.Total.StringFixed(2) != "660.00" || pr.Totals.LabourTakeHome == nil ||
		pr.Totals.LabourTakeHome.StringFixed(2) != "600.00" || pr.Totals.LabourTaxes.StringFixed(2) != "60.00" {
		t.Errorf("A's reader with taxes: %+v, totals %+v", pr.Points, pr.Totals)
	}
}

// Ingredients in the month report (#821): count shortages less surpluses and what guests' orders took, less
// refunds; with the day of the last count and the products taken at no price. See
// docs/operations/economics/costs.md#ingredients-in-the-month-report.
func TestIngredientsAreInTheMonthReport(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var flour, milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Flour', 'g', true, now(), now() FROM c RETURNING id::text`,
		orgID).Scan(&flour); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at,
		updated_at) SELECT gen_random_uuid(), org_id, category_id, 'Milk', 'ml', true, now(), now() FROM products
		WHERE id = $1 RETURNING id::text`, flour).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	move := func(product, kind, quantity, amount, on string) {
		t.Helper()
		exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, occurred_on, created_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, now())`, pointA, product, kind, quantity, amount, on)
	}
	move(flour, "opening", "5", "10", "2026-11-01")        // not in it
	move(flour, "inventory", "-3", "-6.005", "2026-11-10") // a shortage: 6.005
	move(flour, "inventory", "1", "0.5", "2026-11-11")     // a surplus: less 0.50
	move(flour, "sale", "-2", "-3", "2026-11-12")          // a guest's order completed: 3.00
	move(flour, "refund", "1", "1", "2026-11-13")          // back in stock with a refund: less 1.00
	move(flour, "transfer_out", "-1", "-2", "2026-11-14")  // moved to another point: not in it
	move(flour, "used", "-1", "-2", "2026-11-14")          // turned into another product: not in it
	move(flour, "inventory", "-10", "-20", "2026-12-02")   // another month
	move(milk, "used", "-1", "0", "2026-11-15")            // taken at no price, before any priced arrival
	move(flour, "used", "-0.0001", "0", "2026-11-16")      // at a price too small to show: not at no price
	for _, on := range []string{"2026-11-20", "2026-11-30", "2026-12-05"} {
		exec(`INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by, applied_at, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $3, now(), now(), now())`, pointA, on, owner)
	}
	exec(`INSERT INTO inventories (id, point_id, counted_on, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2026-11-25', $2, now(), now())`, pointA, owner) // open: not a count yet

	off, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, false)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, true)
	if err != nil || len(m.Points) != len(off.Points) {
		t.Fatalf("the report = %+v %v", m, err)
	}
	for i, p := range m.Points {
		was := off.Points[i]
		if was.Ingredients != nil || was.LastCount != nil || was.NoPrice != nil {
			t.Errorf("without the feature %s = %+v", was.Name, was)
		}
		switch p.Name {
		case "A":
			if p.Ingredients == nil || p.Ingredients.StringFixed(2) != "7.51" ||
				!p.Before.Equal(was.Before.Add(*p.Ingredients)) || p.Share == nil || !p.Share.Equal(*was.Share) ||
				!p.After.Equal(p.Before.Add(*p.Share)) || p.LastCount == nil ||
				p.LastCount.Format(time.DateOnly) != "2026-11-30" || len(p.NoPrice) != 1 || p.NoPrice[0].Name != "Milk" {
				t.Errorf("A = %+v", p)
			}
		case "B":
			if p.Ingredients == nil || !p.Ingredients.IsZero() || p.LastCount != nil || len(p.NoPrice) != 0 {
				t.Errorf("B = %+v", p)
			}
		}
	}
	if !m.Totals.Own.Equal(off.Totals.Own.Add(decimal.RequireFromString("7.51"))) || !m.Totals.Shared.Equal(*off.Totals.Shared) ||
		!m.Totals.Total.Equal(off.Totals.Total.Add(decimal.RequireFromString("7.51"))) {
		t.Errorf("own = %s, without ingredients %s", m.Totals.Own, off.Totals.Own)
	}
}

// What the points earned and a workshop's profit (#822): on the day each order was completed, less refunds on their
// own day. See docs/operations/economics/costs.md#ingredients-in-the-month-report.
func TestWhatThePointsEarnedIsInTheMonthReport(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// A is a workshop: to stock, neither on site nor takeaway.
	exec(`UPDATE points SET orders_to_stock = true, orders_shipment = true, orders_on_site = false,
		orders_takeaway = false WHERE id = $1`, pointA)
	var croissant string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Croissant', 'pcs', true, now(), now() FROM c RETURNING id::text`,
		orgID).Scan(&croissant); err != nil {
		t.Fatal(err)
	}
	order := func(number int, customer, total, on string) string {
		t.Helper()
		var id string
		guest := customer == "guest"
		if err := pool.QueryRow(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
			customer_point_id, guest_name, guest_phone, guest_address, delivery_price, payment_method, needed_on, total,
			completed_on, completed_at, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $5::date, 'shipment', $3, 'completed',
				CASE WHEN $6 THEN NULL ELSE $7::uuid END, CASE WHEN $6 THEN 'Anna' END, CASE WHEN $6 THEN '+100' END,
				CASE WHEN $6 THEN 'Main st 1' END, CASE WHEN $6 THEN 3.50 END, CASE WHEN $6 THEN 'cash' END,
				$5::date, $4::numeric, $5::date, now(), $8, now(), now()) RETURNING id::text`,
			pointA, number, customer, total, on, guest, pointB, owner).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// To B: 20 croissants at 40.00, which cost 24.00; one refunded at 2.00, back in stock at 1.20.
	toB := order(1, "point", "40", "2026-11-10")
	var line string
	if err := pool.QueryRow(ctx, `INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, created_at)
		VALUES (gen_random_uuid(), $1, 1, $2, 20, 40, now()) RETURNING id::text`, toB, croissant).Scan(&line); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, is_refund, original_line_id,
		returned_to_stock, refunded_on, created_at) VALUES (gen_random_uuid(), $1, 1, $2, 1, 2, true, $3, true,
		'2026-11-12', now())`, toB, croissant, line)
	move := func(kind, quantity, amount, on, orderID string) {
		t.Helper()
		exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, occurred_on, order_id,
			created_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, now())`,
			pointA, croissant, kind, quantity, amount, on, orderID)
	}
	move("transfer_out", "-20", "-24", "2026-11-10", toB)
	move("refund", "1", "1.2", "2026-11-12", toB) // not in the ingredients: it never left as one
	// A guest: 8.70 with the delivery price of 3.50, which was given back.
	guest := order(2, "guest", "8.70", "2026-11-11")
	exec(`UPDATE orders SET delivery_refunded_on = '2026-11-15' WHERE id = $1`, guest)
	// Completed in October at 100.00, one of its lines refunded in November at 10.00: the refund stands on its day.
	october := order(3, "point", "100", "2026-10-30")
	var octLine string
	if err := pool.QueryRow(ctx, `INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, created_at)
		VALUES (gen_random_uuid(), $1, 1, $2, 50, 100, now()) RETURNING id::text`, october, croissant).Scan(&octLine); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, is_refund, original_line_id,
		returned_to_stock, refunded_on, created_at) VALUES (gen_random_uuid(), $1, 1, $2, 5, 10, true, $3, false,
		'2026-11-20', now())`, october, croissant, octLine)

	off, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, false)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range off.Points {
		if p.Shipped != nil || p.ShippedCost != nil || p.ShipmentProfit != nil || p.Deliveries != nil ||
			p.Earned != nil || p.ProfitBefore != nil || p.ProfitAfter != nil {
			t.Errorf("without the feature %s = %+v", p.Name, p)
		}
	}
	if off.Totals.Ingredients != nil || off.Totals.ShipmentProfit != nil {
		t.Errorf("totals without the feature = %+v", off.Totals)
	}
	text := func(d *decimal.Decimal) string {
		if d == nil {
			return "nil"
		}
		return d.StringFixed(2)
	}
	for _, p := range m.Points {
		switch p.Name {
		case "A":
			if text(p.Ingredients) != "0.00" || text(p.Shipped) != "28.00" || text(p.ShippedCost) != "22.80" ||
				text(p.ShipmentProfit) != "5.20" || text(p.Deliveries) != "5.20" || text(p.Earned) != "10.40" ||
				p.ProfitBefore == nil || !p.ProfitBefore.Equal(p.Earned.Sub(p.Before)) || p.ProfitAfter == nil ||
				!p.ProfitAfter.Equal(p.Earned.Sub(*p.After)) {
				t.Errorf("A = %+v", p)
			}
		case "B":
			if text(p.Earned) != "0.00" || p.ProfitBefore != nil || p.ProfitAfter != nil {
				t.Errorf("B = %+v", p)
			}
		}
	}
	// The organisation shows no profit: its total takes the profit on shipments off the ingredients.
	if text(m.Totals.ShipmentProfit) != "5.20" || text(m.Totals.Ingredients) != "0.00" ||
		!m.Totals.Total.Equal(off.Totals.Total.Sub(decimal.RequireFromString("5.20"))) {
		t.Errorf("totals = %+v, without the feature %+v", m.Totals, off.Totals)
	}
	// Without payroll.view there is no profit; what was earned is still there.
	v, err := Read(ctx, pool, subject(t, pool, viewer), 2026, time.November, false, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range v.Points {
		if p.Name == "A" && (p.ProfitBefore != nil || text(p.Earned) != "10.40") {
			t.Errorf("A without payroll.view = %+v", p)
		}
	}
}

// Consumables in the month report (#1145): what orders took and count differences of consumable cards, at cost, a
// line of each point in what it costs and in every total, and their count differences out of Ingredients. See
// docs/operations/economics/costs.md#ingredients-in-the-month-report.
func TestConsumablesAreInTheMonthReport(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var flour, cup string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Flour', 'g', true, now(), now() FROM c RETURNING id::text`,
		orgID).Scan(&flour); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_consumable,
		created_at, updated_at) SELECT gen_random_uuid(), org_id, category_id, 'Cup', 'pcs', true, now(), now()
		FROM products WHERE id = $1 RETURNING id::text`, flour).Scan(&cup); err != nil {
		t.Fatal(err)
	}
	move := func(product, kind, quantity, amount, on string) {
		t.Helper()
		exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, occurred_on, created_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, now())`, pointA, product, kind, quantity, amount, on)
	}
	move(flour, "inventory", "-3", "-6", "2026-11-10")     // an ingredient's shortage: 6.00
	move(cup, "consumable", "-20", "-1.005", "2026-11-12") // what orders took: 1.005
	move(cup, "consumable", "4", "0.2", "2026-11-13")      // brought back by a cancelled order: less 0.20
	move(cup, "inventory", "-10", "-0.5", "2026-11-20")    // a consumable's shortage: 0.50, not in ingredients
	move(cup, "consumable", "-100", "-5", "2026-12-01")    // another month
	reader := subject(t, pool, owner)

	off, err := Read(ctx, pool, reader, 2026, time.November, false, true)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Read(ctx, pool, reader, 2026, time.November, false, true, WithConsumables())
	if err != nil || len(m.Points) != len(off.Points) {
		t.Fatalf("the report = %+v %v", m, err)
	}
	for i, p := range m.Points {
		was := off.Points[i]
		if was.Consumables != nil {
			t.Errorf("without the feature %s = %+v", was.Name, was)
		}
		if p.Name != "A" {
			continue
		}
		// Without the feature the cup's shortage was in the ingredients: 6.00 + 0.50.
		if was.Ingredients == nil || was.Ingredients.StringFixed(2) != "6.50" {
			t.Errorf("A's ingredients without the feature = %v", was.Ingredients)
		}
		if p.Ingredients == nil || p.Ingredients.StringFixed(2) != "6.00" || p.Consumables == nil ||
			p.Consumables.StringFixed(2) != "1.31" ||
			!p.Before.Equal(was.Before.Sub(*was.Ingredients).Add(*p.Ingredients).Add(*p.Consumables)) ||
			!p.After.Equal(p.Before.Add(*p.Share)) {
			t.Errorf("A = %+v", p)
		}
	}
	if m.Totals.Consumables == nil || m.Totals.Consumables.StringFixed(2) != "1.31" ||
		!m.Totals.Own.Equal(off.Totals.Own.Add(decimal.RequireFromString("0.81"))) ||
		!m.Totals.Total.Equal(off.Totals.Total.Add(decimal.RequireFromString("0.81"))) {
		t.Errorf("totals = %+v, without the feature own %s", m.Totals, off.Totals.Own)
	}
	// Without ingredients there are no consumables either: the hour of a point leaves goods out.
	plain, err := Read(ctx, pool, reader, 2026, time.November, false, false, WithConsumables())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range plain.Points {
		if p.Consumables != nil || p.Ingredients != nil {
			t.Errorf("without ingredients %s = %+v", p.Name, p)
		}
	}
}

// Sales to guests in the month report (#1150): each point's sales — on site, to go and delivered, with the
// delivery price — on the day each was paid, less refunds on their own day, and of them what was sold without a
// recipe; deliveries leave Deliveries for Sales, a workshop counts its sales with the profit on shipments, and the
// organisation has its points' sales. See docs/operations/economics/costs.md#ingredients-in-the-month-report.
func TestSalesToGuestsAreInTheMonthReport(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// A is a workshop: to stock and shipment, neither on site nor takeaway; B sells on site.
	exec(`UPDATE points SET orders_to_stock = true, orders_shipment = true, orders_on_site = false,
		orders_takeaway = false WHERE id = $1`, pointA)
	exec(`UPDATE points SET orders_on_site = true WHERE id = $1`, pointB)
	card := func(name string, stored bool) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
				VALUES (gen_random_uuid(), $1, $2 || ' category', now(), now()) RETURNING id)
			INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, created_at, updated_at)
			SELECT gen_random_uuid(), $1, c.id, $2, 'pcs', $3, true, now(), now() FROM c RETURNING id::text`,
			orgID, name, stored).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	croissant, tea, cappuccino, milk := card("Croissant", true), card("Tea", false), card("Cappuccino", false),
		card("Milk", true)
	// The cappuccino is made by its recipe; the tea has none.
	exec(`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 100, now(), now())`, cappuccino, milk)
	order := func(point, kind, status, total string, paidOn, completedOn any) string {
		t.Helper()
		var id string
		delivery := kind == "shipment"
		if err := pool.QueryRow(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
			guest_name, guest_phone, guest_address, delivery_price, payment_method, paid_on, needed_on, total,
			completed_on, completed_at, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, (SELECT COALESCE(max(number), 0) + 1 FROM orders), '2026-11-01', $2, 'guest', $3,
				CASE WHEN $4 THEN 'Anna' END, CASE WHEN $4 THEN '+100' END, CASE WHEN $4 THEN 'Main st 1' END,
				CASE WHEN $4 THEN 3.50 END, 'cash', $5::date, CASE WHEN $4 THEN $5::date END, $6::numeric, $7::date,
				CASE WHEN $7::date IS NULL THEN NULL ELSE now() END, $8, now(), now()) RETURNING id::text`,
			point, kind, status, delivery, paidOn, total, completedOn, owner).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	line := func(orderID, product, quantity, fromStock, total string) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO order_lines (id, order_id, position, product_id, quantity, from_stock,
			total, created_at) VALUES (gen_random_uuid(), $1, (SELECT COALESCE(max(position), 0) + 1 FROM order_lines
			WHERE order_id = $1), $2, $3::numeric, $4::numeric, $5::numeric, now()) RETURNING id::text`,
			orderID, product, quantity, fromStock, total).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// At B, paid and completed on the 5th: a croissant from stock 3.00, two teas 4.00 and a cappuccino 5.00 —
	// only the teas took neither goods nor ingredients. One tea was refunded on the 6th at 2.00.
	onSite := order(pointB, "on_site", "completed", "12", "2026-11-05", "2026-11-05")
	line(onSite, croissant, "1", "1", "3")
	teas := line(onSite, tea, "2", "0", "4")
	line(onSite, cappuccino, "1", "0", "5")
	exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, is_refund, original_line_id,
		returned_to_stock, refunded_on, created_at) VALUES (gen_random_uuid(), $1, 2, $2, 1, 2, true, $3, false,
		'2026-11-06', now())`, onSite, tea, teas)
	// Paid on the 20th and still in progress: in the sales, not yet in what was sold without a recipe.
	open := order(pointB, "on_site", "open", "4", "2026-11-20", nil)
	line(open, tea, "2", "0", "4")
	// At A, a delivery paid on the 28th with its price of 3.50 and completed on 1 December: in November's sales,
	// not in November's deliveries.
	delivery := order(pointA, "shipment", "completed", "8.70", "2026-11-28", "2026-12-01")
	line(delivery, croissant, "2", "2", "5.20")

	text := func(d *decimal.Decimal) string {
		if d == nil {
			return "nil"
		}
		return d.StringFixed(2)
	}
	off, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range off.Points {
		if p.Sales != nil || p.WithoutRecipe != nil {
			t.Errorf("without the feature %s = %+v", p.Name, p)
		}
		// Without sales a delivery stands on the day it was completed: December.
		if p.Name == "A" && text(p.Deliveries) != "0.00" {
			t.Errorf("A's deliveries without sales = %s", text(p.Deliveries))
		}
	}
	if off.Totals.Sales != nil || off.Totals.WithoutRecipe != nil {
		t.Errorf("totals without the feature = %+v", off.Totals)
	}
	m, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, true, WithSales())
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, p := range m.Points {
		switch p.Name {
		case "A":
			seen++
			if text(p.Sales) != "8.70" || text(p.WithoutRecipe) != "0.00" || p.Deliveries != nil ||
				text(p.Earned) != "8.70" || p.ProfitBefore == nil || !p.ProfitBefore.Equal(p.Earned.Sub(p.Before)) {
				t.Errorf("A = %+v", p)
			}
		case "B":
			seen++
			// 12.00 less the tea's 2.00, and 4.00 in progress; without a recipe the teas' 4.00 less 2.00.
			if text(p.Sales) != "14.00" || text(p.WithoutRecipe) != "2.00" || p.Deliveries != nil ||
				text(p.Earned) != "14.00" || p.ProfitBefore != nil {
				t.Errorf("B = %+v", p)
			}
		}
	}
	if seen != 2 {
		t.Errorf("points = %+v", m.Points)
	}
	if text(m.Totals.Sales) != "22.70" || text(m.Totals.WithoutRecipe) != "2.00" {
		t.Errorf("totals = %+v", m.Totals)
	}
	// The delivery price given back in December lowers December's sales, not November's.
	exec(`UPDATE orders SET delivery_refunded_on = '2026-12-02' WHERE id = $1`, delivery)
	dec, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.December, false, true, WithSales())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range dec.Points {
		if p.Name == "A" && text(p.Sales) != "-3.50" {
			t.Errorf("A in December = %+v", p)
		}
	}
}

// Goods from own points (#1151): with the sales feature the internal part of what a point sold, delivered or found
// missing stands apart from its ingredients and in what it costs; the organisation's ingredients hold both, and it
// has no such line. What the point made of such goods is no expense. See
// docs/operations/economics/costs.md#between-own-points.
func TestGoodsFromOwnPointsAreApartFromIngredients(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var croissant string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Croissant', 'pcs', true, now(), now() FROM c RETURNING id::text`,
		orgID).Scan(&croissant); err != nil {
		t.Fatal(err)
	}
	var cups string
	if err := pool.QueryRow(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_consumable,
		created_at, updated_at) SELECT gen_random_uuid(), org_id, category_id, 'Cups', 'pcs', true, now(), now()
		FROM products WHERE id = $1 RETURNING id::text`, croissant).Scan(&cups); err != nil {
		t.Fatal(err)
	}
	move := func(product, kind, quantity, amount, internal, on string) {
		t.Helper()
		exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, internal_amount,
			occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, now())`,
			pointB, product, kind, quantity, amount, internal, on)
	}
	// B sold croissants for 10.00 at cost, 6.00 of it from A's batches; a count found 4.00 missing, 1.00 of it A's.
	move(croissant, "sale", "-5", "-10", "-6", "2026-11-10")
	move(croissant, "inventory", "-2", "-4", "-1", "2026-11-11")
	// A refund brought back 2.00, 1.00 of it into A's batches: both lines drop.
	move(croissant, "refund", "1", "2", "1", "2026-11-13")
	// What B put into a product of A's goods is still in stock: no expense. The made product is B's own and
	// counts whole in Ingredients when it is sold: 3.00.
	move(croissant, "used", "-1", "-2", "-2", "2026-11-12")
	move(croissant, "sale", "-1", "-3", "0", "2026-11-14")
	// Cups from A's batch found missing stay consumables, whatever batch they came from.
	move(cups, "inventory", "-10", "-1.5", "-1.5", "2026-11-15")

	text := func(d *decimal.Decimal) string {
		if d == nil {
			return "nil"
		}
		return d.StringFixed(2)
	}
	b := func(m Month) Point {
		t.Helper()
		for _, p := range m.Points {
			if p.Name == "B" {
				return p
			}
		}
		t.Fatalf("no B in %+v", m.Points)
		return Point{}
	}
	off, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, true)
	if err != nil {
		t.Fatal(err)
	}
	// Without the feature consumables are not apart either: the cups' 1.50 is in Ingredients.
	if p := b(off); text(p.Ingredients) != "16.50" || p.GoodsFromOwnPoints != nil {
		t.Errorf("without the feature B = %+v", p)
	}
	m, err := Read(ctx, pool, subject(t, pool, owner), 2026, time.November, false, true, WithConsumables(),
		WithSales())
	if err != nil {
		t.Fatal(err)
	}
	p := b(m)
	// Ingredients: 4.00 + 3.00 - 1.00 + 3.00; goods from own points: 6.00 + 1.00 - 1.00; consumables 1.50.
	if text(p.Ingredients) != "9.00" || text(p.GoodsFromOwnPoints) != "6.00" || text(p.Consumables) != "1.50" {
		t.Errorf("B = %+v", p)
	}
	// The line is in what B costs: split, the three cost what the ingredients cost without the features.
	if !p.Before.Equal(b(off).Before) {
		t.Errorf("B's before = %s, without the features %s", p.Before, b(off).Before)
	}
	if text(m.Totals.Ingredients) != "15.00" {
		t.Errorf("the organisation's ingredients = %s", text(m.Totals.Ingredients))
	}
}
