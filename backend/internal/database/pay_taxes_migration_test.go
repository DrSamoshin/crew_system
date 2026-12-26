package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The tables of #739: pay_tax_lists and pay_tax_rates. See
// docs/operations/staff/pay-taxes.md#tables.

const (
	payTaxListID  = "00000000-0000-0000-0000-000000000601"
	payTaxList2ID = "00000000-0000-0000-0000-000000000602"
)

func TestPayTaxTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"pay_tax_lists": {
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NULL",
			"id uuid NOT NULL",
			"org_id uuid NOT NULL",
			"starts_on date NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"pay_tax_rates": {
			"id uuid NOT NULL",
			"kind character varying(10) NOT NULL",
			"list_id uuid NOT NULL",
			"name character varying(100) NOT NULL",
			"percent numeric(5,2) NOT NULL",
			"position smallint NOT NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

func TestPayTaxListChecks(t *testing.T) {
	pool := peoplePool(t)
	const list = `INSERT INTO pay_tax_lists (id, org_id, starts_on, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, now(), now())`
	assertAccepted(t, pool, true, "a list from the first of a month", list, peopleOrgID, "2026-01-01", peopleUserID)
	assertAccepted(t, pool, true, "a list from another month", list, peopleOrgID, "2027-02-01", nil)
	assertAccepted(t, pool, false, "a second list for the same month", list, peopleOrgID, "2026-01-01", nil)
	assertAccepted(t, pool, false, "a list from the middle of a month", list, peopleOrgID, "2026-03-15", nil)
	assertAccepted(t, pool, false, "a list from the last day of a month", list, peopleOrgID, "2026-03-31", nil)
	assertAccepted(t, pool, false, "a list of an unknown organisation", list, peopleUserID, "2026-04-01", nil)
	assertAccepted(t, pool, false, "a list created by an unknown user", list, peopleOrgID, "2026-05-01", peopleOrgID)
}

func TestPayTaxRateChecks(t *testing.T) {
	pool := peoplePool(t)
	if _, err := pool.Exec(context.Background(), `INSERT INTO pay_tax_lists (id, org_id, starts_on, created_at,
		updated_at) VALUES ($1, $2, '2026-01-01', now(), now())`, payTaxListID, peopleOrgID); err != nil {
		t.Fatalf("list: %v", err)
	}
	const rate = `INSERT INTO pay_tax_rates (id, list_id, name, kind, percent, position)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5)`
	ok := func(want bool, what string, list any, name, kind string, percent any, position int) {
		t.Helper()
		assertAccepted(t, pool, want, what, rate, list, name, kind, percent, position)
	}
	ok(true, "a withheld tax", payTaxListID, "Income tax", "withheld", "13", 1)
	ok(true, "the same name on the other side", payTaxListID, "Social fund", "withheld", "1", 2)
	ok(true, "a tax paid on top", payTaxListID, "Social fund", "on_top", "34", 3)
	ok(true, "a fractional rate", payTaxListID, "Accident insurance", "on_top", "0.65", 4)
	ok(true, "a rate of 100", payTaxListID, "Everything", "on_top", "100", 5)
	ok(false, "the same name twice on one side", payTaxListID, "Income tax", "withheld", "2", 6)
	ok(false, "the same name on one side in another case", payTaxListID, "SOCIAL FUND", "on_top", "2", 7)
	ok(false, "an unknown kind", payTaxListID, "Church tax", "employer", "2", 8)
	ok(false, "a rate of 0", payTaxListID, "Zero", "withheld", "0", 9)
	ok(false, "a negative rate", payTaxListID, "Negative", "withheld", "-1", 10)
	ok(false, "a rate above 100", payTaxListID, "Too much", "on_top", "100.01", 11)
	ok(false, "a tax of an unknown list", peopleOrgID, "Lost", "withheld", "5", 12)
}

// Up adds the two tables beside existing data, which it leaves as it was, on an empty database and on
// a seeded one; Down drops them, with any list entered since, and keeps the rest; Up again succeeds.
func TestPayTaxesUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { payTaxesUpAndDown(t, seeded) })
	}
}

func payTaxesUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 15); err != nil {
		t.Fatalf("UpTo(15): %v", err)
	}
	exec := func(when, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %s: %v", when, sql, err)
		}
	}
	if seeded {
		exec("before the migration", accessInsertOrg, peopleOrgID)
		exec("before the migration", accessInsertUser, peopleUserID)
		exec("before the migration", `INSERT INTO vacation_norms (id, org_id, days_per_year, starts_on, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, 28, '2026-01-01', now(), now())`, peopleOrgID)
		exec("before the migration", `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
			updated_at) VALUES ($1, $2, $3, 'Ann', now(), now())`, peopleEmpID, peopleOrgID, peopleUserID)
	}
	count := func(table string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		return n
	}
	tables := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name IN ('pay_tax_lists', 'pay_tax_rates')`).Scan(&n); err != nil {
			t.Fatalf("tables: %v", err)
		}
		return n
	}
	before := map[string]int{"organisations": count("organisations"), "vacation_norms": count("vacation_norms"),
		"employees": count("employees")}
	kept := func(when string) {
		t.Helper()
		for table, n := range before {
			if got := count(table); got != n {
				t.Errorf("%s: %s has %d rows, want %d", when, table, got, n)
			}
		}
	}

	if _, err := provider.UpTo(ctx, 16); err != nil {
		t.Fatalf("UpTo(16): %v", err)
	}
	if n := tables(); n != 2 {
		t.Errorf("after Up %d of the 2 pay tax tables exist", n)
	}
	if count("pay_tax_lists") != 0 || count("pay_tax_rates") != 0 {
		t.Error("Up wrote a list of taxes; no data is migrated")
	}
	kept("after Up")

	if seeded {
		exec("after Up", `INSERT INTO pay_tax_lists (id, org_id, starts_on, created_by, created_at, updated_at)
			VALUES ($1, $2, '2026-01-01', $3, now(), now())`, payTaxListID, peopleOrgID, peopleUserID)
		exec("after Up", `INSERT INTO pay_tax_lists (id, org_id, starts_on, created_at, updated_at)
			VALUES ($1, $2, '2027-01-01', now(), now())`, payTaxList2ID, peopleOrgID)
		exec("after Up", `INSERT INTO pay_tax_rates (id, list_id, name, kind, percent, position)
			VALUES (gen_random_uuid(), $1, 'Income tax', 'withheld', 13, 1),
			       (gen_random_uuid(), $1, 'Social fund', 'on_top', 34, 2),
			       (gen_random_uuid(), $2, 'Income tax', 'withheld', 15, 1)`, payTaxListID, payTaxList2ID)
	}

	if _, err := provider.DownTo(ctx, 15); err != nil {
		t.Fatalf("DownTo(15): %v", err)
	}
	if n := tables(); n != 0 {
		t.Errorf("after Down %d pay tax tables are left", n)
	}
	kept("after Down")

	if _, err := provider.UpTo(ctx, 16); err != nil {
		t.Fatalf("UpTo(16) again: %v", err)
	}
	if n := tables(); n != 2 {
		t.Errorf("after Up again %d of the 2 pay tax tables exist", n)
	}
	kept("after Up again")
}
