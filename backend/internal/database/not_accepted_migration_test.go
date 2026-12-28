package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The not_accepted status of #910: a guest's request and a guest's shipment close as not accepted,
// a point's never. See docs/operations/transfers/shipments.md, requests.md#statuses and
// shipment-and-receipt.md#statuses.

func TestNotAcceptedGuestOnly(t *testing.T) {
	p := cataloguePool(t)
	if _, err := p.Exec(context.Background(), `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at,
		updated_at) VALUES ($1, $2, 'Kitchen', 'Europe/Vilnius', '2026-01-01', now(), now())`, shipmentOtherPointID,
		peopleOrgID); err != nil {
		t.Fatal(err)
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000000d" + n }
	req := func(want bool, what, rid, customer string, cpoint, name, pay any, status string) {
		t.Helper()
		assertAccepted(t, p, want, what, insertRequest, rid, peoplePointID, customer, cpoint, name, pay, status,
			peopleUserID)
	}
	req(true, "a guest's request not accepted", id("10"), "guest", nil, "Ana", "card", "not_accepted")
	req(false, "a point's request not accepted", id("11"), "point", shipmentOtherPointID, nil, nil, "not_accepted")
	req(true, "a point's request declined", id("12"), "point", shipmentOtherPointID, nil, nil, "declined")

	ship := func(want bool, what, sid string, rid any, customer string, cpoint, name, pay any, status string) {
		t.Helper()
		assertAccepted(t, p, want, what, insertShipment, sid, peoplePointID, rid, customer, cpoint, name, pay,
			status, peopleUserID)
	}
	ship(true, "a guest's shipment not accepted", id("20"), id("10"), "guest", nil, "Ana", "card", "not_accepted")
	ship(false, "a point's shipment not accepted", id("21"), nil, "point", shipmentOtherPointID, nil, nil,
		"not_accepted")
	ship(true, "a point's shipment cancelled", id("22"), nil, "point", shipmentOtherPointID, nil, nil, "cancelled")
	// shipments_request_key is unchanged: a not accepted shipment keeps its request.
	ship(false, "a second shipment of a not accepted one's request", id("23"), id("10"), "guest", nil, "Ana", "card",
		"ready")
}

// Up then Down then Up succeeds on an empty database and on one with requests and shipments, keeping
// them; once a not_accepted row exists Down fails and changes nothing.
func TestNotAcceptedUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { notAcceptedUpAndDown(t, seeded) })
	}
}

func notAcceptedUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 23); err != nil {
		t.Fatalf("UpTo(23): %v", err)
	}
	exec := func(when, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %s: %v", when, sql, err)
		}
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000000d" + n }
	if seeded {
		exec("before the migration", accessInsertOrg, peopleOrgID)
		exec("before the migration", accessInsertUser, peopleUserID)
		exec("before the migration", `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at,
			updated_at) VALUES ($1, $3, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now()),
			($2, $3, 'Kitchen', 'Europe/Vilnius', '2026-01-01', now(), now())`,
			peoplePointID, shipmentOtherPointID, peopleOrgID)
		exec("before the migration", insertRequest, requestID, peoplePointID, "point", shipmentOtherPointID, nil,
			nil, "accepted", peopleUserID)
		exec("before the migration", insertShipment, shipmentID, peoplePointID, requestID, "point",
			shipmentOtherPointID, nil, nil, "on_the_way", peopleUserID)
		exec("before the migration", insertRequest, id("50"), peoplePointID, "guest", nil, "Ana", "cash", "done",
			peopleUserID)
		exec("before the migration", insertShipment, id("51"), peoplePointID, id("50"), "guest", nil, "Ana", "cash",
			"received", peopleUserID)
	}
	count := func(table string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		return n
	}
	statuses := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(status, ',' ORDER BY id), '') FROM
			(SELECT id, status FROM requests UNION ALL SELECT id, status FROM shipments) x`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	requests, shipments, before := count("requests"), count("shipments"), statuses()
	kept := func(when string) {
		t.Helper()
		if count("requests") != requests || count("shipments") != shipments || statuses() != before {
			t.Errorf("%s: requests and shipments changed", when)
		}
	}

	if _, err := provider.UpTo(ctx, 24); err != nil {
		t.Fatalf("UpTo(24): %v", err)
	}
	kept("after Up")
	if _, err := provider.DownTo(ctx, 23); err != nil {
		t.Fatalf("DownTo(23): %v", err)
	}
	kept("after Down")
	if seeded {
		if _, err := pool.Exec(ctx, `UPDATE shipments SET status = 'not_accepted' WHERE id = $1`, id("51")); err == nil {
			t.Error("after Down a guest's shipment took not_accepted")
		}
	}
	if _, err := provider.UpTo(ctx, 24); err != nil {
		t.Fatalf("UpTo(24) again: %v", err)
	}
	kept("after Up again")
	if !seeded {
		return
	}
	// A not accepted request alone, then with its delivery: Down is refused and loses nothing.
	refused := func(what string) {
		t.Helper()
		after := statuses()
		if _, err := provider.DownTo(ctx, 23); err == nil {
			t.Fatalf("Down succeeded with %s", what)
		}
		if count("requests") != requests || count("shipments") != shipments || statuses() != after {
			t.Errorf("a refused Down with %s changed data", what)
		}
		if v, err := provider.GetDBVersion(ctx); err != nil || v != 24 {
			t.Errorf("after a refused Down with %s the version is %d (%v), want 24", what, v, err)
		}
	}
	exec("after Up again", `UPDATE requests SET status = 'not_accepted' WHERE id = $1`, id("50"))
	refused("a not_accepted request")
	exec("after Up again", `UPDATE shipments SET status = 'not_accepted' WHERE id = $1`, id("51"))
	refused("a not_accepted request and shipment")
}
