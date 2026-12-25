package shifts

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/points"
)

// OrgWeekPoint is a point of the week of all points: its name, its timezone, on whose clock its
// shifts are, and the seven days with its hours in force on each (nil when they mark it closed).
type OrgWeekPoint struct {
	ID       pgtype.UUID
	Name     string
	Timezone string
	Days     []WeekDay
}

// OrgWeekEmployee is a row of the week of all points: one for an employee, however many points
// they work at.
type OrgWeekEmployee struct {
	ID   pgtype.UUID
	Name string
}

// OrgWeekAssignment is an assignment of the week of all points: one of a point's, with that point.
// Its date is the business day on its point's clock.
type OrgWeekAssignment struct {
	WeekAssignment
	PointID pgtype.UUID
}

// OrgWeek is the week of every point whose schedule the reader may see, in one list of employees.
// It carries no cost of shifts and no day's total.
type OrgWeek struct {
	Points      []OrgWeekPoint
	Employees   []OrgWeekEmployee
	Assignments []OrgWeekAssignment
	Absences    []WeekAbsence
	Events      []WeekEvent
}

// GetOrgWeek reads the week from its Monday of every point where the reader holds shifts, as
// points.WithShifts offers them: each point with its hours in force on each day; the rows —
// everybody holding, on a day of the week, a valid role at any of these points or an organisation
// role, once each, by name, whatever its pay; the assignments of these points only, each with its
// point; the absences of the rows that meet the week, with their kind only for a reader with
// org.absences.view; and the events of the rows that meet the week on the clock of timezone, the
// reader's. With no point where the reader holds shifts it answers access.ErrNotFound; a timezone
// that is not an IANA one is points.ErrTimezone.
// See docs/web/schedule.md#all-points.
func GetOrgWeek(ctx context.Context, conn db.DBTX, s *access.Subject, monday time.Time, timezone string,
	now time.Time) (OrgWeek, error) {
	offered, err := points.WithShifts(ctx, conn, s, now)
	if err != nil {
		return OrgWeek{}, err
	}
	if len(offered) == 0 {
		return OrgWeek{}, access.ErrNotFound
	}
	if monday.Weekday() != time.Monday {
		return OrgWeek{}, ErrMonday
	}
	loc, err := points.Location(strings.TrimSpace(timezone))
	if err != nil {
		return OrgWeek{}, err
	}
	_, absencesView := s.Can(access.OrgAbsencesView, access.OrgResource{ID: s.OrgID})

	q := db.New(conn)
	sunday := monday.AddDate(0, 0, 6)
	first, last := pgtype.Date{Time: monday, Valid: true}, pgtype.Date{Time: sunday, Valid: true}
	ids := make([]pgtype.UUID, 0, len(offered))
	for _, p := range offered {
		ids = append(ids, p.ID)
	}
	hours, err := q.PointHoursOf(ctx, ids)
	if err != nil {
		return OrgWeek{}, fmt.Errorf("shifts: read the points' hours: %w", err)
	}
	byPoint := map[pgtype.UUID][]db.PointHoursOfRow{}
	for _, h := range hours {
		byPoint[h.PointID] = append(byPoint[h.PointID], h)
	}

	week := OrgWeek{Points: make([]OrgWeekPoint, 0, len(offered)), Employees: []OrgWeekEmployee{},
		Assignments: []OrgWeekAssignment{}, Absences: []WeekAbsence{}, Events: []WeekEvent{}}
	shown := map[pgtype.UUID]bool{}
	for _, p := range offered {
		wp := OrgWeekPoint{ID: p.ID, Name: p.Name, Timezone: p.Timezone, Days: make([]WeekDay, 7)}
		for i := range wp.Days {
			wp.Days[i].Date = monday.AddDate(0, 0, i)
			if wp.Days[i].Hours, err = hoursOn(byPoint[p.ID], monday, i); err != nil {
				return OrgWeek{}, err
			}
		}
		week.Points = append(week.Points, wp)

		roles, err := q.WeekRoleRows(ctx, db.WeekRoleRowsParams{OrgID: s.OrgID, PointID: p.ID, First: first, Last: last})
		if err != nil {
			return OrgWeek{}, fmt.Errorf("shifts: read the employees' roles: %w", err)
		}
		for _, r := range roles {
			if !shown[r.EmployeeID] {
				shown[r.EmployeeID] = true
				week.Employees = append(week.Employees, OrgWeekEmployee{ID: r.EmployeeID, Name: r.DisplayName})
			}
		}

		rows, err := q.WeekAssignments(ctx, db.WeekAssignmentsParams{PointID: p.ID, First: first, Last: last})
		if err != nil {
			return OrgWeek{}, fmt.Errorf("shifts: read the assignments: %w", err)
		}
		for _, r := range rows {
			week.Assignments = append(week.Assignments, OrgWeekAssignment{PointID: p.ID, WeekAssignment: WeekAssignment{
				Recorded: Recorded{ID: r.ID, EmployeeID: r.EmployeeID, RoleID: r.RoleID,
					PlannedFrom: r.PlannedFrom.Time, PlannedTo: r.PlannedTo.Time, Status: r.Status,
					Record: Record{Missed: r.Status == StatusMissed, ActualFrom: timeOrNil(r.ActualFrom),
						ActualTo: timeOrNil(r.ActualTo), Late: r.Late, LeftEarly: r.LeftEarly}},
				Date: r.Date.Time, RoleName: r.RoleName}})
		}
	}
	slices.SortFunc(week.Employees, func(a, b OrgWeekEmployee) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), bytes.Compare(a.ID.Bytes[:], b.ID.Bytes[:]))
	})
	slices.SortStableFunc(week.Assignments, func(a, b OrgWeekAssignment) int {
		return cmp.Or(a.Date.Compare(b.Date), a.PlannedFrom.Compare(b.PlannedFrom))
	})

	off, err := q.WeekAbsences(ctx, db.WeekAbsencesParams{OrgID: s.OrgID, First: first, Last: last})
	if err != nil {
		return OrgWeek{}, fmt.Errorf("shifts: read the absences: %w", err)
	}
	for _, r := range off {
		if shown[r.EmployeeID] {
			a := WeekAbsence{EmployeeID: r.EmployeeID, StartsOn: r.StartsOn.Time, EndsOn: r.EndsOn.Time}
			if absencesView == nil {
				a.Kind = r.Kind
			}
			week.Absences = append(week.Absences, a)
		}
	}

	// The week on the reader's clock: from their Monday's midnight to the next.
	since := time.Date(monday.Year(), monday.Month(), monday.Day(), 0, 0, 0, 0, loc)
	until := time.Date(monday.Year(), monday.Month(), monday.Day()+7, 0, 0, 0, 0, loc)
	evs, err := q.WeekEvents(ctx, db.WeekEventsParams{OrgID: s.OrgID, Since: pgtype.Timestamptz{Time: since, Valid: true},
		Until: pgtype.Timestamptz{Time: until, Valid: true}})
	if err != nil {
		return OrgWeek{}, fmt.Errorf("shifts: read the events: %w", err)
	}
	for _, e := range evs {
		if shown[e.EmployeeID] {
			week.Events = append(week.Events, WeekEvent{EmployeeID: e.EmployeeID, Name: e.Name,
				StartsAt: e.StartsAt.Time, EndsAt: e.EndsAt.Time})
		}
	}
	return week, nil
}
