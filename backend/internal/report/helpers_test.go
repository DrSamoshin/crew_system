package report

import (
	"context"
	"testing"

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

// openBHalfDays opens B from the start of 2026 on A's weekdays, 08:00 to 14:00 to A's 20:00.
func openBHalfDays(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE points SET opens_on = '2026-01-01' WHERE id = $1`, pointB); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO point_hours (id, point_id, hours, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), $1, replace(hours::text, '20:00', '14:00')::jsonb, starts_on, now(), now()
		FROM point_hours WHERE point_id = $2`, pointB, pointA); err != nil {
		t.Fatal(err)
	}
}
