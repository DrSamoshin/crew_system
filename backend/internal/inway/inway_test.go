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
	return db.AssignmentsInTheWayRow{PointName: "P1", Timezone: "Europe/Vilnius", EmployeeName: "Anna",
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

func TestRefuseLeavesTheEmployeeOut(t *testing.T) {
	var e *Error
	if !errors.As(Refuse(errChange, []db.AssignmentsInTheWayRow{row(14)}), &e) || e.Shifts[0].Employee != "" {
		t.Errorf("Refuse = %+v, want no employee", e)
	}
}

func TestRefuseNamingEmployeesNamesTheEmployee(t *testing.T) {
	err := RefuseNamingEmployees(errChange, []db.AssignmentsInTheWayRow{row(14)})
	want := "the change is refused: P1 on 2026-12-14, 08:00–12:00, Anna"
	if err == nil || err.Error() != want {
		t.Fatalf("error %v, want %q", err, want)
	}
	var e *Error
	if !errors.As(err, &e) || e.Shifts[0].Employee != "Anna" {
		t.Errorf("shifts = %+v, want the employee", e)
	}
	if RefuseNamingEmployees(errChange, nil) != nil {
		t.Error("RefuseNamingEmployees(nil) refuses")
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

func TestTheParamsNameWhatIsInTheWay(t *testing.T) {
	var rows []db.AssignmentsInTheWayRow
	for d := 1; d <= 7; d++ {
		rows = append(rows, row(d))
	}
	var e *Error
	if !errors.As(Refuse(errChange, rows), &e) {
		t.Fatal("Refuse does not answer an *Error")
	}
	params := e.Params()
	shifts, _ := params["shifts"].([]Shift)
	if len(shifts) != 5 || shifts[0] != (Shift{Point: "P1", Date: "2026-12-01", From: "08:00", To: "12:00"}) ||
		params["more"] != 2 || params["absences"] != nil {
		t.Errorf("params %+v, want five shifts in the point's time and 2 more", params)
	}

	first := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	err := Absence(errChange, first, first.AddDate(0, 0, 2))
	if !errors.Is(err, errChange) || err.Error() != "the change is refused: absence 2026-12-14–2026-12-16" {
		t.Errorf("Absence = %v", err)
	}
	if !errors.As(err, &e) {
		t.Fatal("Absence does not answer an *Error")
	}
	params = e.Params()
	if absences, _ := params["absences"].([]Days); len(absences) != 1 ||
		absences[0] != (Days{First: "2026-12-14", Last: "2026-12-16"}) || params["more"] != nil {
		t.Errorf("params %+v, want the one absence", params)
	}
}
