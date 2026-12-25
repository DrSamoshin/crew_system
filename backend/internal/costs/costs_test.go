package costs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func d(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func dp(s string) *time.Time {
	t := d(s)
	return &t
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestInMonth(t *testing.T) {
	for _, c := range []struct {
		what string
		cost Cost
		want string
	}{
		{"a one-off cost dated in the month", Cost{Kind: OneOff, Amount: dec("350"), StartsOn: d("2026-11-30")}, "350.00"},
		{"a one-off cost of another month", Cost{Kind: OneOff, Amount: dec("350"), StartsOn: d("2026-12-01")}, "0.00"},
		{"monthly rent over the whole month", Cost{Kind: Recurring, PeriodMonths: 1, Amount: dec("1200"),
			StartsOn: d("2026-04-01")}, "1200.00"},
		// Rent of 1200 from 16 April is 600 in April (costs.md#one-concept-two-kinds).
		{"rent from the 16th of a 30-day month", Cost{Kind: Recurring, PeriodMonths: 1, Amount: dec("1200"),
			StartsOn: d("2026-11-16")}, "600.00"},
		// Insurance of 1200 a year is 100 in each month.
		{"a year's insurance", Cost{Kind: Recurring, PeriodMonths: 12, Amount: dec("1200"),
			StartsOn: d("2026-01-01")}, "100.00"},
		{"a quarter ending mid-month", Cost{Kind: Recurring, PeriodMonths: 3, Amount: dec("300"),
			StartsOn: d("2026-01-01"), EndsOn: dp("2026-11-10")}, "33.33"},
		{"a half-year, one day", Cost{Kind: Recurring, PeriodMonths: 6, Amount: dec("100"),
			StartsOn: d("2026-11-01"), EndsOn: dp("2026-11-01")}, "0.56"},
		// 0.15 × 1 / 30 is exactly half a cent.
		{"half a cent rounds up", Cost{Kind: Recurring, PeriodMonths: 1, Amount: dec("0.15"),
			StartsOn: d("2026-11-30")}, "0.01"},
		{"ended before the month", Cost{Kind: Recurring, PeriodMonths: 1, Amount: dec("100"),
			StartsOn: d("2026-01-01"), EndsOn: dp("2026-10-31")}, "0.00"},
		{"starting after the month", Cost{Kind: Recurring, PeriodMonths: 1, Amount: dec("100"),
			StartsOn: d("2026-12-01")}, "0.00"},
	} {
		if got := InMonth(c.cost, 2026, time.November).StringFixed(2); got != c.want {
			t.Errorf("%s: %s, want %s", c.what, got, c.want)
		}
	}
}

const (
	pointA  = "00000000-0000-0000-0000-00000000fa01"
	pointB  = "00000000-0000-0000-0000-00000000fa02"
	closedP = "00000000-0000-0000-0000-00000000fa03"
	foreign = "00000000-0000-0000-0000-00000000fa04" // a point of the other organisation
	barista = "00000000-0000-0000-0000-0000000000d5" // point.costs.edit at point A only
)

// costsFixture adds to the fixture two open points, one closed on 2026-12-01, a point of the other
// organisation, an employee holding point.costs.edit at point A only, and a shown and a hidden
// category. It returns the categories.
func costsFixture(t *testing.T) (*pgxpool.Pool, pgtype.UUID, pgtype.UUID) {
	t.Helper()
	pool, _ := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, p := range []struct{ id, org, name, opens, closes string }{
		{pointA, orgID, "A", "2026-12-20", ""},
		{pointB, orgID, "B", "2026-01-01", ""},
		{closedP, orgID, "C", "2026-01-01", "2026-12-01"},
		{foreign, otherID, "X", "2026-01-01", ""},
	} {
		var closes any
		if p.closes != "" {
			closes = p.closes
		}
		exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, closes_on, created_at, updated_at)
			VALUES ($1, $2, $3, 'Europe/Vilnius', $4, $5, now(), now())`, p.id, p.org, p.name, p.opens, closes)
	}
	var roleID, empID, erID string
	if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), 'point', $1, 'Barista', now(), now()) RETURNING id::text`, orgID).Scan(&roleID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'point.costs.edit')`, roleID)
	exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'B', now(), now())`, barista)
	if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 'B', now(), now()) RETURNING id::text`, orgID, barista).Scan(&empID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now()) RETURNING id::text`, empID, roleID).Scan(&erID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		VALUES (gen_random_uuid(), $1, $2, now())`, erID, pointA)
	s := subject(t, pool, owner)
	rent, err := CreateCategory(ctx, pool, s, "Rent", now)
	if err != nil {
		t.Fatal(err)
	}
	old, err := CreateCategory(ctx, pool, s, "Old", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateCategory(ctx, pool, s, old.ID, "Old", true, now); err != nil {
		t.Fatal(err)
	}
	return pool, rent.ID, old.ID
}

func TestAddingACost(t *testing.T) {
	pool, rent, hidden := costsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	a := uuid(t, pointA)

	// Dated before the point opens: the rent of a coffee shop not yet open is that coffee shop's.
	c, err := CreateCost(ctx, pool, s, Draft{PointID: a, CategoryID: rent, Name: " Lease ", Kind: Recurring,
		PeriodMonths: 1, Amount: "1200", StartsOn: d("2026-11-16")}, now)
	if err != nil {
		t.Fatalf("a recurring cost before the point opens: %v", err)
	}
	if c.Name != "Lease" || c.CategoryName != "Rent" || c.Amount.StringFixed(2) != "1200.00" || c.EndsOn != nil ||
		c.PointID != a || c.PointName != "A" || c.PeriodMonths != 1 {
		t.Errorf("created = %+v", c)
	}
	if _, err := CreateCost(ctx, pool, s, Draft{CategoryID: rent, Name: "Bookkeeper", Kind: OneOff,
		Amount: "250.5", StartsOn: d("2026-11-03")}, now); err != nil {
		t.Errorf("a shared one-off cost: %v", err)
	}
	for _, c := range []struct {
		what string
		d    Draft
		want error
	}{
		{"no name", Draft{CategoryID: rent, Name: " ", Kind: OneOff, Amount: "1"}, ErrName},
		{"a negative amount", Draft{CategoryID: rent, Name: "X", Kind: OneOff, Amount: "-1"}, ErrAmount},
		{"three decimals", Draft{CategoryID: rent, Name: "X", Kind: OneOff, Amount: "1.005"}, ErrAmount},
		{"eleven digits", Draft{CategoryID: rent, Name: "X", Kind: OneOff, Amount: "12345678901"}, ErrAmount},
		{"an unknown kind", Draft{CategoryID: rent, Name: "X", Kind: "monthly", Amount: "1"}, ErrKind},
		{"a one-off cost with a period", Draft{CategoryID: rent, Name: "X", Kind: OneOff, PeriodMonths: 1,
			Amount: "1"}, ErrKind},
		{"a one-off cost with an end", Draft{CategoryID: rent, Name: "X", Kind: OneOff, Amount: "1",
			StartsOn: d("2026-11-01"), EndsOn: dp("2026-11-30")}, ErrKind},
		{"a recurring cost of two months", Draft{CategoryID: rent, Name: "X", Kind: Recurring, PeriodMonths: 2,
			Amount: "1"}, ErrPeriod},
		{"a recurring cost with no period", Draft{CategoryID: rent, Name: "X", Kind: Recurring, Amount: "1"}, ErrPeriod},
		{"an end before the start", Draft{CategoryID: rent, Name: "X", Kind: Recurring, PeriodMonths: 1,
			Amount: "1", StartsOn: d("2026-11-02"), EndsOn: dp("2026-11-01")}, ErrDates},
		{"a hidden category", Draft{CategoryID: hidden, Name: "X", Kind: OneOff, Amount: "1",
			StartsOn: d("2026-11-01")}, ErrCategoryHidden},
		{"an unknown category", Draft{CategoryID: uuid(t, foreign), Name: "X", Kind: OneOff, Amount: "1",
			StartsOn: d("2026-11-01")}, ErrCategoryUnknown},
		{"a closed point on its closing date", Draft{PointID: uuid(t, closedP), CategoryID: rent, Name: "X",
			Kind: OneOff, Amount: "1", StartsOn: d("2026-12-01")}, ErrPointClosed},
		{"a point of another organisation", Draft{PointID: uuid(t, foreign), CategoryID: rent, Name: "X",
			Kind: OneOff, Amount: "1", StartsOn: d("2026-11-01")}, access.ErrNotFound},
	} {
		if _, err := CreateCost(ctx, pool, s, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	if _, err := CreateCost(ctx, pool, s, Draft{PointID: uuid(t, closedP), CategoryID: rent, Name: "Repair",
		Kind: OneOff, Amount: "1", StartsOn: d("2026-11-30")}, now); err != nil {
		t.Errorf("a closed point before its closing date: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND org_id = $2
		AND target_id = $3 AND payload->'after'->('costs/' || $3::text)->>'name' = 'Lease'`,
		ActionCreateCost, orgID, uuidText(c.ID)); n != 1 {
		t.Error("adding the cost was not recorded")
	}
}

