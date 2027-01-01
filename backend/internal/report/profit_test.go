package report

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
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

	fillTransactions(t, pool)
	p, err := ReadProfit(ctx, pool, subject(t, pool, owner), 2026, time.November, false, false)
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
	// By category.
	if len(p.Categories) != 2 || p.Categories[0].Total.StringFixed(2) != "150.00" || !p.Categories[1].Equipment ||
		p.Categories[1].Total.StringFixed(2) != "100.00" {
		t.Errorf("by category = %+v", p.Categories)
	}

	// Without payroll.view nothing from which pay could be worked out.
	v, err := ReadProfit(ctx, pool, subject(t, pool, viewer), 2026, time.November, false, false)
	if err != nil || v.WithLabour || v.Organisation == nil || len(v.Points) != 2 {
		t.Fatalf("without payroll.view: %+v %v", v, err)
	}
	if got, want := linesText(*v.Organisation), "58.50 5.00 4.50 49.00 - 15.20 - 1.50 - 50.00 0.00 - - - -"; got != want {
		t.Errorf("the organisation without payroll.view =\n%s, want\n%s", got, want)
	}
	if got, want := linesText(v.Points[0].Lines), "0.00 0.00 0.00 0.00 58.00 36.00 0.00 0.00 - 0.00 0.00 - - - -"; got != want {
		t.Errorf("A without payroll.view =\n%s, want\n%s", got, want)
	}
	if _, err := ReadProfit(ctx, pool, subject(t, pool, nobody), 2026, time.November, false, false); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without costs.view: %v, want not found", err)
	}
}

// reader holds a role at the point B.
const reader = "00000000-0000-0000-0000-0000000000a4"

// readerOfB adds the reader with a role at B that has no rights yet, and returns the role's id.
func readerOfB(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx := context.Background()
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
	return role
}

// A reader of points sees each of them down to the profit before common costs, and no organisation.
func TestTheProfitOfAReaderOfPoints(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	role := readerOfB(t, pool)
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
		p, err := ReadProfit(ctx, pool, subject(t, pool, reader), 2026, time.November, false, false)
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

	// Costs at A too, through a role without payroll.view: it does not reach every point shown, so no labour.
	if _, err := pool.Exec(ctx, `WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'point', $1, 'Costs at A', now(), now()) RETURNING id),
		rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), r.id, $4 FROM r),
		er AS (INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), e.id, r.id, '2025-01-01', now(), now() FROM employees e, r
			WHERE e.user_id = $2 RETURNING id)
		INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		SELECT gen_random_uuid(), er.id, $3::uuid, now() FROM er`, orgID, reader, pointA,
		string(access.PointCostsView)); err != nil {
		t.Fatal(err)
	}
	p, err := ReadProfit(ctx, pool, subject(t, pool, reader), 2026, time.November, false, false)
	if err != nil || p.WithLabour || len(p.Points) != 2 || p.Points[1].Labour != nil {
		t.Errorf("payroll.view at B of A and B: %+v %v", p, err)
	}
}

