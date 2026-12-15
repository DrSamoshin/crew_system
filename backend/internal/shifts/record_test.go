package shifts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func record(t *testing.T, pool *pgxpool.Pool, id pgtype.UUID, rec Record) (Recorded, error) {
	t.Helper()
	return RecordWhat(context.Background(), pool, subject(t, pool, uManager), uuid(t, p1), id, rec, now)
}

// vilnius is a time on a December day in the points' timezone (UTC+2).
func vilnius(d, hour, minute int) *time.Time {
	t := time.Date(2026, 12, d, hour-2, minute, 0, 0, time.UTC)
	return &t
}

// planned puts Vera on P1 on Friday 11 December, 08:00–12:00.
func planned(t *testing.T, pool *pgxpool.Pool) pgtype.UUID {
	t.Helper()
	a, err := assign(t, pool, p1, day(11), Request{EmployeeID: uuid(t, vera), From: "08:00", To: "12:00"})
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}

func TestWhatHappenedIsRecordedOnlyFromTheShiftsDay(t *testing.T) {
	pool := fixture(t)
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "08:00", To: "12:00"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := record(t, pool, a.ID, Record{Missed: true}); !errors.Is(err, ErrNotYet) {
		t.Errorf("error %v, want %v", err, ErrNotYet)
	}
	// Today, 13 December, may be recorded.
	b, err := assign(t, pool, p1, day(13), Request{EmployeeID: uuid(t, vera), From: "08:00", To: "12:00"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := record(t, pool, b.ID, Record{Missed: true}); err != nil {
		t.Errorf("the shift's day: %v", err)
	}
}

func TestThePlanIsTheFactUnlessCorrected(t *testing.T) {
	pool := fixture(t)
	id := planned(t, pool)
	r, err := record(t, pool, id, Record{})
	if err != nil || r.Worked() != 4*time.Hour {
		t.Errorf("as planned: %v, %v", r.Worked(), err)
	}
	// Corrected by agreement, no mark: a later start only; the end reads as planned.
	r, err = record(t, pool, id, Record{ActualFrom: vilnius(11, 9, 0)})
	if err != nil || r.Worked() != 3*time.Hour || r.Late {
		t.Errorf("by agreement: %v %+v, %v", r.Worked(), r.Record, err)
	}
	// An end not after the start is refused.
	if _, err := record(t, pool, id, Record{ActualFrom: vilnius(11, 12, 0)}); !errors.Is(err, ErrRecord) {
		t.Errorf("an empty time: %v, want %v", err, ErrRecord)
	}
}

func TestLateAndLeftEarlyNeedTheirTimes(t *testing.T) {
	pool := fixture(t)
	id := planned(t, pool)
	for name, rec := range map[string]Record{
		"late without an actual start":     {Late: true},
		"late with an earlier start":       {Late: true, ActualFrom: vilnius(11, 7, 30)},
		"left early without an actual end": {LeftEarly: true},
		"left early with the planned end":  {LeftEarly: true, ActualTo: vilnius(11, 12, 0)},
		"missed with a time":               {Missed: true, ActualFrom: vilnius(11, 9, 0)},
		"missed and late":                  {Missed: true, Late: true},
	} {
		if _, err := record(t, pool, id, rec); !errors.Is(err, ErrRecord) {
			t.Errorf("%s: %v, want %v", name, err, ErrRecord)
		}
	}
	r, err := record(t, pool, id, Record{Late: true, ActualFrom: vilnius(11, 8, 30), LeftEarly: true,
		ActualTo: vilnius(11, 11, 0)})
	if err != nil || r.Worked() != 150*time.Minute || r.Status != StatusScheduled {
		t.Errorf("late and left early: %v %+v, %v", r.Worked(), r, err)
	}
}

func TestMissedClearsTimesAndMarksAndKeepsThePlan(t *testing.T) {
	pool := fixture(t)
	id := planned(t, pool)
	if _, err := record(t, pool, id, Record{Late: true, ActualFrom: vilnius(11, 9, 0)}); err != nil {
		t.Fatal(err)
	}
	r, err := record(t, pool, id, Record{Missed: true})
	if err != nil || r.Worked() != 0 || r.Status != StatusMissed {
		t.Fatalf("missed: %v %+v, %v", r.Worked(), r, err)
	}
	var status string
	var from, to, actual pgtype.Timestamptz
	var late bool
	if err := pool.QueryRow(context.Background(), `SELECT status, planned_from, planned_to, actual_from, late
		FROM shift_assignments WHERE id = $1`, id).Scan(&status, &from, &to, &actual, &late); err != nil {
		t.Fatal(err)
	}
	if status != StatusMissed || actual.Valid || late || !from.Time.Equal(*vilnius(11, 8, 0)) ||
		!to.Time.Equal(*vilnius(11, 12, 0)) {
		t.Errorf("row: %s %v %v %v %v", status, from.Time, to.Time, actual, late)
	}
}

func TestTheShiftsDayIsThePointsDay(t *testing.T) {
	pool := fixture(t)
	a, err := assign(t, pool, p1, day(14), Request{EmployeeID: uuid(t, vera), From: "08:00", To: "12:00"})
	if err != nil {
		t.Fatal(err)
	}
	at := func(utc time.Time) error {
		_, err := RecordWhat(context.Background(), pool, subject(t, pool, uManager), uuid(t, p1), a.ID,
			Record{Missed: true}, utc)
		return err
	}
	// 21:30 UTC on the 13th is still the 13th in Vilnius; 22:30 UTC is already the 14th there.
	if err := at(time.Date(2026, 12, 13, 21, 30, 0, 0, time.UTC)); !errors.Is(err, ErrNotYet) {
		t.Errorf("the day before in Vilnius: %v, want %v", err, ErrNotYet)
	}
	if err := at(time.Date(2026, 12, 13, 22, 30, 0, 0, time.UTC)); err != nil {
		t.Errorf("the shift's day in Vilnius, the day before in UTC: %v", err)
	}
}
