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

// Refuse wraps err with the assignments in the way, each as its point, date and planned time in
// the point's timezone: "P1 on 2026-12-14, 08:00–12:00". Nil when there are none.
func Refuse(err error, rows []db.AssignmentsInTheWayRow) error {
	if len(rows) == 0 {
		return nil
	}
	names := make([]string, 0, shown+1)
	for i, r := range rows {
		if i == shown {
			names = append(names, fmt.Sprintf("and %d more", len(rows)-shown))
			break
		}
		// A point's timezone is checked when written; the name only reads it.
		loc, lerr := time.LoadLocation(r.Timezone)
		if lerr != nil {
			loc = time.UTC
		}
		names = append(names, fmt.Sprintf("%s on %s, %s–%s", r.PointName, r.Date.Time.Format(time.DateOnly),
			r.PlannedFrom.Time.In(loc).Format("15:04"), r.PlannedTo.Time.In(loc).Format("15:04")))
	}
	return fmt.Errorf("%w: %s", err, strings.Join(names, "; "))
}

// Absence names an absence by its days only, the first and the last inclusive: "absence
// 2026-12-14–2026-12-16". Never by its kind, which is the absences right's to see: a sick leave is
// health data.
func Absence(first, last time.Time) string {
	return fmt.Sprintf("absence %s–%s", first.Format(time.DateOnly), last.Format(time.DateOnly))
}

// RefuseAbsences wraps err with the absences in the way, each named by Absence. Nil when there are
// none.
func RefuseAbsences(err error, rows []db.AbsencesEndingAfterRow) error {
	if len(rows) == 0 {
		return nil
	}
	names := make([]string, 0, shown+1)
	for i, r := range rows {
		if i == shown {
			names = append(names, fmt.Sprintf("and %d more", len(rows)-shown))
			break
		}
		names = append(names, Absence(r.StartsOn.Time, r.EndsOn.Time))
	}
	return fmt.Errorf("%w: %s", err, strings.Join(names, "; "))
}