// Pay with a tax of 10% on top: Kai, 600 at A, and Lea, 1000 in an organisation role. All of it stands in the
// organisation's labour, and its common costs hold only the other costs; A, the only point working, carries Lea too.
func TestPayInTheProfitOfAMonth(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	for _, e := range []struct {
		name, level string
		salary      int
		point       any
	}{{"Kai", "point", 600, pointA}, {"Lea", "org", 1000, nil}} {
		if _, err := pool.Exec(ctx, `WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
				VALUES (gen_random_uuid(), $1, $2, $3, now(), now()) RETURNING id),
			e AS (INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
				VALUES (gen_random_uuid(), $2, $3, now(), now()) RETURNING id),
			er AS (INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, created_at, updated_at)
				SELECT gen_random_uuid(), e.id, r.id, $4, '2025-01-01', now(), now() FROM e, r RETURNING id)
			INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
			SELECT gen_random_uuid(), er.id, $5::uuid, now() FROM er WHERE $5::uuid IS NOT NULL`,
			e.level, orgID, e.name, e.salary, e.point); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `WITH l AS (INSERT INTO pay_tax_lists (id, org_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, '2026-11-01', now(), now()) RETURNING id)
		INSERT INTO pay_tax_rates (id, list_id, name, kind, percent, position)
		SELECT gen_random_uuid(), id, 'Social fund', 'on_top', 10, 1 FROM l`, orgID); err != nil {
		t.Fatal(err)
	}
	p, err := ReadProfit(ctx, pool, subject(t, pool, owner), 2026, time.November, true, false)
	if err != nil || p.Organisation == nil || len(p.Points) != 2 {
		t.Fatalf("profit = %+v %v", p, err)
	}
	const sold = "0.00 0.00 0.00 0.00 "
	if got, want := linesText(*p.Organisation),
		sold+"- 0.00 - 0.00 1760.00 50.00 0.00 -1810.00 200.00 -2010.00 2010.00"; got != want {
		t.Errorf("the organisation =\n%s, want\n%s", got, want)
	}
	for i, want := range []string{
		sold + "0.00 0.00 0.00 0.00 660.00 0.00 0.00 -660.00 1300.00 -1960.00 -",
		sold + "0.00 0.00 0.00 0.00 0.00 50.00 0.00 -50.00 0.00 -50.00 -",
	} {
		if got := linesText(p.Points[i].Lines); got != want {
			t.Errorf("%s =\n%s, want\n%s", p.Points[i].Name, got, want)
		}
	}
}

