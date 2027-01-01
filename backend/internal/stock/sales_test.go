package stock

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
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
			UnitPrice: "2.60", Total: "7.80", FromStock: "3.0000"},
		{ProductID: cappuccino, Name: "Cappuccino", CategoryName: "Bakery", BaseUnit: "pcs", Quantity: "2.0000",
			UnitPrice: "3.35", Total: "6.70", FromStock: "0.0000"},
		{ProductID: cookies, Name: "Cookies", CategoryName: "Bakery", BaseUnit: "g", Quantity: "333.0000",
			UnitPrice: "12.35", Total: "4.11", FromStock: "333.0000"},
		{ProductID: tea, Name: "Tea", CategoryName: "Bakery", BaseUnit: "pcs", Quantity: "1.0000",
			UnitPrice: "2.00", Total: "2.00", FromStock: "0.0000"},
	}
	if len(o.Lines) != len(wantLines) {
		t.Fatalf("the lines = %+v", o.Lines)
	}
	for i, w := range wantLines {
		w.ID, w.Refunded = o.Lines[i].ID, "0.0000"
		if o.Lines[i] != w {
			t.Errorf("line %d = %+v, want %+v", i+1, o.Lines[i], w)
		}
	}
	// Nothing writes the part from stock nor the method and day of payment in their old columns any more (#1367).
	if n := countRows(t, pool, `SELECT count(*) FROM order_lines WHERE from_stock IS NOT NULL`) + countRows(t, pool,
		`SELECT count(*) FROM orders WHERE paid_on IS NOT NULL OR payment_method IS NOT NULL`); n != 0 {
		t.Errorf("%d rows of the old columns written", n)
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

// Tags and a comment on a guest's order (#1119): shown tags of the list and a comment of up to 500 characters,
// when it is written and at any time after, a completed order too; a hidden tag stays where it was put; nothing
// else moves. See docs/operations/selling/tags.md.
func TestTagsAndACommentOnAGuestsOrder(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_on_site = true WHERE id = $1`, mira)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $1, 'external', 2.60, '2026-01-01', now(), now() FROM products p
		WHERE p.name = 'Croissant'`, mira)
	tag := func(name string, active bool) pgtype.UUID {
		t.Helper()
		var id pgtype.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO tags (id, org_id, name, is_active, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, now(), now()) RETURNING id`, orgID, name, active).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	staff, instagram, old := tag("Staff", true), tag("instagram", true), tag("Old", false)
	var tenOff pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO discounts (id, org_id, name, kind, value, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Ten', 'percent', 10, true, now(), now()) RETURNING id`, orgID).Scan(&tenOff); err != nil {
		t.Fatal(err)
	}
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view")
	point := uuid(t, mira)
	croissant := productID(t, pool, "Croissant")

	// The list the till chooses from: shown ones, by name in any letter case.
	list, err := SaleTags(ctx, pool, seller, point, now)
	if err != nil || len(list) != 2 || list[0].Name != "instagram" || list[1].Name != "Staff" {
		t.Errorf("the tags = %+v %v", list, err)
	}
	if _, err := SaleTags(ctx, pool, reader, point, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the tags with sales.view: %v", err)
	}

	lines := []SaleLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}}
	o, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash,
		Lines: lines, TagIDs: []pgtype.UUID{staff, instagram, staff}, Comment: "No sugar", DiscountID: tenOff}, now)
	if err != nil {
		t.Fatal(err)
	}
	names := func(o SaleOrder) string {
		var out []string
		for _, t := range o.Tags {
			out = append(out, t.Name)
		}
		return strings.Join(out, ",")
	}
	if names(o) != "instagram,Staff" || o.Comment != "No sugar" || o.Total != "4.68" || o.Lines[0].DiscountAmount != "0.52" {
		t.Errorf("the order = %+v", o)
	}
	for name, d := range map[string]SaleOrderDraft{
		"a hidden tag":   {TagIDs: []pgtype.UUID{old}},
		"an unknown tag": {TagIDs: []pgtype.UUID{uuid(t, orgID)}},
		"a long comment": {Comment: strings.Repeat("ж", 501)},
	} {
		d.Type, d.PaymentMethod, d.Lines = OrderTypeOnSite, PaymentCash, lines
		want := ErrSaleTag
		if d.Comment != "" {
			want = ErrSaleComment
		}
		if _, err := CreateSaleOrder(ctx, pool, seller, point, d, now); !errors.Is(err, want) {
			t.Errorf("%s: error %v, want %v", name, err, want)
		}
	}

	// Changed at any time, a completed order too: a tag hidden since stays on it, a hidden one it does not carry
	// is refused; the price does not move.
	exec(`UPDATE orders SET status = 'completed', completed_at = now(), completed_on = '2026-12-27' WHERE id = $1`, o.ID)
	stockState := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM stock_movements)::text || '|' ||
			coalesce((SELECT string_agg(id::text || ':' || quantity::text, ',' ORDER BY id) FROM stock_balances), '')`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	stockBefore := stockState()
	exec(`UPDATE tags SET is_active = false WHERE id = $1`, instagram)
	if _, err := ChangeSaleOrderTags(ctx, pool, seller, point, o.ID, []pgtype.UUID{instagram, old}, "", now); !errors.Is(err, ErrSaleTag) {
		t.Errorf("a hidden tag it does not carry: %v", err)
	}
	if _, err := ChangeSaleOrderTags(ctx, pool, seller, point, o.ID, nil, strings.Repeat("a", 501), now); !errors.Is(err, ErrSaleComment) {
		t.Errorf("a long comment: %v", err)
	}
	changed, err := ChangeSaleOrderTags(ctx, pool, seller, point, o.ID, []pgtype.UUID{instagram}, strings.Repeat("ж", 500), now)
	if err != nil || names(changed) != "instagram" || changed.Comment != strings.Repeat("ж", 500) || changed.Total != "4.68" ||
		changed.Status != OrderCompleted || changed.Lines[0].Total != "4.68" || changed.Lines[0].DiscountName != "Ten" ||
		changed.Lines[0].DiscountAmount != "0.52" || changed.Lines[0].UnitPrice != "2.60" {
		t.Errorf("changed = %+v %v", changed, err)
	}
	if got := stockState(); got != stockBefore {
		t.Errorf("the stock moved: %s, was %s", got, stockBefore)
	}
	// Renaming shows on past orders too; taking every tag off and the comment away leaves none.
	exec(`UPDATE tags SET name = 'Insta' WHERE id = $1`, instagram)
	if again, err := readSaleOrder(ctx, db.New(pool), point, o.ID); err != nil || names(again) != "Insta" {
		t.Errorf("after the rename = %+v %v", again.Tags, err)
	}
	if cleared, err := ChangeSaleOrderTags(ctx, pool, seller, point, o.ID, nil, "", now); err != nil || len(cleared.Tags) != 0 ||
		cleared.Comment != "" {
		t.Errorf("cleared = %+v %v", cleared, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'changeSaleOrderTags'`); n != 2 {
		t.Errorf("recorded changes = %d, want 2", n)
	}
	// Without sales.edit, or of an order that is not a guest's here, nothing changes.
	if _, err := ChangeSaleOrderTags(ctx, pool, reader, point, o.ID, nil, "", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with sales.view: %v", err)
	}
	if _, err := ChangeSaleOrderTags(ctx, pool, seller, uuid(t, soho), o.ID, nil, "", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("at another point: %v", err)
	}
}

