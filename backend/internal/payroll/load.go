package payroll

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

func id(u pgtype.UUID) string {
	b := u.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// IDOf is a row's id as the payroll package names it, e.g. an absence's id for SuggestVacation's
// except.
func IDOf(u pgtype.UUID) string { return id(u) }

func amount(s string) (*decimal.Decimal, error) {
	if s == "" {
		return nil, nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return nil, fmt.Errorf("payroll: %q is not an amount: %w", s, err)
	}
	return &d, nil
}

// EmployeeMonth reads an employee's rows, shifts and absences for a month of the organisation and
// calculates their payroll. Rights are checked by the caller: amounts need payroll.view.
// It calculates without the shifts_every_pay feature; a caller once the feature is released needs
// it passed on, as read takes it.
func EmployeeMonth(ctx context.Context, conn db.DBTX, orgID, employeeID pgtype.UUID, year int,
	month time.Month) (Month, error) {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	rows, shifts, absences, err := read(ctx, db.New(conn), orgID, employeeID,
		Period{First: first, Last: first.AddDate(0, 1, -1)}, false)
	if err != nil {
		return Month{}, err
	}
	return Calculate(year, month, rows, shifts, absences), nil
}

// SuggestVacation reads what a paid vacation of the employee from starts to ends is averaged over
// and suggests its amount. Called when the vacation is written and when its dates change; the
// result is stored rounded, never recalculated later. except is the vacation's own id when its
// dates change, so that its old dates count neither as absence nor against a salary; empty for a
// new one. everyPay is the shifts_every_pay feature, as on Row.
// See docs/operations/staff/absence.md#the-amount-of-paid-vacation.
func SuggestVacation(ctx context.Context, conn db.DBTX, orgID, employeeID pgtype.UUID, starts,
	ends time.Time, except string, everyPay bool) (Suggestion, error) {
	q := db.New(conn)
	// An employee belongs to one organisation, so their roles' periods are the organisation's.
	periods, err := q.EmployeeRolePeriods(ctx, employeeID)
	if err != nil {
		return Suggestion{}, fmt.Errorf("payroll: read the roles' periods: %w", err)
	}
	if len(periods) == 0 {
		// Nobody without a role is away; a vacation is refused before this. No earnings either way.
		return Suggest(starts, ends, starts, nil, nil, nil), nil
	}
	firstRoleDay := periods[0].StartsOn.Time
	p, ok := AveragingPeriod(starts, firstRoleDay)
	if !ok {
		return Suggest(starts, ends, firstRoleDay, nil, nil, nil), nil
	}
	rows, shifts, all, err := read(ctx, q, orgID, employeeID, p, everyPay)
	if err != nil {
		return Suggestion{}, err
	}
	absences := all[:0]
	for _, a := range all {
		if a.ID != except {
			absences = append(absences, a)
		}
	}
	return Suggest(starts, ends, firstRoleDay, rows, shifts, absences), nil
}

// read reads the employee's rows, shifts and absences in the organisation touching the period;
// everyPay, the shifts_every_pay feature, is set on each row.
func read(ctx context.Context, q *db.Queries, orgID, employeeID pgtype.UUID, p Period, everyPay bool) ([]Row,
	[]Shift, []Absence, error) {
	span := struct{ first, last pgtype.Date }{pgtype.Date{Time: date(p.First), Valid: true},
		pgtype.Date{Time: date(p.Last), Valid: true}}

	rowRows, err := q.PayrollRows(ctx, db.PayrollRowsParams{OrgID: orgID, EmployeeID: employeeID,
		First: span.first, Last: span.last})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("payroll: read the roles: %w", err)
	}
	ids := make([]pgtype.UUID, 0, len(rowRows))
	rows := make([]Row, 0, len(rowRows))
	index := map[pgtype.UUID]int{}
	for i, r := range rowRows {
		row := Row{ID: id(r.ID), RoleID: id(r.RoleID), StartsOn: r.StartsOn.Time, EveryPay: everyPay}
		if r.EndsOn.Valid {
			e := r.EndsOn.Time
			row.EndsOn = &e
		}
		if row.Salary, err = amount(r.Salary); err != nil {
			return nil, nil, nil, err
		}
		if row.HourlyRate, err = amount(r.HourlyRate); err != nil {
			return nil, nil, nil, err
		}
		if row.ShiftRate, err = amount(r.ShiftRate); err != nil {
			return nil, nil, nil, err
		}
		ids = append(ids, r.ID)
		index[r.ID] = i
		rows = append(rows, row)
	}
	points, err := q.PayrollRowPoints(ctx, ids)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("payroll: read the roles' points: %w", err)
	}
	for _, p := range points {
		rows[index[p.EmployeeRoleID]].Points = append(rows[index[p.EmployeeRoleID]].Points, id(p.PointID))
	}
	weekdays, err := q.PayrollRowWeekdays(ctx, ids)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("payroll: read the schedules: %w", err)
	}
	for _, w := range weekdays {
		// 1 Monday to 7 Sunday; time.Weekday counts from Sunday.
		rows[index[w.EmployeeRoleID]].Weekdays = append(rows[index[w.EmployeeRoleID]].Weekdays,
			time.Weekday(w.Weekday%7))
	}

	shiftRows, err := q.PayrollShifts(ctx, db.PayrollShiftsParams{OrgID: orgID, EmployeeID: employeeID,
		First: span.first, Last: span.last})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("payroll: read the shifts: %w", err)
	}
	shifts := make([]Shift, 0, len(shiftRows))
	for _, s := range shiftRows {
		shifts = append(shifts, Shift{Date: s.Date.Time, PointID: id(s.PointID), RoleID: id(s.RoleID),
			Seconds: s.Seconds, Missed: s.Missed})
	}

	absenceRows, err := q.PayrollAbsences(ctx, db.PayrollAbsencesParams{OrgID: orgID, EmployeeID: employeeID,
		First: span.first, Last: span.last})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("payroll: read the absences: %w", err)
	}
	absences := make([]Absence, 0, len(absenceRows))
	for _, a := range absenceRows {
		x := Absence{ID: id(a.ID), StartsOn: a.StartsOn.Time, EndsOn: a.EndsOn.Time, Kind: a.Kind}
		if x.Calculated, err = amount(a.CalculatedAmount); err != nil {
			return nil, nil, nil, err
		}
		if x.Amount, err = amount(a.Amount); err != nil {
			return nil, nil, nil, err
		}
		absences = append(absences, x)
	}
	return rows, shifts, absences, nil
}
