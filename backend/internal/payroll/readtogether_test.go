package payroll

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// countedDB counts the queries sent through it.
type countedDB struct {
	db.DBTX
	n int
}

func (c *countedDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.n++
	return c.DBTX.Query(ctx, sql, args...)
}

func (c *countedDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.n++
	return c.DBTX.QueryRow(ctx, sql, args...)
}

// A month is read for all its employees together (#1397): the number of queries does not depend on how many there are,
// and each keeps their own figures. February 2026, 28 days, 10 % of taxes on top, points with no opening hours:
//   - Anna, by the hour at 10 and from the 16th at 12: 2 h at A and then 2 h at B, and a sick leave of 40 that goes
//     30 : 10 by her January;
//   - Ben, on a salary of 1400 held at A until December and at B from January, away from 30 January to 2 February for
//     80: 40 of it in the month, all at A, since January is not in its averaging period;
//   - Cara, hired on the 10th, with no earnings before her sick leave of 20: it goes to A, where she holds her role.
func TestAMonthIsReadForAllEmployeesTogether(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		org     = "00000000-0000-0000-0000-00000000a701"
		pointA  = "00000000-0000-0000-0000-00000000b701"
		pointB  = "00000000-0000-0000-0000-00000000b702"
		user    = "00000000-0000-0000-0000-00000000c701"
		barista = "00000000-0000-0000-0000-00000000d701"
		manager = "00000000-0000-0000-0000-00000000d702"
		owner   = "00000000-0000-0000-0000-00000000d703"
		olga    = "00000000-0000-0000-0000-00000000e700"
		anna    = "00000000-0000-0000-0000-00000000e701"
		ben     = "00000000-0000-0000-0000-00000000e702"
		cara    = "00000000-0000-0000-0000-00000000e703"
		taxes   = "00000000-0000-0000-0000-000000009701"
	)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	employee := func(id, name string) {
		t.Helper()
		exec(`INSERT INTO employees (id, org_id, display_name, created_at, updated_at) VALUES ($1, $2, $3, now(), now())`,
			id, org, name)
	}
	role := func(employee, role, salary, hourly, from, to string, points ...string) {
		t.Helper()
		var row string
		if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, salary, hourly_rate,
			starts_on, ends_on, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, NULLIF($3::text, '')::numeric,
			NULLIF($4::text, '')::numeric, $5::text::date, NULLIF($6::text, '')::date, now(), now()) RETURNING id::text`,
			employee, role, salary, hourly, from, to).Scan(&row); err != nil {
			t.Fatal(err)
		}
		for _, p := range points {
			exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
				VALUES (gen_random_uuid(), $1, $2, now())`, row, p)
		}
	}
	shift := func(employee, point, day string, hours int) {
		t.Helper()
		exec(`WITH s AS (INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at)
				VALUES (gen_random_uuid(), $1, $2::text::date, ($2::text || ' 08:00Z')::timestamptz,
					($2::text || ' 08:00Z')::timestamptz + make_interval(hours => $3::int), now(), now())
				RETURNING id, starts_at, ends_at)
			INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, status, created_by,
				created_at, updated_at)
			SELECT gen_random_uuid(), s.id, $4, $5, s.starts_at, s.ends_at, 'scheduled', $6, now(), now() FROM s`,
			point, day, hours, employee, barista, user)
	}
	sick := func(employee, from, to, amount string) {
		t.Helper()
		exec(`INSERT INTO absences (id, employee_id, kind, starts_on, ends_on, amount, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'sick_leave', $2::text::date, $3::text::date, $4::text::numeric, $5, now(),
				now())`, employee, from, to, amount, user)
	}

	exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Coffee', now(), now())`, org)
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at) VALUES
		($1, $3, 'A', 'UTC', '2025-01-01', now(), now()),
		($2, $3, 'B', 'UTC', '2025-01-01', now() + interval '1 second', now())`, pointA, pointB, org)
	exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'Olga', now(), now())`, user)
	exec(`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
		($1, 'point', $4, 'Barista', now(), now()), ($2, 'point', $4, 'Manager', now(), now()),
		($3, 'org', $4, 'Accountant', now(), now())`, barista, manager, owner, org)
	exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, owner,
		string(access.OrgPayrollView))
	exec(`INSERT INTO pay_tax_lists (id, org_id, starts_on, created_at, updated_at)
		VALUES ($1, $2, '2026-01-01', now(), now())`, taxes, org)
	exec(`INSERT INTO pay_tax_rates (id, list_id, name, kind, percent, position)
		VALUES (gen_random_uuid(), $1, 'Insurance', 'on_top', 10, 1)`, taxes)
	employee(olga, "Olga")
	exec(`UPDATE employees SET user_id = $1 WHERE id = $2`, user, olga)
	// Her role ends before February, so that Anna is the month's only employee at first.
	role(olga, owner, "", "", "2025-01-01", "2026-01-31")
	employee(anna, "Anna")
	role(anna, barista, "", "10", "2026-01-01", "2026-02-15", pointA, pointB)
	role(anna, barista, "", "12", "2026-02-16", "", pointA, pointB)
	shift(anna, pointA, "2026-01-10", 3)
	shift(anna, pointB, "2026-01-11", 1)
	shift(anna, pointA, "2026-02-03", 2)
	shift(anna, pointB, "2026-02-20", 2)
	sick(anna, "2026-02-09", "2026-02-12", "40")

	uuid := func(s string) (u pgtype.UUID) {
		t.Helper()
		if err := u.Scan(s); err != nil {
			t.Fatal(err)
		}
		return u
	}
	s, err := access.Load(ctx, pool, uuid(user), uuid(org), time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	month := func() (Report, int) {
		t.Helper()
		c := &countedDB{DBTX: pool}
		r, err := OrgMonth(ctx, c, s, 2026, time.February, true)
		if err != nil {
			t.Fatal(err)
		}
		return r, c.n
	}
	r, one := month()
	if len(r.Employees) != 1 {
		t.Fatalf("%d employees at first, want one: %+v", len(r.Employees), r.Employees)
	}

	employee(ben, "Ben")
	role(ben, manager, "1400", "", "2025-11-01", "2025-12-31", pointA)
	role(ben, manager, "1400", "", "2026-01-01", "", pointB)
	sick(ben, "2026-01-30", "2026-02-02", "80")
	employee(cara, "Cara")
	role(cara, barista, "", "10", "2026-02-10", "", pointA)
	shift(cara, pointA, "2026-02-11", 1)
	sick(cara, "2026-02-12", "2026-02-13", "20")

	r, several := month()
	if several != one {
		t.Errorf("%d queries for several employees, %d for one", several, one)
	}
	// Salaries, shifts, absences, the total and with taxes; and what the calculation charges to A and to B.
	want := []struct{ id, name, figures, charged string }{
		{anna, "Anna", "0.00 44.00 40.00 84.00 92.40", "50.00 34.00"},
		{ben, "Ben", "1300.00 0.00 40.00 1340.00 1474.00", "40.00 1300.00"},
		{cara, "Cara", "0.00 10.00 20.00 30.00 33.00", "30.00 0.00"},
	}
	if len(r.Employees) != len(want) {
		t.Fatalf("%d employees, want %d: %+v", len(r.Employees), len(want), r.Employees)
	}
	for i, w := range want {
		e := r.Employees[i]
		got := e.Salaries.StringFixed(2) + " " + e.Shifts.StringFixed(2) + " " + e.Absences.StringFixed(2) + " " +
			e.Total.StringFixed(2) + " " + e.TotalWithTaxes.StringFixed(2)
		if e.Name != w.name || got != w.figures {
			t.Errorf("%s = %s, want %s %s", e.Name, got, w.name, w.figures)
		}
		c, _, err := EmployeeCalculation(ctx, pool, s, uuid(w.id), false, 2026, time.February, true)
		if err != nil {
			t.Fatal(err)
		}
		var charges []Charge
		for _, x := range c.Charges() {
			charges = append(charges, x.Charge)
		}
		at := Totals(charges)
		if got := at[pointA].StringFixed(2) + " " + at[pointB].StringFixed(2); got != w.charged {
			t.Errorf("%s is charged %s to A and B, want %s", w.name, got, w.charged)
		}
		if !c.Month.Total.Equal(e.Total) {
			t.Errorf("%s: the calculation's total %s, the month's %s", w.name, c.Month.Total, e.Total)
		}
	}
	if len(r.Points) != 2 || !r.Points[0].Labour.Equal(money("132")) || !r.Points[1].Labour.Equal(money("1467.40")) {
		t.Errorf("points = %+v, want labour with taxes of 132 at A and 1467.40 at B", r.Points)
	}
	if !r.Totals.Payroll.Equal(money("1454")) || !r.Totals.TotalWithTaxes.Equal(money("1599.40")) {
		t.Errorf("totals = %+v, want 1454 and 1599.40 with taxes", r.Totals)
	}
}