// Completing a guest's order (#1120): asking nothing and refused by nothing the stock says; a product kept in
// stock leaves itself, one that is not runs its recipe, one without a recipe takes nothing; the consumables of
// its type at that moment leave; its cost stands on that day. See
// docs/operations/selling/order.md#completing-an-order.
func TestAGuestsOrderIsCompletedWhateverTheStockSays(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithConsumables(plain)
	q := db.New(pool)
	toStock(t, pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_on_site = true, orders_takeaway = true WHERE id = $1`, mira)
	card := func(name, unit string, stored, sold, consumable bool) pgtype.UUID {
		t.Helper()
		var id pgtype.UUID
		if err := pool.QueryRow(plain, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored,
			is_sold, is_consumable, created_at, updated_at)
			SELECT gen_random_uuid(), $1, c.id, $2, $3, $4, $5, $6, now(), now()
			FROM product_categories c WHERE c.org_id = $1 AND c.name = 'Bakery' RETURNING id`,
			orgID, name, unit, stored, sold, consumable).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	tea := card("Tea", "pcs", false, true, false)
	napkin, cup := card("Napkin", "pcs", false, false, true), card("Cup", "pcs", false, false, true)
	exec(`UPDATE products SET recipe_yield = 1 WHERE name = 'Cappuccino'`)
	exec(`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		SELECT gen_random_uuid(), c.id, f.id, 20, now(), now()
		FROM products c, products f WHERE c.name = 'Cappuccino' AND f.name = 'flour'`)
	croissant, cappuccino, flour := productID(t, pool, "Croissant"), productID(t, pool, "Cappuccino"),
		productID(t, pool, "flour")
	for _, p := range []pgtype.UUID{croissant, cappuccino, tea} {
		exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'external', 3.00, '2026-01-01', now(), now())`, p, mira)
	}
	goesWith := func(product pgtype.UUID, orderType string, consumable pgtype.UUID) {
		t.Helper()
		exec(`INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, $3, 1, now(), now())`, product, orderType, consumable)
	}
	goesWith(croissant, catalogue.OrderOnSite, napkin)
	goesWith(cappuccino, catalogue.OrderTakeaway, cup)
	point := uuid(t, mira)
	for _, s := range []struct {
		product    pgtype.UUID
		qty, price string
	}{{croissant, "2", "0.50"}, {flour, "1000", "0.002"}} {
		if _, err := Put(plain, q, Move{PointID: point, ProductID: s.product, Type: MoveSupply, Day: day("2026-12-26")},
			dec(s.qty), dec(s.price), nil, now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	balance := func(product pgtype.UUID) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(plain, `SELECT COALESCE(sum(quantity), 0)::text FROM stock_balances
			WHERE point_id = $1 AND product_id = $2`, point, product).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view")

	o, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash,
		Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "3", Unit: "pcs"},
			{ProductID: cappuccino, Quantity: "2", Unit: "pcs"}, {ProductID: tea, Quantity: "1", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	// While in progress its type changes, and the consumables follow it.
	if _, err := ChangeSaleOrderType(ctx, pool, reader, point, o.ID, OrderTypeTakeaway, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a change with sales.view: %v", err)
	}
	changed, err := ChangeSaleOrderType(ctx, pool, seller, point, o.ID, OrderTypeTakeaway, now)
	if err != nil || changed.Type != OrderTypeTakeaway || changed.Total != "18.00" {
		t.Fatalf("changed = %+v %v", changed, err)
	}
	if _, err := CompleteSaleOrder(ctx, pool, reader, point, o.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("completing with sales.view: %v", err)
	}
	done, err := CompleteSaleOrder(ctx, pool, seller, point, o.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != OrderCompleted || done.CompletedOn == nil || done.CompletedOn.Format(time.DateOnly) != "2026-12-27" ||
		done.CompletedAt == nil || done.PaidOn.Format(time.DateOnly) != "2026-12-27" || done.Total != "18.00" {
		t.Errorf("done = %+v", done)
	}
	// The croissants leave themselves and go below zero; the cappuccinos' flour leaves; the tea takes nothing; the
	// takeaway cups leave, below zero, and no napkin.
	for name, c := range map[string]struct {
		product pgtype.UUID
		want    string
	}{
		"croissant": {croissant, "-1.0000"}, "flour": {flour, "960.0000"}, "tea": {tea, "0"},
		"cup": {cup, "-2.0000"}, "napkin": {napkin, "0"},
	} {
		if got := balance(c.product); got != c.want {
			t.Errorf("%s: balance %s, want %s", name, got, c.want)
		}
	}
	var moves string
	if err := pool.QueryRow(plain, `SELECT string_agg(type || ':' || quantity::text || ':' || occurred_on::text, ','
		ORDER BY type, quantity) FROM stock_movements WHERE order_id = $1`, o.ID).Scan(&moves); err != nil {
		t.Fatal(err)
	}
	if moves != "consumable:-2.0000:2026-12-27,sale:-40.0000:2026-12-27,sale:-3.0000:2026-12-27" {
		t.Errorf("the movements = %s", moves)
	}
	// Its reserve is gone with it.
	reserved, err := reservedAt(WithOrderReserve(ctx), q, point, pgtype.UUID{})
	if err != nil || !reserved[croissant].IsZero() || !reserved[flour].IsZero() {
		t.Errorf("reserved after completion = %v %v", reserved, err)
	}
	// A completed order is not completed again and keeps its type.
	if _, err := CompleteSaleOrder(ctx, pool, seller, point, o.ID, now); !errors.Is(err, ErrSaleOrderNotOpen) {
		t.Errorf("completed twice: %v", err)
	}
	if _, err := ChangeSaleOrderType(ctx, pool, seller, point, o.ID, OrderTypeOnSite, now); !errors.Is(err, ErrSaleOrderNotOpen) {
		t.Errorf("the type of a completed order: %v", err)
	}

	// Paid and completed: written and completed in one act, the napkin of on site leaving.
	both, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCard,
		Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}, Complete: true}, now)
	if err != nil || both.Status != OrderCompleted || both.CompletedOn == nil || both.Number != 2 {
		t.Errorf("paid and completed = %+v %v", both, err)
	}
	if got := balance(napkin); got != "-1.0000" {
		t.Errorf("napkin after paid and completed = %s", got)
	}
	if got := balance(croissant); got != "-2.0000" {
		t.Errorf("croissant after paid and completed = %s", got)
	}

	// The order paid and completed in one act is recorded once, created as it stands at the end, and completed without a
	// method of its own: that is in its payment (#1367).
	var after string
	if err := pool.QueryRow(plain, `SELECT (payload->'after'->('orders/' || $1::uuid::text)->>'status') || ':' ||
		(payload->'after'->('orders/' || $1::uuid::text) ? 'payment_method')::text || ':' ||
		(NOT COALESCE(payload->'before' ? ('orders/' || $1::uuid::text), false))::text
		FROM audit_records WHERE action = 'createSaleOrder' AND target_id = $1::uuid`, both.ID).Scan(&after); err != nil {
		t.Errorf("the audit record of paid and completed: %v", err)
	} else if after != "completed:false:true" {
		t.Errorf("the audit record of paid and completed = %s", after)
	}

	// Paid one day and completed the next: the cost stands on the day of completion, the payment on its own day.
	late, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash,
		Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	next := now.Add(24 * time.Hour)
	lateDone, err := CompleteSaleOrder(ctx, pool, seller, point, late.ID, next)
	if err != nil || lateDone.CompletedOn == nil || lateDone.CompletedOn.Format(time.DateOnly) != "2026-12-28" ||
		lateDone.PaidOn.Format(time.DateOnly) != "2026-12-27" || !lateDone.PaidAt.Equal(now) || lateDone.Total != "3.00" {
		t.Errorf("completed the next day = %+v %v", lateDone, err)
	}
	var lateMoves string
	if err := pool.QueryRow(plain, `SELECT string_agg(type || ':' || occurred_on::text, ',' ORDER BY type)
		FROM stock_movements WHERE order_id = $1`, late.ID).Scan(&lateMoves); err != nil ||
		lateMoves != "consumable:2026-12-28,sale:2026-12-28" {
		t.Errorf("the movements of the next day = %s %v", lateMoves, err)
	}

	// A type the point does not work with is refused; an order elsewhere is not found.
	open, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash,
		Lines: []SaleLineDraft{{ProductID: tea, Quantity: "1", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE points SET orders_takeaway = false WHERE id = $1`, mira)
	if _, err := ChangeSaleOrderType(ctx, pool, seller, point, open.ID, OrderTypeTakeaway, now); !errors.Is(err, ErrSaleOrderType) {
		t.Errorf("a type the point does not work with: %v", err)
	}
	if _, err := CompleteSaleOrder(ctx, pool, seller, uuid(t, soho), open.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("completing at another point: %v", err)
	}
}

