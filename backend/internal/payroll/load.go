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
func EmployeeMonth(ctx context.Context, conn db.DBTX, orgID, employeeID pgtype.UUID, year int,
	month time.Month) (Month, error) {
	q := db.New(conn)
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	span := struct{ first, last pgtype.Date }{pgtype.Date{Time: first, Valid: true},
		pgtype.Date{Time: first.AddDate(0, 1, -1), Valid: true}}

	rowRows, err := q.PayrollRows(ctx, db.PayrollRowsParams{OrgID: orgID, EmployeeID: employeeID,
		First: span.first, Last: span.last})
	if err != nil {
		return Month{}, fmt.Errorf("payroll: read the roles: %w", err)
	}
	ids := make([]pgtype.UUID, 0, len(rowRows))
	rows := make([]Row, 0, len(rowRows))
	index := map[pgtype.UUID]int{}
	for i, r := range rowRows {
		row := Row{ID: id(r.ID), RoleID: id(r.RoleID), StartsOn: r.StartsOn.Time}
		if r.EndsOn.Valid {
			e := r.EndsOn.Time
			row.EndsOn = &e
		}
		if row.Salary, err = amount(r.Salary); err != nil {
			return Month{}, err
		}
		if row.HourlyRate, err = amount(r.HourlyRate); err != nil {
			return Month{}, err
		}
		ids = append(ids, r.ID)
		index[r.ID] = i
		rows = append(rows, row)
	}
	points, err := q.PayrollRowPoints(ctx, ids)
	if err != nil {
		return Month{}, fmt.Errorf("payroll: read the roles' points: %w", err)
	}
	for _, p := range points {
		rows[index[p.EmployeeRoleID]].Points = append(rows[index[p.EmployeeRoleID]].Points, id(p.PointID))
	}
	weekdays, err := q.PayrollRowWeekdays(ctx, ids)
	if err != nil {
		return Month{}, fmt.Errorf("payroll: read the schedules: %w", err)
	}
	for _, w := range weekdays {
		// 1 Monday to 7 Sunday; time.Weekday counts from Sunday.
		rows[index[w.EmployeeRoleID]].Weekdays = append(rows[index[w.EmployeeRoleID]].Weekdays,
			time.Weekday(w.Weekday%7))
	}

	shiftRows, err := q.PayrollShifts(ctx, db.PayrollShiftsParams{OrgID: orgID, EmployeeID: employeeID,
		First: span.first, Last: span.last})
	if err != nil {
		return Month{}, fmt.Errorf("payroll: read the shifts: %w", err)
	}
	shifts := make([]Shift, 0, len(shiftRows))
	for _, s := range shiftRows {
		shifts = append(shifts, Shift{Date: s.Date.Time, PointID: id(s.PointID), RoleID: id(s.RoleID),
			Seconds: s.Seconds})
	}

	absenceRows, err := q.PayrollAbsences(ctx, db.PayrollAbsencesParams{OrgID: orgID, EmployeeID: employeeID,
		First: span.first, Last: span.last})
	if err != nil {
		return Month{}, fmt.Errorf("payroll: read the absences: %w", err)
	}
	absences := make([]Absence, 0, len(absenceRows))
	for _, a := range absenceRows {
		x := Absence{ID: id(a.ID), StartsOn: a.StartsOn.Time, EndsOn: a.EndsOn.Time}
		if x.Amount, err = amount(a.Amount); err != nil {
			return Month{}, err
		}
		absences = append(absences, x)
	}
	return Calculate(year, month, rows, shifts, absences), nil
}
