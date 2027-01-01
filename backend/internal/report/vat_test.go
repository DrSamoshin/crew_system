package report

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// The line VAT of a month (#1321). See docs/operations/economics/point-economics.md#vat.

// vatText writes the lines VAT stands between: before common, common; VAT, of sales, from suppliers; tax, net.
func vatText(l Lines) string {
	if l.VAT == nil {
		return "none"
	}
	return l.BeforeCommon.StringFixed(2) + " " + l.Common.StringFixed(2) + " | " + l.VAT.Amount().StringFixed(2) + " " +
		l.VAT.Sales.StringFixed(2) + " " + l.VAT.Suppliers.StringFixed(2) + " | " + l.Tax.StringFixed(2) + " " +
		l.Net.StringFixed(2)
}

// vatWorld writes what a month with VAT is counted from.
type vatWorld struct {
	t         *testing.T
	pool      *pgxpool.Pool
	croissant string
	orders    int
}

func (w *vatWorld) id(sql string, args ...any) string {
	w.t.Helper()
	var s string
	if err := w.pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
	return s
}

func (w *vatWorld) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.pool.Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
}

// vatFixture is the fixture whose organisation pays 20% of VAT in November 2026 and no more from December.
func vatFixture(t *testing.T) *vatWorld {
	t.Helper()
	w := &vatWorld{t: t, pool: fixture(t)}
	openBHalfDays(t, w.pool)
	w.croissant = w.id(`WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Croissant', 'pcs', true, now(), now() FROM c RETURNING id::text`, orgID)
	w.exec(`INSERT INTO org_vat (id, org_id, starts_on, pays, rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2026-11-01', true, 20, now(), now()),
			(gen_random_uuid(), $1, '2026-12-01', false, 0, now(), now())`, orgID)
	return w
}

// sale is a guest's order at B paid on a day.
func (w *vatWorld) sale(total, on string) string {
	w.t.Helper()
	w.orders++
	return w.id(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, payment_method, paid_on,
		total, completed_on, completed_at, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3::date, 'on_site', 'guest', 'completed', 'cash', $3::date, $4::numeric,
		$3::date, now(), $5, now(), now()) RETURNING id::text`, pointB, w.orders, on, total, owner)
}

func (w *vatWorld) line(order, total string, rate any) string {
	w.t.Helper()
	return w.id(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, vat_rate, created_at)
		VALUES (gen_random_uuid(), $1, 1, $2, 10, $3::numeric, $4::numeric, now()) RETURNING id::text`, order,
		w.croissant, total, rate)
}

func (w *vatWorld) refund(order, of, total, on string) {
	w.t.Helper()
	w.exec(`INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, vat_rate, is_refund,
		original_line_id, returned_to_stock, refunded_on, created_at)
		SELECT gen_random_uuid(), $1, 1, $2, 1, $3::numeric, vat_rate, true, id, false, $4::date, now()
		FROM order_lines WHERE id = $5`, order, w.croissant, total, on, of)
}

// move is a movement on 12 November, or on the day given: its amount and the VAT in it, and what it really cost with its.
func (w *vatWorld) move(point, kind, quantity, amount, vat, internal string, made any, madeVAT, on string, order any) {
	w.t.Helper()
	w.exec(`INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, vat_amount, internal_amount,
		made_amount, made_vat_amount, occurred_on, order_id, created_at) VALUES (gen_random_uuid(), $1, $2, $3, $4::numeric,
		$5::numeric, $6::numeric, $7::numeric, $8::numeric, $9::numeric, $10::date, $11, now())`, point, w.croissant, kind,
		quantity, amount, vat, internal, made, madeVAT, on, order)
}

