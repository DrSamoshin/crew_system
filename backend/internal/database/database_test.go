package database

import (
	"context"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/pgtest"
	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// newPool connects to an empty database of the test's own on the package's one PostgreSQL server,
// dropped when the test ends. See docs/architecture.md#testing.
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := Open(context.Background(), pgtest.Database(t, pgtest.Empty))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

var twoMigrations = fstest.MapFS{
	"00001_first.sql": {Data: []byte(
		"-- +goose Up\nCREATE TABLE first (id integer PRIMARY KEY);\n" +
			"-- +goose Down\nDROP TABLE first;\n")},
	"00002_second.sql": {Data: []byte(
		"-- +goose Up\nCREATE TABLE second (id integer PRIMARY KEY);\n" +
			"-- +goose Down\nDROP TABLE second;\n")},
}

func appliedVersions(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	err := pool.QueryRow(context.Background(),
		"SELECT count(*) FROM goose_db_version WHERE version_id > 0").Scan(&n)
	if err != nil {
		t.Fatalf("count applied migrations: %v", err)
	}
	return n
}

func TestMigrateAppliesPendingMigrationsOnce(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()

	if err := Migrate(ctx, pool, twoMigrations); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := Migrate(ctx, pool, twoMigrations); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	if n := appliedVersions(t, pool); n != 2 {
		t.Errorf("applied migrations = %d, want 2", n)
	}
	for _, query := range []string{"SELECT 1 FROM first", "SELECT 1 FROM second"} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Errorf("%s: %v", query, err)
		}
	}
}

// Pods starting together run Migrate at once; the advisory lock lets each migration apply once.
func TestMigrateConcurrentStartsApplyOnce(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()

	const starts = 3
	errs := make([]error, starts)
	var wg sync.WaitGroup
	for i := range starts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = Migrate(ctx, pool, twoMigrations)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("Migrate %d: %v", i, err)
		}
	}
	if n := appliedVersions(t, pool); n != 2 {
		t.Errorf("applied migrations = %d, want 2", n)
	}
}

func TestMigrateEmbeddedMigrations(t *testing.T) {
	pool := newPool(t)
	if err := Migrate(context.Background(), pool, migrations.FS); err != nil {
		t.Fatalf("Migrate with the embedded migrations: %v", err)
	}
}

func TestMigrateWithoutMigrations(t *testing.T) {
	pool := newPool(t)
	if err := Migrate(context.Background(), pool, fstest.MapFS{}); err != nil {
		t.Fatalf("Migrate with no migrations: %v", err)
	}
}

func TestHealthPing(t *testing.T) {
	pool := newPool(t)
	if err := NewHealth(pool).Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}
