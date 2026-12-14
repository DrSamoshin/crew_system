package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The tables of #131: shifts and shift_assignments.

func TestShiftsTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"shifts": {
			"created_at timestamp with time zone NOT NULL",
			"date date NOT NULL",
			"ends_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"point_id uuid NOT NULL",
			"starts_at timestamp with time zone NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"shift_assignments": {
			"actual_from timestamp with time zone NULL",
			"actual_to timestamp with time zone NULL",
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NOT NULL",
			"employee_id uuid NOT NULL",
			"id uuid NOT NULL",
			"late boolean NOT NULL",
			"left_early boolean NOT NULL",
			"planned_from timestamp with time zone NOT NULL",
			"planned_to timestamp with time zone NOT NULL",
			"role_id uuid NOT NULL",
			"shift_id uuid NOT NULL",
			"status character varying(10) NOT NULL",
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
	shiftID     = "00000000-0000-0000-0000-000000000311"
	insertShift = `INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at)
		VALUES ($1, $2, $3, '2026-12-20 06:00Z', '2026-12-20 18:00Z', now(), now())`
	insertAssignment = `INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from,
		planned_to, actual_from, actual_to, status, late, left_early, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now(), now())`
)

// shiftsPool adds a shift at Mira on 2026-12-20 to the people fixture.
func shiftsPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := peoplePool(t)
	assertAccepted(t, pool, true, "the shift", insertShift, shiftID, peoplePointID, "2026-12-20")
	return pool
}

func TestOneShiftPerPointPerDay(t *testing.T) {
	pool := shiftsPool(t)
	assertAccepted(t, pool, false, "a second shift that day", insertShift,
		"00000000-0000-0000-0000-000000000312", peoplePointID, "2026-12-20")
	assertAccepted(t, pool, true, "a shift the next day", insertShift,
		"00000000-0000-0000-0000-000000000313", peoplePointID, "2026-12-21")
}

// assign inserts an assignment of the people fixture's employee and role.
func assign(t *testing.T, pool *pgxpool.Pool, want bool, what, from, to string, actualFrom, actualTo any,
	status string, late, leftEarly bool) {
	t.Helper()
	assertAccepted(t, pool, want, what, insertAssignment, shiftID, peopleEmpID, peopleRoleID, from, to,
		actualFrom, actualTo, status, late, leftEarly, peopleUserID)
}

func TestAssignmentTimesRunForward(t *testing.T) {
	pool := shiftsPool(t)
	assign(t, pool, false, "planned to before from", "2026-12-20 10:00Z", "2026-12-20 09:00Z", nil, nil, "scheduled", false, false)
	assign(t, pool, false, "planned to at from", "2026-12-20 10:00Z", "2026-12-20 10:00Z", nil, nil, "scheduled", false, false)
	assign(t, pool, false, "actual to before from", "2026-12-20 06:00Z", "2026-12-20 08:00Z",
		"2026-12-20 07:00Z", "2026-12-20 06:30Z", "scheduled", false, false)
	assign(t, pool, false, "actual to at from", "2026-12-20 06:00Z", "2026-12-20 08:00Z",
		"2026-12-20 07:00Z", "2026-12-20 07:00Z", "scheduled", false, false)
	assign(t, pool, true, "only an actual start", "2026-12-20 06:00Z", "2026-12-20 08:00Z",
		"2026-12-20 06:30Z", nil, "scheduled", true, false)
}

func TestMissedHasNoActualTimesOrMarks(t *testing.T) {
	pool := shiftsPool(t)
	assign(t, pool, false, "an unknown status", "2026-12-20 06:00Z", "2026-12-20 08:00Z", nil, nil, "absent", false, false)
	assign(t, pool, false, "missed with an actual start", "2026-12-20 06:00Z", "2026-12-20 08:00Z",
		"2026-12-20 06:30Z", nil, "missed", false, false)
	assign(t, pool, false, "missed and late", "2026-12-20 06:00Z", "2026-12-20 08:00Z", nil, nil, "missed", true, false)
	assign(t, pool, false, "missed and left early", "2026-12-20 06:00Z", "2026-12-20 08:00Z", nil, nil, "missed", false, true)
	assign(t, pool, true, "missed as planned", "2026-12-20 06:00Z", "2026-12-20 08:00Z", nil, nil, "missed", false, false)
}

func TestNobodyIsInTwoPlacesAtOnce(t *testing.T) {
	pool := shiftsPool(t)
	assign(t, pool, true, "a morning", "2026-12-20 06:00Z", "2026-12-20 10:00Z", nil, nil, "scheduled", false, false)
	assign(t, pool, false, "overlapping it", "2026-12-20 09:00Z", "2026-12-20 12:00Z", nil, nil, "scheduled", false, false)
	assign(t, pool, false, "overlapping it, missed", "2026-12-20 09:00Z", "2026-12-20 12:00Z", nil, nil, "missed", false, false)
	assign(t, pool, true, "starting when it ends", "2026-12-20 10:00Z", "2026-12-20 14:00Z", nil, nil, "scheduled", false, false)
}

func TestAnAssignmentIsScheduledWithNoMarksByDefault(t *testing.T) {
	pool := shiftsPool(t)
	var status string
	var late, leftEarly bool
	if err := pool.QueryRow(context.Background(), `INSERT INTO shift_assignments (id, shift_id, employee_id,
		role_id, planned_from, planned_to, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, '2026-12-20 06:00Z', '2026-12-20 08:00Z', $4, now(), now())
		RETURNING status, late, left_early`, shiftID, peopleEmpID, peopleRoleID, peopleUserID).Scan(
		&status, &late, &leftEarly); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if status != "scheduled" || late || leftEarly {
		t.Errorf("defaults = %s, late %v, left early %v; want scheduled, false, false", status, late, leftEarly)
	}
}
