package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// restocks, restock_lines and stock_movements.restock_line_id, #1022 (story #1012). See
// docs/operations/supply/restocks.md and docs/operations/stock/stock-movements.md.

const (
	restockID     = "00000000-0000-0000-0000-000000000d01"
	restockLineID = "00000000-0000-0000-0000-000000000d11"
)

func TestRestocksAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	for table, want := range map[string][]string{
		"restocks": {
			"comment character varying(500) NULL",
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NOT NULL",
			"id uuid NOT NULL",
			"point_id uuid NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"restock_lines": {
			"created_at timestamp with time zone NOT NULL",
			"decided_at timestamp with time zone NULL",
			"decided_by uuid NULL",
			"decided_quantity numeric(14,4) NULL",
			"id uuid NOT NULL",
			"product_id uuid NOT NULL",
			"quantity numeric(14,4) NOT NULL",
			"reason character varying(300) NULL",
			"request_id uuid NULL",
			"restock_id uuid NOT NULL",
			"status character varying(12) NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
	} {
		if got := columns(t, pool, table); !slices.Equal(got, want) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, want)
		}
	}
	if !slices.Contains(columns(t, pool, "stock_movements"), "restock_line_id uuid NULL") {
		t.Errorf("stock_movements has no nullable restock_line_id: %v", columns(t, pool, "stock_movements"))
	}
}

// A line's quantity and decided quantity are above zero, its status one of six; references hold.
func TestRestockChecks(t *testing.T) {
	p := cataloguePool(t)
	ctx := context.Background()
	if _, err := p.Exec(ctx, `INSERT INTO restocks (id, point_id, comment, created_by, created_at, updated_at)
		VALUES ($1, $2, 'For the weekend', $3, now(), now())`, restockID, peoplePointID, peopleUserID); err != nil {
		t.Fatal(err)
	}
	assertAccepted(t, p, false, "a restock of an unknown point", `INSERT INTO restocks (id, point_id, created_by,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, now(), now())`, peopleOrgID, peopleUserID)
	const insert = `INSERT INTO restock_lines (id, restock_id, product_id, quantity, status, decided_quantity,
		request_id, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, now(), now())`
	for _, status := range []string{"waiting", "requested", "ordered", "received", "declined", "withdrawn"} {
		assertAccepted(t, p, true, status, insert, restockID, catalogueFlourID, "32000", status, "30000", nil)
	}
	assertAccepted(t, p, true, "waiting with nothing decided", insert, restockID, catalogueMilkID, "1", "waiting", nil, nil)
	assertAccepted(t, p, false, "an unknown status", insert, restockID, catalogueFlourID, "1", "bought", nil, nil)
	assertAccepted(t, p, false, "a quantity of zero", insert, restockID, catalogueFlourID, "0", "waiting", nil, nil)
	assertAccepted(t, p, false, "a decided quantity of zero", insert, restockID, catalogueFlourID, "1", "ordered", "0",
		nil)
	assertAccepted(t, p, false, "an unknown restock", insert, peopleOrgID, catalogueFlourID, "1", "waiting", nil, nil)
	assertAccepted(t, p, false, "an unknown request", insert, restockID, catalogueFlourID, "1", "requested", "1",
		peopleOrgID)
	assertAccepted(t, p, false, "an unknown product", insert, restockID, peopleOrgID, "1", "waiting", nil, nil)
	assertAccepted(t, p, false, "a restock by an unknown user", `INSERT INTO restocks (id, point_id, created_by,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, now(), now())`, peoplePointID, peopleOrgID)
	const decided = `INSERT INTO restock_lines (id, restock_id, product_id, quantity, status, decided_quantity,
		decided_by, decided_at, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 1, 'ordered', 1, $3, now(), now(), now())`
	assertAccepted(t, p, true, "decided by a user", decided, restockID, catalogueFlourID, peopleUserID)
	assertAccepted(t, p, false, "decided by an unknown user", decided, restockID, catalogueFlourID, peopleOrgID)
	if _, err := p.Exec(ctx, `INSERT INTO restock_lines (id, restock_id, product_id, quantity, status, decided_quantity,
		created_at, updated_at) VALUES ($1, $2, $3, 5000, 'ordered', 5000, now(), now())`,
		restockLineID, restockID, catalogueFlourID); err != nil {
		t.Fatal(err)
	}
	const supply = `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
		restock_line_id, occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 5000, 10, $3, $4,
		'2026-12-29', now())`
	assertAccepted(t, p, true, "a supply that received a line", supply, peoplePointID, catalogueFlourID, peopleUserID,
		restockLineID)
	assertAccepted(t, p, true, "a supply without a line", supply, peoplePointID, catalogueFlourID, peopleUserID, nil)
	assertAccepted(t, p, false, "a supply of an unknown line", supply, peoplePointID, catalogueFlourID, peopleUserID,
		restockID)
}

