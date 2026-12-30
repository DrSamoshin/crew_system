package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// discounts, tags, order_tags and order_lines.discount_id, #1110 (story #1099). See
// docs/operations/discounts/discounts.md, docs/operations/selling/tags.md and
// docs/operations/selling/orders.md.

const (
	discountID = "00000000-0000-0000-0000-000000000f01"
	tagID      = "00000000-0000-0000-0000-000000000f11"
)

func TestDiscountsAndTagsAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	for table, want := range map[string][]string{
		"discounts": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"is_active boolean NOT NULL",
			"kind character varying(10) NOT NULL",
			"name character varying(100) NOT NULL",
			"org_id uuid NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
			"value numeric(10,2) NOT NULL",
		},
		"tags": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"is_active boolean NOT NULL",
			"name character varying(50) NOT NULL",
			"org_id uuid NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"order_tags": {
			"order_id uuid NOT NULL",
			"tag_id uuid NOT NULL",
		},
	} {
		if got := columns(t, pool, table); !slices.Equal(got, want) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, want)
		}
	}
}

// discountsPool is cataloguePool with another organisation.
func discountsPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	p := cataloguePool(t)
	if _, err := p.Exec(context.Background(), accessInsertOrg, catalogueOtherOrgID); err != nil {
		t.Fatal(err)
	}
	return p
}

// A discount is a percentage up to 100 or a sum, above zero; its name is unique in the organisation in any
// letters; a new entry is active.
func TestDiscountChecks(t *testing.T) {
	p := discountsPool(t)
	const insert = `INSERT INTO discounts (id, org_id, name, kind, value, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, now(), now())`
	ok := func(want bool, what, org, name, kind, value string) {
		t.Helper()
		assertAccepted(t, p, want, what, insert, newID(t, p), org, name, kind, value)
	}
	if _, err := p.Exec(context.Background(), insert, discountID, peopleOrgID, "Staff", "percent", "100"); err != nil {
		t.Fatalf("a discount of 100 per cent: %v", err)
	}
	ok(true, "a sum", peopleOrgID, "Birthday", "amount", "150.50")
	ok(true, "a small percentage", peopleOrgID, "Neighbours", "percent", "0.01")
	ok(false, "above 100 per cent", peopleOrgID, "Too much", "percent", "100.01")
	ok(true, "a sum above 100", peopleOrgID, "Big order", "amount", "250")
	ok(false, "a percentage of zero", peopleOrgID, "Nothing", "percent", "0")
	ok(false, "a negative sum", peopleOrgID, "Surcharge", "amount", "-5")
	ok(false, "an unknown kind", peopleOrgID, "Free", "free", "1")
	ok(false, "the same name in other letters", peopleOrgID, "STAFF", "amount", "1")
	ok(true, "the same name in another organisation", catalogueOtherOrgID, "Staff", "percent", "10")
	ok(false, "an unknown organisation", peopleUserID, "Lost", "percent", "10")

	var active bool
	if err := p.QueryRow(context.Background(), `SELECT is_active FROM discounts WHERE id = $1`, discountID).
		Scan(&active); err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Error("a new discount is not active")
	}
}

// A tag's name is unique in the organisation in any letters; an order carries a tag once; a line refers to a
// discount that exists.
func TestTagChecks(t *testing.T) {
	p := discountsPool(t)
	ctx := context.Background()
	const insert = `INSERT INTO tags (id, org_id, name, created_at, updated_at) VALUES ($1, $2, $3, now(), now())`
	if _, err := p.Exec(ctx, insert, tagID, peopleOrgID, "Regular"); err != nil {
		t.Fatalf("a tag: %v", err)
	}
	assertAccepted(t, p, true, "another tag", insert, newID(t, p), peopleOrgID, "Courier")
	assertAccepted(t, p, false, "the same name in other letters", insert, newID(t, p), peopleOrgID, "regular")
	assertAccepted(t, p, true, "the same name in another organisation", insert, newID(t, p), catalogueOtherOrgID,
		"Regular")
	assertAccepted(t, p, false, "an unknown organisation", insert, newID(t, p), peopleUserID, "Lost")
	var active bool
	if err := p.QueryRow(ctx, `SELECT is_active FROM tags WHERE id = $1`, tagID).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Error("a new tag is not active")
	}

	if _, err := p.Exec(ctx, insertOrder, orderID, peoplePointID, 1, "2026-12-30", "takeaway", "guest", "open",
		peopleUserID); err != nil {
		t.Fatal(err)
	}
	const tag = `INSERT INTO order_tags (order_id, tag_id) VALUES ($1, $2)`
	assertAccepted(t, p, true, "a tag on an order", tag, orderID, tagID)
	assertAccepted(t, p, false, "the same tag twice", tag, orderID, tagID)
	assertAccepted(t, p, false, "an unknown tag", tag, orderID, peopleOrgID)
	assertAccepted(t, p, false, "an unknown order", tag, peopleOrgID, tagID)

	if _, err := p.Exec(ctx, `INSERT INTO discounts (id, org_id, name, kind, value, created_at, updated_at)
		VALUES ($1, $2, 'Staff', 'percent', 20, now(), now())`, discountID, peopleOrgID); err != nil {
		t.Fatal(err)
	}
	const line = `INSERT INTO order_lines (id, order_id, position, product_id, quantity, discount_id, created_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 1, $4, now())`
	assertAccepted(t, p, true, "a line with a discount", line, orderID, 1, catalogueBreadID, discountID)
	assertAccepted(t, p, true, "a line without one", line, orderID, 2, catalogueBreadID, nil)
	assertAccepted(t, p, false, "an unknown discount", line, orderID, 3, catalogueBreadID, peopleOrgID)
}

