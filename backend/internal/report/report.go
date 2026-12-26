// Package report holds the month report: what each point and the organisation cost in a month —
// labour, costs and the write-off of equipment, before and after the shared costs are distributed.
// Nothing of it is stored; it is calculated when it is read.
//
// See docs/operations/economics/costs.md#what-a-month-costs.
package report

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
	"github.com/DrSamoshin/crew_system/backend/internal/equipment"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// Point is a point's line of the month. Labour is nil when the report is without labour.
type Point struct {
	ID       pgtype.UUID
	Name     string
	Labour   *decimal.Decimal
	Costs    decimal.Decimal
	WriteOff decimal.Decimal
	// Before is what the point cost before distribution: labour, costs and write-off (fact).
	Before      decimal.Decimal
	WorkingDays int
	// Share is its share of the shared costs, by working days; After is Before plus Share (estimate).
	Share decimal.Decimal
	After decimal.Decimal
}

// Totals are the organisation's figures: what the month cost, the points' own part, the shared
// costs, and of those what no point could carry — a month in which no point has a working day.
type Totals struct {
	Total, Own, Shared, Undistributed decimal.Decimal
}

// Month is the month report. WithLabour says whether labour is in it: without payroll.view the
// labour line is absent, and so is the shared part of payroll.
type Month struct {
	WithLabour bool
	Points     []Point
	Totals     Totals
}

// Read calculates the month report. It needs org.costs.view; labour, and the shared part of payroll,
// need org.payroll.view as well. Each point: labour as payroll charges it, its costs, the write-off
// of its equipment, the total before distribution, its working days, its share of the shared costs —
// the shared part of payroll, the organisation's costs and the write-off of shared equipment,
// distributed together by working days — and the total after. A point with no working days, such as
// one not open yet, carries no share. Each line is rounded to cents and every total is the sum of its
// lines. See docs/operations/economics/costs.md#what-a-month-costs and
// docs/operations/economics/profit.md#shared-costs-are-distributed-by-working-days.
func Read(ctx context.Context, conn db.DBTX, s *access.Subject, year int, month time.Month) (Month, error) {
	if _, err := s.Can(access.OrgCostsView, access.OrgResource{ID: s.OrgID}); err != nil {
		return Month{}, err
	}
	var out Month
	if _, err := s.Can(access.OrgPayrollView, access.OrgResource{ID: s.OrgID}); err == nil {
		out.WithLabour = true
	} else if !errors.Is(err, access.ErrNotFound) {
		return Month{}, err
	}

	points, names, err := payroll.OrgPoints(ctx, conn, s.OrgID)
	if err != nil {
		return Month{}, err
	}
	byCreation := make([]string, len(points))
	for i, p := range points {
		byCreation[i] = p.ID
	}

	labour := map[string]decimal.Decimal{}
	shared := decimal.Zero
	if out.WithLabour {
		pay, err := payroll.OrgMonth(ctx, conn, s, year, month)
		if err != nil {
			return Month{}, err
		}
		for _, p := range pay.Points {
			labour[p.ID] = p.Labour
		}
		if pay.Totals != nil {
			shared = shared.Add(pay.Totals.Shared)
		}
	}

	own := map[string]decimal.Decimal{}
	m, err := costs.MonthCosts(ctx, conn, s, year, month, costs.Filter{})
	if err != nil {
		return Month{}, err
	}
	for _, c := range m.Costs {
		if !c.PointID.Valid {
			shared = shared.Add(c.InMonth)
			continue
		}
		k := payroll.IDOf(c.PointID)
		own[k] = own[k].Add(c.InMonth)
	}

	writeOff, err := equipment.MonthWriteOff(ctx, conn, s.OrgID, byCreation, year, month)
	if err != nil {
		return Month{}, err
	}
	shared = shared.Add(writeOff[payroll.Shared])

	shares := map[string]decimal.Decimal{}
	if !shared.IsZero() {
		for _, x := range payroll.Distribute(shared, points, year, month) {
			// With no working day at any point the shared costs stay on the organisation.
			if x.PointID == payroll.Shared {
				out.Totals.Undistributed = x.Amount
				continue
			}
			shares[x.PointID] = x.Amount
		}
	}

	out.Points = []Point{}
	for _, p := range points {
		line := Point{Name: names[p.ID], Costs: own[p.ID], WriteOff: writeOff[p.ID],
			WorkingDays: payroll.WorkingDays(p, year, month), Share: shares[p.ID]}
		if err := line.ID.Scan(p.ID); err != nil {
			return Month{}, err
		}
		line.Before = line.Costs.Add(line.WriteOff)
		if out.WithLabour {
			l := labour[p.ID]
			line.Labour = &l
			line.Before = line.Before.Add(l)
		}
		line.After = line.Before.Add(line.Share)
		if line.WorkingDays == 0 && line.Before.IsZero() && line.Share.IsZero() {
			continue
		}
		out.Points = append(out.Points, line)
		out.Totals.Own = out.Totals.Own.Add(line.Before)
	}
	out.Totals.Shared = payroll.HalfUp(shared)
	out.Totals.Total = out.Totals.Own.Add(out.Totals.Shared)
	return out, nil
}
