package pgtest

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestOnNamesTheDatabaseAndKeepsTheRest(t *testing.T) {
	got, err := on("postgres://crew:crew@localhost:32768/crew?sslmode=disable", "test_0a1b")
	if want := "postgres://crew:crew@localhost:32768/test_0a1b?sslmode=disable"; err != nil || got != want {
		t.Errorf("on = %q, %v; want %q", got, err, want)
	}
}

func connect(t *testing.T, address string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), address)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// Each test gets a copy of the template that shares no rows with another, and it is dropped when
// the test ends.
func TestEachDatabaseIsACopyOfItsOwnAndIsDropped(t *testing.T) {
	ctx := context.Background()
	Template(t, "pgtest_template", func(ctx context.Context, address string) error {
		conn, err := pgx.Connect(ctx, address)
		if err != nil {
			return err
		}
		defer func() { _ = conn.Close(ctx) }()
		_, err = conn.Exec(ctx, "CREATE TABLE marks (name text PRIMARY KEY); INSERT INTO marks VALUES ('template')")
		return err
	})
	var first string
	t.Run("first", func(t *testing.T) {
		first = Database(t, "pgtest_template")
		conn := connect(t, first)
		if _, err := conn.Exec(ctx, "INSERT INTO marks VALUES ('first')"); err != nil {
			t.Fatalf("insert: %v", err)
		}
	})
	second := connect(t, Database(t, "pgtest_template"))
	var names []string
	rows, err := second.Query(ctx, "SELECT name FROM marks ORDER BY name")
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if got := strings.Join(names, ","); got != "template" {
		t.Errorf("rows of the second copy = %q, want only the template's", got)
	}
	u, err := url.Parse(first)
	if err != nil {
		t.Fatal(err)
	}
	var left int
	if err := second.QueryRow(ctx, "SELECT count(*) FROM pg_database WHERE datname = $1",
		strings.TrimPrefix(u.Path, "/")).Scan(&left); err != nil || left != 0 {
		t.Errorf("the first test's database: %d left, %v; want it dropped", left, err)
	}
	// An empty database has no tables of the template.
	empty := connect(t, Database(t, Empty))
	var tables int
	if err := empty.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE tablename = 'marks'").Scan(&tables); err != nil ||
		tables != 0 {
		t.Errorf("an empty database: %d tables named marks, %v", tables, err)
	}
}
