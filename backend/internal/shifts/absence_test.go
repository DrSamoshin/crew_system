package shifts

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// away records an unpaid vacation of the employee from the first to the last day of December.
func away(t *testing.T, pool *pgxpool.Pool, employee string, first, last int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO absences (id, employee_id, kind, starts_on, ends_on,
		amount, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'unpaid_vacation', $2, $3, 0, $4, now(), now())`,
		employee, day(first), day(last), uManager); err != nil {
		t.Fatal(err)
	}
}

func TestNobodyIsAssignedOnADayOfTheirAbsence(t *testing.T) {
	pool := fixture(t)
	away(t, pool, vera, 14, 15)
	_, err := assign(t, pool, p1, day(15), Request{EmployeeID: uuid(t, vera), From: "08:00", To: "12:00"})
	if !errors.Is(err, ErrAbsence) || !strings.HasSuffix(err.Error(), "absence 2026-12-14–2026-12-15") {
		t.Errorf("on a day of absence: %v, want the absence named", err)
	}
	if _, err := assign(t, pool, p1, day(16), Request{EmployeeID: uuid(t, vera), From: "08:00", To: "12:00"}); err != nil {
		t.Errorf("the day after: %v", err)
	}
}

func TestOnADayOfAbsenceAnAssignmentCanOnlyBeMissed(t *testing.T) {
	pool := fixture(t)
	id := planned(t, pool) // Vera on 11 December
	if _, err := record(t, pool, id, Record{Missed: true}); err != nil {
		t.Fatal(err)
	}
	// She was ill: the sick leave is recorded over the missed day.
	away(t, pool, vera, 11, 11)
	if _, err := record(t, pool, id, Record{}); !errors.Is(err, ErrAbsence) {
		t.Errorf("back to scheduled: %v, want %v", err, ErrAbsence)
	}
	if _, err := record(t, pool, id, Record{Missed: true}); err != nil {
		t.Errorf("missed again: %v", err)
	}
}

func TestAWeekShowsTheAbsencesOfItsRows(t *testing.T) {
	pool := fixture(t)
	grantLead(t, pool, "point.shifts.view")
	away(t, pool, anna, 10, 15)
	away(t, pool, boris, 14, 14) // no hourly rate: not a row
	away(t, pool, vera, 21, 22)  // after the week
	w, err := week(t, pool, uManager, day(14))
	if err != nil {
		t.Fatalf("week: %v", err)
	}
	if len(w.Absences) != 1 || w.Absences[0].EmployeeID != uuid(t, anna) || !w.Absences[0].StartsOn.Equal(day(10)) ||
		!w.Absences[0].EndsOn.Equal(day(15)) {
		t.Errorf("absences = %+v", w.Absences)
	}
}
