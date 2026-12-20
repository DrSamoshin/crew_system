package shifts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/points"
)

// ErrMonday is returned for a week that does not start on a Monday.
var ErrMonday = errors.New("shifts: a week starts on a Monday")

// WeekShift is a day's shift: from its earliest start to its latest end.
type WeekShift struct {
	ID       pgtype.UUID
	StartsAt time.Time
	EndsAt   time.Time
}

// WeekDay is a day of the week: the point's hours in force (nil when they mark it closed), the
// shift once one exists, and the day's total when amounts are shown.
type WeekDay struct {
	Date  time.Time
	Hours *points.Day
	Shift *WeekShift
	Total *decimal.Decimal
}

// WeekRole is a role an employee may work under at the point, with the employee's hourly rate of it
// in force — the latest of the week when it changes during it — when rates are shown.
type WeekRole struct {
	ID         pgtype.UUID
	Name       string
	HourlyRate *decimal.Decimal
	// Pay is the employee's pay of the role in force, the latest of the week, each amount as text and
	// empty for none: with the shifts_every_pay feature, for a reader with payroll.view; nil otherwise.
	Pay *RolePay
}

// RolePay is a role row's pay, an amount as text, empty for none: one form at most.
type RolePay struct {
	Salary     string
	HourlyRate string
	ShiftRate  string
}

// WeekSuggestion is the role suggested when the employee is assigned on a day of the week.
type WeekSuggestion struct {
	Date   time.Time
	RoleID pgtype.UUID
}

// WeekEmployee is a row of the grid.
type WeekEmployee struct {
	ID    pgtype.UUID
	Name  string
	Roles []WeekRole
	// Suggested are the days of the week with a role to suggest when assigning, with the
	// shifts_every_pay feature; nil without it.
	Suggested []WeekSuggestion
}

// The forms of pay an assignment is worth by, with the shifts_every_pay feature.
const (
	PayHourlyRate = "hourly_rate"
	PayShiftRate  = "shift_rate"
	PaySalary     = "salary"
	PayNone       = "none"
)

// WeekAssignment is an assignment in the grid, with what happened and, when amounts are shown,
// its cost.
type WeekAssignment struct {
	Recorded
	Date     time.Time
	RoleName string
	Cost     *decimal.Decimal
	// PayForm is the form of pay of the role row in force on the date, when amounts are shown with
	// the shifts_every_pay feature: an hourly rate or a rate per shift give a cost, a salary or no pay
	// none. Empty otherwise.
	PayForm string
}

// WeekAbsence is an absence of an employee in the grid that meets the week: its days, the first and
// the last inclusive, with no amount, and its kind only when the reader may see absences (empty
// otherwise). It fills the employee's cells.
type WeekAbsence struct {
	EmployeeID pgtype.UUID
	StartsOn   time.Time
	EndsOn     time.Time
	Kind       string
}

// WeekEvent is an event an employee of the grid takes part in that meets the week: its name and
// time only.
type WeekEvent struct {
	EmployeeID pgtype.UUID
	Name       string
	StartsAt   time.Time
	EndsAt     time.Time
}

// Week is what a point's schedule grid shows for one week: the point's name and timezone, on whose
// clock every time is shown, and the grid.
type Week struct {
	PointName   string
	Timezone    string
	Days        []WeekDay
	Employees   []WeekEmployee
	Assignments []WeekAssignment
	Absences    []WeekAbsence
	// Events are read only with the schedule's details; nil without them.
	Events []WeekEvent
}

// Cost is the time worked at the rate, rounded half-up to cents; no rate pays nothing.
// See docs/operations/staff/shifts.md#labour-cost-of-a-point.
func Cost(worked time.Duration, rate string) (decimal.Decimal, error) {
	if rate == "" {
		return decimal.Zero, nil
	}
	r, err := decimal.NewFromString(rate)
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("shifts: the rate %q: %w", rate, err)
	}
	seconds := decimal.NewFromInt(int64(worked / time.Second))
	return r.Mul(seconds).DivRound(decimal.NewFromInt(3600), 2), nil
}

