// Package inway names the assignments and absences that stand in the way of a change: a change that
// would make an existing assignment or absence invalid is refused, and the ones in the way are
// named, so the manager removes or moves them and repeats the change.
//
// See docs/operations/staff/shifts.md#a-change-never-invalidates-what-is-scheduled.
package inway

import (
	"fmt"
	"strings"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// shown is how many assignments are named at most; the rest are counted.
const shown = 5

// Shift is an assignment in the way: its point, date and planned time in the point's timezone, and
// the employee's name where the refusal names it (RefuseNamingEmployees).
type Shift struct {
	Point    string `json:"point"`
	Date     string `json:"date"`
	From     string `json:"from"`
	To       string `json:"to"`
	Employee string `json:"employee,omitempty"`
}

// Days are an absence's first and last day, inclusive — never its kind, which is the absences
// right's to see: a sick leave is health data.
type Days struct {
	First string `json:"first"`
	Last  string `json:"last"`
}

// Error is a refusal with what stands in the way: at most five shifts or absences, and how many
// more there are. Its text names them; errors.Is sees the reason it wraps.
type Error struct {
	reason   error
	Shifts   []Shift
	Absences []Days
	More     int
}

func (e *Error) Error() string {
	names := make([]string, 0, shown+1)
	for _, s := range e.Shifts {
		name := fmt.Sprintf("%s on %s, %s–%s", s.Point, s.Date, s.From, s.To)
		if s.Employee != "" {
			name += ", " + s.Employee
		}
		names = append(names, name)
	}
	for _, a := range e.Absences {
		names = append(names, absence(a))
	}
	if e.More > 0 {
		names = append(names, fmt.Sprintf("and %d more", e.More))
	}
	return fmt.Sprintf("%s: %s", e.reason, strings.Join(names, "; "))
}

func (e *Error) Unwrap() error { return e.reason }

// Params are the error's parameters for the answer with a code: the shifts or the absences, and
// how many more there are when there are more than are named.
func (e *Error) Params() map[string]any {
	params := map[string]any{}
	if len(e.Shifts) > 0 {
		params["shifts"] = e.Shifts
	}
	if len(e.Absences) > 0 {
		params["absences"] = e.Absences
	}
	if e.More > 0 {
		params["more"] = e.More
	}
	return params
}

// Refuse wraps err with the assignments in the way, each as its point, date and planned time in
// the point's timezone: "P1 on 2026-12-14, 08:00–12:00". Nil when there are none.
func Refuse(err error, rows []db.AssignmentsInTheWayRow) error {
	return refuse(err, rows, false)
}

// RefuseNamingEmployees is Refuse with each assignment also named by its employee's name: "P1 on
// 2026-12-14, 08:00–12:00, Anna Petraitė".
func RefuseNamingEmployees(err error, rows []db.AssignmentsInTheWayRow) error {
	return refuse(err, rows, true)
}

func refuse(err error, rows []db.AssignmentsInTheWayRow, employees bool) error {
	if len(rows) == 0 {
		return nil
	}
	e := &Error{reason: err}
	for i, r := range rows {
		if i == shown {
			e.More = len(rows) - shown
			break
		}
		// A point's timezone is checked when written; the name only reads it.
		loc, lerr := time.LoadLocation(r.Timezone)
		if lerr != nil {
			loc = time.UTC
		}
		shift := Shift{Point: r.PointName, Date: r.Date.Time.Format(time.DateOnly),
			From: r.PlannedFrom.Time.In(loc).Format("15:04"), To: r.PlannedTo.Time.In(loc).Format("15:04")}
		if employees {
			shift.Employee = r.EmployeeName
		}
		e.Shifts = append(e.Shifts, shift)
	}
	return e
}

// Absence wraps err with one absence in the way, named by its days only, the first and the last
// inclusive: "absence 2026-12-14–2026-12-16".
func Absence(err error, first, last time.Time) error {
	return &Error{reason: err, Absences: []Days{days(first, last)}}
}

// RefuseAbsences wraps err with the absences in the way, each named as Absence names one. Nil when
// there are none.
func RefuseAbsences(err error, rows []db.AbsencesEndingAfterRow) error {
	if len(rows) == 0 {
		return nil
	}
	e := &Error{reason: err}
	for i, r := range rows {
		if i == shown {
			e.More = len(rows) - shown
			break
		}
		e.Absences = append(e.Absences, days(r.StartsOn.Time, r.EndsOn.Time))
	}
	return e
}

func days(first, last time.Time) Days {
	return Days{First: first.Format(time.DateOnly), Last: last.Format(time.DateOnly)}
}

func absence(d Days) string {
	return fmt.Sprintf("absence %s–%s", d.First, d.Last)
}
