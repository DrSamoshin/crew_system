package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// A point's order types (#793). See docs/operations/points/points.md#order-types-are-columns-not-a-table.

var (
	orderTypeColumns  = []string{"orders_on_site", "orders_takeaway", "orders_to_stock"}
	capabilityColumns = []string{"produces", "sells_to_businesses", "sells_to_guests", "ships_to_points"}
)

// Up adds the three order types, false for every existing point, and drops the four capabilities, on
// an empty database and on a seeded one; Down brings the four back false and drops the three, keeping
// the points; Up again succeeds.
func TestOrderTypesUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { orderTypesUpAndDown(t, seeded) })
	}
}

func orderTypesUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 19); err != nil {
		t.Fatalf("UpTo(19): %v", err)
	}
	exec := func(when, sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %s: %v", when, sql, err)
		}
	}
	if seeded {
		exec("before the migration", accessInsertOrg, peopleOrgID)
		exec("before the migration", `INSERT INTO points (id, org_id, name, timezone, opens_on, sells_to_guests,
			produces, created_at, updated_at) VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', true, true,
			now(), now())`, peoplePointID, peopleOrgID)
	}
	// which says which of the given columns points has.
	which := func(cols []string) []string {
		t.Helper()
		var got []string
		for _, c := range columns(t, pool, "points") {
			for _, want := range cols {
				if c == want+" boolean NOT NULL" {
					got = append(got, want)
				}
			}
		}
		return got
	}
	points := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM points`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := points()

	if _, err := provider.UpTo(ctx, 20); err != nil {
		t.Fatalf("UpTo(20): %v", err)
	}
	if got := which(orderTypeColumns); !slices.Equal(got, orderTypeColumns) {
		t.Errorf("after Up the order types are %v", got)
	}
	if got := which(capabilityColumns); len(got) != 0 {
		t.Errorf("after Up the capabilities %v are left", got)
	}
	if n := points(); n != before {
		t.Errorf("after Up %d points, want %d", n, before)
	}
	if seeded {
		// A point made before has no order type, whatever capabilities it had.
		var onSite, takeaway, toStock bool
		if err := pool.QueryRow(ctx, `SELECT orders_on_site, orders_takeaway, orders_to_stock FROM points
			WHERE id = $1`, peoplePointID).Scan(&onSite, &takeaway, &toStock); err != nil {
			t.Fatal(err)
		}
		if onSite || takeaway || toStock {
			t.Errorf("an existing point has order types %v %v %v", onSite, takeaway, toStock)
		}
		exec("after Up", `UPDATE points SET orders_to_stock = true WHERE id = $1`, peoplePointID)
	}

	if _, err := provider.DownTo(ctx, 19); err != nil {
		t.Fatalf("DownTo(19): %v", err)
	}
	if got := which(capabilityColumns); !slices.Equal(got, capabilityColumns) {
		t.Errorf("after Down the capabilities are %v", got)
	}
	if got := which(orderTypeColumns); len(got) != 0 {
		t.Errorf("after Down the order types %v are left", got)
	}
	if n := points(); n != before {
		t.Errorf("after Down %d points, want %d", n, before)
	}
	if seeded {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM points WHERE sells_to_guests OR sells_to_businesses
			OR ships_to_points OR produces`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("after Down %d points have a capability, want none", n)
		}
	}

	if _, err := provider.UpTo(ctx, 20); err != nil {
		t.Fatalf("UpTo(20) again: %v", err)
	}
	if got := which(orderTypeColumns); !slices.Equal(got, orderTypeColumns) {
		t.Errorf("after Up again the order types are %v", got)
	}
}
