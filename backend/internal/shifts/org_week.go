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
// they work at, with what assigning them needs.
type OrgWeekEmployee struct {
	ID   pgtype.UUID
	Name string
	// Points are the offered points some role of the employee reaches during the week, each with
	// those roles, in the order of the week's points.
	Points []OrgWeekRoles
	// Days are the days of the week with points to offer when the employee is assigned.
	Days []OrgWeekAssignDay
}

// OrgWeekRoles are an employee's roles reaching a point during the week, whatever their pay; each
// with its pay only where the reader holds payroll.view at the point.
type OrgWeekRoles struct {
	PointID pgtype.UUID
	Roles   []WeekRole
}

// OrgWeekAssignDay is a day an employee may be assigned on from the week of all points: the points to
// offer, each with the role to fill in, and the point to fill in (invalid for none).
type OrgWeekAssignDay struct {
	Date    time.Time
	Points  []OrgWeekOffer
	PointID pgtype.UUID
}

// OrgWeekOffer is a point to offer on a day, with the role to fill in there (invalid for none).
type OrgWeekOffer struct {
	PointID pgtype.UUID
	RoleID  pgtype.UUID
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
// reader's. Each row also carries what assigning it needs — see offers. With no point where the
// reader holds shifts it answers access.ErrNotFound; a timezone that is not an IANA one is
// points.ErrTimezone.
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
	_, orgPay := s.Can(access.OrgPayrollView, access.OrgResource{ID: s.OrgID})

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
	held := map[pgtype.UUID]*pointRoles{} // by point: who holds which role there, with its rows
	before := map[pgtype.UUID][]db.LastAssignmentsBeforeRow{}
	var editable []pgtype.UUID // the offered points where the reader holds shifts.edit
	for _, p := range offered {
		at := access.PointResource{ID: p.ID, OrgID: s.OrgID}
		if _, err := s.Can(access.PointShiftsEdit, at); err == nil {
			editable = append(editable, p.ID)
		}
		_, pointPay := s.Can(access.PointPayrollView, at)
		pay := orgPay == nil || pointPay == nil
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
		pr := &pointRoles{roles: map[pgtype.UUID][]WeekRole{}, periods: map[heldRole][]db.WeekRoleRowsRow{}}
		held[p.ID] = pr
		for _, r := range roles {
			if !shown[r.EmployeeID] {
				shown[r.EmployeeID] = true
				week.Employees = append(week.Employees, OrgWeekEmployee{ID: r.EmployeeID, Name: r.DisplayName})
			}
			list := pr.roles[r.EmployeeID]
			if m := len(list); m == 0 || list[m-1].ID != r.RoleID {
				list = append(list, WeekRole{ID: r.RoleID, Name: r.RoleName})
			}
			// Rows come by start, so the last one read is the latest of the week.
			if pay {
				if err := setPay(&list[len(list)-1], r); err != nil {
					return OrgWeek{}, err
				}
			}
			pr.roles[r.EmployeeID] = list
			k := heldRole{r.EmployeeID, r.RoleID}
			pr.periods[k] = append(pr.periods[k], r)
		}
		if before[p.ID], err = q.LastAssignmentsBefore(ctx, db.LastAssignmentsBeforeParams{PointID: p.ID, First: first}); err != nil {
			return OrgWeek{}, fmt.Errorf("shifts: read the earlier assignments: %w", err)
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

	for i := range week.Employees {
		e := &week.Employees[i]
		e.Points = []OrgWeekRoles{}
		for _, p := range week.Points {
			pr := held[p.ID]
			if roles := pr.roles[e.ID]; len(roles) > 0 {
				for j := range roles {
					roles[j].Dates = validDays(pr.periods[heldRole{e.ID, roles[j].ID}], monday)
				}
				e.Points = append(e.Points, OrgWeekRoles{PointID: p.ID, Roles: roles})
			}
		}
		e.Days = offers(e.ID, monday, editable, held, before, week.Assignments, off)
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

// pointRoles are the roles held at one point during the week: each employee's, and each role's rows,
// whose periods say on which days it is valid.
type pointRoles struct {
	roles   map[pgtype.UUID][]WeekRole
	periods map[heldRole][]db.WeekRoleRowsRow
}

// offers are the days of the week an employee may be assigned on from the week of all points, with
// what the assigning dialog fills in. On a day of the employee's absence there is none. A point is
// offered where the reader holds shifts.edit and a role of the employee valid that day reaches it;
// its role to fill in is the employee's only role there, or by the rule for one point: that of their
// assignment there with the latest planned start on an earlier date, if that role is valid that day;
// none otherwise.
// The point to fill in is the only one offered; with several, that of the employee's assignment
// with the latest planned start on an earlier date among them; none otherwise.
// See docs/web/schedule.md#all-points and docs/operations/staff/timesheet.md#an-assignment-names-a-role.
func offers(employee pgtype.UUID, monday time.Time, editable []pgtype.UUID, held map[pgtype.UUID]*pointRoles,
	before map[pgtype.UUID][]db.LastAssignmentsBeforeRow, assignments []OrgWeekAssignment,
	absences []db.WeekAbsencesRow) []OrgWeekAssignDay {
	out := []OrgWeekAssignDay{}
	for d := range 7 {
		day := monday.AddDate(0, 0, d)
		if slices.ContainsFunc(absences, func(a db.WeekAbsencesRow) bool {
			return a.EmployeeID == employee && !a.StartsOn.Time.After(day) && !a.EndsOn.Time.Before(day)
		}) {
			continue
		}
		// The employee's assignments at a point before the day: role and planned start.
		earlier := func(point pgtype.UUID, each func(role pgtype.UUID, at time.Time)) {
			for _, b := range before[point] {
				if b.EmployeeID == employee {
					each(b.RoleID, b.PlannedFrom.Time)
				}
			}
			for _, a := range assignments {
				if a.PointID == point && a.EmployeeID == employee && a.Date.Before(day) {
					each(a.RoleID, a.PlannedFrom)
				}
			}
		}
		ad := OrgWeekAssignDay{Date: day, Points: []OrgWeekOffer{}}
		var latest time.Time
		for _, p := range editable {
			pr := held[p]
			roles := pr.roles[employee]
			if !slices.ContainsFunc(roles, func(r WeekRole) bool {
				return validOn(pr.periods[heldRole{employee, r.ID}], day)
			}) {
				continue
			}
			offer := OrgWeekOffer{PointID: p}
			if len(roles) == 1 {
				offer.RoleID = roles[0].ID
			}
			var last pgtype.UUID
			var lastAt time.Time
			earlier(p, func(role pgtype.UUID, at time.Time) {
				if !last.Valid || at.After(lastAt) {
					last, lastAt = role, at
				}
				if at.After(latest) {
					latest, ad.PointID = at, p
				}
			})
			if len(roles) > 1 && last.Valid && validOn(pr.periods[heldRole{employee, last}], day) {
				offer.RoleID = last
			}
			ad.Points = append(ad.Points, offer)
		}
		if len(ad.Points) == 0 {
			continue
		}
		if len(ad.Points) == 1 {
			ad.PointID = ad.Points[0].PointID
		}
		out = append(out, ad)
	}
	return out
}
