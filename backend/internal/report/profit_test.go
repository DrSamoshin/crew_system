package report

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// linesText writes lines in the order of the table: full price, discounts, refunds, revenue; internal income;
// ingredients, goods from own points, consumables, labour, costs, equipment; before common, common, net; expenses.
func linesText(l Lines) string {
	text := func(d *decimal.Decimal) string {
		if d == nil {
			return "-"
		}
		return d.StringFixed(2)
	}
	var out []string
	for _, d := range []*decimal.Decimal{&l.FullPrice, &l.Discounts, &l.Refunds, &l.Revenue, l.InternalIncome,
		&l.Ingredients, l.GoodsFromOwnPoints, &l.Consumables, l.Labour, &l.Costs, &l.WriteOff, l.BeforeCommon, l.Common,
		l.Net, l.Expenses} {
		out = append(out, text(d))
	}
	return strings.Join(out, " ")
}

// The profit of November 2026 (#1313): A, a kitchen, sends croissants to B, a coffee shop, which sells them. The
// organisation counts them at what they cost A when B sells them, those received with one price less the profit on
// their shipment, and those lost on the way. See
// docs/operations/economics/point-economics.md#two-blocks-with-the-same-lines.
func TestTheProfitOfAMonth(t *testing.T) {
	pool := fixture(t)
	openBHalfDays(t, pool)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	id := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	croissant := id(`WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Croissant', 'pcs', true, now(), now() FROM c RETURNING id::text`, orgID)
	cup := id(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_consumable, created_at, updated_at)
		SELECT gen_random_uuid(), org_id, category_id, 'Cup', 'pcs', true, now(), now() FROM products WHERE id = $1
		RETURNING id::text`, croissant)
	line := func(order, quantity, total string, discount any) string {
		t.Helper()
		return id(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, discount_amount, created_at)
			VALUES (gen_random_uuid(), $1, 1, $2, $3::numeric, $4::numeric, $5::numeric, now()) RETURNING id::text`,
			order, croissant, quantity, total, discount)
	}
	refund := func(order, of, quantity, total, on string) {
		t.Helper()
		exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, is_refund, original_line_id,
			returned_to_stock, refunded_on, created_at)
			VALUES (gen_random_uuid(), $1, 1, $2, $3::numeric, $4::numeric, true, $5, false, $6::date, now())`,
			order, croissant, quantity, total, of, on)
	}
	move := func(point, product, kind, quantity, amount, internal string, made any, on string, order, shipment any) {
		t.Helper()
		exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, internal_amount, made_amount,
			occurred_on, order_id, shipment_id, created_at) VALUES (gen_random_uuid(), $1, $2, $3, $4::numeric, $5::numeric,
			$6::numeric, $7::numeric, $8::date, $9, $10, now())`, point, product, kind, quantity, amount, internal, made, on,
			order, shipment)
	}
	// sent is an order of A to B completed on a day, received with what was accepted of it.
	sent := func(quantity, total, cost, accepted, paid string, made any, on string) string {
		t.Helper()
		order := id(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, customer_point_id,
			needed_on, total, completed_on, completed_at, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 1, $2::date, 'shipment', 'point', 'completed', $3, $2::date, $4::numeric, $2::date,
			now(), $5, now(), now()) RETURNING id::text`, pointA, on, pointB, total, owner)
		shipment := id(`INSERT INTO shipments (id, point_id, order_id, status, received_on, created_by, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 'received', $3::date, $4, now(), now()) RETURNING id::text`, pointA,
			order, on, owner)
		move(pointA, croissant, "transfer_out", "-"+quantity, "-"+cost, "0", nil, on, order, nil)
		move(pointB, croissant, "transfer_in", accepted, paid, paid, made, on, nil, shipment)
		return order
	}
	// Received with one price: 10 at 20.00, made for 12.00. B sold 5 of them.
	sent("10", "20", "12", "10", "20", nil, "2026-11-02")
	move(pointB, croissant, "sale", "-5", "-10", "-10", nil, "2026-11-03", nil, nil)
	// Received with both: 20 at 40.00, made for 24.00; one was lost on the way. B sold 10 of them.
	late := sent("20", "40", "24", "19", "38", "22.8", "2026-11-10")
	refund(late, line(late, "20", "40", nil), "1", "2", "2026-11-11")
	move(pointB, croissant, "sale", "-10", "-20", "-20", "-12", "2026-11-12", nil, nil)
	move(pointB, cup, "consumable", "-10", "-1.5", "0", nil, "2026-11-12", nil, nil)
	// What B paid for in October, or used in making something, is no expense of November.
	move(pointB, croissant, "sale", "-1", "-2", "-2", "-1.2", "2026-10-31", nil, nil)
	move(pointB, croissant, "used", "-1", "-2", "-2", "-1.2", "2026-11-12", nil, nil)
	// Guests of B: 50.00 less 5.00 of a discount, of which 4.50 was given back; and a delivery of 8.50 with its price.
	sale := id(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, payment_method, paid_on,
		total, completed_on, completed_at, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 1, '2026-11-12', 'on_site', 'guest', 'completed', 'cash', '2026-11-12', 45,
		'2026-11-12', now(), $2, now(), now()) RETURNING id::text`, pointB, owner)
	refund(sale, line(sale, "10", "45", "5"), "1", "4.5", "2026-11-13")
	exec(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, guest_name, guest_phone,
		guest_address, delivery_price, payment_method, paid_on, needed_on, total, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 2, '2026-11-14', 'shipment', 'guest', 'open', 'Anna', '+100', 'Main st 1', 3.50,
		'card', '2026-11-14', '2026-11-14', 8.50, $2, now(), now())`, pointB, owner)

	p, err := ReadProfit(ctx, pool, subject(t, pool, owner), 2026, time.November, false)
	if err != nil {
		t.Fatal(err)
	}
	if !p.WithLabour || p.Organisation == nil || len(p.Points) != 2 {
		t.Fatalf("profit = %+v", p)
	}
	// Goods: B's 10.00 at one price less the 8.00 of profit on their shipment, 12.00 for the 10 at both, 1.20 lost.
	if got, want := linesText(*p.Organisation), "58.50 5.00 4.50 49.00 - 15.20 - 1.50 0.00 50.00 0.00 -17.70 200.00 -217.70 266.70"; got != want {
		t.Errorf("the organisation =\n%s, want\n%s", got, want)
	}
	// A is open 12 hours a day and B 6: 200.00 of common costs go two to one.
	for i, want := range []string{
		"0.00 0.00 0.00 0.00 58.00 36.00 0.00 0.00 0.00 0.00 0.00 22.00 133.33 -111.33 -",
		"58.50 5.00 4.50 49.00 0.00 0.00 30.00 1.50 0.00 50.00 0.00 -32.50 66.67 -99.17 -",
	} {
		if got := linesText(p.Points[i].Lines); got != want {
			t.Errorf("%s =\n%s, want\n%s", p.Points[i].Name, got, want)
		}
	}
	// By category is the month report's table.
	if len(p.Categories) != 2 || p.Categories[0].Total.StringFixed(2) != "150.00" || !p.Categories[1].Equipment ||
		p.Categories[1].Total.StringFixed(2) != "100.00" {
		t.Errorf("by category = %+v", p.Categories)
	}

	// Without payroll.view nothing from which pay could be worked out.
	v, err := ReadProfit(ctx, pool, subject(t, pool, viewer), 2026, time.November, false)
	if err != nil || v.WithLabour || v.Organisation == nil || len(v.Points) != 2 {
		t.Fatalf("without payroll.view: %+v %v", v, err)
	}
	if got, want := linesText(*v.Organisation), "58.50 5.00 4.50 49.00 - 15.20 - 1.50 - 50.00 0.00 - - - -"; got != want {
		t.Errorf("the organisation without payroll.view =\n%s, want\n%s", got, want)
	}
	if got, want := linesText(v.Points[0].Lines), "0.00 0.00 0.00 0.00 58.00 36.00 0.00 0.00 - 0.00 0.00 - - - -"; got != want {
		t.Errorf("A without payroll.view =\n%s, want\n%s", got, want)
	}
	if _, err := ReadProfit(ctx, pool, subject(t, pool, nobody), 2026, time.November, false); err != access.ErrNotFound {
		t.Errorf("without costs.view: %v, want not found", err)
	}
}

// A reader of points sees each of them down to the profit before common costs, and no organisation.
func TestTheProfitOfAReaderOfPoints(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	const reader = "00000000-0000-0000-0000-0000000000a4"
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'M', now(), now())`, reader); err != nil {
		t.Fatal(err)
	}
	var role string
	if err := pool.QueryRow(ctx, `WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'point', $1, 'Manager', now(), now()) RETURNING id),
		e AS (INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'M', now(), now()) RETURNING id),
		er AS (INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), e.id, r.id, '2025-01-01', now(), now() FROM e, r RETURNING id),
		ep AS (INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
			SELECT gen_random_uuid(), er.id, $3::uuid, now() FROM er)
		SELECT id::text FROM r`, orgID, reader, pointB).Scan(&role); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		right  access.Right
		labour bool
		want   string
	}{
		{access.PointCostsView, false, "0.00 0.00 0.00 0.00 0.00 0.00 0.00 0.00 - 50.00 0.00 - - - -"},
		{access.PointPayrollView, true, "0.00 0.00 0.00 0.00 0.00 0.00 0.00 0.00 0.00 50.00 0.00 -50.00 - - -"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`,
			role, string(c.right)); err != nil {
			t.Fatal(err)
		}
		p, err := ReadProfit(ctx, pool, subject(t, pool, reader), 2026, time.November, false)
		if err != nil || p.Organisation != nil || p.WithLabour != c.labour || len(p.Points) != 1 {
			t.Fatalf("with %s: %+v %v", c.right, p, err)
		}
		if got := linesText(p.Points[0].Lines); got != c.want {
			t.Errorf("with %s B =\n%s, want\n%s", c.right, got, c.want)
		}
		if len(p.Categories) == 0 || p.Categories[0].Shared != nil {
			t.Errorf("with %s by category = %+v", c.right, p.Categories)
		}
	}
}
