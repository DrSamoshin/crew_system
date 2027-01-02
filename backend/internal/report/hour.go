package report

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/equipment"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// Hours is what an hour of each point cost in a month: what the point cost after distribution — pay with
// taxes, its costs, the card fee, the write-off of its equipment and its share of the shared costs by opening
// hours — without goods, over the hours in the shifts worked there that month, actual or planned times and
// nothing for a missed one. A point is absent when the month gives it no hour: it was not open and cost nothing,
// or no hour was worked there. The month is calculated once for all the points (#1396). It is calculated for the
// production price whoever reads it, so it reads the costs and the payroll as the organisation. See
// docs/operations/catalog/pricing.md#the-production-price-goes-by-the-time-of-making.
func Hours(ctx context.Context, conn db.DBTX, orgID pgtype.UUID, year int, month time.Month,
	taxes bool) (map[pgtype.UUID]decimal.Decimal, error) {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	rows, err := db.New(conn).PointsSecondsWorked(ctx, db.PointsSecondsWorkedParams{OrgID: orgID,
		First: pgtype.Date{Time: first, Valid: true}, Last: pgtype.Date{Time: last, Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("report: the hours worked at the points: %w", err)
	}
	worked := map[pgtype.UUID]int64{}
	for _, r := range rows {
		if r.Seconds > 0 {
			worked[r.PointID] = r.Seconds
		}
	}
	hours := make(map[pgtype.UUID]decimal.Decimal, len(worked))
	if len(worked) == 0 {
		return hours, nil
	}
	costs, err := pointCosts(ctx, conn, orgID, first, taxes)
	if err != nil {
		return nil, err
	}
	for point, seconds := range worked {
		if cost, ok := costs[payroll.IDOf(point)]; ok {
			hours[point] = cost.Mul(decimal.NewFromInt(3600)).Div(decimal.NewFromInt(seconds))
		}
	}
	return hours, nil
}

// pointCosts is what each point of the organisation cost after distribution in the month starting on first, without
// goods; a point that was not open in the month and cost nothing is absent.
func pointCosts(ctx context.Context, conn db.DBTX, orgID pgtype.UUID, first time.Time,
	taxes bool) (map[string]decimal.Decimal, error) {
	s := access.Calculation(orgID, access.OrgCostsView, access.OrgPayrollView)
	year, month := first.Year(), first.Month()
	points, _, err := payroll.OrgPoints(ctx, conn, orgID)
	if err != nil {
		return nil, err
	}
	byCreation := make([]string, len(points))
	for i, p := range points {
		byCreation[i] = p.ID
	}
	pay, err := payroll.OrgMonth(ctx, conn, s, year, month, taxes)
	if err != nil {
		return nil, err
	}
	entered, err := readCosts(ctx, conn, s, year, month)
	if err != nil {
		return nil, err
	}
	writeOff, err := equipment.MonthWriteOff(ctx, conn, orgID, byCreation, year, month)
	if err != nil {
		return nil, err
	}
	cardFees, _, err := readCardFees(ctx, conn, orgID, first)
	if err != nil {
		return nil, err
	}
	labour := make(map[string]decimal.Decimal, len(pay.Points))
	for _, p := range pay.Points {
		labour[p.ID] = p.Labour
	}
	shared := entered.shared.Add(writeOff[payroll.Shared])
	if pay.Totals != nil {
		shared = shared.Add(pay.Totals.Shared)
	}
	shares := divided(shared, points, year, month)
	out := make(map[string]decimal.Decimal, len(points))
	for _, p := range points {
		cost := entered.own[p.ID].Add(writeOff[p.ID]).Add(cardFees[p.ID]).Add(labour[p.ID]).Add(shares[p.ID])
		if payroll.OpeningMinutes(p, year, month) > 0 || !cost.IsZero() {
			out[p.ID] = cost
		}
	}
	return out, nil
}

// divided shares out between the points what is common in a month, by their opening hours; in a month when no point
// works nothing is shared out, and it stays with the organisation. See
// docs/operations/economics/point-economics.md#common-costs-go-by-working-hours.
func divided(amount decimal.Decimal, points []payroll.WorkingPoint, year int,
	month time.Month) map[string]decimal.Decimal {
	shares := map[string]decimal.Decimal{}
	for _, x := range payroll.Distribute(amount, points, year, month) {
		shares[x.PointID] = x.Amount
	}
	delete(shares, payroll.Shared)
	return shares
}
