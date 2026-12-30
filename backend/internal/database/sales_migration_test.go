package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// Sales, #1115 (story #1101): orders.paid_on with its backfill, the snapshots, discount and refund reason of
// an order line, a paid request, and the sales rights of Administrator and every Owner. See
// docs/operations/selling/orders.md, docs/operations/transfers/shipments.md#requests and
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

var salesRights = []string{"point.sales.edit", "point.sales.view"}

// A request is paid by cash, card or transfer on a day, both or neither, and only a guest's.
func TestPaidRequestChecks(t *testing.T) {
	p := cataloguePool(t)
	const insert = `INSERT INTO requests (id, point_id, customer, guest_name, guest_phone, guest_address,
		delivery_price, payment_method, paid_on, needed_on, status, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, '2026-12-31', 'new', $9, now(), now())`
	ok := func(want bool, what, customer string, method, paid any) {
		t.Helper()
		var name, phone, address, price any
		if customer == "guest" {
			name, phone, address, price = "Ann", "+370 600 00000", "Gedimino 1", "5.00"
		}
		assertAccepted(t, p, want, what, insert, peoplePointID, customer, name, phone, address, price, method, paid,
			peopleUserID)
	}
	for _, method := range []string{"cash", "card", "transfer"} {
		ok(true, "a guest's request paid by "+method, "guest", method, "2026-12-30")
	}
	ok(true, "a guest's request not paid", "guest", nil, nil)
	ok(true, "a point's request", "point", nil, nil)
	ok(false, "paid with no day", "guest", "cash", nil)
	ok(false, "a day with no method", "guest", nil, "2026-12-30")
	ok(false, "an unknown method", "guest", "cheque", "2026-12-30")
	ok(false, "a point's request paid", "point", "cash", "2026-12-30")
}

// Up then Down then Up succeeds on an empty database and on one with orders and roles: Up gives paid_on to
// every completed guest's order, its completed_on, and to no other order, and gives the sales rights to
// Administrator and every Owner only; Down drops the columns and those rights, keeping everything else.
func TestSalesUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { salesUpAndDown(t, seeded) })
	}
}

func salesUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 34); err != nil {
		t.Fatalf("UpTo(34): %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000001a" + n }
	const order = `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, created_by,
		guest_name, guest_phone, guest_address, delivery_price, needed_on, payment_method, total, completed_at,
		completed_on, created_at, updated_at)
		VALUES ($1, $2, $3, '2026-12-20', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, now(), now())`
	if seeded {
		exec(accessInsertOrg, peopleOrgID)
		exec(accessInsertOrg, stockOrg2ID)
		exec(accessInsertUser, peopleUserID)
		exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
		exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, created_at,
			updated_at) VALUES ($1, $2, $3, 'Bread', 'pcs', true, true, now(), now())`, catalogueBreadID, peopleOrgID,
			catalogueCategoryID)
		// Completed on another day than written: paid_on takes the day it was completed.
		exec(order, id("01"), peoplePointID, 1, "takeaway", "guest", "completed", peopleUserID, nil, nil, nil, nil,
			nil, "card", "3.00", "2026-12-21T10:00:00Z", "2026-12-21")
		exec(order, id("02"), peoplePointID, 2, "shipment", "guest", "completed", peopleUserID, "Ann", "+370 600",
			"Gedimino 1", "5.00", "2026-12-22", "cash", "8.00", "2026-12-22T10:00:00Z", "2026-12-22")
		exec(order, id("03"), peoplePointID, 3, "on_site", "guest", "open", peopleUserID, nil, nil, nil, nil, nil, nil,
			nil, nil, nil)
		exec(order, id("04"), peoplePointID, 4, "to_stock", "point", "completed", peopleUserID, nil, nil, nil, nil,
			nil, nil, nil, "2026-12-20T18:00:00Z", "2026-12-20")
		exec(order, id("05"), peoplePointID, 5, "takeaway", "guest", "cancelled", peopleUserID, nil, nil, nil, nil,
			nil, nil, nil, nil, nil)
		exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, unit_price, created_at)
			VALUES ($1, $2, 1, $3, 1, 3.00, now())`, id("11"), id("01"), catalogueBreadID)
		exec(`INSERT INTO requests (id, point_id, customer, guest_name, guest_phone, guest_address, delivery_price,
			needed_on, status, created_by, created_at, updated_at)
			VALUES ($1, $2, 'guest', 'Ann', '+370 600', 'Gedimino 1', 5.00, '2026-12-31', 'new', $3, now(), now())`,
			id("21"), peoplePointID, peopleUserID)
		exec(`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Owner', true, now(), now())`, stockOwnerID, peopleOrgID)
		exec(`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Owner', true, now(), now())`, stockOwner2ID, stockOrg2ID)
		exec(`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ($1, 'org', $2, 'Barista', now(), now())`, stockRoleID, peopleOrgID)
		exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'org.staff.view')`,
			stockOwnerID)
		// A role the organisation gave a sales right itself keeps it through Down.
		exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'point.sales.edit')`,
			stockRoleID)
		// An Owner that already holds one keeps one row of it.
		exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, 'point.sales.view')`,
			stockOwner2ID)
	}
	state := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT
			coalesce((SELECT string_agg(id || ':' || status || ':' || coalesce(completed_on::text, ''), ',' ORDER BY id)
				FROM orders), '') || '|' ||
			coalesce((SELECT string_agg(id || ':' || quantity::text, ',' ORDER BY id) FROM order_lines), '') || '|' ||
			coalesce((SELECT string_agg(id || ':' || status, ',' ORDER BY id) FROM requests), '')`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	rightsOf := func(where string, args ...any) []string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT rr."right" FROM role_rights rr JOIN roles r ON r.id = rr.role_id
			WHERE `+where+` ORDER BY 1`, args...)
		if err != nil {
			t.Fatalf("rights: %v", err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var r string
			if err := rows.Scan(&r); err != nil {
				t.Fatalf("scan: %v", err)
			}
			got = append(got, r)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("rights: %v", err)
		}
		return got
	}
	paid := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(id || ':' || paid_on::text, ',' ORDER BY id), '')
			FROM orders WHERE paid_on IS NOT NULL`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	const admin = `r.level = 'platform' AND r.name = 'Administrator'`
	with := func(base []string) []string {
		return slices.Sorted(slices.Values(append(slices.Clone(base), salesRights...)))
	}
	before, adminBefore := state(), rightsOf(admin)
	wantPaid := ""
	if seeded {
		wantPaid = id("01") + ":2026-12-21," + id("02") + ":2026-12-22"
	}

	up := func(step string) {
		t.Helper()
		if _, err := provider.UpTo(ctx, 35); err != nil {
			t.Fatalf("%s: UpTo(35): %v", step, err)
		}
		if got := state(); got != before {
			t.Errorf("%s: state = %q, want %q", step, got, before)
		}
		if got := paid(); got != wantPaid {
			t.Errorf("%s: paid orders = %q, want %q", step, got, wantPaid)
		}
		if got, want := rightsOf(admin), with(adminBefore); !slices.Equal(got, want) {
			t.Errorf("%s: Administrator rights =\n%v\nwant\n%v", step, got, want)
		}
		if got := rightsOf(`r.level = 'platform' AND r.name = 'Base'`); len(got) != 0 {
			t.Errorf("%s: Base rights = %v, want none", step, got)
		}
		if !seeded {
			return
		}
		if got, want := rightsOf("r.id = $1", stockOwnerID), with([]string{"org.staff.view"}); !slices.Equal(got, want) {
			t.Errorf("%s: Owner rights = %v, want %v", step, got, want)
		}
		if got := rightsOf("r.id = $1", stockOwner2ID); !slices.Equal(got, salesRights) {
			t.Errorf("%s: second Owner rights = %v, want %v once each", step, got, salesRights)
		}
		if got := rightsOf("r.id = $1", stockRoleID); !slices.Equal(got, []string{"point.sales.edit"}) {
			t.Errorf("%s: Barista rights = %v, want its own only", step, got)
		}
	}

	up("Up")
	if seeded {
		// What sales writes, lost with Down.
		exec(`UPDATE order_lines SET name = 'Bread', category_name = 'Bakery', discount_name = 'Staff',
			discount_amount = 0.30, refund_reason = NULL WHERE id = $1`, id("11"))
		exec(`UPDATE requests SET payment_method = 'card', paid_on = '2026-12-30' WHERE id = $1`, id("21"))
	}
	if _, err := provider.DownTo(ctx, 34); err != nil {
		t.Fatalf("DownTo(34): %v", err)
	}
	if got := state(); got != before {
		t.Errorf("after Down: state = %q, want %q", got, before)
	}
	for table, gone := range map[string][]string{
		"orders": {"paid_on date NULL"},
		"order_lines": {"name character varying(100) NULL", "category_name character varying(100) NULL",
			"discount_name character varying(100) NULL", "discount_amount numeric(10,2) NULL",
			"refund_reason character varying(300) NULL"},
		"requests": {"paid_on date NULL", "payment_method character varying(20) NULL"},
	} {
		cols := columns(t, pool, table)
		for _, c := range gone {
			if slices.Contains(cols, c) {
				t.Errorf("after Down %s still has %s", table, c)
			}
		}
	}
	if got := rightsOf(admin); !slices.Equal(got, adminBefore) {
		t.Errorf("after Down Administrator rights =\n%v\nwant\n%v", got, adminBefore)
	}
	if seeded {
		if got := rightsOf(`rr."right" = ANY($1) AND r.is_owner`, salesRights); len(got) != 0 {
			t.Errorf("after Down an Owner keeps sales rights: %v", got)
		}
		if got := rightsOf("r.id = $1", stockRoleID); !slices.Equal(got, []string{"point.sales.edit"}) {
			t.Errorf("after Down Barista rights = %v, want its own", got)
		}
	}
	up("Up again")
}
