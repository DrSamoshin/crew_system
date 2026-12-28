package database

import (
	"context"
	"slices"
	"testing"
)

// The tables of #102: points and point_hours, and the reference of employee_role_points to points.

func TestPointsTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"points": {
			"address text NULL",
			"closes_on date NULL",
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"latitude numeric(9,6) NULL",
			"longitude numeric(9,6) NULL",
			"name character varying(100) NOT NULL",
			"opens_on date NOT NULL",
			"orders_on_site boolean NOT NULL",
			"orders_shipment boolean NOT NULL",
			"orders_takeaway boolean NOT NULL",
			"orders_to_stock boolean NOT NULL",
			"org_id uuid NOT NULL",
			"timezone character varying(64) NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"point_hours": {
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NULL",
			"hours jsonb NOT NULL",
			"id uuid NOT NULL",
			"point_id uuid NOT NULL",
			"starts_on date NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

const insertPoint = `INSERT INTO points (id, org_id, name, timezone, opens_on, closes_on, created_at, updated_at)
	VALUES (gen_random_uuid(), $1, $2, 'Europe/Vilnius', $3, $4, now(), now())`

func TestPointNamesUniqueInAnOrganisation(t *testing.T) {
	pool := peoplePool(t) // has the point Mira
	ctx := context.Background()
	const otherOrg = "00000000-0000-0000-0000-000000000299"
	if _, err := pool.Exec(ctx, accessInsertOrg, otherOrg); err != nil {
		t.Fatal(err)
	}
	assertAccepted(t, pool, false, "the same name in other letters", insertPoint, peopleOrgID, "MIRA", "2026-01-01", nil)
	assertAccepted(t, pool, true, "another name", insertPoint, peopleOrgID, "Downtown", "2026-01-01", nil)
	assertAccepted(t, pool, true, "the same name in another organisation", insertPoint, otherOrg, "Mira", "2026-01-01", nil)
}

func TestPointClosesAfterItOpens(t *testing.T) {
	pool := peoplePool(t)
	assertAccepted(t, pool, false, "closing on the day it opens", insertPoint, peopleOrgID, "A", "2026-03-01", "2026-03-01")
	assertAccepted(t, pool, false, "closing before it opens", insertPoint, peopleOrgID, "B", "2026-03-01", "2026-02-01")
	assertAccepted(t, pool, true, "closing the next day", insertPoint, peopleOrgID, "C", "2026-03-01", "2026-03-02")
	assertAccepted(t, pool, true, "opening in the future, still working", insertPoint, peopleOrgID, "D", "2030-01-01", nil)
}

func TestPointHoursOneRowPerDay(t *testing.T) {
	pool := peoplePool(t)
	const insert = `INSERT INTO point_hours (id, point_id, hours, starts_on, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '{"monday": {"open": "08:00", "close": "20:00"}}', $2, $3, now(), now())`
	assertAccepted(t, pool, true, "hours from the opening", insert, peoplePointID, "2026-01-01", nil)
	assertAccepted(t, pool, true, "a change from a later day", insert, peoplePointID, "2026-06-01", peopleUserID)
	assertAccepted(t, pool, false, "two rows from one day", insert, peoplePointID, "2026-06-01", peopleUserID)
	assertAccepted(t, pool, false, "hours of no point", insert, "00000000-0000-0000-0000-000000000298", "2026-01-01", nil)
}

func TestEmployeeRolePointsReferencePoints(t *testing.T) {
	pool := peoplePool(t)
	const insert = `INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		VALUES (gen_random_uuid(), $1, $2, now())`
	assertAccepted(t, pool, true, "a point that exists", insert, peopleERID, peoplePointID)
	assertAccepted(t, pool, false, "a point that does not", insert, peopleERID,
		"00000000-0000-0000-0000-000000000298")

	var targets []string
	rows, err := pool.Query(context.Background(), `SELECT confrelid::regclass::text FROM pg_constraint
		WHERE conrelid = 'public.employee_role_points'::regclass AND contype = 'f' ORDER BY 1`)
	if err != nil {
		t.Fatalf("foreign keys: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var target string
		if err := rows.Scan(&target); err != nil {
			t.Fatalf("scan: %v", err)
		}
		targets = append(targets, target)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("foreign keys: %v", err)
	}
	if want := []string{"employee_roles", "points"}; !slices.Equal(targets, want) {
		t.Errorf("employee_role_points references %v, want %v", targets, want)
	}
}

// The order types of #793 replace the four capabilities: a point has none until they are set. See
// docs/operations/points/points.md#order-types-are-columns-not-a-table.
func TestPointOrderTypesDefaultToFalse(t *testing.T) {
	pool := peoplePool(t)
	var onSite, takeaway, toStock bool
	if err := pool.QueryRow(context.Background(), `SELECT orders_on_site, orders_takeaway, orders_to_stock
		FROM points WHERE id = $1`, peoplePointID).Scan(&onSite, &takeaway, &toStock); err != nil {
		t.Fatal(err)
	}
	if onSite || takeaway || toStock {
		t.Errorf("order types = %v %v %v, want all false", onSite, takeaway, toStock)
	}
}
