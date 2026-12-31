package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The tables of #1315: org_taxes and org_card_fees. See
// docs/operations/economics/point-economics.md#taxes and #the-card-fee.

func TestTaxAndCardFeeTables(t *testing.T) {
	pool := peoplePool(t)
	for table, want := range map[string][]string{
		"org_taxes": {
			"base character varying(10) NOT NULL",
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"org_id uuid NOT NULL",
			"rate numeric(5,2) NOT NULL",
			"starts_on date NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"org_card_fees": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"org_id uuid NOT NULL",
			"rate numeric(5,2) NOT NULL",
			"starts_on date NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
	} {
		if got := columns(t, pool, table); !slices.Equal(got, want) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, want)
		}
	}

	const tax = `INSERT INTO org_taxes (id, org_id, starts_on, base, rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())`
	assertAccepted(t, pool, true, "a tax of the revenue", tax, peopleOrgID, "2026-01-01", "revenue", "5.25")
	assertAccepted(t, pool, true, "a tax of 0", tax, peopleOrgID, "2026-02-01", "profit", "0")
	assertAccepted(t, pool, true, "a tax of 100", tax, peopleOrgID, "2026-03-01", "profit", "100")
	assertAccepted(t, pool, false, "a second tax for a month", tax, peopleOrgID, "2026-01-01", "profit", "5")
	assertAccepted(t, pool, false, "a tax from the middle of a month", tax, peopleOrgID, "2026-04-15", "revenue", "5")
	assertAccepted(t, pool, false, "a tax of something else", tax, peopleOrgID, "2026-04-01", "turnover", "5")
	assertAccepted(t, pool, false, "a negative tax", tax, peopleOrgID, "2026-04-01", "revenue", "-1")
	assertAccepted(t, pool, false, "a tax above 100", tax, peopleOrgID, "2026-04-01", "revenue", "100.01")
	assertAccepted(t, pool, false, "a tax of an unknown organisation", tax, peopleUserID, "2026-04-01", "revenue", "5")

	const fee = `INSERT INTO org_card_fees (id, org_id, starts_on, rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, now(), now())`
	assertAccepted(t, pool, true, "a card fee", fee, peopleOrgID, "2026-01-01", "1.5")
	assertAccepted(t, pool, true, "a card fee of 0", fee, peopleOrgID, "2026-02-01", "0")
	assertAccepted(t, pool, false, "a second card fee for a month", fee, peopleOrgID, "2026-01-01", "2")
	assertAccepted(t, pool, false, "a card fee from the middle of a month", fee, peopleOrgID, "2026-04-15", "2")
	assertAccepted(t, pool, false, "a negative card fee", fee, peopleOrgID, "2026-04-01", "-1")
	assertAccepted(t, pool, false, "a card fee above 100", fee, peopleOrgID, "2026-04-01", "100.01")
}

// Up adds the two tables and keeps what is there; Down drops both with what was entered; Up again succeeds.
func TestTaxAndCardFeeUpAndDown(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 40); err != nil {
		t.Fatalf("UpTo(40): %v", err)
	}
	if _, err := pool.Exec(ctx, accessInsertOrg, peopleOrgID); err != nil {
		t.Fatal(err)
	}
	state := func(when string, tables int) {
		t.Helper()
		var n, orgs int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name IN ('org_taxes', 'org_card_fees')),
			(SELECT count(*) FROM organisations WHERE id = $1)`, peopleOrgID).Scan(&n, &orgs); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if n != tables || orgs != 1 {
			t.Errorf("%s: %d tables and %d organisations, want %d and 1", when, n, orgs, tables)
		}
	}
	for _, step := range []string{"Up", "Up again"} {
		if _, err := provider.UpTo(ctx, 41); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		state(step, 2)
		if _, err := pool.Exec(ctx, `WITH t AS (INSERT INTO org_taxes (id, org_id, starts_on, base, rate, created_at,
				updated_at) VALUES (gen_random_uuid(), $1, '2026-01-01', 'revenue', 5, now(), now()))
			INSERT INTO org_card_fees (id, org_id, starts_on, rate, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, '2026-01-01', 1.5, now(), now())`, peopleOrgID); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if _, err := provider.DownTo(ctx, 40); err != nil {
			t.Fatalf("DownTo(40): %v", err)
		}
		state("Down", 0)
	}
}