func (w *vatWorld) read(user string, month time.Month, vat bool) Profit {
	w.t.Helper()
	fillTransactions(w.t, w.pool)
	p, err := ReadProfit(context.Background(), w.pool, subject(w.t, w.pool, user), 2026, month, false, vat)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

// Sold for 12,000 with 2,000 of VAT and used goods for 3,600 with 600: the line is 1,400 and the profit 7,000.
func TestVATIsAnExpenseBesideTheTax(t *testing.T) {
	w := vatFixture(t)
	w.exec(`DELETE FROM costs`)
	w.exec(`DELETE FROM equipment_points`)
	w.exec(`DELETE FROM equipment`)
	for _, on := range []string{"2026-10-12", "2026-11-12", "2026-12-12"} {
		w.line(w.sale("12000", on), "12000", "20")
		w.move(pointB, "sale", "-10", "-3600", "-600", "0", nil, "0", on, nil)
	}
	for _, c := range []struct{ base, rate, want string }{
		{"", "", "8400.00 0.00 | 1400.00 2000.00 600.00 | 0.00 7000.00"},
		// Of the revenue without VAT, 10,000; of the profit after the line VAT, 7,000.
		{"revenue", "5", "8400.00 0.00 | 1400.00 2000.00 600.00 | 500.00 6500.00"},
		{"profit", "20", "8400.00 0.00 | 1400.00 2000.00 600.00 | 1400.00 5600.00"},
	} {
		w.exec(`DELETE FROM org_taxes`)
		if c.base != "" {
			w.exec(`INSERT INTO org_taxes (id, org_id, starts_on, base, rate, created_at, updated_at)
				VALUES (gen_random_uuid(), $1, '2026-11-01', $2, $3::numeric, now(), now())`, orgID, c.base, c.rate)
		}
		p := w.read(owner, time.November, true)
		if got := vatText(*p.Organisation); got != c.want || !p.WithVAT {
			t.Errorf("a tax of the %q: %s, want %s", c.base, got, c.want)
		}
		// The four figures at the top meet: the revenue less the expenses, VAT among them, and the tax.
		o := p.Organisation
		if !o.Revenue.Sub(*o.Expenses).Sub(*o.Tax).Equal(*o.Net) {
			t.Errorf("a tax of the %q: expenses = %s", c.base, o.Expenses)
		}
	}
	w.exec(`DELETE FROM org_taxes`)

	// Before VAT, after it was stopped, and without the feature, nothing of it is read.
	for name, p := range map[string]Profit{"before": w.read(owner, time.October, true),
		"after": w.read(owner, time.December, true), "off": w.read(owner, time.November, false)} {
		if p.WithVAT || p.Organisation.VAT != nil || p.Organisation.Net.StringFixed(2) != "8400.00" {
			t.Errorf("%s: %+v", name, p.Organisation)
		}
		for _, x := range p.Points {
			if x.VAT != nil {
				t.Errorf("%s: %s = %+v", name, x.Name, x.VAT)
			}
		}
	}

	// Without payroll.view, and for a reader of points, there is no line VAT; the sums are with it all the same.
	role := readerOfB(t, w.pool)
	for _, right := range []access.Right{access.PointCostsView, access.PointPayrollView} {
		w.exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, role, string(right))
	}
	for name, p := range map[string]Profit{"without payroll.view": w.read(viewer, time.November, true),
		"of points": w.read(reader, time.November, true)} {
		if !p.WithVAT || p.Organisation != nil && p.Organisation.VAT != nil {
			t.Errorf("a reader %s: %+v", name, p)
		}
		for _, x := range p.Points {
			if x.VAT != nil {
				t.Errorf("a reader %s at %s = %+v", name, x.Name, x.VAT)
			}
		}
	}
}

