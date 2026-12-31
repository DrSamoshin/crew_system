package report

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Hour is what an hour of a point cost in a month: what the point cost after distribution — pay with
// taxes, its costs, the write-off of its equipment and its share of the shared costs — less
// ingredients, over the hours in the shifts worked there that month, actual or planned times and
// nothing for a missed one. ok is false when the month gives no hour: the point has no line in it or
// no hour worked. It is calculated for the production price whoever reads it, so it reads the month
// report as the organisation, with labour, and without ingredients (#821), which are taken out here.
// opts are those the report is read with, WithOpeningHours and WithCardFee among them.
// See docs/operations/catalog/pricing.md#the-production-price-goes-by-the-time-of-making.
func Hour(ctx context.Context, conn db.DBTX, orgID, pointID pgtype.UUID, year int, month time.Month,
	taxes bool, opts ...Option) (hour decimal.Decimal, ok bool, err error) {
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
	m, err := Read(ctx, conn, access.Calculation(orgID, access.OrgCostsView, access.OrgPayrollView), year, month,
		taxes, false, opts...)
	if err != nil {
		return decimal.Zero, false, err
	}
	for _, p := range m.Points {
		if p.ID != pointID || p.After == nil {
			continue
		}
		return p.After.Mul(decimal.NewFromInt(3600)).Div(decimal.NewFromInt(seconds)), true, nil
	}
	return decimal.Zero, false, nil
}
