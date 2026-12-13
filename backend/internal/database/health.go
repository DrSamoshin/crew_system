package database

import (
	"context"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Health checks the database with a query, through the code sqlc generates.
type Health struct {
	queries *db.Queries
}

// NewHealth returns a check over conn, normally the pool.
func NewHealth(conn db.DBTX) *Health {
	return &Health{queries: db.New(conn)}
}

// Ping runs the Ping query.
func (h *Health) Ping(ctx context.Context) error {
	_, err := h.queries.Ping(ctx)
	return err
}
