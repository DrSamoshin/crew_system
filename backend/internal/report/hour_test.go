package report

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

func TestTheHourOfAPointIsWhatItCostAfterDistributionOverTheHoursWorked(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	org, a, b := uuid(t, orgID), uuid(t, pointA), uuid(t, pointB)
	hourAt := func(point pgtype.UUID, month time.Month) (decimal.Decimal, bool, error) {
		t.Helper()
		hours, err := Hours(ctx, pool, org, 2026, month, false)
		hour, ok := hours[point]
		return hour, ok, err
	}

	// Without a shift worked in the month there is no hour.
	if _, ok, err := hourAt(a, time.November); err != nil || ok {
		t.Fatalf("without shifts: ok %v, %v", ok, err)
	}

	// The owner works two shifts at A in November, 6 and 4 hours, and misses a third: 10 hours. The Owner
	// role carries no pay, so A cost its share of the shared costs, 200.00 — 20.00 an hour.
	assign := workedShift(t, pool, pointA)
	assign("2026-11-10 08:00+02", "2026-11-10 14:00+02", "scheduled")
	assign("2026-11-11 08:00+02", "2026-11-11 12:00+02", "scheduled")
	assign("2026-11-12 08:00+02", "2026-11-12 20:00+02", "missed")

	hour, ok, err := hourAt(a, time.November)
	if err != nil || !ok || hour.StringFixed(2) != "20.00" {
		t.Errorf("hour at A = %s %v %v", hour, ok, err)
	}
	// B worked no hour; December has no shift at A.
	if _, ok, err := hourAt(b, time.November); err != nil || ok {
		t.Errorf("B: ok %v, %v", ok, err)
	}
	if _, ok, err := hourAt(a, time.December); err != nil || ok {
		t.Errorf("December: ok %v, %v", ok, err)
	}

	// With B open too, half as long a day, A carries 133.33 of the shared 200.00.
	openBHalfDays(t, pool)
	hour, ok, err = hourAt(a, time.November)
	if err != nil || !ok || hour.StringFixed(2) != "13.33" {
		t.Errorf("hour at A by opening hours = %s %v %v, want 13.33", hour, ok, err)
	}
}

