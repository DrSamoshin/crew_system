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
func EmployeeMonth(ctx context.Context, conn db.DBTX, orgID, employeeID pgtype.UUID, year int,
	month time.Month) (Month, error) {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	all, err := read(ctx, db.New(conn), orgID, []pgtype.UUID{employeeID},
		Period{First: first, Last: first.AddDate(0, 1, -1)})
	if err != nil {
		return Month{}, err
	}
	e := all[employeeID]
	return Calculate(year, month, e.rows, e.shifts, e.absences), nil
}

// SuggestVacation reads what a paid vacation of the employee from starts to ends is averaged over
// and suggests its amount. Called when the vacation is written and when its dates change; the
// result is stored rounded, never recalculated later. except is the vacation's own id when its
// dates change, so that its old dates count neither as absence nor against a salary; empty for a
// new one.
// See docs/operations/staff/absence.md#the-amount-of-paid-vacation.
func SuggestVacation(ctx context.Context, conn db.DBTX, orgID, employeeID pgtype.UUID, starts,
	ends time.Time, except string) (Suggestion, error) {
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
	all, err := read(ctx, q, orgID, []pgtype.UUID{employeeID}, p)
	if err != nil {
		return Suggestion{}, err
	}
	e := all[employeeID]
	var absences []Absence
	for _, a := range e.absences {
		if a.ID != except {
			absences = append(absences, a)
		}
	}
	return Suggest(starts, ends, firstRoleDay, e.rows, e.shifts, absences), nil
}

// records are an employee's rows, shifts and absences in the organisation touching a period.
type records struct {
	rows     []Row
	shifts   []Shift
	absences []Absence
}

// touching are the records touching the period, which lies inside the one they were read for: what
// read gives for it.
func (r records) touching(p Period) records {
	first, last := date(p.First), date(p.Last)
	overlaps := func(from time.Time, to *time.Time) bool {
		return !date(from).After(last) && (to == nil || !date(*to).Before(first))
	}
	var out records
	for _, x := range r.rows {
		if overlaps(x.StartsOn, x.EndsOn) {
			out.rows = append(out.rows, x)
		}
	}
	for _, x := range r.shifts {
		if overlaps(x.Date, &x.Date) {
			out.shifts = append(out.shifts, x)
		}
	}
	for _, x := range r.absences {
		if overlaps(x.StartsOn, &x.EndsOn) {
			out.absences = append(out.absences, x)
		}
	}
	return out
}

// read reads the records of the employees in the organisation touching the period, by employee, in
// a number of queries that does not depend on how many they are. An employee with none is absent.
func read(ctx context.Context, q *db.Queries, orgID pgtype.UUID, employees []pgtype.UUID,
	p Period) (map[pgtype.UUID]records, error) {
	first, last := pgtype.Date{Time: date(p.First), Valid: true}, pgtype.Date{Time: date(p.Last), Valid: true}
	out := make(map[pgtype.UUID]records, len(employees))

	rows, err := q.PayrollRows(ctx, db.PayrollRowsParams{OrgID: orgID, EmployeeIds: employees,
		First: first, Last: last})
	if err != nil {
		return nil, fmt.Errorf("payroll: read the roles: %w", err)
	}
	ids := make([]pgtype.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	pointRows, err := q.PayrollRowPoints(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("payroll: read the roles' points: %w", err)
	}
	points := map[pgtype.UUID][]string{}
	for _, x := range pointRows {
		points[x.EmployeeRoleID] = append(points[x.EmployeeRoleID], id(x.PointID))
	}
	for _, r := range rows {
		row := Row{ID: id(r.ID), RoleID: id(r.RoleID), StartsOn: r.StartsOn.Time, Points: points[r.ID]}
		if r.EndsOn.Valid {
			e := r.EndsOn.Time
			row.EndsOn = &e
		}
		if row.Salary, err = amount(r.Salary); err != nil {
			return nil, err
		}
		if row.HourlyRate, err = amount(r.HourlyRate); err != nil {
			return nil, err
		}
		if row.ShiftRate, err = amount(r.ShiftRate); err != nil {
			return nil, err
		}
		e := out[r.EmployeeID]
		e.rows = append(e.rows, row)
		out[r.EmployeeID] = e
	}

	shifts, err := q.PayrollShifts(ctx, db.PayrollShiftsParams{OrgID: orgID, EmployeeIds: employees,
		First: first, Last: last})
	if err != nil {
		return nil, fmt.Errorf("payroll: read the shifts: %w", err)
	}
	for _, s := range shifts {
		e := out[s.EmployeeID]
		e.shifts = append(e.shifts, Shift{Date: s.Date.Time, PointID: id(s.PointID), RoleID: id(s.RoleID),
			Seconds: s.Seconds, Missed: s.Missed})
		out[s.EmployeeID] = e
	}

	absences, err := q.PayrollAbsences(ctx, db.PayrollAbsencesParams{OrgID: orgID, EmployeeIds: employees,
		First: first, Last: last})
	if err != nil {
		return nil, fmt.Errorf("payroll: read the absences: %w", err)
	}
	for _, a := range absences {
		x := Absence{ID: id(a.ID), StartsOn: a.StartsOn.Time, EndsOn: a.EndsOn.Time, Kind: a.Kind}
		if x.Calculated, err = amount(a.CalculatedAmount); err != nil {
			return nil, err
		}
		if x.Amount, err = amount(a.Amount); err != nil {
			return nil, err
		}
		e := out[a.EmployeeID]
		e.absences = append(e.absences, x)
		out[a.EmployeeID] = e
	}
	return out, nil
}
