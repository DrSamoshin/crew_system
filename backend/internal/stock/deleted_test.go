package stock

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A deleted card in the stock of a point (#1392): its past reads as it was, and its stock is not moved again. See
// docs/operations/catalog/product.md#deleting-a-card.

// deletes the card, by somebody with org.catalog.edit, once every point's balance of it is brought to zero.
func deletes(t *testing.T, pool *pgxpool.Pool, product pgtype.UUID) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE stock_balances SET quantity = 0 WHERE product_id = $1`, product); err != nil {
		t.Fatal(err)
	}
	if err := catalogue.DeleteProduct(ctx, pool, cataloguer(t, pool), product, now); err != nil {
		t.Fatal(err)
	}
}

func cataloguer(t *testing.T, pool *pgxpool.Pool) *access.Subject {
	t.Helper()
	const user = "00000000-0000-0000-0000-0000000000ee"
	if countRows(t, pool, `SELECT count(*) FROM users WHERE id = '`+user+`'`) == 1 {
		return subject(t, pool, user)
	}
	return withRights(t, pool, user, "Cat", "org.catalog.edit")
}

// onlyOf says that an error names just this card, for this reason.
func onlyOf(err, reason error, name string) bool {
	var named *OrderProductsError
	return errors.Is(err, reason) && errors.As(err, &named) && len(named.Products) == 1 && named.Products[0].Name == name
}

func TestARefundReturnsNothingOfADeletedCardToStock(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	point, croissant := uuid(t, mira), productID(t, pool, "Croissant")
	for _, sql := range []string{
		`UPDATE points SET orders_on_site = true WHERE id = '` + mira + `'`,
		`INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), id, '` + mira + `', 'external', 2.60, '2026-01-01', now(), now() FROM products
			WHERE name = 'Croissant'`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Put(ctx, db.New(pool), Move{PointID: point, ProductID: croissant, Type: MoveSupply, Day: day("2026-12-26")},
		dec("10"), dec("0.50"), nil, now); err != nil {
		t.Fatal(err)
	}
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.sales.edit")
	o, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash,
		Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "3", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompleteSaleOrder(ctx, pool, seller, point, o.ID, now); err != nil {
		t.Fatal(err)
	}
	deletes(t, pool, croissant)
	// The order reads as it was.
	read, err := ReadSaleOrder(ctx, pool, seller, point, o.ID, now)
	if err != nil || len(read.Lines) != 1 || read.Lines[0].Name != "Croissant" || read.Lines[0].CategoryName != "Bakery" ||
		read.Total != o.Total || !read.Lines[0].CardDeleted {
		t.Errorf("the old order = %+v %v", read, err)
	}
	refund := SaleRefundDraft{Lines: []SaleRefundLineDraft{{LineID: o.Lines[0].ID, Quantity: "1", Unit: "pcs",
		BackInStock: true}}, Method: PaymentCash}
	if _, err := RefundSaleOrder(ctx, pool, seller, point, o.ID, refund, now); !onlyOf(err, ErrRefundCardDeleted, "Croissant") {
		t.Errorf("back in stock: %v", err)
	}
	refund.Lines[0].BackInStock = false
	got, err := RefundSaleOrder(ctx, pool, seller, point, o.ID, refund, now)
	if err != nil || len(got.Refunds) != 1 || got.Refunds[0].Total != "2.60" {
		t.Errorf("the money given back = %+v %v", got.Refunds, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'refund'`); n != 0 {
		t.Errorf("%d movements of the refund, want none", n)
	}
	// It is sold no more.
	if _, err := CreateSaleOrder(ctx, pool, seller, point, SaleOrderDraft{Type: OrderTypeOnSite, PaymentMethod: PaymentCash,
		Lines: []SaleLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, now); !errors.Is(err, ErrSaleProduct) {
		t.Errorf("selling it: %v", err)
	}
}

