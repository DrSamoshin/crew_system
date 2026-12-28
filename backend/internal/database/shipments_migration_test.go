package database

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The tables of #805: requests and request_lines, shipments and shipment_lines, and
// stock_movements.shipment_id with the types transfer_in, transfer_out and sale. See
// docs/operations/transfers/shipments.md and docs/operations/stock/stock-movements.md#types.

var shipmentTables = []string{"requests", "request_lines", "shipments", "shipment_lines"}

func TestShipmentTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	guest := []string{
		"delivery_price numeric(10,2) NULL",
		"guest_address character varying(300) NULL",
		"guest_name character varying(100) NULL",
		"guest_phone character varying(30) NULL",
		"payment_method character varying(20) NULL",
	}
	sorted := func(cols ...[]string) []string {
		out := []string{}
		for _, c := range cols {
			out = append(out, c...)
		}
		slices.Sort(out)
		return out
	}
	want := map[string][]string{
		"requests": sorted(guest, []string{
			"comment character varying(500) NULL",
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NOT NULL",
			"customer character varying(10) NOT NULL",
			"customer_point_id uuid NULL",
			"decline_reason character varying(300) NULL",
			"id uuid NOT NULL",
			"needed_on date NOT NULL",
			"point_id uuid NOT NULL",
			"status character varying(12) NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		}),
		"request_lines": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"product_id uuid NOT NULL",
			"quantity numeric(14,4) NOT NULL",
			"request_id uuid NOT NULL",
			"unit_price numeric(10,2) NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"shipments": sorted(guest, []string{
			"comment character varying(500) NULL",
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NOT NULL",
			// Relaxed by #936: the order says to whom.
			"customer character varying(10) NULL",
			"customer_point_id uuid NULL",
			"dispatched_at timestamp with time zone NULL",
			"id uuid NOT NULL",
			"order_id uuid NULL",
			"point_id uuid NOT NULL",
			"received_by uuid NULL",
			"received_on date NULL",
			"request_id uuid NULL",
			"status character varying(12) NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		}),
		"shipment_lines": {
			"accepted_quantity numeric(14,4) NULL",
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"product_id uuid NOT NULL",
			"quantity numeric(14,4) NOT NULL",
			"shipment_id uuid NOT NULL",
			"unit_price numeric(10,2) NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

const (
	shipmentOtherPointID = "00000000-0000-0000-0000-000000000c01"
	requestID            = "00000000-0000-0000-0000-000000000c02"
	shipmentID           = "00000000-0000-0000-0000-000000000c03"
)

const insertRequest = `INSERT INTO requests (id, point_id, customer, customer_point_id, guest_name, payment_method,
	needed_on, status, created_by, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, '2026-12-28', $7, $8,
	now(), now())`

const insertShipment = `INSERT INTO shipments (id, point_id, request_id, customer, customer_point_id, guest_name,
	payment_method, status, created_by, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now(),
	now())`

func TestShipmentChecks(t *testing.T) {
	p := cataloguePool(t)
	if _, err := p.Exec(context.Background(), `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at,
		updated_at) VALUES ($1, $2, 'Kitchen', 'Europe/Vilnius', '2026-01-01', now(), now())`, shipmentOtherPointID,
		peopleOrgID); err != nil {
		t.Fatal(err)
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000000c" + n }
	req := func(want bool, what, rid, customer string, cpoint, name, pay any, status string) {
		t.Helper()
		assertAccepted(t, p, want, what, insertRequest, rid, peoplePointID, customer, cpoint, name, pay, status,
			peopleUserID)
	}
	req(true, "a point's request", requestID, "point", shipmentOtherPointID, nil, nil, "new")
	req(false, "a point asking itself", id("10"), "point", peoplePointID, nil, nil, "new")
	req(false, "a guest's request naming a point", id("11"), "guest", shipmentOtherPointID, "Ana", nil, "new")
	req(false, "a point's request with a guest's name", id("12"), "point", shipmentOtherPointID, "Ana", nil, "new")
	req(true, "a guest's request, unpaid and new", id("13"), "guest", nil, "Ana", nil, "new")
	// #936: a request is never paid.
	req(true, "a guest's request accepted unpaid", id("14"), "guest", nil, "Ana", nil, "accepted")
	req(true, "a guest's request paid and accepted", id("15"), "guest", nil, "Ana", "card", "accepted")
	req(true, "a guest's request done unpaid", id("18"), "guest", nil, "Ana", nil, "done")
	req(false, "an unknown payment", id("16"), "guest", nil, "Ana", "cheque", "new")
	req(false, "an unknown status", id("17"), "point", shipmentOtherPointID, nil, nil, "sent")

	const line = `INSERT INTO request_lines (id, request_id, product_id, quantity, created_at, updated_at)
		VALUES ($1, $2, $3, $4, now(), now())`
	assertAccepted(t, p, true, "a line", line, id("20"), requestID, catalogueFlourID, "1000")
	assertAccepted(t, p, false, "the product twice", line, id("21"), requestID, catalogueFlourID, "5")
	assertAccepted(t, p, false, "nothing asked", line, id("22"), requestID, catalogueBreadID, "0")

	ship := func(want bool, what, sid string, rid any, customer string, cpoint, name, pay any, status string) {
		t.Helper()
		assertAccepted(t, p, want, what, insertShipment, sid, peoplePointID, rid, customer, cpoint, name, pay,
			status, peopleUserID)
	}
	ship(true, "a shipment of a request", shipmentID, requestID, "point", shipmentOtherPointID, nil, nil, "ready")
	ship(false, "a second shipment of the request", id("30"), requestID, "point", shipmentOtherPointID, nil, nil,
		"ready")
	ship(true, "a shipment nobody asked for", id("31"), nil, "point", shipmentOtherPointID, nil, nil, "on_the_way")
	ship(false, "a guest's shipment on the way unpaid", id("32"), nil, "guest", nil, "Ana", nil, "on_the_way")
	ship(true, "a guest's shipment ready unpaid", id("33"), nil, "guest", nil, "Ana", nil, "ready")
	ship(false, "a guest's shipment received unpaid", id("36"), nil, "guest", nil, "Ana", nil, "received")
	ship(true, "a guest's shipment paid and on the way", id("37"), nil, "guest", nil, "Ana", "cash", "on_the_way")
	ship(false, "an unknown status", id("34"), nil, "point", shipmentOtherPointID, nil, nil, "lost")
	if _, err := p.Exec(context.Background(), `UPDATE shipments SET status = 'cancelled' WHERE id = $1`,
		shipmentID); err != nil {
		t.Fatal(err)
	}
	ship(true, "the request shipped again once cancelled", id("35"), requestID, "point", shipmentOtherPointID,
		nil, nil, "ready")

	const sline = `INSERT INTO shipment_lines (id, shipment_id, product_id, quantity, accepted_quantity, created_at,
		updated_at) VALUES ($1, $2, $3, $4, $5, now(), now())`
	assertAccepted(t, p, true, "a line sent", sline, id("40"), shipmentID, catalogueFlourID, "1000", nil)
	assertAccepted(t, p, true, "less accepted", sline, id("41"), shipmentID, catalogueBreadID, "10", "9")
	assertAccepted(t, p, false, "the product twice", sline, id("42"), shipmentID, catalogueFlourID, "1", nil)
	assertAccepted(t, p, false, "more accepted than sent", sline, id("43"), id("31"), catalogueFlourID, "10", "11")
	assertAccepted(t, p, false, "nothing sent", sline, id("44"), id("31"), catalogueBreadID, "0", nil)

	const movement = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, shipment_id,
		occurred_on, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, '2026-12-27', now())`
	for _, m := range []struct{ id, point, kind, quantity, amount string }{
		{id("50"), peoplePointID, "transfer_out", "-10", "-1"},
		{id("51"), shipmentOtherPointID, "transfer_in", "10", "1"},
		{id("52"), peoplePointID, "sale", "-10", "-1"},
	} {
		assertAccepted(t, p, true, m.kind, movement, m.id, m.point, catalogueFlourID, m.kind, m.quantity, m.amount,
			id("31"))
	}
	assertAccepted(t, p, false, "an unknown shipment", movement, id("59"), peoplePointID, catalogueFlourID,
		"transfer_out", "-1", "-0.1", peopleOrgID)
}

// Up adds the four tables and the column beside existing data, on an empty database and on a seeded
// one; Down restores the type CHECK and drops them, keeping the rest; Up again succeeds. Once a movement
// of a new type exists Down fails and changes nothing.
func TestShipmentTablesUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { shipmentTablesUpAndDown(t, seeded) })
	}
}

func shipmentTablesUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 22); err != nil {
		t.Fatalf("UpTo(22): %v", err)
	}
	exec := func(when, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %s: %v", when, sql, err)
		}
	}
	const supply = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
		occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 25000, 212.25, $3, '2026-12-27',
		now())`
	if seeded {
		exec("before the migration", accessInsertOrg, peopleOrgID)
		exec("before the migration", accessInsertUser, peopleUserID)
		exec("before the migration", `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at,
			updated_at) VALUES ($1, $3, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now()),
			($2, $3, 'Kitchen', 'Europe/Vilnius', '2026-01-01', now(), now())`,
			peoplePointID, shipmentOtherPointID, peopleOrgID)
		exec("before the migration", `INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
		exec("before the migration", `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored,
			created_at, updated_at) VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`,
			catalogueFlourID, peopleOrgID, catalogueCategoryID)
		exec("before the migration", supply, peoplePointID, catalogueFlourID, peopleUserID)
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
			WHERE table_schema = 'public' AND table_name = ANY($1)`, shipmentTables).Scan(&n); err != nil {
			t.Fatalf("tables: %v", err)
		}
		return n
	}
	hasShipmentID := func() bool {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'stock_movements' AND column_name = 'shipment_id'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	movements := count("stock_movements")

	if _, err := provider.UpTo(ctx, 23); err != nil {
		t.Fatalf("UpTo(23): %v", err)
	}
	if n := tables(); n != len(shipmentTables) || !hasShipmentID() {
		t.Errorf("after Up %d of the %d tables exist, shipment_id %v", n, len(shipmentTables), hasShipmentID())
	}
	if count("requests") != 0 || count("shipments") != 0 || count("stock_movements") != movements {
		t.Errorf("Up changed data; none is migrated")
	}
	if seeded {
		exec("after Up", insertShipment, shipmentID, peoplePointID, nil, "point", shipmentOtherPointID, nil, nil,
			"ready", peopleUserID)
		exec("after Up", `INSERT INTO shipment_lines (id, shipment_id, product_id, quantity, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 1000, now(), now())`, shipmentID, catalogueFlourID)
	}

	if _, err := provider.DownTo(ctx, 22); err != nil {
		t.Fatalf("DownTo(22): %v", err)
	}
	if n := tables(); n != 0 || hasShipmentID() {
		t.Errorf("after Down %d tables are left, shipment_id %v", n, hasShipmentID())
	}
	if got := count("stock_movements"); got != movements {
		t.Errorf("after Down %d movements, want %d", got, movements)
	}
	var check string
	if err := pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conname = 'stock_movements_type_check'`).Scan(&check); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(check, "transfer") || strings.Contains(check, "sale") || !strings.Contains(check, "made") {
		t.Errorf("after Down the type CHECK is %s", check)
	}

	if _, err := provider.UpTo(ctx, 23); err != nil {
		t.Fatalf("UpTo(23) again: %v", err)
	}
	if n := tables(); n != len(shipmentTables) || !hasShipmentID() {
		t.Errorf("after Up again %d of the %d tables exist", n, len(shipmentTables))
	}
	if !seeded {
		return
	}
	// A movement of a shipment: Down is refused and loses nothing.
	exec("after Up again", insertShipment, shipmentID, peoplePointID, nil, "point", shipmentOtherPointID, nil, nil,
		"received", peopleUserID)
	exec("after Up again", `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
		shipment_id, occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'transfer_out', -1000, -8.49, $3,
		$4, '2026-12-27', now())`, peoplePointID, catalogueFlourID, peopleUserID, shipmentID)
	if _, err := provider.DownTo(ctx, 22); err == nil {
		t.Fatal("Down succeeded with a transfer movement in place")
	}
	if n := tables(); n != len(shipmentTables) || count("shipments") != 1 || count("stock_movements") != movements+1 {
		t.Errorf("a refused Down changed data")
	}
}
