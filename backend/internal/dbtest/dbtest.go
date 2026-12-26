// Package dbtest gives tests a PostgreSQL database with every migration applied.
package dbtest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/database"
	"github.com/DrSamoshin/crew_system/backend/internal/pgtest"
	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// template is the package's migrated database, which every test's database copies.
const template = "crew_template"

// New connects to a database of the test's own with every embedded migration applied: a copy of
// the package's template, migrated once on the package's one PostgreSQL server, dropped when the
// test ends. The test is skipped with -short and when no container provider is available.
// See docs/architecture.md#testing.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pgtest.Template(t, template, migrate)
	ctx := context.Background()
	pool, err := database.Open(ctx, pgtest.Database(t, template))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// migrate applies the embedded migrations to the template and closes its connections, so that it
// can be copied.
func migrate(ctx context.Context, url string) error {
	pool, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	return database.Migrate(ctx, pool, migrations.FS)
}
