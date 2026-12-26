package report

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

var decimalCent = decimal.RequireFromString("0.01")

// payrollFigures are what payroll charges in November 2026: the shared part and each point's labour,
// by the point's id.
type payrollFigures struct {
	shared decimal.Decimal
	labour map[string]decimal.Decimal
}

func payrollMonth(ctx context.Context, pool *pgxpool.Pool, s *access.Subject) (payrollFigures, error) {
	r, err := payroll.OrgMonth(ctx, pool, s, 2026, 11, false)
	if err != nil {
		return payrollFigures{}, err
	}
	out := payrollFigures{shared: r.Totals.Shared, labour: map[string]decimal.Decimal{}}
	for _, p := range r.Points {
		out.labour[p.ID] = p.Labour
	}
	return out, nil
}
