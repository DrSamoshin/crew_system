// Package absences holds an employee's absences: paid and unpaid vacation and sick leave, and the
// vacation balance they draw on.
//
// See docs/operations/staff/absence.md.
package absences

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ErrDays is returned for a vacation length that is not a positive number of days.
var ErrDays = errors.New("absences: a vacation lasts one day or more")

// Balance is an employee's vacation balance on a day, in days. LeftAfter is set only when the
// length of a paid vacation starting on the day was given.
type Balance struct {
	On        time.Time
	Accrued   float64
	Used      int64
	Balance   float64
	LeftAfter *float64
}

// day is the UTC day of t: an organisation has no timezone, so its day is the UTC one.
// See docs/operations/organisation/organisations.md#no-timezone-here.
func day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// period is a role's validity: from and to inclusive; to is zero while it runs on.
type period struct{ from, to time.Time }

// GetBalance reads an employee's vacation balance on a day: accrued, used and the balance, and —
// given the length of a paid vacation starting that day — what is left after it. It needs
// org.absences.view: the balance holds no money. Calculated when read, never stored. An employee
// of another organisation is not found.
//
//	accrued = Σ over each day up to and including D holding any valid role in the organisation:
//	          norm in force that day / 365
//	used    = days of paid vacation that started before D
//	balance = accrued − used
//
// See docs/operations/staff/absence.md#the-vacation-balance.
func GetBalance(ctx context.Context, conn db.DBTX, s *access.Subject, employeeID pgtype.UUID, on time.Time,
	days int) (Balance, error) {
	if _, err := s.Can(access.OrgAbsencesView, access.OrgResource{ID: s.OrgID}); err != nil {
		return Balance{}, err
	}
	if days < 0 {
		return Balance{}, ErrDays
	}
	q := db.New(conn)
	found, err := q.EmployeeInOrg(ctx, db.EmployeeInOrgParams{OrgID: s.OrgID, ID: employeeID})
	if err != nil {
		return Balance{}, fmt.Errorf("absences: find the employee: %w", err)
	}
	if !found {
		return Balance{}, access.ErrNotFound
	}
	return balanceOf(ctx, q, s.OrgID, employeeID, on, days)
}

// MyBalance reads the subject's own vacation balance on a day, with no right: an employee always
// sees themselves. It is calculated as GetBalance is. A user with no employee in the organisation
// is not found. See docs/operations/access/visibility.md#an-employee-always-sees-themselves.
func MyBalance(ctx context.Context, conn db.DBTX, s *access.Subject, on time.Time) (Balance, error) {
	if !s.EmployeeID.Valid {
		return Balance{}, access.ErrNotFound
	}
	return balanceOf(ctx, db.New(conn), s.OrgID, s.EmployeeID, on, 0)
}

// balanceOf calculates an employee of the organisation's balance on a day; days > 0 adds what is
// left after a paid vacation of that length.
func balanceOf(ctx context.Context, q *db.Queries, orgID, employeeID pgtype.UUID, on time.Time,
	days int) (Balance, error) {
	d := day(on)
	rows, err := q.EmployeeRolePeriods(ctx, employeeID)
	if err != nil {
		return Balance{}, fmt.Errorf("absences: read the roles: %w", err)
	}
	periods := make([]period, 0, len(rows))
	for _, r := range rows {
		p := period{from: r.StartsOn.Time}
		if r.EndsOn.Valid {
			p.to = r.EndsOn.Time
		}
		periods = append(periods, p)
	}
	norms, err := q.VacationNorms(ctx, orgID)
	if err != nil {
		return Balance{}, fmt.Errorf("absences: read the norms: %w", err)
	}
	used, err := q.PaidVacationDaysBefore(ctx, db.PaidVacationDaysBeforeParams{EmployeeID: employeeID,
		Day: pgtype.Date{Time: d, Valid: true}})
	if err != nil {
		return Balance{}, fmt.Errorf("absences: read the paid vacations: %w", err)
	}
	b := Balance{On: d, Used: used}
	// Rounded to two decimals only for the answer; the balance comes from the exact figure.
	accrued := float64(accruedNorms(periods, norms, d)) / 365
	b.Accrued = round2(accrued)
	b.Balance = round2(accrued - float64(used))
	if days > 0 {
		left := round2(accrued - float64(used) - float64(days))
		b.LeftAfter = &left
	}
	return b, nil
}

// accruedNorms sums, over each day up to and including d on which any period holds, the norm in
// force that day: the latest one starting not after it, none before the first. norms are the
// latest first. A change of the norm counts from its date, so nothing accrued is recalculated.
func accruedNorms(periods []period, norms []db.VacationNormsRow, d time.Time) int64 {
	if len(periods) == 0 {
		return 0
	}
	first := periods[0].from
	for _, p := range periods {
		if p.from.Before(first) {
			first = p.from
		}
	}
	var sum int64
	for x := first; !x.After(d); x = x.AddDate(0, 0, 1) {
		held := false
		for _, p := range periods {
			if !x.Before(p.from) && (p.to.IsZero() || !x.After(p.to)) {
				held = true
				break
			}
		}
		if !held {
			continue
		}
		for _, n := range norms {
			if !n.StartsOn.Time.After(x) {
				sum += int64(n.DaysPerYear)
				break
			}
		}
	}
	return sum
}
