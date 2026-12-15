package inway

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

var errChange = errors.New("the change is refused")

func row(d int) db.AssignmentsInTheWayRow {
	at := func(h int) pgtype.Timestamptz {
		return pgtype.Timestamptz{Time: time.Date(2026, 12, d, h, 0, 0, 0, time.UTC), Valid: true}
	}
	return db.AssignmentsInTheWayRow{PointName: "P1", Timezone: "Europe/Vilnius",
		Date:        pgtype.Date{Time: time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC), Valid: true},
		PlannedFrom: at(6), PlannedTo: at(10)}
}

func TestNothingInTheWayRefusesNothing(t *testing.T) {
	if err := Refuse(errChange, nil); err != nil {
		t.Errorf("Refuse(nil) = %v", err)
	}
}

func TestTheAssignmentsAreNamedInThePointsTime(t *testing.T) {
	err := Refuse(errChange, []db.AssignmentsInTheWayRow{row(14), row(15)})
	if !errors.Is(err, errChange) {
		t.Fatalf("%v does not wrap the refusal", err)
	}
	want := "the change is refused: P1 on 2026-12-14, 08:00–12:00; P1 on 2026-12-15, 08:00–12:00"
	if err.Error() != want {
		t.Errorf("error %q, want %q", err, want)
	}
}

func TestOnlyTheFirstFiveAreNamed(t *testing.T) {
	var rows []db.AssignmentsInTheWayRow
	for d := 1; d <= 8; d++ {
		rows = append(rows, row(d))
	}
	if got := Refuse(errChange, rows).Error(); !strings.HasSuffix(got, "; and 3 more") {
		t.Errorf("error %q, want the rest counted", got)
	}
}

func TestAbsencesAreNamedByTheirDaysOnly(t *testing.T) {
	day := func(d int) pgtype.Date {
		return pgtype.Date{Time: time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC), Valid: true}
	}
	if err := RefuseAbsences(errChange, nil); err != nil {
		t.Errorf("RefuseAbsences(nil) = %v", err)
	}
	err := RefuseAbsences(errChange, []db.AbsencesEndingAfterRow{
		{Kind: "sick_leave", StartsOn: day(14), EndsOn: day(16)},
		{Kind: "paid_vacation", StartsOn: day(21), EndsOn: day(21)},
	})
	if !errors.Is(err, errChange) {
		t.Fatalf("%v does not wrap the refusal", err)
	}
	want := "the change is refused: absence 2026-12-14–2026-12-16; absence 2026-12-21–2026-12-21"
	if err.Error() != want {
		t.Errorf("error %q, want %q", err, want)
	}
}
