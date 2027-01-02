package database

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// The indexes orders, stock movements, the audit log and shift assignments are read by, #1393.

// Up adds exactly the indexes named, Down removes exactly them, and Up again succeeds.
func TestReadIndexesUpAndDown(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	indexes := func() []string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT tablename || ' ' || indexname FROM pg_indexes
			WHERE schemaname = 'public' ORDER BY 1`)
		if err != nil {
			t.Fatalf("indexes: %v", err)
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatalf("indexes: %v", err)
		}
		return names
	}
	up := func() {
		t.Helper()
		if _, err := provider.UpTo(ctx, 52); err != nil {
			t.Fatalf("UpTo(52): %v", err)
		}
	}
	if _, err := provider.UpTo(ctx, 51); err != nil {
		t.Fatalf("UpTo(51): %v", err)
	}
	before := indexes()

	up()
	var added []string
	for _, name := range indexes() {
		if !slices.Contains(before, name) {
			added = append(added, name)
		}
	}
	slices.Sort(added)
	want := []string{
		"audit_records audit_records_org_idx",
		"audit_records audit_records_target_idx",
		"order_lines order_lines_order_idx",
		"order_lines order_lines_original_line_idx",
		"orders orders_completed_idx",
		"orders orders_in_progress_idx",
		"shift_assignments shift_assignments_shift_idx",
		"stock_movements stock_movements_day_idx",
		"stock_movements stock_movements_inventory_idx",
		"stock_movements stock_movements_order_idx",
		"stock_movements stock_movements_product_idx",
		"stock_movements stock_movements_shipment_idx",
	}
	if !slices.Equal(added, want) {
		t.Errorf("Up added\n%v\nwant\n%v", added, want)
	}

	if _, err := provider.DownTo(ctx, 51); err != nil {
		t.Fatalf("DownTo(51): %v", err)
	}
	if after := indexes(); !slices.Equal(after, before) {
		t.Errorf("indexes after Down =\n%v\nwant\n%v", after, before)
	}
	up()
}

// errCaptured is what a captured statement answers instead of running.
var errCaptured = errors.New("captured, not run")

// statement stands in for the database of the generated queries: it keeps the SQL and the arguments it
// is given, so that the plan shown is of the query the code sends.
type statement struct {
	sql  string
	args []any
}

func (s *statement) keep(sql string, args []any) { s.sql, s.args = sql, args }

func (s *statement) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	s.keep(sql, args)
	return pgconn.CommandTag{}, errCaptured
}

func (s *statement) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	s.keep(sql, args)
	return nil, errCaptured
}

func (s *statement) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	s.keep(sql, args)
	return capturedRow{}
}

type capturedRow struct{}

func (capturedRow) Scan(...any) error { return errCaptured }

// readRows fills a hundred organisations of one point and five products each: 30,000 orders, one a day
// at each point from 2026-01-01, a payment, two lines and two sale movements each, 10,000 supplies and 20,000 audit
// records. The id of a row is the md5 of its table and number.
var readRows = []string{
	`INSERT INTO organisations (id, name, created_at, updated_at)
		SELECT md5('org' || g)::uuid, 'Org ' || g, now(), now() FROM generate_series(0, 99) g`,
	`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		SELECT md5('point' || g)::uuid, md5('org' || g)::uuid, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now()
		FROM generate_series(0, 99) g`,
	`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
		SELECT md5('category' || g)::uuid, md5('org' || g)::uuid, 'Bakery', now(), now()
		FROM generate_series(0, 99) g`,
	`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, created_at, updated_at)
		SELECT md5('product' || g)::uuid, md5('org' || g % 100)::uuid, md5('category' || g % 100)::uuid,
			'Product ' || g, 'pcs', true, true, now(), now() FROM generate_series(0, 499) g`,
	`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, total, completed_at, completed_on,
			created_at, updated_at)
		SELECT md5('order' || g)::uuid, md5('point' || g % 100)::uuid, 1, d.day, 'takeaway', 'guest', 'completed', 10,
			d.day + time '12:00', d.day, d.day + time '12:00', d.day + time '12:00'
		FROM generate_series(0, 29999) g, LATERAL (SELECT date '2026-01-01' + g / 100 AS day) d`,
	`INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_at)
		SELECT md5('payment' || g)::uuid, md5('order' || g)::uuid, md5('point' || g % 100)::uuid, 'payment', 10, 'card',
			d.day, d.day + time '12:00'
		FROM generate_series(0, 29999) g, LATERAL (SELECT date '2026-01-01' + g / 100 AS day) d`,
	`INSERT INTO order_lines (id, order_id, position, product_id, quantity, unit_price, total, created_at)
		SELECT md5('line' || g || '-' || n)::uuid, md5('order' || g)::uuid, n,
			md5('product' || g % 100 + 100 * ((g / 100 + n) % 5))::uuid, 1, 5, 5, now()
		FROM generate_series(0, 29999) g, generate_series(1, 2) n`,
	`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, order_id, occurred_on, created_at)
		SELECT md5('sale' || g || '-' || n)::uuid, md5('point' || g % 100)::uuid,
			md5('product' || g % 100 + 100 * ((g / 100 + n) % 5))::uuid, 'sale', -1, -2, md5('order' || g)::uuid,
			d.day, d.day + time '12:00'
		FROM generate_series(0, 29999) g, generate_series(1, 2) n,
			LATERAL (SELECT date '2026-01-01' + g / 100 AS day) d`,
	`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, occurred_on, created_at)
		SELECT md5('supply' || g)::uuid, md5('point' || g % 100)::uuid, md5('product' || g % 500)::uuid, 'supply', 10,
			20, d.day, d.day + time '08:00'
		FROM generate_series(0, 9999) g, LATERAL (SELECT date '2026-01-01' + g / 500 * 15 AS day) d`,
	`INSERT INTO audit_records (id, occurred_at, org_id, action, target_type, target_id, payload)
		SELECT md5('audit' || g)::uuid, timestamptz '2026-01-01 12:00+00' + g / 100 * interval '1 day',
			md5('org' || g % 100)::uuid, 'completeOrder', 'order', md5('order' || g)::uuid, '{}'
		FROM generate_series(0, 19999) g`,
	`ANALYZE`,
}

// On tables with enough rows the queries of every sale, month and audit log find their rows by an index,
// and none of them reads a table that grows with the history as a whole.
func TestReadsUseTheIndexes(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	for _, sql := range readRows {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	id := func(row string) pgtype.UUID {
		t.Helper()
		var u pgtype.UUID
		if err := pool.QueryRow(ctx, `SELECT md5($1::text)::uuid`, row).Scan(&u); err != nil {
			t.Fatalf("id of %s: %v", row, err)
		}
		return u
	}
	day := func(d int) pgtype.Date {
		return pgtype.Date{Time: time.Date(2026, time.March, d, 0, 0, 0, 0, time.UTC), Valid: true}
	}
	for _, c := range []struct {
		name    string
		send    func(q *db.Queries) error
		indexes []string
	}{
		{"GuestOrderLines", func(q *db.Queries) error {
			_, err := q.GuestOrderLines(ctx, []pgtype.UUID{id("order15042")})
			return err
		}, []string{"order_lines_order_idx", "stock_movements_order_idx"}},
		{"SaleOrderRefunds", func(q *db.Queries) error {
			_, err := q.SaleOrderRefunds(ctx, []pgtype.UUID{id("order15042")})
			return err
		}, []string{"order_lines_order_idx", "audit_records_target_idx"}},
		{"LatestArrival", func(q *db.Queries) error {
			_, err := q.LatestArrival(ctx, db.LatestArrivalParams{PointID: id("point42"), ProductID: id("product142"),
				Excluded: id("supply142")})
			return err
		}, []string{"stock_movements_product_idx"}},
		{"MonthGoods", func(q *db.Queries) error {
			_, err := q.MonthGoods(ctx, db.MonthGoodsParams{OrgID: id("org42"), FromDay: day(1), ToDay: day(31)})
			return err
		}, []string{"stock_movements_day_idx"}},
		// The discounts of the orders of the month only, #1394.
		{"MonthRevenue", func(q *db.Queries) error {
			_, err := q.MonthRevenue(ctx, db.MonthRevenueParams{OrgID: id("org42"), FromDay: day(1), ToDay: day(31)})
			return err
		}, []string{"order_transactions_day_idx", "order_lines_order_idx"}},
		{"AuditRecords", func(q *db.Queries) error {
			_, err := q.AuditRecords(ctx, db.AuditRecordsParams{OrgID: id("org42"), RowLimit: 50})
			return err
		}, []string{"audit_records_org_idx"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var s statement
			if err := c.send(db.New(&s)); !errors.Is(err, errCaptured) {
				t.Fatalf("the query was not captured: %v", err)
			}
			rows, err := pool.Query(ctx, "EXPLAIN "+s.sql, s.args...)
			if err != nil {
				t.Fatalf("EXPLAIN: %v", err)
			}
			lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatalf("EXPLAIN: %v", err)
			}
			plan := strings.Join(lines, "\n")
			for _, index := range c.indexes {
				if !strings.Contains(plan, index) {
					t.Errorf("the plan does not use %s:\n%s", index, plan)
				}
			}
			for _, table := range []string{"orders", "order_lines", "order_transactions", "stock_movements",
				"audit_records"} {
				if strings.Contains(plan, "Seq Scan on "+table+" ") {
					t.Errorf("the plan reads the whole of %s:\n%s", table, plan)
				}
			}
		})
	}
}