// An order for another point whose shipment was cancelled, refunded whole, and its request and restocking done: with the
// card and its category deleted they read as they did, and nothing new is written of it.
func TestThePastOfADeletedCardBetweenPoints(t *testing.T) {
	pool := fixture(t)
	plain := context.Background()
	ctx := WithOrderReserve(plain)
	point, other, croissant := uuid(t, mira), uuid(t, soho), productID(t, pool, "Croissant")
	for _, sql := range []string{
		`UPDATE points SET orders_shipment = true, orders_to_stock = true`,
		`INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at, updated_at)
			SELECT gen_random_uuid(), '` + mira + `', id, 0.5, 30, now(), now(), now() FROM products WHERE name = 'Croissant'`,
		`WITH r AS (INSERT INTO restocks (id, point_id, created_by, created_at, updated_at)
				VALUES (gen_random_uuid(), '` + mira + `', '` + keeper + `', now(), now()) RETURNING id)
			INSERT INTO restock_lines (id, restock_id, product_id, quantity, status, created_at, updated_at)
			SELECT gen_random_uuid(), r.id, p.id, 1, 'received', now(), now() FROM r, products p WHERE p.name = 'Croissant'`,
	} {
		if _, err := pool.Exec(plain, sql); err != nil {
			t.Fatal(err)
		}
	}
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit", "point.purchasing.edit",
		"point.prices.view")
	o, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: other, NeededOn: day("2026-12-29"),
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "20", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	done, err := CompleteOrder(ctx, pool, s, point, o.ID, nil, "", true, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CancelShipment(ctx, pool, s, point, done.ShipmentID, now); err != nil {
		t.Fatal(err)
	}
	refund := func(quantity string, back bool) error {
		_, err := RefundOrder(ctx, pool, s, point, o.ID, RefundDraft{Lines: []RefundLineDraft{{ProductID: croissant,
			Quantity: quantity, Unit: "pcs", BackInStock: back}}}, now)
		return err
	}
	if err := refund("15", false); err != nil {
		t.Fatal(err)
	}
	// Part of it is still held: marked as deleted by hand, to see the refusal of this kind of order too.
	if _, err := pool.Exec(plain, `UPDATE products SET deleted_at = now() WHERE id = $1`, croissant); err != nil {
		t.Fatal(err)
	}
	if err := refund("5", true); !onlyOf(err, ErrRefundCardDeleted, "Croissant") {
		t.Errorf("back in stock: %v", err)
	}
	if _, err := pool.Exec(plain, `UPDATE products SET deleted_at = NULL WHERE id = $1`, croissant); err != nil {
		t.Fatal(err)
	}
	if err := refund("5", false); err != nil {
		t.Fatal(err)
	}
	deletes(t, pool, croissant)
	if _, err := pool.Exec(plain, `UPDATE products SET category_id = NULL WHERE id = $1`, croissant); err != nil {
		t.Fatal(err)
	}
	read, err := ReadOrder(ctx, pool, s, point, o.ID, nil, true, now)
	if err != nil || len(read.Shipped) != 1 || read.Shipped[0].Name != "Croissant" || read.Shipped[0].Sent != "20.0000" ||
		read.Brings != "10.00" || len(read.Refunds) != 2 {
		t.Errorf("the old order = %+v %v", read, err)
	}
	lines, err := db.New(pool).PurchasingLines(plain, db.PurchasingLinesParams{PointIds: []pgtype.UUID{point},
		Statuses: []string{"received"}})
	if err != nil || len(lines) != 1 || lines[0].ProductName != "Croissant" || lines[0].CategoryName != "" {
		t.Errorf("the restocking done = %+v %v", lines, err)
	}

	asked := RequestDraft{NeededOn: day("2026-12-29"), Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1",
		Unit: "pcs"}}}
	if _, err := CreateRequest(ctx, pool, s, point, other, asked, now); !errors.Is(err, ErrRequestProduct) {
		t.Errorf("asking for it: %v", err)
	}
	if _, err := AskToRestock(ctx, pool, s, point, RestockDraft{Lines: asked.Lines}, now); !errors.Is(err, ErrRequestProduct) {
		t.Errorf("restocking it: %v", err)
	}
	if _, err := OpenShipmentOrder(ctx, pool, s, point, ShipOrderDraft{CustomerPointID: other, NeededOn: day("2026-12-29"),
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, now); !errors.Is(err, ErrRequestProduct) {
		t.Errorf("shipping it: %v", err)
	}
	if _, err := OpenOrder(ctx, pool, s, point, []OrderLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}, nil,
		now); !errors.Is(err, ErrOrderProduct) {
		t.Errorf("making it: %v", err)
	}
	low, high := "1", "2"
	if _, err := SetLimits(ctx, pool, s, point, croissant, &low, &high, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("limiting it: %v", err)
	}
}

