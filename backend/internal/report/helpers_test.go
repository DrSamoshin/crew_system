package report

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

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
