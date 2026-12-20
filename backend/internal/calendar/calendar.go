// Package calendar reads an employee's month, day by day: the salary days of their schedules (until
// the shifts_every_pay feature), their shifts at any point, their absences and the events they take
// part in. A view, not a table: it reads rows that already exist and stores nothing of its own.
//
// See docs/operations/staff/calendar.md and docs/web/calendar.md.
package calendar

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
	"github.com/DrSamoshin/crew_system/backend/internal/staff"
)

// SalaryDay is a day of a salaried role's weekly schedule: the role and its hours, HH:MM, an end at
// or before the start running past midnight.
type SalaryDay struct {
	Date     time.Time
	RoleID   pgtype.UUID
	RoleName string
	StartsAt string
	EndsAt   string
}

// Shift is an assignment of the employee at any point of the organisation, with what happened.
// Amount is nil unless the reader sees pay at the shift's point: the hourly rate times the hours,
// zero when missed. With the shifts_every_pay feature PayForm, given where the amount would be, is
// the form of pay of the employee's row of the role in force on the date, and Amount what the shift
// is worth by it: hours times the hourly rate, the rate per shift unless missed, nil for a salary
// or no pay. See docs/operations/staff/calendar.md#what-a-day-shows.
type Shift struct {
	shifts.Recorded
	Date      time.Time
	PointID   pgtype.UUID
	PointName string
	Timezone  string
	RoleName  string
	Amount    *decimal.Decimal
	PayForm   string
}

// Absence is an absence of the employee. Amount and Calculated are nil unless the reader sees the
// organisation's pay; Amount is nil too for a sick leave waiting for one, and Calculated for every
// kind but a paid vacation. Shown says whether the amounts are.
type Absence struct {
	ID         pgtype.UUID
	Kind       string
	StartsOn   time.Time
	EndsOn     time.Time
	Amount     *decimal.Decimal
	Calculated *decimal.Decimal
	Shown      bool
}

// pay says where the reader sees amounts: an absence's with the organisation's payroll.view, a
// shift's with payroll.view at its point. All is one's own calendar.
type pay struct {
	s   *access.Subject
	all bool
}

func (p pay) org() bool {
	if p.all {
		return true
	}
	_, err := p.s.Can(access.OrgPayrollView, access.OrgResource{ID: p.s.OrgID})
	return err == nil
}

func (p pay) at(pointID pgtype.UUID) bool {
	if p.all {
		return true
	}
	_, err := p.s.Can(access.PointPayrollView, access.PointResource{ID: pointID, OrgID: p.s.OrgID})
	return err == nil || p.org()
}

// Event is an event the employee takes part in. Participants are given only to a reader holding
// org.events.edit, who changes the event from any participant's calendar with all of them; nil
// otherwise. See docs/web/calendar.md#adding-an-event.
type Event struct {
	ID           pgtype.UUID
	Name         string
	StartsAt     time.Time
	EndsAt       time.Time
	Address      string
	Participants []pgtype.UUID
}

// Month is an employee's calendar for a month. SalaryDays is empty with the shifts_every_pay
// feature: a salary works shifts.
type Month struct {
	EmployeeID pgtype.UUID
	Name       string
	Year       int
	Month      time.Month
	SalaryDays []SalaryDay
	Shifts     []Shift
	Absences   []Absence
	Events     []Event
}

