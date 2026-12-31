package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The fields a category gives its products, #1332 (story #1331): product_fields, category_fields,
// product_field_options and product_field_values. See docs/operations/catalog/product-fields.md#tables.

const (
	fieldCountryID  = "00000000-0000-0000-0000-000000000f01"
	fieldHeightID   = "00000000-0000-0000-0000-000000000f02"
	optionBrazilID  = "00000000-0000-0000-0000-000000000f03"
	optionKenyaID   = "00000000-0000-0000-0000-000000000f04"
	insertField     = `INSERT INTO product_fields (id, org_id, name, kind, unit, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, now(), now())`
	insertFieldName = `INSERT INTO product_fields (id, org_id, name, kind, unit, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())`
	insertFieldOption = `INSERT INTO product_field_options (id, field_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, now(), now())`
	insertCategoryField = `INSERT INTO category_fields (id, category_id, field_id, position, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, now(), now())`
	insertFieldValue = `INSERT INTO product_field_values (id, product_id, field_id, option_id, number, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())`
)

var productFieldTables = []string{"product_fields", "category_fields", "product_field_options", "product_field_values"}

func TestProductFieldsTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"product_fields": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"kind character varying(10) NOT NULL",
			"name character varying(100) NOT NULL",
			"org_id uuid NOT NULL",
			"unit character varying(20) NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"category_fields": {
			"category_id uuid NOT NULL",
			"created_at timestamp with time zone NOT NULL",
			"field_id uuid NOT NULL",
			"id uuid NOT NULL",
			"position integer NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"product_field_options": {
			"created_at timestamp with time zone NOT NULL",
			"field_id uuid NOT NULL",
			"id uuid NOT NULL",
			"name character varying(100) NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"product_field_values": {
			"created_at timestamp with time zone NOT NULL",
			"field_id uuid NOT NULL",
			"id uuid NOT NULL",
			"number numeric(14,4) NULL",
			"option_id uuid NULL",
			"product_id uuid NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

func TestProductFieldsChecks(t *testing.T) {
	p := cataloguePool(t)
	if _, err := p.Exec(context.Background(), accessInsertOrg, catalogueOtherOrgID); err != nil {
		t.Fatal(err)
	}
	assertAccepted(t, p, true, "several values", insertField, fieldCountryID, peopleOrgID, "Country", "many", nil)
	assertAccepted(t, p, true, "a number with a unit", insertField, fieldHeightID, peopleOrgID, "Grown at", "number", "m")
	assertAccepted(t, p, true, "a number without a unit", insertFieldName, peopleOrgID, "Harvest", "number", nil)
	assertAccepted(t, p, true, "the same name in another organisation", insertFieldName, catalogueOtherOrgID, "Country",
		"one", nil)
	assertAccepted(t, p, false, "the same name in other letters", insertFieldName, peopleOrgID, "COUNTRY", "one", nil)
	assertAccepted(t, p, false, "an unknown kind", insertFieldName, peopleOrgID, "Taste", "text", nil)
	assertAccepted(t, p, false, "a unit of a field that is no number", insertFieldName, peopleOrgID, "Roast", "one", "m")

	assertAccepted(t, p, true, "a category's field", insertCategoryField, catalogueCategoryID, fieldCountryID, 0)
	assertAccepted(t, p, false, "the same field twice", insertCategoryField, catalogueCategoryID, fieldCountryID, 1)
	assertAccepted(t, p, false, "an unknown field", insertCategoryField, catalogueCategoryID, peopleOrgID, 1)

	assertAccepted(t, p, true, "a value to choose", insertFieldOption, optionBrazilID, fieldCountryID, "Brazil")
	assertAccepted(t, p, true, "another one", insertFieldOption, optionKenyaID, fieldCountryID, "Kenya")
	assertAccepted(t, p, false, "the same in other letters", insertFieldOption, peopleOrgID, fieldCountryID, "BRAZIL")

	assertAccepted(t, p, true, "a value", insertFieldValue, catalogueFlourID, fieldCountryID, optionBrazilID, nil)
	assertAccepted(t, p, true, "a second value of the field", insertFieldValue, catalogueFlourID, fieldCountryID,
		optionKenyaID, nil)
	assertAccepted(t, p, false, "the same value twice", insertFieldValue, catalogueFlourID, fieldCountryID, optionKenyaID, nil)
	assertAccepted(t, p, true, "a number of zero", insertFieldValue, catalogueFlourID, fieldHeightID, nil, "0")
	assertAccepted(t, p, false, "a second number", insertFieldValue, catalogueFlourID, fieldHeightID, nil, "1900.5")
	assertAccepted(t, p, true, "a number with four decimals", insertFieldValue, catalogueMilkID, fieldHeightID, nil,
		"1900.1234")
	assertAccepted(t, p, false, "a negative number", insertFieldValue, catalogueBreadID, fieldHeightID, nil, "-1")
	assertAccepted(t, p, false, "neither a value nor a number", insertFieldValue, catalogueBreadID, fieldHeightID, nil, nil)
	assertAccepted(t, p, false, "both a value and a number", insertFieldValue, catalogueBreadID, fieldCountryID,
		optionBrazilID, "1")
}

// Up adds the four tables, empty, on an empty and on a seeded database; Down drops them and keeps the rest;
// Up again succeeds.
func TestProductFieldsUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { productFieldsUpAndDown(t, seeded) })
	}
}

func productFieldsUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if _, err := provider.UpTo(ctx, 41); err != nil {
		t.Fatalf("UpTo(41): %v", err)
	}
	if seeded {
		exec(accessInsertOrg, peopleOrgID)
		exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Coffee', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			VALUES ($1, $2, $3, 'Huila', 'pcs', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
	}
	state := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT
			coalesce((SELECT string_agg(id || ':' || name, ',') FROM product_categories), '') || '|' ||
			coalesce((SELECT string_agg(id || ':' || name, ',') FROM products), '')`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := state()
	check := func(when string, tables int) {
		t.Helper()
		if got := state(); got != before {
			t.Errorf("%s: state = %q, want %q", when, got, before)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = ANY($1)`, productFieldTables).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != tables {
			t.Errorf("%s: %d of the tables exist, want %d", when, n, tables)
		}
	}
	if _, err := provider.UpTo(ctx, 42); err != nil {
		t.Fatalf("UpTo(42): %v", err)
	}
	check("after Up", len(productFieldTables))
	if seeded {
		exec(insertField, fieldCountryID, peopleOrgID, "Country", "many", nil)
		exec(insertCategoryField, catalogueCategoryID, fieldCountryID, 0)
		exec(insertFieldOption, optionBrazilID, fieldCountryID, "Brazil")
		exec(insertFieldValue, catalogueFlourID, fieldCountryID, optionBrazilID, nil)
	}
	if _, err := provider.DownTo(ctx, 41); err != nil {
		t.Fatalf("DownTo(41): %v", err)
	}
	check("after Down", 0)
	if _, err := provider.UpTo(ctx, 42); err != nil {
		t.Fatalf("UpTo(42) again: %v", err)
	}
	check("after Up again", len(productFieldTables))
	for _, table := range productFieldTables {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s holds %d rows after Up again: %v", table, n, err)
		}
	}
}