// Up then Down then Up succeeds on an empty database and on one with movements, which keep their rows
// with restock_line_id null.
func TestRestocksUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) {
			pool := newPool(t)
			ctx := context.Background()
			db := stdlib.OpenDBFromPool(pool)
			defer db.Close()
			provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
			if err != nil {
				t.Fatalf("provider: %v", err)
			}
			if _, err := provider.UpTo(ctx, 31); err != nil {
				t.Fatalf("UpTo(31): %v", err)
			}
			exec := func(sql string, args ...any) {
				t.Helper()
				if _, err := pool.Exec(ctx, sql, args...); err != nil {
					t.Fatalf("%s: %v", sql, err)
				}
			}
			if seeded {
				exec(accessInsertOrg, peopleOrgID)
				exec(accessInsertUser, peopleUserID)
				exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
					VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
				exec(`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
					VALUES ($1, $2, 'Bakery', now(), now())`, catalogueCategoryID, peopleOrgID)
				exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
					VALUES ($1, $2, $3, 'Flour', 'g', true, now(), now())`, catalogueFlourID, peopleOrgID, catalogueCategoryID)
				exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id, occurred_on,
					created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 1000, 2, $3, '2026-12-29', now())`,
					peoplePointID, catalogueFlourID, peopleUserID)
			}
			count := func(sql string) int {
				t.Helper()
				var n int
				if err := pool.QueryRow(ctx, sql).Scan(&n); err != nil {
					t.Fatalf("%s: %v", sql, err)
				}
				return n
			}
			movements := count(`SELECT count(*) FROM stock_movements`)
			if _, err := provider.UpTo(ctx, 32); err != nil {
				t.Fatalf("UpTo(32): %v", err)
			}
			if n := count(`SELECT count(*) FROM stock_movements WHERE restock_line_id IS NOT NULL`); n != 0 {
				t.Errorf("after Up %d movements have restock_line_id, want none", n)
			}
			if seeded {
				exec(`INSERT INTO restocks (id, point_id, created_by, created_at, updated_at)
					VALUES ($1, $2, $3, now(), now())`, restockID, peoplePointID, peopleUserID)
				exec(`INSERT INTO restock_lines (id, restock_id, product_id, quantity, status, decided_quantity,
					created_at, updated_at) VALUES ($1, $2, $3, 1000, 'received', 1000, now(), now())`,
					restockLineID, restockID, catalogueFlourID)
				// A supply that received the line: it stays after Down, without the reference.
				exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
					restock_line_id, occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 1000, 2, $3, $4,
					'2026-12-29', now())`, peoplePointID, catalogueFlourID, peopleUserID, restockLineID)
				movements++
			}
			if _, err := provider.DownTo(ctx, 31); err != nil {
				t.Fatalf("DownTo(31): %v", err)
			}
			if n := count(`SELECT count(*) FROM information_schema.tables
				WHERE table_name IN ('restocks', 'restock_lines')`); n != 0 {
				t.Errorf("after Down %d restock tables are there", n)
			}
			if n := count(`SELECT count(*) FROM information_schema.columns
				WHERE table_name = 'stock_movements' AND column_name = 'restock_line_id'`); n != 0 {
				t.Error("after Down stock_movements keeps restock_line_id")
			}
			if n := count(`SELECT count(*) FROM stock_movements`); n != movements {
				t.Errorf("after Down movements = %d, want %d: the supplies stay", n, movements)
			}
			if _, err := provider.UpTo(ctx, 32); err != nil {
				t.Fatalf("UpTo(32) again: %v", err)
			}
		})
	}
}
