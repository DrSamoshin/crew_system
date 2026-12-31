package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The table and the columns of #1319: org_vat, and the rate of a cost and of equipment. See
// docs/operations/economics/point-economics.md#vat.

func TestVATTable(t *testing.T) {
	pool := peoplePool(t)
	want := []string{
		"created_at timestamp with time zone NOT NULL",
		"id uuid NOT NULL",
		"org_id uuid NOT NULL",
		"pays boolean NOT NULL",
		"rate numeric(5,2) NOT NULL",
		"starts_on date NOT NULL",
		"updated_at timestamp with time zone NOT NULL",
	}
	if got := columns(t, pool, "org_vat"); !slices.Equal(got, want) {
		t.Errorf("org_vat columns =\n%v\nwant\n%v", got, want)
	}
	const vat = `INSERT INTO org_vat (id, org_id, starts_on, pays, rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())`
	assertAccepted(t, pool, true, "VAT paid", vat, peopleOrgID, "2027-01-01", true, "21")
	assertAccepted(t, pool, true, "VAT not paid", vat, peopleOrgID, "2027-02-01", false, "0")
	assertAccepted(t, pool, true, "a rate of 100", vat, peopleOrgID, "2027-03-01", true, "100")
	assertAccepted(t, pool, false, "a second change for a month", vat, peopleOrgID, "2027-01-01", false, "0")
	assertAccepted(t, pool, false, "a change from the middle of a month", vat, peopleOrgID, "2027-04-15", true, "21")
	assertAccepted(t, pool, false, "a negative rate", vat, peopleOrgID, "2027-04-01", true, "-1")
	assertAccepted(t, pool, false, "a rate above 100", vat, peopleOrgID, "2027-04-01", true, "100.01")

	const item = `INSERT INTO equipment (id, org_id, name, bought_on, price, useful_life_months, vat_rate, sale_vat_rate,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 'Grinder', '2027-01-01', 1210, 60, $2, $3, now(), now())`
	assertAccepted(t, pool, true, "equipment without rates", item, peopleOrgID, nil, nil)
	assertAccepted(t, pool, true, "equipment with rates", item, peopleOrgID, "21", "0")
	assertAccepted(t, pool, false, "a price with a rate above 100", item, peopleOrgID, "100.01", nil)
	assertAccepted(t, pool, false, "a sale with a negative rate", item, peopleOrgID, nil, "-1")

	const cost = `WITH c AS (INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, now(), now()) RETURNING id)
		INSERT INTO costs (id, org_id, category_id, name, kind, amount, starts_on, vat_rate, created_at, updated_at)
		SELECT gen_random_uuid(), $1, id, 'Paint', 'one_off', 121, '2027-01-05', $3, now(), now() FROM c`
	assertAccepted(t, pool, true, "a cost without a rate", cost, peopleOrgID, "One", nil)
	assertAccepted(t, pool, true, "a cost with a rate", cost, peopleOrgID, "Two", "21")
	assertAccepted(t, pool, false, "a cost with a negative rate", cost, peopleOrgID, "Three", "-1")
	assertAccepted(t, pool, false, "a cost with a rate above 100", cost, peopleOrgID, "Four", "100.01")
}

// Up adds and changes nothing that is there: equipment entered before has no rate; Down drops what Up added; Up again
// succeeds.
func TestVATUpAndDown(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 42); err != nil {
		t.Fatalf("UpTo(42): %v", err)
	}
	if _, err := pool.Exec(ctx, accessInsertOrg, peopleOrgID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO equipment (id, org_id, name, bought_on, price, useful_life_months,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 'Grinder', '2026-01-01', 2400, 24, now(), now())`,
		peopleOrgID); err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 43); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM equipment WHERE price = 2400 AND vat_rate IS NULL
			AND sale_vat_rate IS NULL`).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s: %d items without a rate %v, want 1", step, n, err)
		}
		if _, err := provider.DownTo(ctx, 42); err != nil {
			t.Fatalf("DownTo(42): %v", err)
		}
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'org_vat') + (SELECT count(*) FROM information_schema.columns
			WHERE table_schema = 'public' AND column_name IN ('vat_rate', 'sale_vat_rate'))`).Scan(&n); err != nil || n != 0 {
			t.Errorf("Down left %d of the table and the columns %v", n, err)
		}
	}
}