// workedShift writes a shift of a point on 10 to 12 November 2026 and answers how to assign the owner to it.
func workedShift(t *testing.T, pool *pgxpool.Pool, point string) func(from, to, status string) {
	t.Helper()
	ctx := context.Background()
	var shift string
	if err := pool.QueryRow(ctx, `INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2026-11-10', '2026-11-10 08:00+02', '2026-11-12 20:00+02', now(), now())
		RETURNING id::text`, point).Scan(&shift); err != nil {
		t.Fatal(err)
	}
	return func(from, to, status string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from,
			planned_to, status, created_by, created_at, updated_at)
			SELECT gen_random_uuid(), $1, e.id, er.role_id, $2, $3, $4, e.user_id, now(), now()
			FROM employees e JOIN employee_roles er ON er.employee_id = e.id WHERE e.user_id = $5`,
			shift, from, to, status, owner); err != nil {
			t.Fatal(err)
		}
	}
}

// countedDB counts the queries sent through it by the name sqlc gives each.
type countedDB struct {
	db.DBTX
	byName map[string]int
}

func (c *countedDB) count(sql string) {
	if name, ok := strings.CutPrefix(sql, "-- name: "); ok {
		name, _, _ = strings.Cut(name, " ")
		c.byName[name]++
	}
}

func (c *countedDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.count(sql)
	return c.DBTX.Query(ctx, sql, args...)
}

func (c *countedDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.count(sql)
	return c.DBTX.QueryRow(ctx, sql, args...)
}

// A card calculates the payroll of a month once, whatever the number of points, and each point has its own hour (#1396).
func TestACardCalculatesThePayrollOfAMonthOnce(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	openBHalfDays(t, pool)
	// 10 hours at A and 5 at B.
	workedShift(t, pool, pointA)("2026-11-10 08:00+02", "2026-11-10 18:00+02", "scheduled")
	workedShift(t, pool, pointB)("2026-11-11 08:00+02", "2026-11-11 13:00+02", "scheduled")
	// Bread takes an hour and 500 g of flour, 0.50 at A and at B.
	const (
		bakery = "00000000-0000-0000-0000-00000000ac01"
		flour  = "00000000-0000-0000-0000-00000000ac02"
		bread  = "00000000-0000-0000-0000-00000000ac03"
		pointD = "00000000-0000-0000-0000-00000000ab04"
	)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
		VALUES ($1, $2, 'Bakery', now(), now())`, bakery, orgID)
	exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, recipe_yield, recipe_minutes,
		created_at, updated_at) VALUES ($1, $3, $4, 'Flour', 'g', true, NULL, NULL, now(), now()),
		($2, $3, $4, 'Bread', 'pcs', true, 1, 60, now(), now())`, flour, bread, orgID, bakery)
	exec(`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 500, now(), now())`, bread, flour)
	exec(`INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at, updated_at)
		SELECT gen_random_uuid(), id, $1, 0.001, 1000, now(), now(), now() FROM points WHERE org_id = $2`, flour, orgID)
	s := subject(t, pool, owner)
	// read opens the card and answers the hour and the production price of each point by its name,
	// and what was asked of the database.
	read := func() (map[string]string, map[string]int) {
		t.Helper()
		conn := &countedDB{DBTX: pool, byName: map[string]int{}}
		got, err := catalogue.ReadCard(ctx, conn, s, uuid(t, bread), pgtype.UUID{}, now,
			func(ctx context.Context, year int, month time.Month) (map[pgtype.UUID]decimal.Decimal, error) {
				return Hours(ctx, conn, s.OrgID, year, month, false)
			})
		if err != nil {
			t.Fatal(err)
		}
		hours := map[string]string{}
		for _, p := range got.Points {
			hours[p.PointName] = p.Hour + " " + p.ProductionPrice
		}
		return hours, conn.byName
	}
	once := func(what string, asked map[string]int) {
		t.Helper()
		for _, name := range []string{"PointsSecondsWorked", "PayrollEmployees"} {
			if asked[name] != 1 {
				t.Errorf("%s: %s asked %d times, want once", what, name, asked[name])
			}
		}
	}

	// B closed in December: the card shows A alone, and November is as it was. A carries 133.33 of the shared 200.00.
	exec(`UPDATE points SET closes_on = '2026-12-10' WHERE id = $1`, pointB)
	hours, one := read()
	if len(hours) != 1 || hours["A"] != "13.33 13.83" {
		t.Errorf("one point: %v", hours)
	}
	once("one point", one)

	exec(`UPDATE points SET closes_on = NULL WHERE id = $1`, pointB)
	// Nobody worked at C; D was not open in November and cost nothing, though 2 hours are written there.
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at) VALUES
		(gen_random_uuid(), $1, 'C', 'Europe/Vilnius', '2026-01-01', now(), now()),
		($2, $1, 'D', 'Europe/Vilnius', '2027-01-01', now(), now())`, orgID, pointD)
	workedShift(t, pool, pointD)("2026-11-12 08:00+02", "2026-11-12 10:00+02", "scheduled")
	// B cost its own 50.00 and 66.67 of the shared over 5 hours.
	hours, several := read()
	if len(hours) != 4 || hours["A"] != "13.33 13.83" || hours["B"] != "23.33 23.83" || hours["C"] != " " || hours["D"] != " " {
		t.Errorf("four points: %v", hours)
	}
	once("four points", several)
	for name, n := range several {
		if strings.HasPrefix(name, "Payroll") && n != one[name] {
			t.Errorf("%s asked %d times for four points, %d for one", name, n, one[name])
		}
	}
}
