package report

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// The full price, discounts and refunds of November 2026 at each point (#1394): of orders with several discounted
// lines and with none, of a delivery, and a refund of an order of October; nothing of a cancelled order or of another
// organisation. The discounts meet MonthDiscounts. See docs/operations/discounts/bearers.md.
func TestTheRevenueOfAMonth(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	one := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	product := one(`WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Croissant', 'pcs', true, now(), now() FROM c RETURNING id::text`, orgID)
	otherOrg := one(`INSERT INTO organisations (id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), 'Other', now(), now()) RETURNING id::text`)
	otherPoint := one(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'C', 'Europe/Vilnius', '2026-01-01', now(), now()) RETURNING id::text`, otherOrg)
	number := 0
	order := func(point, status, total, paid string) string {
		t.Helper()
		number++
		return one(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, total, completed_on,
			completed_at, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3::date, 'on_site', 'guest', $4, $5::numeric, $3::date, now(), $6,
			now(), now()) RETURNING id::text`, point, number, paid, status, total, owner)
	}
	line := func(order string, position int, total string, name, off any) string {
		t.Helper()
		return one(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, discount_name,
			discount_amount, created_at) VALUES (gen_random_uuid(), $1, $2, $3, 1, $4::numeric, $5, $6::numeric, now())
			RETURNING id::text`, order, position, product, total, name, off)
	}
	refund := func(order, of, total, off, on string) {
		t.Helper()
		one(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, discount_name, discount_amount,
			is_refund, original_line_id, returned_to_stock, refunded_on, created_at)
			VALUES (gen_random_uuid(), $1, 9, $2, 1, $3::numeric, 'Staff', $4::numeric, true, $5, false, $6::date, now())
			RETURNING id::text`, order, product, total, off, of, on)
	}

	// At B an order of three discounted lines and one without, one line of it given back, and an order with no discount.
	several := order(pointB, "completed", "48", "2026-11-12")
	first := line(several, 1, "27", "Staff", "3")
	line(several, 2, "9", "Staff", "1")
	line(several, 3, "2", "Yesterday's", "8")
	line(several, 4, "10", nil, nil)
	refund(several, first, "27", "3", "2026-11-13")
	line(order(pointB, "completed", "5", "2026-11-30"), 1, "5", nil, nil)
	line(order(pointB, "cancelled", "9", "2026-11-12"), 1, "9", "Staff", "1")
	// At A a delivery for 3.50, and an order of October given back in November.
	delivery := one(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, guest_name,
		guest_phone, guest_address, delivery_price, needed_on, total, completed_on, completed_at, created_by, created_at,
		updated_at)
		VALUES (gen_random_uuid(), $1, 100, '2026-11-01', 'shipment', 'guest', 'completed', 'Anna', '+100', 'Main st 1',
		3.50, '2026-11-01', 8.70, '2026-11-01', now(), $2, now(), now()) RETURNING id::text`, pointA, owner)
	line(delivery, 1, "5.20", "Staff", "0.80")
	october := order(pointA, "completed", "9", "2026-10-31")
	refund(october, line(october, 1, "9", "Staff", "1"), "9", "1", "2026-11-02")
	// Another organisation sells in the same month.
	line(order(otherPoint, "completed", "50", "2026-11-12"), 1, "50", "Staff", "50")
	fillTransactions(t, pool)

	q := db.New(pool)
	from := pgtype.Date{Time: time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC), Valid: true}
	to := pgtype.Date{Time: time.Date(2026, time.November, 30, 0, 0, 0, 0, time.UTC), Valid: true}
	sum := func(s string) decimal.Decimal {
		t.Helper()
		d, err := decimal.NewFromString(s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for org, want := range map[string]map[string]string{
		orgID:    {pointA: "9.50 0.80 9.00", pointB: "65.00 12.00 27.00"},
		otherOrg: {otherPoint: "100.00 50.00 0.00"},
	} {
		sold, err := q.MonthRevenue(ctx, db.MonthRevenueParams{OrgID: uuid(t, org), FromDay: from, ToDay: to})
		if err != nil {
			t.Fatal(err)
		}
		discounts, err := q.MonthDiscounts(ctx, db.MonthDiscountsParams{OrgID: uuid(t, org), FromDay: from, ToDay: to})
		if err != nil {
			t.Fatal(err)
		}
		byPoint := map[string]decimal.Decimal{}
		for _, d := range discounts {
			at := payroll.IDOf(d.PointID)
			byPoint[at] = byPoint[at].Add(sum(d.Amount))
		}
		if len(sold) != len(want) {
			t.Errorf("%d points sold, want %d: %+v", len(sold), len(want), sold)
		}
		for _, r := range sold {
			at := payroll.IDOf(r.PointID)
			off := sum(r.Discounts)
			got := sum(r.FullPrice).StringFixed(2) + " " + off.StringFixed(2) + " " + sum(r.Refunds).StringFixed(2)
			if got != want[at] {
				t.Errorf("point %s = %s, want %s", at, got, want[at])
			}
			if !off.Equal(byPoint[at]) {
				t.Errorf("point %s: the discounts %s do not meet MonthDiscounts' %s", at, off, byPoint[at])
			}
		}
	}
}
