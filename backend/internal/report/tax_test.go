package report

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// afterText writes the lines the tax and the card fee are in: revenue, card fee; before common, common, tax, net;
// expenses.
func afterText(l Lines) string {
	out := l.Revenue.StringFixed(2) + " " + l.CardFee.StringFixed(2)
	for _, d := range []*decimal.Decimal{l.BeforeCommon, l.Common, l.Tax, l.Net, l.Expenses} {
		if d == nil {
			out += " -"
			continue
		}
		out += " " + d.StringFixed(2)
	}
	return out
}

// The tax and the card fee of November 2026 (#1315): B sells 1000.00 by card, 100.00 of it a
// delivery with its price, of which 20.00 is given back, and 50.00 in cash and by transfer; A sells nothing. The month costs B 50.00 and the organisation 200.00 in common, two to one by opening hours.
// See docs/operations/economics/point-economics.md#taxes and #the-card-fee.
func TestTheTaxAndTheCardFeeInTheProfit(t *testing.T) {
	pool := fixture(t)
	openBHalfDays(t, pool)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var croissant string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Croissant', 'pcs', true, now(), now() FROM c RETURNING id::text`,
		orgID).Scan(&croissant); err != nil {
		t.Fatal(err)
	}
	sale := func(point string, number int, method, total, on string) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
			payment_method, paid_on, total, completed_on, completed_at, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $5::date, 'on_site', 'guest', 'completed', $3, $5::date, $4::numeric,
			$5::date, now(), $6, now(), now()) RETURNING id::text`, point, number, method, total, on, owner).
			Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	card := sale(pointB, 1, "card", "900", "2026-11-12")
	sale(pointB, 2, "cash", "30", "2026-11-12")
	sale(pointB, 3, "transfer", "20", "2026-11-12")
	sale(pointB, 4, "card", "400", "2026-10-31")
	exec(`INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, guest_name, guest_phone,
		guest_address, delivery_price, payment_method, paid_on, needed_on, total, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 5, '2026-11-14', 'shipment', 'guest', 'open', 'Anna', '+100', 'Main st 1', 3.50,
		'card', '2026-11-14', '2026-11-14', 100, $2, now(), now())`, pointB, owner)
	exec(`WITH l AS (INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, created_at)
			VALUES (gen_random_uuid(), $1, 1, $2, 9, 900, now()) RETURNING id)
		INSERT INTO order_lines (id, order_id, position, product_id, quantity, total, is_refund, original_line_id,
			returned_to_stock, refunded_on, created_at)
		SELECT gen_random_uuid(), $1, 1, $2, 1, 20, true, id, false, '2026-11-13', now() FROM l`, card, croissant)
	exec(`INSERT INTO org_card_fees (id, org_id, starts_on, rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2026-11-01', 1.5, now(), now())`, orgID)
	exec(`INSERT INTO org_taxes (id, org_id, starts_on, base, rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2026-11-01', 'revenue', 5, now(), now())`, orgID)

	read := func(user string, month time.Month) Profit {
		t.Helper()
		p, err := ReadProfit(ctx, pool, subject(t, pool, user), 2026, month, false)
		if err != nil || p.Organisation == nil {
			t.Fatalf("profit = %+v %v", p, err)
		}
		return p
	}
	for _, c := range []struct{ base, rate, org, a, b string }{
		{"revenue", "5", "1030.00 15.00 965.00 200.00 51.50 713.50 265.00",
			"0.00 0.00 0.00 133.33 0.00 -133.33 -", "1030.00 15.00 965.00 66.67 51.50 846.83 -"},
		// A tax on the profit goes by opening hours, so A, which loses, carries a part of it.
		{"profit", "20", "1030.00 15.00 965.00 200.00 153.00 612.00 265.00",
			"0.00 0.00 0.00 133.33 102.00 -235.33 -", "1030.00 15.00 965.00 66.67 51.00 847.33 -"},
		{"revenue", "0", "1030.00 15.00 965.00 200.00 0.00 765.00 265.00",
			"0.00 0.00 0.00 133.33 0.00 -133.33 -", "1030.00 15.00 965.00 66.67 0.00 898.33 -"},
	} {
		exec(`UPDATE org_taxes SET base = $1, rate = $2::numeric`, c.base, c.rate)
		p := read(owner, time.November)
		if len(p.Points) != 2 || (p.Tax != nil) != (c.rate != "0") {
			t.Fatalf("%s %s: %+v", c.base, c.rate, p)
		}
		for i, got := range []string{afterText(*p.Organisation), afterText(p.Points[0].Lines),
			afterText(p.Points[1].Lines)} {
			if want := []string{c.org, c.a, c.b}[i]; got != want {
				t.Errorf("%s %s, column %d =\n%s, want\n%s", c.base, c.rate, i, got, want)
			}
		}
	}

	// By category the card fee has a row of its own before the equipment.
	exec(`UPDATE org_taxes SET base = 'profit', rate = 20`)
	p := read(owner, time.November)
	fee := p.Categories[len(p.Categories)-2]
	if !fee.CardFee || fee.Equipment || fee.Points[0].StringFixed(2) != "0.00" ||
		fee.Points[1].StringFixed(2) != "15.00" || fee.Total.StringFixed(2) != "15.00" {
		t.Errorf("by category = %+v", p.Categories)
	}
	// October is before both; December, with nothing sold, has no profit to take a tax of.
	before := read(owner, time.October)
	if before.Tax != nil || !before.Organisation.CardFee.IsZero() || !before.Organisation.Tax.IsZero() {
		t.Errorf("October = %+v", before)
	}
	for _, c := range before.Categories {
		if c.CardFee {
			t.Errorf("October by category = %+v", before.Categories)
		}
	}
	if loss := read(owner, time.December); loss.Tax == nil || !loss.Organisation.Tax.IsZero() {
		t.Errorf("December = %+v", loss)
	}
	// Each point has the fee of what was paid there, and the organisation that of both.
	sale(pointA, 6, "card", "200", "2026-12-10")
	sale(pointB, 7, "card", "100", "2026-12-10")
	if p := read(owner, time.December); p.Organisation.CardFee.StringFixed(2) != "4.50" ||
		p.Points[0].CardFee.StringFixed(2) != "3.00" || p.Points[1].CardFee.StringFixed(2) != "1.50" {
		t.Errorf("the card fee of two points = %+v", p)
	}
	// Without payroll.view the card fee stands and nothing of the tax.
	v := read(viewer, time.November)
	if v.Tax != nil || afterText(*v.Organisation) != "1030.00 15.00 - - - - -" ||
		afterText(v.Points[1].Lines) != "1030.00 15.00 - - - - -" {
		t.Errorf("without payroll.view = %+v", v)
	}

	// The card fee is a cost of the point, so it is in its hour: 50.00, 15.00 and 66.67 over 10 hours. The tax is not.
	exec(`WITH s AS (INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, '2026-11-10', '2026-11-10 08:00+02', '2026-11-10 18:00+02', now(), now())
			RETURNING id)
		INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, status, created_by,
			created_at, updated_at)
		SELECT gen_random_uuid(), s.id, e.id, er.role_id, '2026-11-10 08:00+02', '2026-11-10 18:00+02', 'scheduled',
			e.user_id, now(), now()
		FROM s, employees e JOIN employee_roles er ON er.employee_id = e.id WHERE e.user_id = $2`, pointB, owner)
	for _, c := range []struct {
		opts []Option
		want string
	}{{[]Option{WithOpeningHours()}, "11.67"}, {[]Option{WithOpeningHours(), WithCardFee()}, "13.17"}} {
		hour, ok, err := Hour(ctx, pool, uuid(t, orgID), uuid(t, pointB), 2026, time.November, false, c.opts...)
		if err != nil || !ok || hour.StringFixed(2) != c.want {
			t.Errorf("the hour of B = %s %v %v, want %s", hour, ok, err, c.want)
		}
	}
}