// Everything VAT is counted from: the lines by their rates, refunds and a delivery; goods from own points with none in
// their price, those lost on the way; costs, the write-off, equipment sold; and what is common by opening hours, two to one.
func TestWhatTheVATOfAMonthIsMadeOf(t *testing.T) {
	w := vatFixture(t)
	const day = "2026-11-12"
	// B: 600.00 at 20%, 50.00 at 0 and 30.00 of what has no rate; 60.00 of the first given back; a delivery for 12.00, and
	// one paid before VAT whose price was given back with none.
	order := w.sale("680", day)
	first := w.line(order, "600", "20")
	w.line(order, "50", "0")
	w.line(order, "30", nil)
	w.refund(order, first, "60", "2026-11-13")
	for _, c := range []struct {
		paid string
		back any
	}{{day, nil}, {"2026-10-30", "2026-11-02"}} {
		w.orders++
		w.exec(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, guest_name, guest_phone,
			guest_address, delivery_price, delivery_refunded_on, payment_method, paid_on, needed_on, total, completed_on,
			completed_at, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3::date, 'shipment', 'guest', 'completed', 'Anna', '+100', 'Main st 1', 12,
			$4::date, 'cash', $3::date, $3::date, 12, $3::date, now(), $5, now(), now())`, pointB, w.orders, c.paid, c.back,
			owner)
	}
	// A sends B goods it bought for 120.00 with 20.00 of VAT; B sells them at the internal 200.00, which has none.
	w.move(pointA, "transfer_out", "-10", "-120", "-20", "0", nil, "0", day, nil)
	w.move(pointB, "sale", "-10", "-200", "0", "-200", "-120", "-20", day, nil)
	// Of 10 more for 60.00 with 10.00, one was lost on the way.
	w.orders++
	lost := w.id(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, customer_point_id,
		needed_on, total, completed_on, completed_at, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3::date, 'shipment', 'point', 'completed', $4, $3::date, 100, $3::date, now(),
		$5, now(), now()) RETURNING id::text`, pointA, w.orders, day, pointB, owner)
	w.move(pointA, "transfer_out", "-10", "-60", "-10", "0", nil, "0", day, lost)
	w.refund(lost, w.line(lost, "100", nil), "10", day)
	// 60.00 of a cost of B and 120.00 of a common one, each at 20%; the shared laptop writes 100.00 off at 20%.
	w.exec(`UPDATE costs SET vat_rate = 20, amount = CASE WHEN point_id IS NULL THEN 120 ELSE 60 END
		WHERE starts_on >= '2026-11-01'`)
	w.exec(`UPDATE equipment SET vat_rate = 20`)
	// Bought for 1200.00 and sold at A with 1100.00 left for 240.00: all the rest is an expense, the price a sale.
	w.exec(`WITH e AS (INSERT INTO equipment (id, org_id, name, bought_on, price, vat_rate, useful_life_months,
			out_of_use_on, sale_price, sale_vat_rate, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Oven', '2026-10-01', 1200, 20, 12, '2026-11-10', 240, 20, now(), now()) RETURNING id)
		INSERT INTO equipment_points (id, equipment_id, point_id, starts_on, created_at)
		SELECT gen_random_uuid(), id, $2, '2026-10-01', now() FROM e`, orgID, pointA)

	p := w.read(owner, time.November, true)
	if len(p.Points) != 2 {
		t.Fatalf("profit = %+v", p)
	}
	text := func(l Lines) string {
		return l.VAT.Amount().StringFixed(2) + " " + l.VAT.Sales.StringFixed(2) + " " + l.VAT.Suppliers.StringFixed(2)
	}
	for _, c := range []struct{ name, got, want string }{
		// 92.00 of B and the oven's 40.00; goods 20.00 and 1.00 lost, costs 30.00, the oven 183.33 and the laptop 16.67.
		{"the organisation", text(*p.Organisation), "-119.00 132.00 251.00"},
		// 30.00 of goods, 183.33 of the oven and 24.45 of the common 36.67: a workshop's line adds to its profit.
		{"A", text(p.Points[0].Lines), "-197.78 40.00 237.78"},
		{"B", text(p.Points[1].Lines), "69.78 92.00 22.22"},
	} {
		if c.got != c.want {
			t.Errorf("%s: VAT = %s, want %s", c.name, c.got, c.want)
		}
	}
	for _, x := range p.Points {
		if want := x.BeforeCommon.Sub(*x.Common).Sub(x.VAT.Amount()); !x.Net.Equal(want) {
			t.Errorf("%s: net = %s, want %s", x.Name, x.Net, want)
		}
	}
	// A tax of the revenue is each point's own, without the VAT in it and not that of equipment sold: 5% of 620.00 less 92.00.
	w.exec(`INSERT INTO org_taxes (id, org_id, starts_on, base, rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2026-11-01', 'revenue', 5, now(), now())`, orgID)
	p = w.read(owner, time.November, true)
	if a, b := p.Points[0].Tax.StringFixed(2), p.Points[1].Tax.StringFixed(2); a != "0.00" || b != "26.40" ||
		p.Organisation.Tax.StringFixed(2) != "26.40" {
		t.Errorf("the tax = %s of A, %s of B, %s of the organisation", a, b, p.Organisation.Tax)
	}
}