// What the Sales screens read (#1121): the orders in progress, the oldest first, and an order with everything it
// carries — its refunds with who, when and why, how far it is refunded and whether anything is left. With
// point.sales.view; no cost. See docs/web/sales.md#in-progress and #an-order.
func TestWhatTheSalesScreensRead(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_on_site = true, orders_takeaway = true WHERE id = $1`, mira)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $1, 'external', 2.60, '2026-01-01', now(), now() FROM products p
		WHERE p.name IN ('Croissant', 'Cappuccino')`, mira)
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ola", "point.stock.view", "point.prices.view")
	point := uuid(t, mira)
	croissant, cappuccino := productID(t, pool, "Croissant"), productID(t, pool, "Cappuccino")
	write := func(at time.Time, kind string, complete bool, comment string) SaleOrder {
		t.Helper()
		o, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: kind, PaymentMethod: PaymentCash,
			Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"},
				{ProductID: cappuccino, Quantity: "1", Unit: "pcs"}}, Complete: complete, Comment: comment}, at)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	yesterday := write(now.Add(-24*time.Hour), OrderTypeTakeaway, false, "From yesterday")
	today := write(now, OrderTypeOnSite, false, "")
	done := write(now, OrderTypeOnSite, true, "")

	var regular pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO tags (id, org_id, name, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Regular', true, now(), now()) RETURNING id`, orgID).Scan(&regular); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeSaleOrderTags(ctx, pool, seller, point, today.ID, []pgtype.UUID{regular}, "No sugar", now); err != nil {
		t.Fatal(err)
	}
	// In progress: the oldest first, an earlier day before all; the completed one is not there.
	list, err := SaleOrders(ctx, pool, reader, point, now)
	if err == nil && len(list) == 2 && (list[0].Number != 1 || list[1].Number != 1 || list[0].CreatedAt.IsZero() ||
		len(list[1].Tags) != 1 || list[1].Tags[0].Name != "Regular" || list[1].Comment != "No sugar") {
		t.Errorf("the cards = %+v", list)
	}
	if err != nil || len(list) != 2 || list[0].ID != yesterday.ID || list[0].Day.Format(time.DateOnly) != "2026-12-26" ||
		list[0].Comment != "From yesterday" || list[0].Type != OrderTypeTakeaway || len(list[0].Lines) != 2 ||
		list[0].Lines[0].Quantity != "2.0000" || list[1].ID != today.ID {
		t.Errorf("in progress = %+v %v", list, err)
	}
	for name, who := range map[string]*access.Subject{"stock.view": keeper} {
		if _, err := SaleOrders(ctx, pool, who, point, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("in progress with %s: %v", name, err)
		}
		if _, err := ReadSaleOrder(ctx, pool, who, point, done.ID, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("an order with %s: %v", name, err)
		}
	}

	// A completed order with nothing given back: something is left to refund; an order in progress has nothing to refund.
	o, err := ReadSaleOrder(ctx, pool, reader, point, done.ID, now)
	if err != nil || o.Status != OrderCompleted || o.Refunded != "" || !o.Refundable || o.BringsNow != "7.80" ||
		o.Total != "7.80" || len(o.Refunds) != 0 || o.CreatedByName != "Tomas" || o.PaymentMethod != PaymentCash {
		t.Errorf("the completed order = %+v %v", o, err)
	}
	if o, err := ReadSaleOrder(ctx, pool, reader, point, today.ID, now); err != nil || o.Refundable || o.BringsNow != "7.80" {
		t.Errorf("the order in progress = %+v %v", o, err)
	}

	// A refund of one croissant, with a reason and who made it as the audit log records the write.
	refund := func(line SaleLine, quantity, total, reason string) {
		t.Helper()
		var id pgtype.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO order_lines (id, order_id, position, product_id, quantity, name,
			unit_price, total, is_refund, original_line_id, refunded_on, refund_reason, created_at)
			VALUES (gen_random_uuid(), $1, 99, $2, $3::numeric, $4, 2.60, $5::numeric, true, $6, '2026-12-27',
				NULLIF($7, ''), now()) RETURNING id`, done.ID, line.ProductID, quantity, line.Name, total, line.ID,
			reason).Scan(&id); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO audit_records (id, occurred_at, org_id, user_id, action, target_type, target_id, payload)
			VALUES (gen_random_uuid(), now(), $1, $2, 'refundOrder', 'orders', $3,
				jsonb_build_object('after', jsonb_build_object('order_lines/' || $4::uuid::text, '{}'::jsonb)))`,
			orgID, "00000000-0000-0000-0000-0000000000fa", done.ID, id)
	}
	croissantLine, cappuccinoLine := done.Lines[0], done.Lines[1]
	refund(croissantLine, "1", "2.60", "Dropped it")
	o, err = ReadSaleOrder(ctx, pool, reader, point, done.ID, now)
	// Netted: one croissant left at 2.60; the stored total stays what was sold.
	if err != nil || o.Refunded != RefundedPartly || !o.Refundable || o.BringsNow != "5.20" || o.Total != "7.80" ||
		len(o.Lines) != 2 || o.Lines[0].Refunded != "1.0000" || o.Lines[0].Quantity != "1.0000" ||
		o.Lines[0].Total != "2.60" || o.Lines[1].Refunded != "0.0000" || o.Lines[1].Total != "2.60" || len(o.Refunds) != 1 {
		t.Fatalf("partly refunded = %+v %v", o, err)
	}
	if f := o.Refunds[0]; f.Reason != "Dropped it" || f.RefundedByName != "Tomas" || f.Quantity != "1.0000" ||
		f.Total != "2.60" || f.LineID != done.Lines[0].ID || f.Day.Format(time.DateOnly) != "2026-12-27" || f.BackInStock {
		t.Errorf("the refund = %+v", f)
	}
	// The rest given back: refunded whole, nothing left.
	refund(croissantLine, "1", "2.60", "")
	refund(cappuccinoLine, "1", "2.60", "")
	o, err = ReadSaleOrder(ctx, pool, reader, point, done.ID, now)
	if err != nil || o.Refunded != RefundedWhole || o.Refundable || o.BringsNow != "0.00" || len(o.Refunds) != 3 ||
		o.Refunds[1].Reason != "" || len(o.Lines) != 0 || o.Total != "7.80" {
		t.Errorf("refunded whole = %+v %v", o, err)
	}
}

