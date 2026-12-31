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

// Hour is what an hour of a point cost in a month: what the point cost after distribution — pay with
// taxes, its costs, the card fee, the write-off of its equipment and its share of the shared costs by opening
// hours — without goods, over the hours in the shifts worked there that month, actual or planned times and
// nothing for a missed one. ok is false when the month gives no hour: the point was not open and cost nothing, or
// no hour was worked. It is calculated for the production price whoever reads it, so it reads the costs and the
// payroll as the organisation. See
// docs/operations/catalog/pricing.md#the-production-price-goes-by-the-time-of-making.
func Hour(ctx context.Context, conn db.DBTX, orgID, pointID pgtype.UUID, year int, month time.Month,
	taxes bool) (hour decimal.Decimal, ok bool, err error) {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	seconds, err := db.New(conn).PointSecondsWorked(ctx, db.PointSecondsWorkedParams{PointID: pointID,
		First: pgtype.Date{Time: first, Valid: true}, Last: pgtype.Date{Time: last, Valid: true}})
	if err != nil {
		return decimal.Zero, false, fmt.Errorf("report: the hours worked at the point: %w", err)
	}
	if seconds <= 0 {
		return decimal.Zero, false, nil
	}
	cost, ok, err := pointCost(ctx, conn, orgID, payroll.IDOf(pointID), first, taxes)
	if err != nil || !ok {
		return decimal.Zero, false, err
	}
	return cost.Mul(decimal.NewFromInt(3600)).Div(decimal.NewFromInt(seconds)), true, nil
}

// pointCost is what a point cost after distribution in the month starting on first, without goods; ok is false when
// it is no point of the organisation, or was not open in the month and cost nothing.
func pointCost(ctx context.Context, conn db.DBTX, orgID pgtype.UUID, point string, first time.Time,
	taxes bool) (cost decimal.Decimal, ok bool, err error) {
	s := access.Calculation(orgID, access.OrgCostsView, access.OrgPayrollView)
	year, month := first.Year(), first.Month()
	points, _, err := payroll.OrgPoints(ctx, conn, orgID)
	if err != nil {
		return decimal.Zero, false, err
	}
	byCreation := make([]string, len(points))
	var open int64
	for i, p := range points {
		byCreation[i] = p.ID
		if p.ID == point {
			ok, open = true, payroll.OpeningMinutes(p, year, month)
		}
	}
	if !ok {
		return decimal.Zero, false, nil
	}
	pay, err := payroll.OrgMonth(ctx, conn, s, year, month, taxes)
	if err != nil {
		return decimal.Zero, false, err
	}
	entered, err := readCosts(ctx, conn, s, year, month)
	if err != nil {
		return decimal.Zero, false, err
	}
	writeOff, err := equipment.MonthWriteOff(ctx, conn, orgID, byCreation, year, month)
	if err != nil {
		return decimal.Zero, false, err
	}
	cardFees, _, err := readCardFees(ctx, conn, orgID, first)
	if err != nil {
		return decimal.Zero, false, err
	}
	cost = entered.own[point].Add(writeOff[point]).Add(cardFees[point])
	for _, p := range pay.Points {
		if p.ID == point {
			cost = cost.Add(p.Labour)
		}
	}
	shared := entered.shared.Add(writeOff[payroll.Shared])
	if pay.Totals != nil {
		shared = shared.Add(pay.Totals.Shared)
	}
	cost = cost.Add(divided(shared, points, year, month)[point])
	return cost, open > 0 || !cost.IsZero(), nil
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