// The rest of it: a discounted line, a consumable, goods received with one price, a recurring cost by its part in the
// month, and common equipment sold, whose VAT of sales is shared by opening hours as well.
func TestTheVATOfConsumablesPartsAndCommonSales(t *testing.T) {
	w := vatFixture(t)
	for _, table := range []string{"costs", "equipment_points", "equipment"} {
		w.exec(`DELETE FROM ` + table)
	}
	const day = "2026-11-12"
	// 120.00 less 12.00 of a discount: 18.00 in the 108.00 paid.
	discounted := w.line(w.sale("108", day), "108", "20")
	w.exec(`UPDATE order_lines SET discount_amount = 12 WHERE id = $1`, discounted)
	// Received by B with one price, 100.00, of what cost A 60.00 with 10.00 of VAT, and sold.
	w.orders++
	order := w.id(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, customer_point_id,
		needed_on, total, completed_on, completed_at, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3::date, 'shipment', 'point', 'completed', $4, $3::date, 100, $3::date, now(),
		$5, now(), now()) RETURNING id::text`, pointA, w.orders, day, pointB, owner)
	shipment := w.id(`INSERT INTO shipments (id, point_id, order_id, status, received_on, created_by, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 'received', $3::date, $4, now(), now()) RETURNING id::text`, pointA,
		order, day, owner)
	w.move(pointA, "transfer_out", "-10", "-60", "-10", "0", nil, "0", day, order)
	w.move(pointB, "transfer_in", "10", "100", "0", "100", nil, "0", day, nil)
	w.exec(`UPDATE stock_movements SET shipment_id = $1 WHERE type = 'transfer_in'`, shipment)
	w.move(pointB, "sale", "-10", "-100", "0", "-100", nil, "0", day, nil)
	// A quarter of 360.00 at 20%: 120.00 in the month.
	w.exec(`INSERT INTO costs (id, org_id, point_id, category_id, name, kind, period_months, amount, vat_rate, starts_on,
		created_at, updated_at)
		SELECT gen_random_uuid(), org_id, $1, id, 'Cleaning', 'recurring', 3, 360, 20, '2026-11-01', now(), now()
		FROM cost_categories`, pointB)
	// Shared, bought before VAT and sold with it for 90.00.
	w.exec(`WITH e AS (INSERT INTO equipment (id, org_id, name, bought_on, price, useful_life_months, out_of_use_on,
			sale_price, sale_vat_rate, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Van', '2026-10-01', 1200, 12, '2026-11-10', 90, 20, now(), now()) RETURNING id)
		INSERT INTO equipment_points (id, equipment_id, starts_on, created_at)
		SELECT gen_random_uuid(), id, '2026-10-01', now() FROM e`, orgID)
	// B's cups for 12.00 with 2.00.
	w.croissant = w.id(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_consumable, created_at, updated_at)
		SELECT gen_random_uuid(), org_id, category_id, 'Cup', 'pcs', true, now(), now() FROM products WHERE id = $1
		RETURNING id::text`, w.croissant)
	w.move(pointB, "consumable", "-10", "-12", "-2", "0", nil, "0", day, nil)

	p := w.read(owner, time.November, true)
	if len(p.Points) != 2 {
		t.Fatalf("profit = %+v", p)
	}
	for _, c := range []struct {
		name string
		got  *VATLine
		want string
	}{
		{"the organisation", p.Organisation.VAT, "33.00 32.00"},
		{"A", p.Points[0].VAT, "10.00 10.00"},
		{"B", p.Points[1].VAT, "23.00 22.00"},
	} {
		if got := c.got.Sales.StringFixed(2) + " " + c.got.Suppliers.StringFixed(2); got != c.want {
			t.Errorf("%s: VAT = %s, want %s", c.name, got, c.want)
		}
	}
}
