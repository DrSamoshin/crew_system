package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/discounts"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Guests' orders on site and to go (#1117): written when the guest pays, with point.sales.edit and no stock
// right; lines snapshotted and rounded each; open and reserving; never cancelled. Mira sells on site a
// croissant kept in stock with a recipe of flour, a cappuccino made by its recipe of 20 g of flour, a tea with
// no recipe and cookies kept in stock and sold by weight. See docs/operations/selling/order.md#a-guests-order.

func TestAGuestsOrderIsWrittenWhenTheGuestPays(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	toStock(t, pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_on_site = true WHERE id = $1`, mira)
	exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, is_active, created_at,
		updated_at) SELECT gen_random_uuid(), $1, c.id, v.name, v.unit, v.stored, true, true, now(), now()
		FROM product_categories c, (VALUES ('Tea', 'pcs', false), ('Cookies', 'g', true)) AS v (name, unit, stored)
		WHERE c.org_id = $1`, orgID)
	exec(`UPDATE products SET recipe_yield = 1 WHERE name = 'Cappuccino'`)
	exec(`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		SELECT gen_random_uuid(), c.id, f.id, 20, now(), now()
		FROM products c, products f WHERE c.name = 'Cappuccino' AND f.name = 'flour'`)
	price := func(product, point, amount string) {
		t.Helper()
		exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), p.id, $2, 'external', $3::numeric, '2026-01-01', now(), now()
			FROM products p WHERE p.name = $1`, product, point, amount)
	}
	price("Croissant", mira, "2.60")
	price("Cappuccino", mira, "3.35")
	price("Tea", mira, "2.00")
	price("Cookies", mira, "12.35") // a kilogram
	price("Old cup", mira, "1.00")  // hidden
	// A barista: sales.edit alone, no stock right.
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ola", "point.stock.edit")
	point := uuid(t, mira)
	croissant, cappuccino := productID(t, pool, "Croissant"), productID(t, pool, "Cappuccino")
	tea, cookies, flour := productID(t, pool, "Tea"), productID(t, pool, "Cookies"), productID(t, pool, "flour")

	// The tiles: shown products with an external price here, by category and name, with a recipe or without.
	tiles, err := SaleProducts(ctx, pool, seller, point, now)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range tiles {
		names = append(names, p.Name+" "+p.CategoryName+" "+p.Price+" "+p.BaseUnit)
	}
	want := []string{"Cappuccino Bakery 3.35 pcs", "Cookies Bakery 12.35 g", "Croissant Bakery 2.60 pcs",
		"Tea Bakery 2.00 pcs"}
	if len(names) != len(want) {
		t.Fatalf("tiles = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("tiles = %v, want %v", names, want)
			break
		}
	}
	if got, err := SaleProducts(ctx, pool, seller, uuid(t, soho), now); err != nil || len(got) != 0 {
		t.Errorf("tiles at a point with no prices = %+v %v", got, err)
	}
	for name, who := range map[string]*access.Subject{"sales.view": reader, "stock.edit": keeper} {
		if _, err := SaleProducts(ctx, pool, who, point, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("tiles with %s: %v", name, err)
		}
	}

	d := SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash, Lines: []SaleLineDraft{
		{ProductID: croissant, Quantity: "3", Unit: "pcs"},
		{ProductID: cappuccino, Quantity: "2", Unit: "pcs"},
		{ProductID: cookies, Quantity: "333", Unit: "g"},
		{ProductID: tea, Quantity: "1", Unit: "pcs"},
	}}
	o, err := CreateSaleOrder(ctx, pool, seller, point, d, now)
	if err != nil {
		t.Fatal(err)
	}
	// Paid today and open; 12.35 × 0.333 = 4.11255 is rounded on its own line; the order is the sum.
	if o.Number != 1 || o.Status != OrderOpen || o.Type != OrderTypeOnSite || o.PaymentMethod != PaymentCash ||
		o.Day.Format(time.DateOnly) != "2026-12-27" || o.PaidOn.Format(time.DateOnly) != "2026-12-27" ||
		o.Total != "20.61" || o.CreatedByName != "Tomas" {
		t.Errorf("the order = %+v", o)
	}
	wantLines := []SaleLine{
		{ProductID: croissant, Name: "Croissant", CategoryName: "Bakery", BaseUnit: "pcs", Quantity: "3.0000",
			UnitPrice: "2.60", Total: "7.80"},
		{ProductID: cappuccino, Name: "Cappuccino", CategoryName: "Bakery", BaseUnit: "pcs", Quantity: "2.0000",
			UnitPrice: "3.35", Total: "6.70"},
		{ProductID: cookies, Name: "Cookies", CategoryName: "Bakery", BaseUnit: "g", Quantity: "333.0000",
			UnitPrice: "12.35", Total: "4.11"},
		{ProductID: tea, Name: "Tea", CategoryName: "Bakery", BaseUnit: "pcs", Quantity: "1.0000",
			UnitPrice: "2.00", Total: "2.00"},
	}
	if len(o.Lines) != len(wantLines) {
		t.Fatalf("the lines = %+v", o.Lines)
	}
	for i, w := range wantLines {
		w.ID = o.Lines[i].ID
		if o.Lines[i] != w {
			t.Errorf("line %d = %+v, want %+v", i+1, o.Lines[i], w)
		}
	}
	// What it takes from stock: all of what is kept, none of what is made by its recipe.
	var fromStock []string
	rows, err := pool.Query(ctx, `SELECT from_stock::text FROM order_lines WHERE order_id = $1 ORDER BY position`, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		fromStock = append(fromStock, v)
	}
	rows.Close()
	if len(fromStock) != 4 || fromStock[0] != "3.0000" || fromStock[1] != "0.0000" || fromStock[2] != "333.0000" ||
		fromStock[3] != "0.0000" {
		t.Errorf("from stock = %v", fromStock)
	}

	// It reserves as an open order does: the croissants and the cookies themselves, the cappuccinos' flour,
	// nothing for the tea.
	reserved, err := reservedAt(WithOrderReserve(ctx), db.New(pool), point, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}
	if reserved[croissant].String() != "3" || reserved[cookies].String() != "333" || reserved[flour].String() != "40" ||
		!reserved[tea].IsZero() || !reserved[cappuccino].IsZero() {
		t.Errorf("reserved = %v", reserved)
	}

	// A later change to the card or its price never moves what was sold.
	exec(`UPDATE products SET name = 'Butter croissant' WHERE name = 'Croissant'`)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 'external', 2.90, '2026-12-27', now(), now())`, croissant, mira)
	again, err := readSaleOrder(ctx, db.New(pool), point, o.ID)
	if err != nil || again.Lines[0].Name != "Croissant" || again.Lines[0].UnitPrice != "2.60" || again.Total != "20.61" {
		t.Errorf("after the change = %+v %v", again, err)
	}

	// The number goes on per point and day, one sequence for every type.
	exec(`UPDATE points SET orders_takeaway = true WHERE id = $1`, mira)
	second, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeTakeaway,
		PaymentMethod: PaymentTransfer, Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, now)
	if err != nil || second.Number != 2 || second.Type != OrderTypeTakeaway || second.Total != "2.90" ||
		second.Lines[0].Name != "Butter croissant" {
		t.Errorf("the second order = %+v %v", second, err)
	}

	// Its lines are fixed and it is never cancelled: the orders of stock do not find it.
	if _, err := CancelOrder(ctx, pool, keeper, point, o.ID, true, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("cancelling a guest's order: %v", err)
	}
	if _, err := ChangeOrderLines(ctx, pool, keeper, point, o.ID,
		[]OrderLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("changing a guest's order: %v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1`, o.ID).Scan(&status); err != nil ||
		status != OrderOpen {
		t.Errorf("status = %q %v", status, err)
	}

	// What it refuses.
	exec(`UPDATE points SET orders_takeaway = false WHERE id = $1`, mira)
	for name, c := range map[string]struct {
		change func(*SaleOrderDraft)
		point  string
		want   error
	}{
		"takeaway off":    {func(d *SaleOrderDraft) { d.Type = OrderTypeTakeaway }, mira, ErrSaleOrderType},
		"shipment":        {func(d *SaleOrderDraft) { d.Type = "shipment" }, mira, ErrSaleOrderType},
		"to stock":        {func(d *SaleOrderDraft) { d.Type = "to_stock" }, mira, ErrSaleOrderType},
		"no method":       {func(d *SaleOrderDraft) { d.PaymentMethod = "" }, mira, ErrSalePayment},
		"unknown method":  {func(d *SaleOrderDraft) { d.PaymentMethod = "cheque" }, mira, ErrSalePayment},
		"no line":         {func(d *SaleOrderDraft) { d.Lines = nil }, mira, ErrOrderNoLines},
		"twice":           {func(d *SaleOrderDraft) { d.Lines = append(d.Lines, d.Lines[0]) }, mira, ErrOrderProductTwice},
		"zero":            {func(d *SaleOrderDraft) { d.Lines[0].Quantity = "0" }, mira, ErrOrderQuantity},
		"five decimals":   {func(d *SaleOrderDraft) { d.Lines[0].Quantity = "1.00001" }, mira, ErrOrderQuantity},
		"a unit":          {func(d *SaleOrderDraft) { d.Lines[0].Unit = "l" }, mira, ErrSupplyUnit},
		"hidden":          {func(d *SaleOrderDraft) { d.Lines[0].ProductID = productID(t, pool, "Old cup") }, mira, ErrSaleProduct},
		"not sold":        {func(d *SaleOrderDraft) { d.Lines[0].ProductID = flour }, mira, ErrSaleProduct},
		"Soho takes none": {func(d *SaleOrderDraft) {}, soho, ErrSaleOrderType},
		"card by card":    {func(d *SaleOrderDraft) { d.PaymentMethod = PaymentCard }, mira, nil},
		"unknown product": {func(d *SaleOrderDraft) { d.Lines[0].ProductID = uuid(t, orgID) }, mira, ErrSaleProduct},
	} {
		d := SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash,
			Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}
		c.change(&d)
		if _, err := CreateSaleOrder(ctx, pool, seller, uuid(t, c.point), d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
	// A point that takes orders on site but has no price for the product.
	exec(`UPDATE points SET orders_on_site = true WHERE id = $1`, soho)
	if _, err := CreateSaleOrder(ctx, pool, seller, uuid(t, soho), SaleOrderDraft{Type: OrderTypeOnSite,
		PaymentMethod: PaymentCash, Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}},
		now); !errors.Is(err, ErrSaleProduct) {
		t.Errorf("no price at the point: %v", err)
	}
	// Without sales.edit nothing is written.
	for name, who := range map[string]*access.Subject{"sales.view": reader, "stock.edit": keeper} {
		if _, err := CreateSaleOrder(ctx, pool, who, point, d, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("writing with %s: %v", name, err)
		}
	}
}

// Discounts on a guest's order (#1118): one of the shown list per line, or one on the whole order in place of
// them; a percentage or a sum, never below zero; a sum on the whole order spread by the lines' totals, the last
// line taking the rest. See docs/operations/discounts/directory.md#what-an-entry-carries.
func TestDiscountsOnAGuestsOrder(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_on_site = true WHERE id = $1`, mira)
	exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, is_active, created_at,
		updated_at) SELECT gen_random_uuid(), $1, c.id, 'Cookies', 'g', true, true, true, now(), now()
		FROM product_categories c WHERE c.org_id = $1`, orgID)
	for product, amount := range map[string]string{"Croissant": "2.60", "Cappuccino": "3.35", "Cookies": "12.35"} {
		exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), p.id, $2, 'external', $3::numeric, '2026-01-01', now(), now()
			FROM products p WHERE p.name = $1`, product, mira, amount)
	}
	discount := func(name, kind, value string, active bool) pgtype.UUID {
		t.Helper()
		var id pgtype.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO discounts (id, org_id, name, kind, value, is_active, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4::numeric, $5, now(), now()) RETURNING id`,
			orgID, name, kind, value, active).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	staff := discount("Staff 10%", discounts.KindPercent, "10", true)
	five := discount("Five off", discounts.KindAmount, "5", true)
	big := discount("Big", discounts.KindAmount, "100", true)
	old := discount("Old", discounts.KindPercent, "50", false)
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view")
	point := uuid(t, mira)
	croissant, cappuccino, cookies := productID(t, pool, "Croissant"), productID(t, pool, "Cappuccino"),
		productID(t, pool, "Cookies")

	// The list the till chooses from: shown ones, by name.
	list, err := SaleDiscounts(ctx, pool, seller, point, now)
	if err != nil || len(list) != 3 || list[0].Name != "Big" || list[1].Name != "Five off" ||
		list[2].Name != "Staff 10%" || list[2].Kind != discounts.KindPercent || list[2].Value != "10.00" ||
		list[1].Kind != discounts.KindAmount || list[1].Value != "5.00" {
		t.Errorf("the discounts = %+v %v", list, err)
	}
	if _, err := SaleDiscounts(ctx, pool, reader, point, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the discounts with sales.view: %v", err)
	}

	write := func(whole pgtype.UUID, lines ...SaleLineDraft) SaleOrder {
		t.Helper()
		o, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite,
			PaymentMethod: PaymentCard, Lines: lines, DiscountID: whole}, now)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	type got struct{ off, total, name string }
	check := func(what string, o SaleOrder, total string, want ...got) {
		t.Helper()
		if o.Total != total || len(o.Lines) != len(want) {
			t.Errorf("%s: total %s, lines %+v; want %s", what, o.Total, o.Lines, total)
			return
		}
		for i, w := range want {
			l := o.Lines[i]
			if l.DiscountAmount != w.off || l.Total != w.total || l.DiscountName != w.name ||
				l.DiscountID.Valid != (w.name != "") {
				t.Errorf("%s: line %d = %+v, want %+v", what, i+1, l, w)
			}
		}
	}
	none := pgtype.UUID{}
	// On a line: 10% of 7.80 is 0.78; of 12.35 × 0.333 = 4.11255 it is 0.41, and 4.11255 − 0.41 rounds to 3.70.
	check("a percentage on lines", write(none,
		SaleLineDraft{ProductID: croissant, Quantity: "3", Unit: "pcs", DiscountID: staff},
		SaleLineDraft{ProductID: cappuccino, Quantity: "2", Unit: "pcs"},
		SaleLineDraft{ProductID: cookies, Quantity: "333", Unit: "g", DiscountID: staff}),
		"17.42", got{"0.78", "7.02", "Staff 10%"}, got{"", "6.70", ""}, got{"0.41", "3.70", "Staff 10%"})
	// A sum is taken off a line, never below zero.
	check("a sum on a line", write(none, SaleLineDraft{ProductID: cappuccino, Quantity: "1", Unit: "pcs", DiscountID: five}),
		"0.00", got{"3.35", "0.00", "Five off"})
	// On the whole order, in place of the lines' own: a sum of 5 over 7.80, 6.70 and 4.11 (18.61) is 2.10 and 1.80,
	// the last line taking the rest, 1.10.
	check("a sum on the order", write(five,
		SaleLineDraft{ProductID: croissant, Quantity: "3", Unit: "pcs", DiscountID: staff},
		SaleLineDraft{ProductID: cappuccino, Quantity: "2", Unit: "pcs"},
		SaleLineDraft{ProductID: cookies, Quantity: "333", Unit: "g"}),
		"13.61", got{"2.10", "5.70", "Five off"}, got{"1.80", "4.90", "Five off"}, got{"1.10", "3.01", "Five off"})
	// A percentage on the whole order goes to every line.
	check("a percentage on the order", write(staff,
		SaleLineDraft{ProductID: croissant, Quantity: "3", Unit: "pcs"},
		SaleLineDraft{ProductID: cappuccino, Quantity: "2", Unit: "pcs"},
		SaleLineDraft{ProductID: cookies, Quantity: "333", Unit: "g"}),
		"16.75", got{"0.78", "7.02", "Staff 10%"}, got{"0.67", "6.03", "Staff 10%"}, got{"0.41", "3.70", "Staff 10%"})
	// A sum above the order takes every line to zero, and no further.
	check("a sum above the order", write(big,
		SaleLineDraft{ProductID: croissant, Quantity: "3", Unit: "pcs"},
		SaleLineDraft{ProductID: cookies, Quantity: "333", Unit: "g"}),
		"0.00", got{"7.80", "0.00", "Big"}, got{"4.11", "0.00", "Big"})

	// A later change of the list moves nothing already sold.
	first := write(none, SaleLineDraft{ProductID: croissant, Quantity: "1", Unit: "pcs", DiscountID: staff})
	exec(`UPDATE discounts SET name = 'Team', value = 20 WHERE id = $1`, staff)
	again, err := readSaleOrder(ctx, db.New(pool), point, first.ID)
	if err != nil || again.Lines[0].DiscountName != "Staff 10%" || again.Lines[0].DiscountAmount != "0.26" ||
		again.Lines[0].Total != "2.34" {
		t.Errorf("after the list changed = %+v %v", again.Lines, err)
	}

	// A hidden or unknown discount is refused, on a line and on the whole order.
	for name, c := range map[string]struct {
		line, whole pgtype.UUID
	}{
		"hidden on a line":     {old, none},
		"unknown on a line":    {uuid(t, orgID), none},
		"hidden on the order":  {none, old},
		"unknown on the order": {none, uuid(t, orgID)},
	} {
		_, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash,
			Lines:      []SaleLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs", DiscountID: c.line}},
			DiscountID: c.whole}, now)
		if !errors.Is(err, ErrSaleDiscount) {
			t.Errorf("%s: error %v, want %v", name, err, ErrSaleDiscount)
		}
	}
}
