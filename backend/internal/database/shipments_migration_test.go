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
	// A request's guest; never paid since the contract of #945, and paid again before it is accepted with
	// sales (#1115).
	guest := []string{
		"delivery_price numeric(10,2) NULL",
		"guest_address character varying(300) NULL",
		"guest_name character varying(100) NULL",
		"guest_phone character varying(30) NULL",
		"paid_on date NULL",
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
		// The road of an order since the contract of #945: the order says to whom, the guest, the payment and
		// the comment.
		"shipments": {
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NOT NULL",
			"dispatched_at timestamp with time zone NULL",
			"id uuid NOT NULL",
			"order_id uuid NOT NULL",
			"point_id uuid NOT NULL",
			"received_by uuid NULL",
			"received_on date NULL",
			"status character varying(12) NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"shipment_lines": {
			"accepted_quantity numeric(14,4) NULL",
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"product_id uuid NOT NULL",
			"quantity numeric(14,4) NOT NULL",
			"shipment_id uuid NOT NULL",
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

// TestShipmentChecks of #805 read the columns the contract of #945 dropped; the checks that stand are in
// TestOrderShipmentChecks.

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