func TestAddingNeedsCostsEditWhereItGoes(t *testing.T) {
	pool, rent, _ := costsFixture(t)
	ctx := context.Background()
	at := func(point string) Draft {
		dr := Draft{CategoryID: rent, Name: "X", Kind: OneOff, Amount: "1", StartsOn: d("2026-11-01")}
		if point != "" {
			dr.PointID = uuid(t, point)
		}
		return dr
	}
	for _, c := range []struct {
		user, point string
		want        error
	}{
		{barista, pointA, nil},
		{barista, pointB, access.ErrNotFound},
		{barista, "", access.ErrNotFound},
		{picker, pointB, nil}, // point.costs.edit in an organisation role reaches every point
		{picker, "", access.ErrNotFound},
		{viewer, pointA, access.ErrNotFound},
		{viewer, "", access.ErrNotFound},
		{owner, "", nil},
	} {
		if _, err := CreateCost(ctx, pool, subject(t, pool, c.user), at(c.point), now); !errors.Is(err, c.want) {
			t.Errorf("%s at %q: error %v, want %v", c.user, c.point, err, c.want)
		}
	}
}

func TestTheCostsOfAMonth(t *testing.T) {
	pool, rent, _ := costsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	utilities, err := CreateCategory(ctx, pool, s, "Utilities", now)
	if err != nil {
		t.Fatal(err)
	}
	add := func(dr Draft) {
		t.Helper()
		if _, err := CreateCost(ctx, pool, s, dr, now); err != nil {
			t.Fatalf("add %s: %v", dr.Name, err)
		}
	}
	a, b := uuid(t, pointA), uuid(t, pointB)
	add(Draft{PointID: a, CategoryID: rent, Name: "Lease A", Kind: Recurring, PeriodMonths: 1, Amount: "1200",
		StartsOn: d("2026-11-16")})
	add(Draft{PointID: b, CategoryID: utilities.ID, Name: "Power B", Kind: Recurring, PeriodMonths: 3, Amount: "300",
		StartsOn: d("2026-01-01")})
	add(Draft{CategoryID: rent, Name: "Office", Kind: Recurring, PeriodMonths: 12, Amount: "1200",
		StartsOn: d("2026-01-01")})
	add(Draft{PointID: b, CategoryID: utilities.ID, Name: "Repair B", Kind: OneOff, Amount: "99.99",
		StartsOn: d("2026-11-30")})
	add(Draft{PointID: b, CategoryID: utilities.ID, Name: "Last month", Kind: OneOff, Amount: "10",
		StartsOn: d("2026-10-31")})
	add(Draft{PointID: b, CategoryID: rent, Name: "Ended", Kind: Recurring, PeriodMonths: 1, Amount: "10",
		StartsOn: d("2026-01-01"), EndsOn: dp("2026-10-31")})

	read := func(user string, f Filter) (Month, error) {
		t.Helper()
		return MonthCosts(ctx, pool, subject(t, pool, user), 2026, time.November, f)
	}
	names := func(m Month) map[string]string {
		out := map[string]string{}
		for _, c := range m.Costs {
			out[c.Name] = c.InMonth.StringFixed(2)
		}
		return out
	}
	m, err := read(owner, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"Lease A": "600.00", "Power B": "100.00", "Office": "100.00", "Repair B": "99.99"}
	if got := names(m); len(got) != len(want) || got["Lease A"] != "600.00" || got["Power B"] != "100.00" ||
		got["Office"] != "100.00" || got["Repair B"] != "99.99" {
		t.Errorf("owner reads %v, want %v", got, want)
	}
	if m.Total.StringFixed(2) != "899.99" {
		t.Errorf("total = %s, want 899.99", m.Total.StringFixed(2))
	}
	if m, err := read(owner, Filter{Shared: true}); err != nil || len(m.Costs) != 1 || m.Costs[0].Name != "Office" ||
		m.Costs[0].PointID.Valid {
		t.Errorf("shared: %+v %v", m.Costs, err)
	}
	if m, err := read(owner, Filter{PointID: b, CategoryID: utilities.ID}); err != nil || len(m.Costs) != 2 ||
		m.Total.StringFixed(2) != "199.99" {
		t.Errorf("point B, utilities: %+v %v", m, err)
	}
	// point.costs.view reaches its points and no shared costs.
	if m, err := read(barista, Filter{}); err != nil || len(m.Costs) != 1 || m.Costs[0].Name != "Lease A" {
		t.Errorf("barista reads %+v %v", m.Costs, err)
	}
	if m, err := read(picker, Filter{}); err != nil || len(m.Costs) != 3 || names(m)["Office"] != "" {
		t.Errorf("picker reads %v %v", names(m), err)
	}
	if _, err := read(owner, Filter{PointID: uuid(t, foreign)}); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a point of another organisation: error %v, want %v", err, access.ErrNotFound)
	}
	for _, f := range []Filter{{PointID: b}, {Shared: true}} {
		if _, err := read(barista, f); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("barista filters %+v: error %v, want %v", f, err, access.ErrNotFound)
		}
	}
	if _, err := read(nobody, Filter{}); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without costs.view: error %v, want %v", err, access.ErrNotFound)
	}
	if m, err := read(viewer, Filter{}); err != nil || len(m.Costs) != 4 {
		t.Errorf("org.costs.view reads %v %v", names(m), err)
	}
}
