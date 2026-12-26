// Package pgtest gives the tests of one package one PostgreSQL server and each test a database of
// its own on it. The server starts in a container at the first test that asks; the container is
// removed by testcontainers' reaper (Ryuk) when the test binary exits, and stays behind when the
// reaper is turned off (TESTCONTAINERS_RYUK_DISABLED). See docs/architecture.md#testing.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// Empty is the template of an empty database, as initdb made the server's first one.
const Empty = "template1"

var (
	started  sync.Once
	adminURL string // the server's own database, from which databases are created and dropped
	startErr error

	templates sync.Map // name → *template
)

type template struct {
	once sync.Once
	err  error
}

// server starts the package's server once and answers the address of its own database. The test is
// skipped with -short and when no container provider is available, as with a server each.
func server(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("needs a database; skipped with -short")
	}
	testcontainers.SkipIfProviderIsNotHealthy(t)
	started.Do(func() {
		ctx := context.Background()
		ctr, err := postgres.Run(ctx, "postgres:18",
			postgres.WithDatabase("crew"),
			postgres.WithUsername("crew"),
			postgres.WithPassword("crew"),
			postgres.BasicWaitStrategies(),
		)
		if err != nil {
			startErr = fmt.Errorf("start postgres: %w", err)
			return
		}
		if adminURL, err = ctr.ConnectionString(ctx, "sslmode=disable"); err != nil {
			startErr = fmt.Errorf("connection string: %w", err)
		}
	})
	if startErr != nil {
		t.Fatal(startErr)
	}
	return adminURL
}

// on answers the address of the database name on the server of admin.
func on(admin, name string) (string, error) {
	u, err := url.Parse(admin)
	if err != nil {
		return "", fmt.Errorf("connection string: %w", err)
	}
	u.Path = "/" + name
	return u.String(), nil
}

// exec runs one statement in the server's own database: CREATE and DROP DATABASE run outside a
// transaction, on a connection of their own.
func exec(ctx context.Context, admin, sql string) error {
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, sql); err != nil {
		return fmt.Errorf("%s: %w", sql, err)
	}
	return nil
}

func create(ctx context.Context, admin, name, from string) error {
	return exec(ctx, admin, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()+" TEMPLATE "+
		pgx.Identifier{from}.Sanitize())
}

// Template creates the database name once for the package, from an empty one, and runs prepare on
// it, such as applying the migrations. prepare must close every connection it opens: a database
// is copied only while nobody is connected to it. A failure fails every test that asks.
func Template(t *testing.T, name string, prepare func(ctx context.Context, url string) error) {
	t.Helper()
	admin := server(t)
	v, _ := templates.LoadOrStore(name, &template{})
	tpl := v.(*template)
	tpl.once.Do(func() {
		ctx := context.Background()
		if tpl.err = create(ctx, admin, name, Empty); tpl.err != nil {
			return
		}
		address, err := on(admin, name)
		if err != nil {
			tpl.err = err
			return
		}
		if err := prepare(ctx, address); err != nil {
			tpl.err = fmt.Errorf("template %s: %w", name, err)
		}
	})
	if tpl.err != nil {
		t.Fatal(tpl.err)
	}
}

// Database creates a database of the test's own, a copy of the template from (Empty, or one made
// with Template), and answers its address. It is dropped when the test ends, after the cleanups
// registered later, such as closing the test's pool.
func Database(t *testing.T, from string) string {
	t.Helper()
	admin := server(t)
	ctx := context.Background()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("database name: %v", err)
	}
	name := "test_" + hex.EncodeToString(b)
	if err := create(ctx, admin, name, from); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		if err := exec(context.Background(), admin, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+
			" WITH (FORCE)"); err != nil {
			t.Errorf("drop database: %v", err)
		}
	})
	address, err := on(admin, name)
	if err != nil {
		t.Fatal(err)
	}
	return address
}