// GetWeek reads a point's week from its Monday: each day's hours in force and shift, the
// employees who can work at the point — a role with an hourly rate at it, or an org role with one,
// on a day of the week — every assignment with what happened, and the days of those employees'
// absences that meet the week, which fill their cells. It needs point.shifts.view at the point;
// costs and the day's totals only with payroll.view there.
//
// With details (the schedule_details feature) the week also carries each row employee's events
// that meet it on the point's clock, each absence's kind for a reader with org.absences.view, and
// each role's hourly rate in force for a reader with payroll.view at the point.
//
// With everyPay (the shifts_every_pay feature) the rows are everybody holding a role valid at the
// point or an organisation role on a day of the week, whatever its pay; with payroll.view each role
// carries its pay in force, and each assignment its form of pay and what it is worth — hours times
// the hourly rate, the rate per shift unless missed, nothing for a salary or no pay, which add
// nothing to the day's total. Each row also carries, for each day, the role to suggest: that of the
// employee's assignment at the point with the latest planned start on an earlier date whose role is
// valid that day and reaches the point; none without one.
// See docs/web/schedule.md#a-week-as-a-grid and
// docs/operations/staff/timesheet.md#an-assignment-names-a-role.
func GetWeek(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, monday time.Time,
	details, everyPay bool) (Week, error) {
	at := access.PointResource{ID: pointID, OrgID: s.OrgID}
	if _, err := s.Can(access.PointShiftsView, at); err != nil {
		return Week{}, err
	}
	if monday.Weekday() != time.Monday {
		return Week{}, ErrMonday
	}
	_, orgPay := s.Can(access.OrgPayrollView, access.OrgResource{ID: s.OrgID})
	_, pointPay := s.Can(access.PointPayrollView, at)
	amounts := orgPay == nil || pointPay == nil
	_, absencesView := s.Can(access.OrgAbsencesView, access.OrgResource{ID: s.OrgID})
	kinds := details && absencesView == nil
	rates := details && amounts

	q := db.New(conn)
	p, err := q.PointForShift(ctx, db.PointForShiftParams{OrgID: s.OrgID, ID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Week{}, access.ErrNotFound
	}
	if err != nil {
		return Week{}, fmt.Errorf("shifts: find the point: %w", err)
	}
	sunday := monday.AddDate(0, 0, 6)
	first, last := pgtype.Date{Time: monday, Valid: true}, pgtype.Date{Time: sunday, Valid: true}

	hours, err := q.PointHoursOf(ctx, []pgtype.UUID{pointID})
	if err != nil {
		return Week{}, fmt.Errorf("shifts: read the point's hours: %w", err)
	}
	week := Week{PointName: p.Name, Timezone: p.Timezone, Days: make([]WeekDay, 7), Employees: []WeekEmployee{}, Assignments: []WeekAssignment{},
		Absences: []WeekAbsence{}}
	index := map[string]int{} // by date: a date from the request and one from the database compare as text
	for i := range week.Days {
		d := monday.AddDate(0, 0, i)
		week.Days[i].Date = d
		index[d.Format(time.DateOnly)] = i
		if amounts {
			zero := decimal.Zero
			week.Days[i].Total = &zero
		}
		row, ok := points.InForce(hours, d)
		if !ok {
			continue
		}
		var h points.Hours
		if err := json.Unmarshal(row.Hours, &h); err != nil {
			return Week{}, fmt.Errorf("shifts: the point's hours: %w", err)
		}
		if day, ok := h[points.Weekdays[i]]; ok {
			week.Days[i].Hours = &day
		}
	}

	shiftRows, err := q.WeekShifts(ctx, db.WeekShiftsParams{PointID: pointID, First: first, Last: last})
	if err != nil {
		return Week{}, fmt.Errorf("shifts: read the shifts: %w", err)
	}
	for _, r := range shiftRows {
		week.Days[index[r.Date.Time.Format(time.DateOnly)]].Shift = &WeekShift{ID: r.ID, StartsAt: r.StartsAt.Time, EndsAt: r.EndsAt.Time}
	}

	periods := map[heldRole][]db.WeekRoleRowsRow{}
	if everyPay {
		if periods, err = everyRole(ctx, q, &week, s.OrgID, pointID, first, last, amounts); err != nil {
			return Week{}, err
		}
	}
	var people []db.WeekEmployeesRow
	if !everyPay {
		people, err = q.WeekEmployees(ctx, db.WeekEmployeesParams{OrgID: s.OrgID, PointID: pointID, First: first,
			Last: last})
		if err != nil {
			return Week{}, fmt.Errorf("shifts: read the employees: %w", err)
		}
	}
	for _, p := range people {
		n := len(week.Employees)
		if n == 0 || week.Employees[n-1].ID != p.ID {
			week.Employees = append(week.Employees, WeekEmployee{ID: p.ID, Name: p.DisplayName})
			n++
		}
		role := WeekRole{ID: p.RoleID, Name: p.RoleName}
		if rates {
			r, err := decimal.NewFromString(p.HourlyRate)
			if err != nil {
				return Week{}, fmt.Errorf("shifts: the rate %q: %w", p.HourlyRate, err)
			}
			role.HourlyRate = &r
		}
		week.Employees[n-1].Roles = append(week.Employees[n-1].Roles, role)
	}

	off, err := q.WeekAbsences(ctx, db.WeekAbsencesParams{OrgID: s.OrgID, First: first, Last: last})
	if err != nil {
		return Week{}, fmt.Errorf("shifts: read the absences: %w", err)
	}
	shown := map[pgtype.UUID]bool{}
	for _, e := range week.Employees {
		shown[e.ID] = true
	}
	for _, r := range off {
		if shown[r.EmployeeID] {
			a := WeekAbsence{EmployeeID: r.EmployeeID, StartsOn: r.StartsOn.Time, EndsOn: r.EndsOn.Time}
			if kinds {
				a.Kind = r.Kind
			}
			week.Absences = append(week.Absences, a)
		}
	}

	if details {
		loc, err := time.LoadLocation(p.Timezone)
		if err != nil {
			return Week{}, fmt.Errorf("shifts: the point's timezone: %w", err)
		}
		since := time.Date(monday.Year(), monday.Month(), monday.Day(), 0, 0, 0, 0, loc)
		until := time.Date(monday.Year(), monday.Month(), monday.Day()+7, 0, 0, 0, 0, loc)
		evs, err := q.WeekEvents(ctx, db.WeekEventsParams{OrgID: s.OrgID, Since: pgtype.Timestamptz{Time: since, Valid: true},
			Until: pgtype.Timestamptz{Time: until, Valid: true}})
		if err != nil {
			return Week{}, fmt.Errorf("shifts: read the events: %w", err)
		}
		week.Events = []WeekEvent{}
		for _, e := range evs {
			if shown[e.EmployeeID] {
				week.Events = append(week.Events, WeekEvent{EmployeeID: e.EmployeeID, Name: e.Name,
					StartsAt: e.StartsAt.Time, EndsAt: e.EndsAt.Time})
			}
		}
	}

	rows, err := q.WeekAssignments(ctx, db.WeekAssignmentsParams{PointID: pointID, First: first, Last: last})
	if err != nil {
		return Week{}, fmt.Errorf("shifts: read the assignments: %w", err)
	}
	for _, r := range rows {
		a := WeekAssignment{Recorded: Recorded{ID: r.ID, EmployeeID: r.EmployeeID, RoleID: r.RoleID,
			PlannedFrom: r.PlannedFrom.Time, PlannedTo: r.PlannedTo.Time, Status: r.Status,
			Record: Record{Missed: r.Status == StatusMissed, ActualFrom: timeOrNil(r.ActualFrom),
				ActualTo: timeOrNil(r.ActualTo), Late: r.Late, LeftEarly: r.LeftEarly}},
			Date: r.Date.Time, RoleName: r.RoleName}
		if amounts {
			if everyPay {
				if a.Cost, a.PayForm, err = worth(a, r); err != nil {
					return Week{}, err
				}
			} else {
				c, err := Cost(a.Worked(), r.HourlyRate)
				if err != nil {
					return Week{}, err
				}
				a.Cost = &c
			}
			if a.Cost != nil {
				day := &week.Days[index[r.Date.Time.Format(time.DateOnly)]]
				total := day.Total.Add(*a.Cost)
				day.Total = &total
			}
		}
		week.Assignments = append(week.Assignments, a)
	}
	if everyPay {
		if err := suggest(ctx, q, &week, pointID, monday, first, periods); err != nil {
			return Week{}, err
		}
	}
	return week, nil
}

// heldRole is an employee's role.
type heldRole struct{ employee, role pgtype.UUID }

// everyRole fills the grid's rows with the shifts_every_pay feature: everybody holding a role
// valid at the point or an organisation role on a day of the week, whatever its pay, each role with
// its pay in force — the latest of the week — for a reader with payroll.view. It returns each role's rows,
// whose periods say on which days it is valid.
func everyRole(ctx context.Context, q *db.Queries, week *Week, orgID, pointID pgtype.UUID, first, last pgtype.Date,
	rates bool) (map[heldRole][]db.WeekRoleRowsRow, error) {
	rows, err := q.WeekRoleRows(ctx, db.WeekRoleRowsParams{OrgID: orgID, PointID: pointID, First: first, Last: last})
	if err != nil {
		return nil, fmt.Errorf("shifts: read the employees' roles: %w", err)
	}
	periods := map[heldRole][]db.WeekRoleRowsRow{}
	for _, r := range rows {
		n := len(week.Employees)
		if n == 0 || week.Employees[n-1].ID != r.EmployeeID {
			week.Employees = append(week.Employees, WeekEmployee{ID: r.EmployeeID, Name: r.DisplayName})
			n++
		}
		roles := &week.Employees[n-1].Roles
		if m := len(*roles); m == 0 || (*roles)[m-1].ID != r.RoleID {
			*roles = append(*roles, WeekRole{ID: r.RoleID, Name: r.RoleName})
		}
		role := &(*roles)[len(*roles)-1]
		// Rows come by start, so the last one read is the latest of the week.
		if rates {
			role.Pay = &RolePay{Salary: r.Salary, HourlyRate: r.HourlyRate, ShiftRate: r.ShiftRate}
			role.HourlyRate = nil
			if r.HourlyRate != "" {
				v, err := decimal.NewFromString(r.HourlyRate)
				if err != nil {
					return nil, fmt.Errorf("shifts: the rate %q: %w", r.HourlyRate, err)
				}
				role.HourlyRate = &v
			}
		}
		k := heldRole{r.EmployeeID, r.RoleID}
		periods[k] = append(periods[k], r)
	}
	return periods, nil
}

// worth is what an assignment is worth by the pay of its role row in force on its date, with the
// shifts_every_pay feature. See Worth.
func worth(a WeekAssignment, r db.WeekAssignmentsRow) (*decimal.Decimal, string, error) {
	return Worth(a.Worked(), a.Status == StatusMissed,
		RolePay{Salary: r.Salary, HourlyRate: r.HourlyRate, ShiftRate: r.ShiftRate})
}

// Worth is what an assignment is worth by the pay of its role row in force on its date, with the
// shifts_every_pay feature, and the form of pay it is worth by: hours times the hourly rate, the
// rate per shift unless missed, and no amount for a salary or no pay.
// See docs/operations/staff/shifts.md#labour-cost-of-a-point.
func Worth(worked time.Duration, missed bool, p RolePay) (*decimal.Decimal, string, error) {
	switch {
	case p.HourlyRate != "":
		c, err := Cost(worked, p.HourlyRate)
		if err != nil {
			return nil, "", err
		}
		return &c, PayHourlyRate, nil
	case p.ShiftRate != "":
		c := decimal.Zero
		if !missed {
			v, err := decimal.NewFromString(p.ShiftRate)
			if err != nil {
				return nil, "", fmt.Errorf("shifts: the rate per shift %q: %w", p.ShiftRate, err)
			}
			c = v
		}
		return &c, PayShiftRate, nil
	case p.Salary != "":
		return nil, PaySalary, nil
	default:
		return nil, PayNone, nil
	}
}

// validOn says whether one of a role's rows is valid on the day.
func validOn(rows []db.WeekRoleRowsRow, day time.Time) bool {
	for _, r := range rows {
		if !r.StartsOn.Time.After(day) && (!r.EndsOn.Valid || !r.EndsOn.Time.Before(day)) {
			return true
		}
	}
	return false
}

// suggest sets each row's role to suggest for each day of the week: that of the employee's
// assignment at the point with the latest planned start on an earlier date, among the roles valid
// that day at the point; none without one, so what is suggested is never refused.
// See docs/operations/staff/timesheet.md#an-assignment-names-a-role.
func suggest(ctx context.Context, q *db.Queries, week *Week, pointID pgtype.UUID, monday time.Time, first pgtype.Date,
	periods map[heldRole][]db.WeekRoleRowsRow) error {
	before, err := q.LastAssignmentsBefore(ctx, db.LastAssignmentsBeforeParams{PointID: pointID, First: first})
	if err != nil {
		return fmt.Errorf("shifts: read the earlier assignments: %w", err)
	}
	for i := range week.Employees {
		e := &week.Employees[i]
		e.Suggested = []WeekSuggestion{}
		for d := range 7 {
			day := monday.AddDate(0, 0, d)
			var best pgtype.UUID
			var bestAt time.Time
			consider := func(role pgtype.UUID, at time.Time) {
				if validOn(periods[heldRole{e.ID, role}], day) && (!best.Valid || at.After(bestAt)) {
					best, bestAt = role, at
				}
			}
			for _, b := range before {
				if b.EmployeeID == e.ID {
					consider(b.RoleID, b.PlannedFrom.Time)
				}
			}
			for _, a := range week.Assignments {
				if a.EmployeeID == e.ID && a.Date.Before(day) {
					consider(a.RoleID, a.PlannedFrom)
				}
			}
			if best.Valid {
				e.Suggested = append(e.Suggested, WeekSuggestion{Date: day, RoleID: best})
			}
		}
	}
	return nil
}
