package catalogue

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Deleting a card for good and its emptied category (#1392). See
// docs/operations/catalog/product.md#deleting-a-card and docs/operations/catalog/product-categories.md.

func kinds(list []Place) string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		out = append(out, p.Kind)
	}
	return strings.Join(out, ",")
}

// An order of Mira's with a line of the card: its id. One that is completed may have a shipment.
func (w *fieldsWorld) order(p Product, number int, kind, customer, status, shipment string) pgtype.UUID {
	w.t.Helper()
	var id pgtype.UUID
	if err := w.pool.QueryRow(context.Background(), `INSERT INTO orders (id, point_id, number, occurred_on, type, customer,
			status, customer_point_id, needed_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, '2026-12-27', $3::text, $4::text, $5,
			CASE WHEN $3::text = 'shipment' AND $4::text = 'point' THEN $6::uuid END,
			CASE WHEN $3::text = 'shipment' THEN DATE '2026-12-28' END, now(), now()) RETURNING id`, vilnius, number, kind,
		customer, status, london).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	exec(w.t, w.pool, `INSERT INTO order_lines (id, order_id, position, product_id, quantity, created_at)
		VALUES (gen_random_uuid(), $1, 1, $2, 5, now())`, id, p.ID)
	if shipment != "" {
		w.ships(id, p, shipment)
	}
	return id
}

func (w *fieldsWorld) ships(order pgtype.UUID, p Product, status string) {
	w.t.Helper()
	exec(w.t, w.pool, `WITH s AS (INSERT INTO shipments (id, point_id, order_id, status, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, clock_timestamp(), now()) RETURNING id)
		INSERT INTO shipment_lines (id, shipment_id, product_id, quantity, created_at, updated_at)
		SELECT gen_random_uuid(), s.id, $5, 5, now(), now() FROM s`, vilnius, order, status, owner, p.ID)
}

// gives back a quantity of an order's line.
func (w *fieldsWorld) refunds(order pgtype.UUID, quantity int) {
	w.t.Helper()
	exec(w.t, w.pool, `INSERT INTO order_lines (id, order_id, position, product_id, quantity, is_refund, original_line_id,
			returned_to_stock, refunded_on, created_at)
		SELECT gen_random_uuid(), l.order_id, l.position, l.product_id, $2::int, true, l.id, false, '2026-12-27', now()
		FROM order_lines l WHERE l.order_id = $1 AND NOT l.is_refund`, order, quantity)
}

// request is one of London to Mira for the card.
func (w *fieldsWorld) request(p Product, status string) pgtype.UUID {
	w.t.Helper()
	var id pgtype.UUID
	if err := w.pool.QueryRow(context.Background(), `INSERT INTO requests (id, point_id, customer, customer_point_id,
			needed_on, status, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'point', $2, '2026-12-29', $3, $4, now(), now()) RETURNING id`, vilnius, london,
		status, owner).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	exec(w.t, w.pool, `INSERT INTO request_lines (id, request_id, product_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 1, now(), now())`, id, p.ID)
	return id
}

func (w *fieldsWorld) places(p Product) []Place {
	w.t.Helper()
	got, err := Places(context.Background(), w.pool, w.s, p.ID)
	if err != nil {
		w.t.Fatal(err)
	}
	return got
}