// Counts, refunds and goods sent on: each point has them at the price they cost it, the organisation at what they
// really cost, and nothing of what only moved between its points.
func TestCountsRefundsAndGoodsSentOnInTheProfit(t *testing.T) {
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
	croissant := one(`WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Croissant', 'pcs', true, now(), now() FROM c RETURNING id::text`, orgID)
	cup := one(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_consumable, created_at, updated_at)
		SELECT gen_random_uuid(), org_id, category_id, 'Cup', 'pcs', true, now(), now() FROM products WHERE id = $1
		RETURNING id::text`, croissant)
	number := 0
	order := func(from, to string) string {
		t.Helper()
		number++
		return one(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, customer_point_id,
			needed_on, total, completed_on, completed_at, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $4, '2026-11-02', 'shipment', 'point', 'completed', $2, '2026-11-02', 0,
			'2026-11-02', now(), $3, now(), now()) RETURNING id::text`, from, to, owner, number)
	}
	move := func(point, product, kind, quantity, amount, internal string, made, order any) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount,
			internal_amount, made_amount, occurred_on, order_id, created_at) VALUES (gen_random_uuid(), $1, $2, $3,
			$4::numeric, $5::numeric, $6::numeric, $7::numeric, '2026-11-10', $8, now())`, point, product, kind, quantity,
			amount, internal, made, order); err != nil {
			t.Fatal(err)
		}
	}
	// At B: goods of A found missing and brought back by a guest, its own found over, and goods of A sent back to A.
	move(pointB, croissant, "inventory", "-2", "-4", "-4", "-2", nil)
	move(pointB, croissant, "refund", "1", "2", "2", "1.2", nil)
	move(pointB, croissant, "inventory", "1", "2", "0", nil, nil)
	move(pointB, croissant, "transfer_out", "-5", "-10", "-10", "-6", order(pointB, pointA))
	// Cups found missing stand in Consumables alone.
	move(pointB, cup, "inventory", "-10", "-0.5", "0", nil, nil)
	// At A: a croissant of an order to B that came back.
	move(pointA, croissant, "refund", "1", "1.2", "0", nil, order(pointA, pointB))

	// Made of goods from own points (#1336), it is the point's own and keeps what it really cost: B sells one made for
	// 1.20 at its 2.00, and one of the four A made and sent the same way was lost.
	move(pointB, croissant, "sale", "-1", "-2", "0", "-1.2", nil)
	lost := order(pointA, pointB)
	move(pointA, croissant, "transfer_out", "-4", "-8", "0", "-4.8", lost)
	sentLine := one(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, created_at)
		VALUES (gen_random_uuid(), $1, 1, $2, 4, 12, now()) RETURNING id::text`, lost, croissant)
	one(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, is_refund, original_line_id,
		returned_to_stock, refunded_on, created_at)
		VALUES (gen_random_uuid(), $1, 1, $2, 1, 3, true, $3, false, '2026-11-11', now()) RETURNING id::text`, lost,
		croissant, sentLine)

	p, err := ReadProfit(ctx, pool, subject(t, pool, owner), 2026, time.November, false, false)
	if err != nil || p.Organisation == nil || len(p.Points) != 2 {
		t.Fatalf("profit = %+v %v", p, err)
	}
	goods := func(l Lines) string {
		f := strings.Fields(linesText(l))
		return strings.Join(f[5:8], " ")
	}
	for _, c := range []struct{ name, got, want string }{
		{"the organisation", goods(*p.Organisation), "1.20 - 0.50"},
		{"A", goods(p.Points[0].Lines), "6.80 0.00 0.00"},
		{"B", goods(p.Points[1].Lines), "0.00 12.00 0.50"},
	} {
		if c.got != c.want {
			t.Errorf("%s: goods = %s, want %s", c.name, c.got, c.want)
		}
	}
}

// Internal income is only of orders to own points, less what is refunded in the month whenever the order was completed;
// a delivery price given back to a guest is a refund on its own day.
func TestInternalIncomeAndADeliveryGivenBack(t *testing.T) {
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
	croissant := one(`WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Croissant', 'pcs', true, now(), now() FROM c RETURNING id::text`, orgID)
	toB := func(number int, total, on string) string {
		t.Helper()
		return one(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, customer_point_id,
			needed_on, total, completed_on, completed_at, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3::date, 'shipment', 'point', 'completed', $4, $3::date, $5::numeric,
			$3::date, now(), $6, now(), now()) RETURNING id::text`, pointA, number, on, pointB, total, owner)
	}
	toB(1, "40", "2026-11-10")
	// Completed in October at 100.00, 10.00 of it refunded in November.
	october := toB(2, "100", "2026-10-30")
	sent := one(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, created_at)
		VALUES (gen_random_uuid(), $1, 1, $2, 50, 100, now()) RETURNING id::text`, october, croissant)
	one(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, is_refund, original_line_id,
		returned_to_stock, refunded_on, created_at) VALUES (gen_random_uuid(), $1, 1, $2, 5, 10, true, $3, false,
		'2026-11-20', now()) RETURNING id::text`, october, croissant, sent)
	// A guest's delivery completed in November, its price of 3.50 given back three days later.
	one(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, guest_name, guest_phone,
		guest_address, delivery_price, delivery_refunded_on, payment_method, paid_on, needed_on, total, completed_on,
		completed_at, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 3, '2026-11-11', 'shipment', 'guest', 'completed', 'Anna', '+100', 'Main st 1',
		3.50, '2026-11-14', 'cash', '2026-11-11', '2026-11-11', 8.70, '2026-11-11', now(), $2, now(), now())
		RETURNING id::text`, pointA, owner)

	fillTransactions(t, pool)
	p, err := ReadProfit(ctx, pool, subject(t, pool, owner), 2026, time.November, false, false)
	if err != nil || len(p.Points) == 0 || p.Points[0].Name != "A" {
		t.Fatalf("profit = %+v %v", p, err)
	}
	got := strings.Join(strings.Fields(linesText(p.Points[0].Lines))[:5], " ")
	if want := "8.70 0.00 3.50 5.20 30.00"; got != want {
		t.Errorf("A = %s, want %s", got, want)
	}
}