// Get reads an employee's calendar for a month. One's own is always seen with every amount.
// Somebody else's needs staff.view in a scope the employee's roles reach; a shift's amount needs
// payroll.view at its point, an absence's the organisation's payroll.view, as the absences
// themselves do. Anything else is not found. See docs/operations/staff/calendar.md#who-sees-it.
// everyPay is the shifts_every_pay feature.
func Get(ctx context.Context, conn db.DBTX, s *access.Subject, employeeID pgtype.UUID, year int,
	month time.Month, everyPay bool) (Month, error) {
	q := db.New(conn)
	e, err := q.CalendarEmployee(ctx, db.CalendarEmployeeParams{OrgID: s.OrgID, ID: employeeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Month{}, access.ErrNotFound
	}
	if err != nil {
		return Month{}, fmt.Errorf("calendar: find the employee: %w", err)
	}
	if s.EmployeeID.Valid && s.EmployeeID == employeeID {
		m, err := read(ctx, q, s.OrgID, e, year, month, pay{s: s, all: true}, everyPay)
		if err != nil {
			return Month{}, err
		}
		return m, participants(ctx, q, s, m.Events)
	}
	if err := staff.CalendarReached(ctx, conn, s, employeeID); err != nil {
		return Month{}, err
	}
	m, err := read(ctx, q, s.OrgID, e, year, month, pay{s: s}, everyPay)
	if err != nil {
		return Month{}, err
	}
	return m, participants(ctx, q, s, m.Events)
}

// Mine reads the user's own calendar in the organisation: every employee has it with no right, and
// always with amounts. Not found when the user has no employee there.
// See docs/web/calendar.md#my-calendar. everyPay is the shifts_every_pay feature.
func Mine(ctx context.Context, conn db.DBTX, s *access.Subject, year int, month time.Month,
	everyPay bool) (Month, error) {
	if !s.EmployeeID.Valid {
		return Month{}, access.ErrNotFound
	}
	q := db.New(conn)
	e, err := q.CalendarEmployee(ctx, db.CalendarEmployeeParams{OrgID: s.OrgID, ID: s.EmployeeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Month{}, access.ErrNotFound
	}
	if err != nil {
		return Month{}, fmt.Errorf("calendar: find the employee: %w", err)
	}
	return read(ctx, q, s.OrgID, e, year, month, pay{s: s, all: true}, everyPay)
}

// participants fills the events' participants for a reader holding org.events.edit.
func participants(ctx context.Context, q *db.Queries, s *access.Subject, events []Event) error {
	if _, err := s.Can(access.OrgEventsEdit, access.OrgResource{ID: s.OrgID}); err != nil || len(events) == 0 {
		return nil
	}
	ids := make([]pgtype.UUID, 0, len(events))
	for _, e := range events {
		ids = append(ids, e.ID)
	}
	rows, err := q.CalendarEventParticipants(ctx, ids)
	if err != nil {
		return fmt.Errorf("calendar: read the events' participants: %w", err)
	}
	by := map[pgtype.UUID][]pgtype.UUID{}
	for _, r := range rows {
		by[r.EventID] = append(by[r.EventID], r.EmployeeID)
	}
	for i := range events {
		events[i].Participants = by[events[i].ID]
		if events[i].Participants == nil {
			events[i].Participants = []pgtype.UUID{}
		}
	}
	return nil
}

func amountOf(s string) (*decimal.Decimal, error) {
	if s == "" {
		return nil, nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return nil, fmt.Errorf("calendar: %q is not an amount: %w", s, err)
	}
	return &d, nil
}

func timeOrNil(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// read assembles the month. With everyPay (the shifts_every_pay feature) there are no salary days
// and each shift is worth what its form of pay gives. See
// docs/operations/staff/calendar.md#what-a-day-shows.
func read(ctx context.Context, q *db.Queries, orgID pgtype.UUID, e db.CalendarEmployeeRow, year int,
	month time.Month, amounts pay, everyPay bool) (Month, error) {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	from, to := pgtype.Date{Time: first, Valid: true}, pgtype.Date{Time: last, Valid: true}
	out := Month{EmployeeID: e.ID, Name: e.DisplayName, Year: year, Month: month,
		SalaryDays: []SalaryDay{}, Shifts: []Shift{}, Absences: []Absence{}, Events: []Event{}}

	absent := map[string]bool{} // the month's days of absence, by date
	absenceRows, err := q.CalendarAbsences(ctx, db.CalendarAbsencesParams{EmployeeID: e.ID, First: from, Last: to})
	if err != nil {
		return Month{}, fmt.Errorf("calendar: read the absences: %w", err)
	}
	for _, r := range absenceRows {
		a := Absence{ID: r.ID, Kind: r.Kind, StartsOn: r.StartsOn.Time, EndsOn: r.EndsOn.Time, Shown: amounts.org()}
		if a.Shown {
			if a.Amount, err = amountOf(r.Amount); err != nil {
				return Month{}, err
			}
			if a.Calculated, err = amountOf(r.CalculatedAmount); err != nil {
				return Month{}, err
			}
		}
		out.Absences = append(out.Absences, a)
		for d := r.StartsOn.Time; !d.After(r.EndsOn.Time); d = d.AddDate(0, 0, 1) {
			absent[d.Format(time.DateOnly)] = true
		}
	}

	if !everyPay {
		if err := salaryDays(ctx, q, e.ID, first, last, absent, &out); err != nil {
			return Month{}, err
		}
	}

	shiftRows, err := q.CalendarShifts(ctx, db.CalendarShiftsParams{EmployeeID: e.ID, OrgID: orgID, First: from,
		Last: to})
	if err != nil {
		return Month{}, fmt.Errorf("calendar: read the shifts: %w", err)
	}
	for _, r := range shiftRows {
		sh := Shift{Recorded: shifts.Recorded{ID: r.ID, EmployeeID: e.ID, RoleID: r.RoleID,
			PlannedFrom: r.PlannedFrom.Time, PlannedTo: r.PlannedTo.Time, Status: r.Status,
			Record: shifts.Record{Missed: r.Status == shifts.StatusMissed, ActualFrom: timeOrNil(r.ActualFrom),
				ActualTo: timeOrNil(r.ActualTo), Late: r.Late, LeftEarly: r.LeftEarly}},
			Date: r.Date.Time, PointID: r.PointID, PointName: r.PointName, Timezone: r.Timezone, RoleName: r.RoleName}
		if amounts.at(r.PointID) {
			if everyPay {
				if sh.Amount, sh.PayForm, err = shifts.Worth(sh.Worked(), sh.Status == shifts.StatusMissed,
					shifts.RolePay{Salary: r.Salary, HourlyRate: r.HourlyRate, ShiftRate: r.ShiftRate}); err != nil {
					return Month{}, err
				}
			} else {
				c, err := shifts.Cost(sh.Worked(), r.HourlyRate)
				if err != nil {
					return Month{}, err
				}
				sh.Amount = &c
			}
		}
		out.Shifts = append(out.Shifts, sh)
	}

	// Events are placed in time, not on dates: every event meeting the month in any timezone.
	eventRows, err := q.CalendarEvents(ctx, db.CalendarEventsParams{EmployeeID: e.ID, OrgID: orgID,
		WindowFrom: pgtype.Timestamptz{Time: first.AddDate(0, 0, -1), Valid: true},
		WindowTo:   pgtype.Timestamptz{Time: last.AddDate(0, 0, 2), Valid: true}})
	if err != nil {
		return Month{}, fmt.Errorf("calendar: read the events: %w", err)
	}
	for _, r := range eventRows {
		out.Events = append(out.Events, Event{ID: r.ID, Name: r.Name, StartsAt: r.StartsAt.Time, EndsAt: r.EndsAt.Time,
			Address: r.Address})
	}
	return out, nil
}

// salaryDays adds the days of the salaried rows' weekly schedules, without the shifts_every_pay
// feature. An absence replaces salary days.
func salaryDays(ctx context.Context, q *db.Queries, employeeID pgtype.UUID, first, last time.Time,
	absent map[string]bool, out *Month) error {
	salaryRows, err := q.CalendarSalaryDays(ctx, db.CalendarSalaryDaysParams{EmployeeID: employeeID,
		First: pgtype.Date{Time: first, Valid: true}, Last: pgtype.Date{Time: last, Valid: true}})
	if err != nil {
		return fmt.Errorf("calendar: read the salary schedules: %w", err)
	}
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		if absent[d.Format(time.DateOnly)] {
			continue
		}
		// 1 Monday to 7 Sunday.
		weekday := int16((int(d.Weekday())+6)%7 + 1)
		for _, r := range salaryRows {
			if r.Weekday != weekday || d.Before(r.StartsOn.Time) || (r.EndsOn.Valid && d.After(r.EndsOn.Time)) {
				continue
			}
			out.SalaryDays = append(out.SalaryDays, SalaryDay{Date: d, RoleID: r.RoleID, RoleName: r.RoleName,
				StartsAt: r.StartsAt, EndsAt: r.EndsAt})
		}
	}
	return nil
}