func TestEveryPlaceACardIsInUseIsNamedAtOnce(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	p, latte := w.product("Milk", w.beans), w.product("Latte", w.beans)
	w.hide(latte, w.beans)
	// Below zero at Mira; at Soho two batches add up to nothing.
	exec(t, w.pool, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $3, 1, -2, now(), now(), now()),
			(gen_random_uuid(), $2, $3, 1, 4, now(), now(), now()), (gen_random_uuid(), $2, $3, 2, -4, now(), now(), now())`,
		vilnius, london, p.ID)
	exec(t, w.pool, `INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 1, now(), now())`, latte.ID, p.ID)
	w.order(p, 17, "to_stock", "point", "open", "")
	w.order(p, 18, "to_stock", "point", "completed", "")
	w.order(p, 19, "to_stock", "point", "cancelled", "")
	exec(t, w.pool, `WITH r AS (INSERT INTO restocks (id, point_id, created_by, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, now(), now()) RETURNING id)
		INSERT INTO restock_lines (id, restock_id, product_id, quantity, status, created_at, updated_at)
		SELECT gen_random_uuid(), r.id, $3, 1, v.status, now(), now()
		FROM r, (VALUES ('waiting'), ('ordered'), ('declined')) AS v (status)`, london, owner, p.ID)
	exec(t, w.pool, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_at, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, '2026-12-27', $2, NULL, now(), now()),
			(gen_random_uuid(), $1, '2026-12-20', $2, now(), now(), now()) RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $3, 1, now(), now(), now() FROM i`, vilnius, owner, p.ID)
	w.request(p, "new")
	w.request(p, "declined")
	w.order(p, 20, "shipment", "point", "completed", "on_the_way")
	w.order(p, 21, "shipment", "point", "completed", "received")
	w.order(p, 22, "shipment", "point", "completed", "cancelled")

	err := DeleteProduct(ctx, w.pool, w.s, p.ID, now)
	var used *InUseError
	if !errors.As(err, &used) {
		t.Fatalf("deleting a card in use: %v", err)
	}
	if got := kinds(used.Places); got != "stock,recipe,order,restock,count,request,shipment,unsettled" {
		t.Errorf("places = %s", got)
	}
	if got := w.places(p); !slices.Equal(got, used.Places) {
		t.Errorf("before the question %+v, in the refusal %+v", got, used.Places)
	}
	if len(used.Places) != 8 {
		t.FailNow()
	}
	if s := used.Places[0]; s.PointName != "Mira" || s.PointID != vilnius {
		t.Errorf("the stock of %+v", s)
	}
	if r := used.Places[1]; r.Name != "Latte" || r.ID != uuidString(latte.ID) {
		t.Errorf("the recipe of %+v", r)
	}
	if o := used.Places[2]; o.Number != 17 || o.Day != "2026-12-27" || o.OrderType != "to_stock" {
		t.Errorf("the order %+v", o)
	}
	if r := used.Places[5]; r.PointName != "Mira" || r.OtherPointName != "Soho" || r.Day != "2026-12-29" {
		t.Errorf("the request %+v", r)
	}
	if u := used.Places[7]; u.Number != 22 || u.OtherPointID != london {
		t.Errorf("the order not received %+v", u)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM products WHERE id = $1 AND deleted_at IS NULL`, p.ID); n != 1 {
		t.Error("the refused card is not as it was")
	}
}

// An accepted request and a completed order whose shipment did not arrive hold the card until they are settled.
func TestWhatWaitsToBeSettledStopsDeleting(t *testing.T) {
	w := fieldsFixture(t)
	asked := w.product("Asked", w.beans)
	request := w.request(asked, "accepted")
	order := w.order(asked, 1, "to_stock", "point", "completed", "")
	// Its order lives: the order says the rest.
	exec(t, w.pool, `UPDATE orders SET request_id = $1 WHERE id = $2`, request, order)
	if got := kinds(w.places(asked)); got != "" {
		t.Errorf("a request with its order: %s", got)
	}
	exec(t, w.pool, `UPDATE orders SET status = 'cancelled' WHERE id = $1`, order)
	if got := kinds(w.places(asked)); got != "request" {
		t.Errorf("a request whose order was cancelled: %s", got)
	}
	exec(t, w.pool, `UPDATE requests SET status = 'declined' WHERE id = $1`, request)
	if got := kinds(w.places(asked)); got != "" {
		t.Errorf("a request declined: %s", got)
	}

	sent := w.product("Sent", w.beans)
	first := w.order(sent, 2, "shipment", "point", "completed", "cancelled")
	w.refunds(first, 3)
	// A guest who did not take it leaves the goods there too.
	refused := w.product("Refused", w.beans)
	w.order(refused, 4, "shipment", "point", "completed", "not_accepted")
	if got := kinds(w.places(refused)); got != "unsettled" {
		t.Errorf("not accepted: %s", got)
	}
	if got := kinds(w.places(sent)); got != "unsettled" {
		t.Errorf("refunded in part: %s", got)
	}
	w.refunds(first, 2)
	if got := kinds(w.places(sent)); got != "" {
		t.Errorf("refunded whole: %s", got)
	}
	again := w.order(sent, 3, "shipment", "point", "completed", "cancelled")
	w.ships(again, sent, "received")
	if got := kinds(w.places(sent)); got != "" {
		t.Errorf("shipped again and received: %s", got)
	}
}

func TestAUsedCardIsDeletedWithWhatIsItsOwn(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	roast := w.field("Roast", FieldOne, "", w.beans)
	p, milk, cup := w.product("Yirgacheffe", w.beans), w.product("Milk", w.beans), w.product("Cup", w.beans)
	w.gives(p, roast, w.option(roast, "Filter"))
	exec(t, w.pool, `UPDATE products SET recipe_yield = 1, recipe_minutes = 2, is_sold = true WHERE id = $1`, p.ID)
	exec(t, w.pool, `INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 3, now(), now())`, p.ID, milk.ID)
	exec(t, w.pool, `INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, 'takeaway', $2, 1, now(), now())`, p.ID, cup.ID)
	exec(t, w.pool, `INSERT INTO stock_limits (id, point_id, product_id, minimum, up_to, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $3, 1, 2, now(), now()), (gen_random_uuid(), $2, $3, 1, 2, now(), now())`, vilnius,
		london, p.ID)
	exec(t, w.pool, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 'external', 13.50, '2026-12-01', now(), now()),
		                   (gen_random_uuid(), $1, $3, 'internal', 9, '2026-12-27', now(), now())`, p.ID, vilnius, london)
	exec(t, w.pool, `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, occurred_on,
		created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 10, 5, '2026-12-01', now())`, vilnius, p.ID)

	// With catalog.edit alone.
	editor := catalogEditor(t, w.pool)
	if err := DeleteProduct(ctx, w.pool, subject(t, w.pool, viewer), p.ID, now); err == nil {
		t.Error("deleted with catalog.view alone")
	}
	if err := DeleteProduct(ctx, w.pool, editor, p.ID, now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM products WHERE id = $1 AND deleted_at IS NOT NULL AND recipe_yield IS NULL
		AND recipe_minutes IS NULL AND name = 'Yirgacheffe'`, p.ID); n != 1 {
		t.Error("the row of a used card is not kept as deleted")
	}
	if n := count(t, w.pool, `SELECT (SELECT count(*) FROM recipe_lines WHERE product_id = $1)
		+ (SELECT count(*) FROM stock_limits WHERE product_id = $1) + (SELECT count(*) FROM product_consumables WHERE product_id = $1)
		+ (SELECT count(*) FROM product_field_values WHERE product_id = $1)`, p.ID); n != 0 {
		t.Errorf("%d rows of its own are left", n)
	}
	// Each price ends from its point's today — the 28th in Vilnius, the 27th in UTC — and the earlier one stays.
	if n := count(t, w.pool, `SELECT count(*) FROM product_point_prices WHERE product_id = $1
		AND ((point_id = $2 AND starts_on = '2026-12-28' AND price IS NULL)
			OR (point_id = $2 AND starts_on = '2026-12-01' AND price = 13.50)
			OR (point_id = $3 AND starts_on = '2026-12-27' AND price IS NULL))`, p.ID, vilnius, london); n != 3 {
		t.Errorf("%d of the three prices are as they should be", n)
	}
	// Everything that went is recorded.
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND user_id = $2
		AND payload->'before'->('products/' || $3::uuid::text)->>'name' = 'Yirgacheffe'
		AND payload->'before'->('products/' || $3::uuid::text)->>'content_quantity' = '250.0000'
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'before') k WHERE k LIKE 'recipe_lines/%') = 1
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'before') k WHERE k LIKE 'stock_limits/%') = 2
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'before') k WHERE k LIKE 'product_consumables/%') = 1
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'before') k WHERE k LIKE 'product_field_values/%') = 1
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'after') k WHERE k LIKE 'product_point_prices/%') = 2`,
		ActionDeleteProduct, editor.UserID, p.ID); n != 1 {
		t.Errorf("recorded %d times with everything that went, want 1", n)
	}

	// It is found nowhere, and no write takes it.
	for _, hidden := range []bool{false, true} {
		list, err := Products(ctx, w.pool, w.s, Filter{Search: "yirga", OnlyHidden: hidden}, now)
		if err != nil || len(list) != 0 {
			t.Errorf("listed with hidden %v: %+v %v", hidden, list, err)
		}
	}
	if c := w.card(w.beans); c.Category.Products != 2 || len(c.Products) != 2 {
		t.Errorf("its category counts %d cards and lists %d, want 2", c.Category.Products, len(c.Products))
	}
	if _, err := ReadCard(ctx, w.pool, w.s, p.ID, pgtype.UUID{}, now, noHour); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("its address: %v", err)
	}
	if _, err := UpdateProduct(ctx, w.pool, w.s, p.ID, Draft{Name: "Back", CategoryID: w.beans.ID, BaseUnit: UnitPiece,
		Ingredient: true}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("changing it: %v", err)
	}
	if _, err := SetPrice(ctx, w.pool, w.s, p.ID, uuid(t, london), PriceExternal, "1", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("giving it a price: %v", err)
	}
	if _, err := SaveRecipe(ctx, w.pool, w.s, milk.ID, RecipeDraft{Yield: "1", Lines: []LineDraft{lineOf(p, "1", "pcs")}},
		now); !errors.Is(err, ErrRecipeInputUnknown) {
		t.Errorf("putting it into a recipe: %v", err)
	}
	if err := DeleteProduct(ctx, w.pool, w.s, p.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting it twice: %v", err)
	}
	// Its name is free for a card that shares nothing with it.
	if other := w.product("yirgacheffe", w.beans); other.ID == p.ID {
		t.Error("the new card is the deleted one")
	}
}