// Refunding a guest's order (#1123): a completed one, by line and quantity until nothing is left, with a reason;
// the rows copy the name, the price and the discount; back in stock only what is kept there. See
// docs/operations/selling/refunds.md.
func TestRefundingAGuestsOrder(t *testing.T) {
	pool := fixture(t)
	ctx := WithConsumables(context.Background())
	q := db.New(pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_on_site = true WHERE id = $1`, mira)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $1, 'external', CASE WHEN p.name = 'Croissant' THEN 2.60 ELSE 3.00 END,
			'2026-01-01', now(), now() FROM products p WHERE p.name IN ('Croissant', 'Cappuccino')`, mira)
	var ten pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO discounts (id, org_id, name, kind, value, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Ten', 'percent', 10, true, now(), now()) RETURNING id`, orgID).Scan(&ten); err != nil {
		t.Fatal(err)
	}
	point := uuid(t, mira)
	croissant, cappuccino := productID(t, pool, "Croissant"), productID(t, pool, "Cappuccino")
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-26")},
		dec("10"), dec("0.50"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	// A napkin goes with each croissant on site: it leaves with the order and never comes back.
	var napkin pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold,
		is_consumable, created_at, updated_at) SELECT gen_random_uuid(), $1, c.id, 'Napkin', 'pcs', false, false, true,
		now(), now() FROM product_categories c WHERE c.org_id = $1 RETURNING id`, orgID).Scan(&napkin); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'on_site', $2, 1, now(), now())`, croissant, napkin)
	napkins := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(quantity), 0)::text FROM stock_balances
			WHERE point_id = $1 AND product_id = $2`, point, napkin).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view")
	// Three croissants at 2.60 less 10%: 7.02, of which 0.78 off; a cappuccino at 3.00.
	o, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash,
		Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "3", Unit: "pcs", DiscountID: ten},
			{ProductID: cappuccino, Quantity: "1", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	croissantLine, cappuccinoLine := o.Lines[0].ID, o.Lines[1].ID
	one := SaleRefundDraft{Lines: []SaleRefundLineDraft{{LineID: croissantLine, Quantity: "1", Unit: "pcs", BackInStock: true}},
		Method: PaymentCash, Reason: "Dropped it"}
	if _, err := RefundSaleOrder(ctx, pool, seller, point, o.ID, one, now); !errors.Is(err, ErrOrderNotCompleted) {
		t.Errorf("refunding an order in progress: %v", err)
	}
	if _, err := CompleteSaleOrder(ctx, pool, seller, point, o.ID, now); err != nil {
		t.Fatal(err)
	}
	balance := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(quantity), 0)::text FROM stock_balances
			WHERE point_id = $1 AND product_id = $2`, point, croissant).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := balance(); got != "7.0000" {
		t.Fatalf("croissants after the sale = %s", got)
	}
	if got := napkins(); got != "-3.0000" {
		t.Fatalf("napkins after the sale = %s", got)
	}

	// What the order took is what left, whatever the card says since: the cappuccino never left as itself.
	if _, err := pool.Exec(ctx, `UPDATE products SET is_stored = true WHERE id = $1`, cappuccino); err != nil {
		t.Fatal(err)
	}
	// What it refuses.
	for name, c := range map[string]struct {
		d    SaleRefundDraft
		want error
	}{
		"nothing":        {SaleRefundDraft{Method: PaymentCash}, ErrRefund},
		"not its line":   {SaleRefundDraft{Method: PaymentCash, Lines: []SaleRefundLineDraft{{LineID: uuid(t, orgID), Quantity: "1", Unit: "pcs"}}}, ErrRefund},
		"above the line": {SaleRefundDraft{Method: PaymentCash, Lines: []SaleRefundLineDraft{{LineID: croissantLine, Quantity: "4", Unit: "pcs"}}}, ErrRefund},
		"a line twice":   {SaleRefundDraft{Method: PaymentCash, Lines: []SaleRefundLineDraft{{LineID: croissantLine, Quantity: "1", Unit: "pcs"}, {LineID: croissantLine, Quantity: "1", Unit: "pcs"}}}, ErrRefund},
		"not kept back":  {SaleRefundDraft{Method: PaymentCash, Lines: []SaleRefundLineDraft{{LineID: cappuccinoLine, Quantity: "1", Unit: "pcs", BackInStock: true}}}, ErrRefund},
		"a long reason":  {SaleRefundDraft{Lines: one.Lines, Reason: strings.Repeat("ж", 301)}, ErrRefundReason},
		"no method":      {SaleRefundDraft{Lines: one.Lines}, ErrRefundMethod},
		"by cheque":      {SaleRefundDraft{Lines: one.Lines, Method: "cheque"}, ErrRefundMethod},
		"zero":           {SaleRefundDraft{Method: PaymentCash, Lines: []SaleRefundLineDraft{{LineID: croissantLine, Quantity: "0", Unit: "pcs"}}}, ErrRefund},
	} {
		if _, err := RefundSaleOrder(ctx, pool, seller, point, o.ID, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
	if _, err := RefundSaleOrder(ctx, pool, reader, point, o.ID, one, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with sales.view: %v", err)
	}

	// One croissant back in stock: its share of the line, 2.34, and of the discount, 0.26.
	got, err := RefundSaleOrder(ctx, pool, seller, point, o.ID, one, now)
	if err != nil || got.Refunded != RefundedPartly || got.BringsNow != "7.68" || len(got.Refunds) != 1 {
		t.Fatalf("one refunded = %+v %v", got, err)
	}
	if f := got.Refunds[0]; f.Total != "2.34" || f.Reason != "Dropped it" || !f.BackInStock || f.Name != "Croissant" ||
		f.RefundedByName != "Tomas" {
		t.Errorf("the refund = %+v", f)
	}
	if got := balance(); got != "8.0000" {
		t.Errorf("croissants after one came back = %s", got)
	}
	var row string
	if err := pool.QueryRow(ctx, `SELECT name || '|' || category_name || '|' || unit_price::text || '|' || discount_name || '|' ||
		discount_amount::text FROM order_lines WHERE order_id = $1 AND is_refund`, o.ID).Scan(&row); err != nil ||
		row != "Croissant|Bakery|2.60|Ten|0.26" {
		t.Errorf("the refund row = %s %v", row, err)
	}

	// The rest, lost: the last part of the line takes what is left of its sum and discount; nothing comes back.
	got, err = RefundSaleOrder(ctx, pool, seller, point, o.ID, SaleRefundDraft{Method: PaymentCash, Lines: []SaleRefundLineDraft{
		{LineID: croissantLine, Quantity: "2", Unit: "pcs"}, {LineID: cappuccinoLine, Quantity: "1", Unit: "pcs"}}},
		now.Add(time.Minute))
	if err != nil || got.Refunded != RefundedWhole || got.BringsNow != "0.00" || got.Refundable || len(got.Refunds) != 3 {
		t.Fatalf("refunded whole = %+v %v", got, err)
	}
	// The rows of one refund share its time: read them by their line.
	for _, f := range got.Refunds[1:] {
		want := "4.68"
		if f.LineID == cappuccinoLine {
			want = "3.00"
		}
		if f.Total != want || f.Reason != "" || f.RefundedByName != "Tomas" {
			t.Errorf("the rest = %+v", got.Refunds)
		}
	}
	var off string
	if err := pool.QueryRow(ctx, `SELECT sum(discount_amount)::text FROM order_lines WHERE order_id = $1 AND is_refund`,
		o.ID).Scan(&off); err != nil || off != "0.78" {
		t.Errorf("the discount given back = %s %v", off, err)
	}
	if got := balance(); got != "8.0000" {
		t.Errorf("lost goods came back: %s", got)
	}
	// Consumables never come back; a cappuccino's row has no back in stock at all.
	if got := napkins(); got != "-3.0000" {
		t.Errorf("napkins after the refunds = %s", got)
	}
	var cappuccinoBack string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(returned_to_stock::text, 'null') FROM order_lines
		WHERE original_line_id = $1`, cappuccinoLine).Scan(&cappuccinoBack); err != nil || cappuccinoBack != "null" {
		t.Errorf("the cappuccino's returned_to_stock = %s %v", cappuccinoBack, err)
	}
	if _, err := RefundSaleOrder(ctx, pool, seller, point, o.ID, SaleRefundDraft{Method: PaymentCash, Lines: []SaleRefundLineDraft{
		{LineID: cappuccinoLine, Quantity: "1", Unit: "pcs"}}}, now); !errors.Is(err, ErrRefund) {
		t.Errorf("refunded beyond what is left: %v", err)
	}
}

// A point's day in Sales (#1122): the orders completed on it, the latest first, of the filters; and what the day
// brought — money on the day it was paid, refunds on the day they were made. See docs/web/sales.md#completed.
func TestWhatADayBrought(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_on_site = true, orders_takeaway = true WHERE id = $1`, mira)
	exec(`INSERT INTO products (id, org_id, category_id, name, base_unit, is_sold, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Tea', 'pcs', true, now(), now() FROM product_categories c WHERE c.org_id = $1`, orgID)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $1, 'external', CASE WHEN p.name = 'Croissant' THEN 2.60 ELSE 2.00 END,
			'2026-01-01', now(), now() FROM products p WHERE p.name IN ('Croissant', 'Tea')`, mira)
	var staff pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO tags (id, org_id, name, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Staff', true, now(), now()) RETURNING id`, orgID).Scan(&staff); err != nil {
		t.Fatal(err)
	}
	point := uuid(t, mira)
	croissant, tea := productID(t, pool, "Croissant"), productID(t, pool, "Tea")
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-25")},
		dec("10"), dec("0.50"), nil, now.Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ola", "point.stock.view")
	write := func(at time.Time, kind, payment string, product pgtype.UUID, qty string, tags ...pgtype.UUID) SaleOrder {
		t.Helper()
		o, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: kind, PaymentMethod: payment,
			Lines: []SaleLineDraft{{ProductID: product, Quantity: qty, Unit: "pcs"}}, TagIDs: tags}, at)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	complete := func(o SaleOrder, at time.Time) {
		t.Helper()
		if _, err := CompleteSaleOrder(ctx, pool, seller, point, o.ID, at); err != nil {
			t.Fatal(err)
		}
	}
	yesterday := now.Add(-24 * time.Hour)
	// Yesterday: two croissants by cash, completed yesterday; a tea by card, completed today.
	d := write(yesterday, OrderTypeOnSite, PaymentCash, croissant, "2")
	complete(d, yesterday.Add(time.Minute))
	e := write(yesterday.Add(2*time.Minute), OrderTypeOnSite, PaymentCard, tea, "1")
	// Today: a croissant by cash, two teas to go by card for staff, both completed; a tea by transfer in progress.
	a := write(now, OrderTypeOnSite, PaymentCash, croissant, "1")
	b := write(now, OrderTypeTakeaway, PaymentCard, tea, "2", staff)
	write(now, OrderTypeOnSite, PaymentTransfer, tea, "1")
	complete(a, now)
	complete(b, now.Add(time.Minute))
	complete(e, now.Add(2*time.Minute))
	// Today one of yesterday's croissants is given back.
	if _, err := RefundSaleOrder(ctx, pool, seller, point, d.ID, SaleRefundDraft{Method: PaymentCash, Lines: []SaleRefundLineDraft{
		{LineID: d.Lines[0].ID, Quantity: "1", Unit: "pcs"}}}, now.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	numbers := func(day SaleDay) []int32 {
		out := []int32{}
		for _, o := range day.Orders {
			out = append(out, o.Number)
		}
		return out
	}
	read := func(f SaleDayFilter) SaleDay {
		t.Helper()
		got, err := ReadSaleDay(ctx, pool, reader, point, f, now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// Today: what was completed, the latest first — yesterday's tea included; the tea in progress is in the sums
	// of the day it was paid, and the refund is in today's, though the order was paid yesterday.
	got := read(SaleDayFilter{})
	if got.Day.Format(time.DateOnly) != "2026-12-27" || len(got.Orders) != 3 || got.Orders[0].ID != e.ID ||
		got.Orders[1].ID != b.ID || got.Orders[2].ID != a.ID || got.Sum != "6.00" || got.Count != 3 ||
		got.Cash != "0.00" || got.Card != "4.00" || got.Transfer != "2.00" {
		t.Errorf("today = %v %+v", numbers(got), got)
	}
	// Yesterday: the croissants, and what was paid then.
	y := day("2026-12-26")
	if got := read(SaleDayFilter{Day: &y}); len(got.Orders) != 1 || got.Orders[0].ID != d.ID || got.Sum != "7.20" ||
		got.Count != 2 || got.Cash != "5.20" || got.Card != "2.00" || got.Orders[0].Refunded != RefundedPartly {
		t.Errorf("yesterday = %+v", got)
	}
	// The filters narrow the list and the sums alike.
	if got := read(SaleDayFilter{Payment: PaymentCard}); len(got.Orders) != 2 || got.Sum != "4.00" || got.Count != 1 ||
		got.Cash != "0.00" {
		t.Errorf("by card = %v %+v", numbers(got), got)
	}
	if got := read(SaleDayFilter{TagID: staff}); len(got.Orders) != 1 || got.Orders[0].ID != b.ID || got.Sum != "4.00" ||
		len(got.Orders[0].Tags) != 1 {
		t.Errorf("by tag = %+v", got)
	}
	if got := read(SaleDayFilter{Type: OrderTypeTakeaway}); len(got.Orders) != 1 || got.Orders[0].ID != b.ID ||
		got.Sum != "4.00" || got.Count != 1 {
		t.Errorf("to go = %+v", got)
	}
	// Numbers restart each day: today's tea to go and yesterday's tea, completed today, are both number 2.
	two := int32(2)
	if got := read(SaleDayFilter{Number: &two}); len(got.Orders) != 2 || got.Count != 1 || got.Sum != "4.00" {
		t.Errorf("number 2 = %v %+v", numbers(got), got)
	}
	if _, err := ReadSaleDay(ctx, pool, reader, point, SaleDayFilter{Type: "to_stock"}, now); !errors.Is(err, ErrSaleDayFilter) {
		t.Errorf("an unknown type: %v", err)
	}
	if _, err := ReadSaleDay(ctx, pool, keeper, point, SaleDayFilter{}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with stock.view: %v", err)
	}
}

// A delivery written paid in Sales (#1124): at a point with Shipment, the guest, the day and the delivery price;
// anything with an external price, a cappuccino included; no Paid and completed. With sales Stock ships to
// another point only and leaves guests' orders out. See
// docs/operations/transfers/shipment-and-receipt.md#delivery-to-a-guest.
func TestADeliveryIsWrittenPaidInSales(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithOrderReserve(plain))
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_shipment = true, orders_on_site = true WHERE id = $1`, mira)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $1, 'external', CASE WHEN p.name = 'Croissant' THEN 2.60 ELSE 3.00 END,
			'2026-01-01', now(), now() FROM products p WHERE p.name IN ('Croissant', 'Cappuccino')`, mira)
	var instagram pgtype.UUID
	if err := pool.QueryRow(plain, `INSERT INTO tags (id, org_id, name, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Instagram', true, now(), now()) RETURNING id`, orgID).Scan(&instagram); err != nil {
		t.Fatal(err)
	}
	point := uuid(t, mira)
	croissant, cappuccino := productID(t, pool, "Croissant"), productID(t, pool, "Cappuccino")
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Ola", "point.stock.edit", "point.stock.view")
	delivery := &SaleDelivery{Name: "Mantas", Phone: "+370 600", Address: "Gedimino 1", NeededOn: day("2026-12-28"),
		DeliveryPrice: "3.50"}
	d := SaleOrderDraft{Type: OrderTypeShipment, PaymentMethod: PaymentTransfer, Delivery: delivery, TagIDs: []pgtype.UUID{instagram},
		Comment: "Ring twice", Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"},
			{ProductID: cappuccino, Quantity: "1", Unit: "pcs"}}}
	o, err := CreateSaleOrder(ctx, pool, seller, point, d, now)
	if err != nil {
		t.Fatal(err)
	}
	// 2 × 2.60 and a cappuccino at 3.00, with the delivery price: 11.70, paid today, in progress.
	if o.Type != OrderTypeShipment || o.Status != OrderOpen || o.Total != "11.70" || o.PaymentMethod != PaymentTransfer ||
		o.PaidOn.Format(time.DateOnly) != "2026-12-27" || o.GuestName != "Mantas" || o.GuestPhone != "+370 600" ||
		o.GuestAddress != "Gedimino 1" || o.DeliveryPrice != "3.50" || o.NeededOn == nil ||
		o.NeededOn.Format(time.DateOnly) != "2026-12-28" || o.Comment != "Ring twice" || len(o.Tags) != 1 || len(o.Lines) != 2 {
		t.Fatalf("the delivery = %+v", o)
	}
	// It is in progress in Sales, and its tags change there; its type does not.
	list, err := SaleOrders(ctx, pool, seller, point, now)
	if err != nil || len(list) != 1 || list[0].ID != o.ID {
		t.Errorf("in progress = %+v %v", list, err)
	}
	if _, err := ChangeSaleOrderTags(ctx, pool, seller, point, o.ID, nil, "Ring once", now); err != nil {
		t.Errorf("its tags: %v", err)
	}
	if _, err := ChangeSaleOrderType(ctx, pool, seller, point, o.ID, OrderTypeOnSite, now); !errors.Is(err, ErrSaleOrderType) {
		t.Errorf("its type: %v", err)
	}
	// What the day brought counts it, the delivery price included.
	if got, err := ReadSaleDay(ctx, pool, seller, point, SaleDayFilter{}, now); err != nil || got.Transfer != "11.70" || got.Count != 1 {
		t.Errorf("the day = %+v %v", got, err)
	}
	// What it refuses.
	for name, c := range map[string]struct {
		change func(*SaleOrderDraft)
		want   error
	}{
		"paid and completed": {func(d *SaleOrderDraft) { d.Complete = true }, ErrSaleDeliveryComplete},
		"no guest":           {func(d *SaleOrderDraft) { d.Delivery = nil }, ErrOrderCustomer},
		"a guest on site":    {func(d *SaleOrderDraft) { d.Type = OrderTypeOnSite }, ErrOrderCustomer},
		"no name":            {func(d *SaleOrderDraft) { g := *delivery; g.Name = " "; d.Delivery = &g }, ErrOrderCustomer},
		"a price below zero": {func(d *SaleOrderDraft) { g := *delivery; g.DeliveryPrice = "-1"; d.Delivery = &g }, ErrRequestDeliveryPrice},
		"zero delivery":      {func(d *SaleOrderDraft) { g := *delivery; g.DeliveryPrice = "0"; d.Delivery = &g }, nil},
	} {
		draft := d
		c.change(&draft)
		if _, err := CreateSaleOrder(ctx, pool, seller, point, draft, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
	exec(`UPDATE points SET orders_shipment = false WHERE id = $1`, mira)
	if _, err := CreateSaleOrder(ctx, pool, seller, point, d, now); !errors.Is(err, ErrSaleOrderType) {
		t.Errorf("at a point without Shipment: %v", err)
	}
	exec(`UPDATE points SET orders_shipment = true WHERE id = $1`, mira)

	// With sales an order to ship is for another point only, and the orders of Stock leave guests' orders out.
	if _, err := OpenShipmentOrder(ctx, pool, seller, point, ShipOrderDraft{Guest: &Guest{Name: "Anna", Phone: "+1",
		Address: "Main 1", DeliveryPrice: "0"}, NeededOn: day("2026-12-28"),
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, now); !errors.Is(err, ErrOrderGuestInSales) {
		t.Errorf("a guest's order written as one for a point under sales: %v", err)
	}
	orders, err := Orders(ctx, pool, keeper, point, "", "", true, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range orders {
		if s.Customer == CustomerGuest {
			t.Errorf("Stock lists a guest's order under sales: %+v", s)
		}
	}
	all, err := Orders(plain, pool, keeper, point, "", "", true, now)
	guests := 0
	for _, s := range all {
		if s.Customer == CustomerGuest {
			guests++
		}
	}
	if err != nil || guests == 0 {
		t.Errorf("without sales Stock lists them: %+v %v", all, err)
	}
	// A delivery written in Sales is not cancelled, nor completed as an order for a point is; stock.edit finds none.
	if _, err := CancelOrder(ctx, pool, keeper, point, o.ID, true, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("cancelled with stock.edit: %v", err)
	}
	if _, err := CancelOrder(ctx, pool, seller, point, o.ID, true, now); !errors.Is(err, ErrOrderGuestInSales) {
		t.Errorf("a delivery cancelled: %v", err)
	}
	if _, err := CompleteOrder(ctx, pool, seller, point, o.ID, nil, PaymentCash, true, now); !errors.Is(err, ErrOrderGuestInSales) {
		t.Errorf("completed as one for a point: %v", err)
	}
	// A discount on the whole order goes to its lines, as on any guest's order; the delivery price is not discounted.
	var ten pgtype.UUID
	if err := pool.QueryRow(plain, `INSERT INTO discounts (id, org_id, name, kind, value, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Ten', 'percent', 10, true, now(), now()) RETURNING id`, orgID).Scan(&ten); err != nil {
		t.Fatal(err)
	}
	discounted := d
	discounted.DiscountID = ten
	if got, err := CreateSaleOrder(ctx, pool, seller, point, discounted, now); err != nil || got.Total != "10.88" ||
		got.Lines[0].DiscountAmount != "0.52" || got.Lines[1].DiscountAmount != "0.30" {
		t.Errorf("a discounted delivery = %+v %v", got, err)
	}
}

// A delivery written in Sales is completed as any guest's order (#1125): with point.sales.edit, whatever the stock
// says; its Delivery consumables leave and it gets its shipment, ready, with exactly what the order holds. Its cost
// stands on the day of completion, its income on the day of its payment. Its shipment is sent and marked delivered or not
// accepted with point.sales.edit as well as point.stock.edit. See docs/operations/selling/order.md#completing-an-order
// and docs/operations/transfers/shipment-and-receipt.md#rights.
func TestADeliveryIsCompletedInSales(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithConsumables(plain))
	q := db.New(pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_shipment = true WHERE id = $1`, mira)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $1, 'external', 2.60, '2026-01-01', now(), now()
		FROM products p WHERE p.name = 'Croissant'`, mira)
	var box, napkin pgtype.UUID
	for name, id := range map[string]*pgtype.UUID{"Box": &box, "Napkin": &napkin} {
		if err := pool.QueryRow(plain, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored,
			is_sold, is_consumable, created_at, updated_at)
			SELECT gen_random_uuid(), $1, c.id, $2, 'pcs', false, false, true, now(), now()
			FROM product_categories c WHERE c.org_id = $1 AND c.name = 'Bakery' RETURNING id`,
			orgID, name).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	croissant := productID(t, pool, "Croissant")
	for orderType, consumable := range map[string]pgtype.UUID{catalogue.OrderDelivery: box, catalogue.OrderOnSite: napkin} {
		exec(`INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, $3, 1, now(), now())`, croissant, orderType, consumable)
	}
	point := uuid(t, mira)
	if _, err := Put(plain, q, Move{PointID: point, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-26")},
		dec("1"), dec("0.50"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	balance := func(product pgtype.UUID) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(plain, `SELECT COALESCE(sum(quantity), 0)::text FROM stock_balances
			WHERE point_id = $1 AND product_id = $2`, point, product).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Ola", "point.stock.edit", "point.stock.view")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Mia", "point.sales.view")
	deliver := func() SaleOrder {
		t.Helper()
		o, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeShipment,
			PaymentMethod: PaymentTransfer, Delivery: &SaleDelivery{Name: "Mantas", Phone: "+370 600",
				Address: "Gedimino 1", NeededOn: day("2026-12-28"), DeliveryPrice: "3.50"},
			Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	o := deliver()
	if _, err := CompleteSaleOrder(ctx, pool, reader, point, o.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("completing with sales.view: %v", err)
	}
	// Paid on the 27th, completed on the 28th with one croissant in stock for two: it goes below zero.
	next := now.Add(24 * time.Hour)
	done, err := CompleteSaleOrder(ctx, pool, seller, point, o.ID, next)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != OrderCompleted || done.CompletedOn == nil || done.CompletedOn.Format(time.DateOnly) != "2026-12-28" ||
		done.PaidOn.Format(time.DateOnly) != "2026-12-27" || done.Total != "8.70" || done.PaymentMethod != PaymentTransfer {
		t.Errorf("done = %+v", done)
	}
	// Its income stays on the day it was paid; the day of completion brings none.
	if got, err := ReadSaleDay(ctx, pool, seller, point, SaleDayFilter{}, now); err != nil || got.Transfer != "8.70" {
		t.Errorf("the day it was paid = %+v %v", got, err)
	}
	if got, err := ReadSaleDay(ctx, pool, seller, point, SaleDayFilter{}, next); err != nil || got.Transfer != "0.00" {
		t.Errorf("the day of completion = %+v %v", got, err)
	}
	if got := balance(croissant); got != "-1.0000" {
		t.Errorf("croissant = %s", got)
	}
	if got, gotNapkin := balance(box), balance(napkin); got != "-2.0000" || gotNapkin != "0" {
		t.Errorf("box = %s, napkin = %s", got, gotNapkin)
	}
	var moves string
	if err := pool.QueryRow(plain, `SELECT string_agg(type || ':' || quantity::text || ':' || occurred_on::text, ','
		ORDER BY type) FROM stock_movements WHERE order_id = $1`, o.ID).Scan(&moves); err != nil ||
		moves != "consumable:-2.0000:2026-12-28,sale:-2.0000:2026-12-28" {
		t.Errorf("the movements = %s %v", moves, err)
	}
	// Its shipment, ready, with exactly what the order holds, recorded with the completion.
	var shipmentID pgtype.UUID
	var status, lines string
	if err := pool.QueryRow(plain, `SELECT s.id, s.status, string_agg(l.quantity::text, ',')
		FROM shipments s JOIN shipment_lines l ON l.shipment_id = s.id WHERE s.order_id = $1 GROUP BY s.id, s.status`,
		o.ID).Scan(&shipmentID, &status, &lines); err != nil {
		t.Fatal(err)
	}
	if status != ShipmentReady || lines != "2.0000" {
		t.Errorf("the shipment = %s %s", status, lines)
	}
	var recorded bool
	if err := pool.QueryRow(plain, `SELECT payload->'after' ? ('shipments/' || $2::uuid::text)
		FROM audit_records WHERE action = 'completeSaleOrder' AND target_id = $1::uuid`, o.ID, shipmentID).Scan(&recorded); err != nil ||
		!recorded {
		t.Errorf("the shipment in the audit record: %v %v", recorded, err)
	}
	// A completed delivery is not completed again.
	if _, err := CompleteSaleOrder(ctx, pool, seller, point, o.ID, next); !errors.Is(err, ErrSaleOrderNotOpen) {
		t.Errorf("completed twice: %v", err)
	}

	// The seller sends it and marks it not accepted; neither sales.view nor stock.edit does, and stock.edit does not
	// cancel it (#1368).
	if _, err := SendShipment(ctx, pool, reader, point, shipmentID, next); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("sent with sales.view: %v", err)
	}
	if _, err := CancelShipment(ctx, pool, keeper, point, shipmentID, next); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("cancelled with stock.edit: %v", err)
	}
	if _, err := SendShipment(ctx, pool, keeper, point, shipmentID, next); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("sent with stock.edit: %v", err)
	}
	if _, err := ChangeDeliveryGuest(ctx, pool, keeper, point, shipmentID, GuestDraft{Name: "Mantas", Phone: "+370 600",
		Address: "Pilies 2"}, next); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("corrected with stock.edit: %v", err)
	}
	if got, err := ChangeDeliveryGuest(ctx, pool, seller, point, shipmentID, GuestDraft{Name: "Mantas", Phone: "+370 600",
		Address: "Pilies 2"}, next); err != nil || got.GuestAddress != "Pilies 2" {
		t.Errorf("corrected with sales.edit = %+v %v", got, err)
	}
	if sent, err := SendShipment(ctx, pool, seller, point, shipmentID, next); err != nil || sent.Status != ShipmentOnTheWay {
		t.Errorf("sent with sales.edit = %+v %v", sent, err)
	}
	if got, err := NotAcceptShipment(ctx, pool, seller, point, shipmentID, next); err != nil || got.Status != ShipmentNotAccepted {
		t.Errorf("not accepted with sales.edit = %+v %v", got, err)
	}

	// Another is delivered by the seller; without the sales feature sales.edit does not; stock.edit does not either.
	other := deliver()
	if _, err := CompleteSaleOrder(ctx, pool, seller, point, other.ID, next); err != nil {
		t.Fatal(err)
	}
	var otherShipment pgtype.UUID
	if err := pool.QueryRow(plain, `SELECT id FROM shipments WHERE order_id = $1`, other.ID).Scan(&otherShipment); err != nil {
		t.Fatal(err)
	}
	if _, err := DeliverShipment(WithConsumables(plain), pool, seller, point, otherShipment, next); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("delivered with sales.edit and sales off: %v", err)
	}
	if got, err := DeliverShipment(ctx, pool, seller, point, otherShipment, next); err != nil || got.Status != ShipmentReceived {
		t.Errorf("delivered with sales.edit = %+v %v", got, err)
	}
	third := deliver()
	if _, err := CompleteSaleOrder(ctx, pool, seller, point, third.ID, next); err != nil {
		t.Fatal(err)
	}
	var thirdShipment pgtype.UUID
	if err := pool.QueryRow(plain, `SELECT id FROM shipments WHERE order_id = $1`, third.ID).Scan(&thirdShipment); err != nil {
		t.Fatal(err)
	}
	if _, err := DeliverShipment(ctx, pool, keeper, point, thirdShipment, next); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("delivered with stock.edit: %v", err)
	}
}

// The points a reader opens in Sales (#1128): with sales.view, of those working with On site, Takeaway or
// Shipment, saying which and whether the reader may write an order there.
func TestThePointsAReaderOpensInSales(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_on_site = true, orders_takeaway = true WHERE id = $1;`, mira); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_shipment = true, timezone = 'Europe/London' WHERE id = $1`, soho); err != nil {
		t.Fatal(err)
	}
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.sales.view")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ola", "point.stock.edit")
	got, err := SalePoints(ctx, pool, seller)
	// Old Town works with none of the three.
	if err != nil || len(got) != 2 || got[0].Name != "Mira" || !got[0].OnSite || !got[0].Takeaway || got[0].Shipment ||
		!got[0].Edit || got[1].Name != "Soho" || !got[1].Shipment || got[1].OnSite {
		t.Errorf("the seller's points = %+v %v", got, err)
	}
	// Each with its own time zone (#1210).
	if len(got) == 2 && (got[1].Timezone != "Europe/London" || got[0].Timezone == "Europe/London") {
		t.Errorf("the time zones = %q %q", got[0].Timezone, got[1].Timezone)
	}
	if got, err := SalePoints(ctx, pool, reader); err != nil || len(got) != 2 || got[0].Edit {
		t.Errorf("the reader's points = %+v %v", got, err)
	}
	if _, err := SalePoints(ctx, pool, keeper); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with stock.edit only: %v", err)
	}
}

// A guest's delivery that was not taken is shipped again from Sales (#1154): with point.sales.edit, with what was
// not refunded; one refunded whole is not; Stock no longer ships a guest's delivery again under sales. See
// docs/web/sales.md#an-order.
func TestADeliveryIsShippedAgainInSales(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithSales(WithConsumables(plain))
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(plain, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`UPDATE points SET orders_shipment = true WHERE id = $1`, mira)
	exec(`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $1, 'external', CASE WHEN p.name = 'Croissant' THEN 2.60 ELSE 3.00 END,
			'2026-01-01', now(), now() FROM products p WHERE p.name IN ('Croissant', 'Cappuccino')`, mira)
	point := uuid(t, mira)
	croissant, cappuccino := productID(t, pool, "Croissant"), productID(t, pool, "Cappuccino")
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	keeper := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Ola", "point.stock.edit", "point.stock.view")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Mia", "point.sales.view")
	o, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeShipment, PaymentMethod: PaymentCard,
		Delivery: &SaleDelivery{Name: "Mantas", Phone: "+370 600", Address: "Gedimino 1", NeededOn: day("2026-12-28"),
			DeliveryPrice: "3.50"},
		Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "2", Unit: "pcs"},
			{ProductID: cappuccino, Quantity: "1", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompleteSaleOrder(ctx, pool, seller, point, o.ID, now); err != nil {
		t.Fatal(err)
	}
	latest := func() (pgtype.UUID, string, string) {
		t.Helper()
		var id pgtype.UUID
		var status, lines string
		if err := pool.QueryRow(plain, `SELECT s.id, s.status, string_agg(l.quantity::text, ',' ORDER BY l.quantity)
			FROM shipments s JOIN shipment_lines l ON l.shipment_id = s.id WHERE s.order_id = $1
			GROUP BY s.id, s.status, s.created_at ORDER BY s.created_at DESC, s.id DESC LIMIT 1`, o.ID).Scan(&id, &status,
			&lines); err != nil {
			t.Fatal(err)
		}
		return id, status, lines
	}
	first, _, _ := latest()
	// It is in one tab at a time (#1368): not in Completed while its shipment has not ended, and what it paid is in the
	// figures of its day all along.
	completed := func(when string, want string) {
		t.Helper()
		got, err := ReadSaleDay(ctx, pool, reader, point, SaleDayFilter{}, now.Add(2*time.Minute))
		if err != nil || got.Count != 1 {
			t.Errorf("the day %s = %+v %v", when, got, err)
			return
		}
		status := ""
		for _, o := range got.Orders {
			status += o.ShipmentStatus
		}
		if status != want {
			t.Errorf("completed %s = %q, want %q", when, status, want)
		}
	}
	completed("while ready", "")
	if got, err := ReadSaleOrder(ctx, pool, seller, point, o.ID, now); err != nil || got.Refundable || got.ShipsAgain {
		t.Errorf("refundable or shipped again while its shipment is ready = %+v %+v %v", got.Refundable, got.ShipsAgain, err)
	}
	// While its shipment is ready it is not shipped again.
	if _, err := ShipSaleOrderAgain(ctx, pool, seller, point, o.ID, now); !errors.Is(err, ErrOrderNotShippedAgain) {
		t.Errorf("shipped again while ready: %v", err)
	}
	if _, err := SendShipment(ctx, pool, seller, point, first, now); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadSaleOrder(ctx, pool, seller, point, o.ID, now); err != nil || got.Refundable {
		t.Errorf("refundable while its shipment is on the way = %+v %v", got.Refundable, err)
	}
	if _, err := NotAcceptShipment(ctx, pool, seller, point, first, now); err != nil {
		t.Fatal(err)
	}
	// Refundable once its shipment has ended, not while it was ready (#1134).
	if got, err := ReadSaleOrder(ctx, pool, seller, point, o.ID, now); err != nil || !got.Refundable || !got.ShipsAgain {
		t.Errorf("refundable and shipped again once not accepted = %+v %+v %v", got.Refundable, got.ShipsAgain, err)
	}
	completed("once not accepted", ShipmentNotAccepted)
	// A guest's delivery is not shipped again as an order for a point is; sales.view does nothing; without the feature
	// Sales does not.
	if _, err := ShipOrderAgain(ctx, pool, seller, point, o.ID, now); !errors.Is(err, ErrOrderGuestInSales) {
		t.Errorf("shipped again as an order for a point: %v", err)
	}
	if _, err := ShipSaleOrderAgain(ctx, pool, reader, point, o.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("shipped again with sales.view: %v", err)
	}
	if _, err := ShipSaleOrderAgain(WithConsumables(plain), pool, seller, point, o.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("shipped again in Sales with sales off: %v", err)
	}
	// A croissant was given back: the new shipment holds what was not refunded.
	if _, err := RefundOrder(ctx, pool, seller, point, o.ID, RefundDraft{Method: PaymentCard, Lines: []RefundLineDraft{{ProductID: croissant,
		Quantity: "1", Unit: "pcs"}}}, now); err != nil {
		t.Fatal(err)
	}
	// A minute later, so the new shipment is the latest.
	later := now.Add(time.Minute)
	again, err := ShipSaleOrderAgain(ctx, pool, seller, point, o.ID, later)
	if err != nil || again.ID != o.ID || again.Status != OrderCompleted {
		t.Fatalf("shipped again = %+v %v", again, err)
	}
	second, status, lines := latest()
	if second == first || status != ShipmentReady || lines != "1.0000,1.0000" {
		t.Errorf("the new shipment = %s %s", status, lines)
	}
	completed("once shipped again", "")
	if again.ShipsAgain {
		t.Errorf("shipped again while its new shipment is ready")
	}
	// Cancelled again and the rest refunded: refunded whole, it is not shipped again.
	if _, err := CancelShipment(ctx, pool, seller, point, second, later); err != nil {
		t.Fatal(err)
	}
	completed("once cancelled", ShipmentCancelled)
	// Cancelled with something not refunded, it is shipped again (#1155).
	if got, err := ReadSaleOrder(ctx, pool, seller, point, o.ID, later); err != nil || !got.ShipsAgain {
		t.Errorf("shipped again once cancelled = %+v %v", got.ShipsAgain, err)
	}
	if _, err := RefundOrder(ctx, pool, seller, point, o.ID, RefundDraft{Method: PaymentCard, Lines: []RefundLineDraft{
		{ProductID: croissant, Quantity: "1", Unit: "pcs"}, {ProductID: cappuccino, Quantity: "1", Unit: "pcs"}}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ShipSaleOrderAgain(ctx, pool, seller, point, o.ID, now); !errors.Is(err, ErrOrderRefundedWhole) {
		t.Errorf("refunded whole and shipped again: %v", err)
	}
	if got, err := ReadSaleOrder(ctx, pool, seller, point, o.ID, now); err != nil || got.ShipsAgain {
		t.Errorf("refunded whole, shipped again = %+v %v", got.ShipsAgain, err)
	}
	// An order for another point is shipped again with sales.edit too, by an operation of its own (#1367).
	exec(`INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 0.5, 30, now(), now(), now())`, mira, croissant)
	opened, err := OpenShipmentOrder(ctx, pool, seller, point, ShipOrderDraft{CustomerPointID: uuid(t, soho),
		NeededOn: day("2026-12-29"), Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "5", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	toSoho, err := CompleteOrder(ctx, pool, seller, point, opened.ID, nil, "", true, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CancelShipment(ctx, pool, seller, point, toSoho.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ShipSaleOrderAgain(ctx, pool, seller, point, toSoho.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an order for another point shipped again as a delivery: %v", err)
	}
	if _, err := ShipOrderAgain(ctx, pool, keeper, point, toSoho.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an order for another point shipped again with stock.edit: %v", err)
	}
	if _, err := ShipOrderAgain(ctx, pool, seller, point, toSoho.ID, now); err != nil {
		t.Errorf("an order for another point shipped again with sales.edit: %v", err)
	}
	var recorded int
	if err := pool.QueryRow(plain, `SELECT count(*) FROM audit_records WHERE action = 'shipSaleOrderAgain'
		AND target_id = $1::uuid`, o.ID).Scan(&recorded); err != nil || recorded != 1 {
		t.Errorf("recorded = %d %v", recorded, err)
	}
}
