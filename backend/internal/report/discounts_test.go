package report

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// discountsText writes the discounts of a month: the full price; each name with its orders, pieces and amount; the
// total; and each point with its full price and amount.
func discountsText(d Discounts) string {
	figures := func(f DiscountFigures) string {
		return fmt.Sprintf("%d/%s/%s", f.Orders, f.Pieces, f.Amount.StringFixed(2))
	}
	out := []string{d.FullPrice.StringFixed(2)}
	for _, x := range d.List {
		out = append(out, x.Name+" "+figures(x.DiscountFigures))
	}
	out = append(out, "total "+figures(d.Total))
	for _, p := range d.Points {
		out = append(out, p.Name+" "+p.FullPrice.StringFixed(2)+"/"+p.Amount.StringFixed(2))
	}
	return strings.Join(out, ", ")
}

// The discounts of November 2026 (#1314) by the names in the orders, for the organisation and for a point, and the
// line Discounts they meet. See docs/operations/discounts/bearers.md.
func TestTheDiscountsOfAMonth(t *testing.T) {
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
	// The directory calls it Team now, and it is hidden.
	staff := one(`INSERT INTO discounts (id, org_id, name, kind, value, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Team', 'percent', 10, false, now(), now()) RETURNING id::text`, orgID)
	number := 0
	order := func(point, status, total, paid string) string {
		t.Helper()
		number++
		return one(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, payment_method, paid_on,
			total, completed_on, completed_at, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3::date, 'on_site', 'guest', $4, 'cash', $3::date, $5::numeric, $3::date,
			now(), $6, now(), now()) RETURNING id::text`, point, number, paid, status, total, owner)
	}
	line := func(order string, position int, quantity, total string, id, name, off any) string {
		t.Helper()
		return one(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, discount_id, discount_name,
			discount_amount, created_at) VALUES (gen_random_uuid(), $1, $2, $3, $4::numeric, $5::numeric, $6, $7,
			$8::numeric, now()) RETURNING id::text`, order, position, product, quantity, total, id, name, off)
	}
	// At B an order with Staff on two lines and Yesterday's on a third, and a line with none.
	mixed := order(pointB, "completed", "48", "2026-11-12")
	first := line(mixed, 1, "3", "27", staff, "Staff", "3")
	line(mixed, 2, "1", "9", staff, "Staff", "1")
	line(mixed, 3, "2", "2", nil, "Yesterday's", "8")
	line(mixed, 4, "1", "10", nil, nil, nil)
	// Another with Staff, and one at A.
	line(order(pointB, "completed", "9", "2026-11-30"), 1, "1", "9", staff, "Staff", "1")
	line(order(pointA, "completed", "18", "2026-11-01"), 1, "2", "18", staff, "Staff", "2")
	// A refund in the month changes none of it; a cancelled order and one of October are not in it.
	one(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, discount_id, discount_name,
		discount_amount, is_refund, original_line_id, returned_to_stock, refunded_on, created_at)
		VALUES (gen_random_uuid(), $1, 5, $2, 1, 9, $3, 'Staff', 1, true, $4, false, '2026-11-13', now())
		RETURNING id::text`, mixed, product, staff, first)
	line(order(pointB, "cancelled", "9", "2026-11-12"), 1, "1", "9", staff, "Staff", "1")
	line(order(pointB, "completed", "9", "2026-10-31"), 1, "1", "9", staff, "Staff", "1")

	at := func(point string) *pgtype.UUID {
		t.Helper()
		var id pgtype.UUID
		if err := id.Scan(point); err != nil {
			t.Fatal(err)
		}
		return &id
	}
	fillTransactions(t, pool)
	full := subject(t, pool, owner)
	p, err := ReadProfit(ctx, pool, full, 2026, time.November, false, false)
	if err != nil || p.Organisation == nil || len(p.Points) != 2 {
		t.Fatalf("profit = %+v %v", p, err)
	}
	for _, c := range []struct {
		name  string
		point *pgtype.UUID
		lines Lines
		want  string
	}{
		{"the organisation", nil, *p.Organisation, "90.00, Yesterday's 1/2/8.00, Staff 3/7/7.00, total 4/9/15.00, " +
			"B 70.00/13.00, A 20.00/2.00"},
		{"A", at(pointA), p.Points[0].Lines, "20.00, Staff 1/2/2.00, total 1/2/2.00"},
		{"B", at(pointB), p.Points[1].Lines, "70.00, Yesterday's 1/2/8.00, Staff 2/5/5.00, total 3/7/13.00"},
	} {
		d, err := ReadDiscounts(ctx, pool, full, c.point, 2026, time.November)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := discountsText(d); got != c.want {
			t.Errorf("%s =\n%s, want\n%s", c.name, got, c.want)
		}
		if !d.Total.Amount.Equal(c.lines.Discounts) || !d.FullPrice.Equal(c.lines.FullPrice) {
			t.Errorf("%s: %s off %s does not meet the profit's %s off %s", c.name, d.Total.Amount, d.FullPrice,
				c.lines.Discounts, c.lines.FullPrice)
		}
	}

	// A reader of B opens B alone: neither the organisation nor A.
	role := readerOfB(t, pool)
	if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`,
		role, string(access.PointCostsView)); err != nil {
		t.Fatal(err)
	}
	ofB := subject(t, pool, reader)
	if d, err := ReadDiscounts(ctx, pool, ofB, at(pointB), 2026, time.November); err != nil || d.Points != nil ||
		len(d.List) != 2 {
		t.Errorf("a reader of B at B: %+v %v", d, err)
	}
	for name, point := range map[string]*pgtype.UUID{"the organisation": nil, "A": at(pointA)} {
		if _, err := ReadDiscounts(ctx, pool, ofB, point, 2026, time.November); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("a reader of B at %s: %v, want not found", name, err)
		}
	}
	if _, err := ReadDiscounts(ctx, pool, subject(t, pool, nobody), at(pointB), 2026,
		time.November); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without costs.view: %v, want not found", err)
	}
}