func TestACategoryOfDeletedCardsIsDeleted(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	used, hidden := w.product("Used", w.beans), w.product("Hidden", w.beans)
	w.hide(hidden, w.beans)
	w.order(used, 1, "to_stock", "point", "completed", "")
	var past, open pgtype.UUID
	const insert = `INSERT INTO inventories (id, point_id, category_id, counted_on, created_by, applied_at, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, '2026-12-20', $3, CASE WHEN $4 THEN now() END, now(), now()) RETURNING id`
	if err := w.pool.QueryRow(ctx, insert, vilnius, w.beans.ID, owner, true).Scan(&past); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx, insert, london, w.beans.ID, owner, false).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if err := DeleteProduct(ctx, w.pool, w.s, used.ID, now); err != nil {
		t.Fatal(err)
	}
	// A hidden card still holds it.
	if err := DeleteCategory(ctx, w.pool, w.s, w.beans.ID, now); !errors.Is(err, ErrCategoryHasProducts) {
		t.Errorf("with a hidden card: %v", err)
	}
	if err := DeleteProduct(ctx, w.pool, w.s, hidden.ID, now); err != nil {
		t.Fatal(err)
	}
	// So does an open count, named by its point and day, before the question and in the refusal.
	var counted *CategoryCountedError
	if err := DeleteCategory(ctx, w.pool, w.s, w.beans.ID, now); !errors.As(err, &counted) || len(counted.Counts) != 1 ||
		counted.Counts[0].PointName != "Soho" || counted.Counts[0].Day != "2026-12-20" {
		t.Errorf("with an open count: %v", err)
	}
	if got, err := OpenCounts(ctx, w.pool, w.s, w.beans.ID); err != nil || len(got) != 1 || got[0].ID != uuidString(open) {
		t.Errorf("open counts = %+v %v", got, err)
	}
	exec(t, w.pool, `UPDATE inventories SET applied_at = now() WHERE id = $1`, open)
	if err := DeleteCategory(ctx, w.pool, w.s, w.beans.ID, now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM products WHERE id = $1 AND category_id IS NULL AND deleted_at IS NOT NULL`,
		used.ID); n != 1 {
		t.Error("the deleted card is not left without a category")
	}
	if n := count(t, w.pool, `SELECT count(*) FROM inventories WHERE category_id IS NULL AND category_name = 'Coffee beans'`); n != 2 {
		t.Errorf("%d counts keep the name of the category, want 2", n)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records WHERE action = $1
		AND payload->'after'->('inventories/' || $2::uuid::text)->>'category_name' = 'Coffee beans'`, ActionDeleteCategory,
		past); n != 1 {
		t.Errorf("the counts are recorded %d times, want 1", n)
	}
}

// Somebody writes of the card while it is being deleted: deleting waits for the write, neither stops the other, and the
// place it made is named.
func TestDeletingWaitsForAWriteOfTheCard(t *testing.T) {
	w := fieldsFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p := w.product("Milk", w.beans)
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := db.New(tx).StockProduct(ctx, db.StockProductParams{OrgID: w.s.OrgID, ID: p.ID}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- DeleteProduct(ctx, w.pool, w.s, p.ID, now) }()
	for waiting := 0; waiting == 0; {
		if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	// The audit log refers to the organisation last, as every write does.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM organisations WHERE id = $1 FOR KEY SHARE`, orgID); err != nil {
		t.Fatalf("the write waits for deleting: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 1, 5, now(), now(), now())`, vilnius, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var used *InUseError
	if err := <-done; !errors.As(err, &used) || kinds(used.Places) != "stock" {
		t.Errorf("deleting after the write: %v", err)
	}
}