func TestWhatHoldsADeletedCardIsNotCancelled(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := WithConversions(context.Background())
	point := uuid(t, mira)
	s := subject(t, pool, keeper)
	conv := packIntoCoffee(t, pool, now)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	var supply pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM stock_movements WHERE type = 'supply' AND product_id = $1`, pack).
		Scan(&supply); err != nil {
		t.Fatal(err)
	}
	deletes(t, pool, pack)
	if _, err := CancelSupply(ctx, pool, s, point, supply, now); !errors.Is(err, ErrSupplyCardDeleted) {
		t.Errorf("cancelling its supply: %v", err)
	}
	if _, err := CancelConversion(ctx, pool, s, point, conv.ID, now); !onlyOf(err, ErrConversionCardDeleted, "Kenya pack") {
		t.Errorf("cancelling its conversion: %v", err)
	}
	// The other product still names it, and says why the conversion is not cancelled; its own page is gone.
	page, err := ProductAtPoint(ctx, pool, s, point, coffee, now)
	if err != nil || len(page.Movements) != 1 || page.Movements[0].Conversion == nil ||
		page.Movements[0].Conversion.ProductName != "Kenya pack" || page.Movements[0].Conversion.Cancellable ||
		page.Movements[0].Conversion.NotCancellable != NotCancellableDeleted {
		t.Errorf("the page of the coffee = %+v %v", page.Movements, err)
	}
	if _, err := ProductAtPoint(ctx, pool, s, point, pack, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("its page: %v", err)
	}
	// No balance, choice or write has it.
	balances, err := PointStock(ctx, pool, s, point, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range balances.Products {
		if b.Card.ID == pack {
			t.Error("it is among the balances")
		}
	}
	directory, err := ReadDirectory(ctx, pool, s, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range directory.Cards {
		if c.ID == pack {
			t.Error("it is offered")
		}
	}
	if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: pack, Quantity: "1", Unit: "pcs", Price: "1"},
		now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a supply of it: %v", err)
	}
	if _, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: coffee, FromQuantity: "1", FromUnit: "g",
		ToProductID: pack, ToQuantity: "1", ToUnit: "pcs"}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a conversion into it: %v", err)
	}
}

func TestAnOrderToStockOfADeletedCardIsNotCancelled(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	_, bun, sugar := bakery(t, pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	point := uuid(t, mira)
	lines := []OrderLineDraft{{ProductID: bun, Quantity: "10", Unit: "pcs"}}
	o, err := OpenCompletedOrder(ctx, pool, s, point, lines, lines, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	// The sugar is taken out of the recipe, and deleted.
	if _, err := pool.Exec(ctx, `DELETE FROM recipe_lines WHERE input_product_id = $1`, sugar); err != nil {
		t.Fatal(err)
	}
	deletes(t, pool, sugar)
	if _, err := CancelOrder(ctx, pool, s, point, o.ID, false, now); !onlyOf(err, ErrOrderCardDeleted, "sugar") {
		t.Errorf("cancelling the order: %v", err)
	}
	read, err := ReadOrder(ctx, pool, s, point, o.ID, nil, false, now)
	if err != nil || read.Cancellable {
		t.Fatalf("the order = %+v %v", read, err)
	}
	named := false
	for _, i := range read.Ingredients {
		named = named || i.ProductID == sugar && i.Name == "sugar"
	}
	if !named {
		t.Errorf("the order took %+v, the sugar among it", read.Ingredients)
	}
}

func TestACountOfADeletedCategoryKeepsItsNameAndWhatItCounted(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.inventory.edit", "point.prices.view")
	point := uuid(t, mira)
	milk := card(t, pool, "Milk", "ml")
	var dairy pgtype.UUID
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		UPDATE products SET category_id = c.id FROM c WHERE products.id = $2 RETURNING category_id`, orgID, milk).
		Scan(&dairy); err != nil {
		t.Fatal(err)
	}
	c, err := StartCount(ctx, pool, s, point, dairy, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, milk, LineDraft{Counted: "2", Unit: "l", UnitPrice: "1"},
		now); err != nil {
		t.Fatal(err)
	}
	// While the count is open the category is not deleted, nor the card in its line.
	editor := cataloguer(t, pool)
	if err := catalogue.DeleteProduct(ctx, pool, editor, milk, now); !errors.Is(err, catalogue.ErrInUse) {
		t.Errorf("deleting a card being counted: %v", err)
	}
	before, err := ApplyCount(ctx, pool, s, point, c.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	deletes(t, pool, milk)
	if err := catalogue.DeleteCategory(ctx, pool, editor, dairy, now); err != nil {
		t.Fatal(err)
	}
	after, err := ReadCount(ctx, pool, s, point, c.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if after.CategoryName != "Dairy" || after.CategoryID.Valid || len(after.Lines) != 1 || after.NotCounted != 0 {
		t.Fatalf("the count = %+v", after)
	}
	if was, is := before.Lines[0], after.Lines[0]; is.Name != "Milk" || is.Counted != was.Counted ||
		is.Expected != was.Expected || is.Difference != was.Difference || is.Cost != was.Cost || is.Opening != was.Opening ||
		after.Opening != before.Opening || after.Difference != before.Difference {
		t.Errorf("the line was %+v and is %+v", was, is)
	}
	list, err := Counts(ctx, pool, s, point, now)
	if err != nil || len(list.Counts) != 1 || list.Counts[0].CategoryName != "Dairy" || list.Counts[0].Counted != 1 ||
		list.Counts[0].Of != 1 {
		t.Errorf("the list = %+v %v", list, err)
	}
	// A count of it is not started any more.
	if _, err := StartCount(ctx, pool, s, point, dairy, nil, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("counting a deleted category: %v", err)
	}
}