func newID(t *testing.T, p *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := p.QueryRow(context.Background(), `SELECT gen_random_uuid()::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// Up then Down then Up succeeds on an empty database and on one with an order and its lines, keeping them;
// Down drops the lists and the discount of a line.
func TestDiscountsAndTagsUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { discountsAndTagsUpAndDown(t, seeded) })
	}
}

func discountsAndTagsUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 33); err != nil {
		t.Fatalf("UpTo(33): %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if seeded {
		exec(accessInsertOrg, peopleOrgID)
		exec(accessInsertUser, peopleUserID)
		exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
		exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_sold, created_at, updated_at)
			VALUES ($1, $2, $3, 'Bread', 'pcs', true, now(), now())`, catalogueBreadID, peopleOrgID,
			catalogueCategoryID)
		exec(insertOrder, orderID, peoplePointID, 1, "2026-12-30", "takeaway", "guest", "open", peopleUserID)
		exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, created_at)
			VALUES ($1, $2, 1, $3, 2, now())`, orderLineID, orderID, catalogueBreadID)
	}
	state := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT
			coalesce((SELECT string_agg(id || ':' || status || ':' || type, ',' ORDER BY id) FROM orders), '') || '|' ||
			coalesce((SELECT string_agg(id || ':' || order_id || ':' || quantity::text, ',' ORDER BY id)
				FROM order_lines), '')`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := state()
	kept := func(when string) {
		t.Helper()
		if got := state(); got != before {
			t.Errorf("%s: state = %q, want %q", when, got, before)
		}
	}
	noDiscounts := func(when string) {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM order_lines WHERE discount_id IS NOT NULL`).
			Scan(&n); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if n != 0 {
			t.Errorf("%s: %d lines have a discount, want none", when, n)
		}
	}

	if _, err := provider.UpTo(ctx, 34); err != nil {
		t.Fatalf("UpTo(34): %v", err)
	}
	kept("after Up")
	noDiscounts("after Up")
	if seeded {
		// Lists filled while the flag was on are lost with Down; the order and its lines stay.
		exec(`INSERT INTO discounts (id, org_id, name, kind, value, created_at, updated_at)
			VALUES ($1, $2, 'Staff', 'percent', 20, now(), now())`, discountID, peopleOrgID)
		exec(`INSERT INTO tags (id, org_id, name, created_at, updated_at) VALUES ($1, $2, 'Regular', now(), now())`,
			tagID, peopleOrgID)
		exec(`INSERT INTO order_tags (order_id, tag_id) VALUES ($1, $2)`, orderID, tagID)
		exec(`UPDATE order_lines SET discount_id = $1 WHERE id = $2`, discountID, orderLineID)
	}
	if _, err := provider.DownTo(ctx, 33); err != nil {
		t.Fatalf("DownTo(33): %v", err)
	}
	kept("after Down")
	if slices.Contains(columns(t, pool, "order_lines"), "discount_id uuid NULL") {
		t.Error("after Down order_lines still has discount_id")
	}
	for _, table := range []string{"discounts", "tags", "order_tags"} {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass('public.' || $1) IS NOT NULL`, table).
			Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists {
			t.Errorf("after Down %s still exists", table)
		}
	}
	if _, err := provider.UpTo(ctx, 34); err != nil {
		t.Fatalf("UpTo(34) again: %v", err)
	}
	kept("after Up again")
	noDiscounts("after Up again")
}
