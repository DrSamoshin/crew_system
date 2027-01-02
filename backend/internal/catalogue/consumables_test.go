package catalogue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// The Consumable mark on a card, the consumables feature (#1104): Draft.Consumables and WithConsumables
// are the feature. See docs/operations/catalog/product.md#three-marks, consumables.md and
// docs/web/catalogue.md.

func noHour(context.Context, pgtype.UUID, int, time.Month) (decimal.Decimal, bool, error) {
	return decimal.Zero, false, nil
}

// consumableFixture is the fixture with a category, a consumable cup and a draft of it.
func consumableFixture(t *testing.T) (*pgxpool.Pool, *access.Subject, Category) {
	t.Helper()
	pool, _ := fixture(t)
	s := subject(t, pool, owner)
	cups, err := CreateCategory(context.Background(), pool, s, "Packaging", now)
	if err != nil {
		t.Fatal(err)
	}
	return pool, s, cups
}

func TestACardIsCreatedWithConsumableAlone(t *testing.T) {
	pool, s, cups := consumableFixture(t)
	ctx := context.Background()
	cup, err := CreateProduct(ctx, pool, s, Draft{Name: "Paper cup 250 ml", CategoryID: cups.ID, BaseUnit: UnitPiece,
		Consumables: true, Consumable: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !cup.Consumable || cup.Ingredient || cup.Sold {
		t.Errorf("created = %+v", cup)
	}
	if n := count(t, pool, `SELECT count(*) FROM products WHERE id = $1 AND is_consumable AND NOT is_stored
		AND NOT is_sold`, cup.ID); n != 1 {
		t.Errorf("the cup is not stored as a consumable alone")
	}

	for _, c := range []struct {
		what string
		d    Draft
		want error
	}{
		{"Consumable with Ingredient", Draft{Ingredient: true, Consumables: true, Consumable: true}, ErrConsumableAlone},
		{"Consumable with Product", Draft{Sold: true, Consumables: true, Consumable: true}, ErrConsumableAlone},
		{"all three marks", Draft{Ingredient: true, Sold: true, Consumables: true, Consumable: true}, ErrConsumableAlone},
		{"no mark", Draft{Consumables: true}, ErrMarks},
		{"Consumable without the feature", Draft{Consumable: true}, ErrMarks},
	} {
		c.d.Name, c.d.CategoryID, c.d.BaseUnit = "Lid", cups.ID, UnitPiece
		if _, err := CreateProduct(ctx, pool, s, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM products WHERE name = 'Lid'`); n != 0 {
		t.Errorf("%d refused cards were written", n)
	}

	// Changed: Consumable with another mark, or without the feature, is refused and nothing changes.
	lid, err := CreateProduct(ctx, pool, s, Draft{Name: "Lid", CategoryID: cups.ID, BaseUnit: UnitPiece,
		Ingredient: true, Consumables: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		what string
		d    Draft
		want error
	}{
		{"Consumable with Ingredient", Draft{Ingredient: true, Consumables: true, Consumable: true}, ErrConsumableAlone},
		{"Consumable without the feature", Draft{Consumable: true}, ErrMarks},
	} {
		c.d.Name, c.d.CategoryID, c.d.BaseUnit = "Lid 80 mm", cups.ID, UnitPiece
		if _, err := UpdateProduct(ctx, pool, s, lid.ID, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("changed with %s: error %v, want %v", c.what, err, c.want)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM products WHERE id = $1 AND name = 'Lid' AND is_stored
		AND NOT is_consumable`, lid.ID); n != 1 {
		t.Error("a refused change changed the card")
	}
}

func TestTheListFiltersConsumables(t *testing.T) {
	pool, s, cups := consumableFixture(t)
	ctx := context.Background()
	for _, d := range []Draft{
		{Name: "Cup", BaseUnit: UnitPiece, Consumables: true, Consumable: true},
		{Name: "Milk", BaseUnit: UnitMillilitre, Ingredient: true, Consumables: true},
		{Name: "Brownie", BaseUnit: UnitPiece, Sold: true, Consumables: true},
	} {
		d.CategoryID = cups.ID
		if _, err := CreateProduct(ctx, pool, s, d, now); err != nil {
			t.Fatal(err)
		}
	}
	names := func(k Kind) []string {
		t.Helper()
		list, err := Products(ctx, pool, subject(t, pool, viewer), Filter{Kind: k}, now)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range list {
			n := p.Name
			if p.Consumable {
				n += " (consumable)"
			}
			out = append(out, n)
		}
		return out
	}
	for k, want := range map[Kind][]string{
		KindAll:         {"Brownie", "Cup (consumable)", "Milk"},
		KindIngredients: {"Milk"},
		KindProducts:    {"Brownie"},
		KindConsumables: {"Cup (consumable)"},
	} {
		if got := names(k); !equal(got, want) {
			t.Errorf("%s: %v, want %v", k, got, want)
		}
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A consumable has no recipe, stands in no recipe and has no prices.
func TestAConsumableHasNoRecipeAndNoPrices(t *testing.T) {
	pool, s, cups := consumableFixture(t)
	ctx := context.Background()
	cup, err := CreateProduct(ctx, pool, s, Draft{Name: "Cup", CategoryID: cups.ID, BaseUnit: UnitPiece,
		Consumables: true, Consumable: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	flour, err := CreateProduct(ctx, pool, s, Draft{Name: "Flour", CategoryID: cups.ID, BaseUnit: UnitGram,
		Ingredient: true, Consumables: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	coffee, err := CreateProduct(ctx, pool, s, Draft{Name: "Coffee to go", CategoryID: cups.ID, BaseUnit: UnitPiece,
		Sold: true, Consumables: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveRecipe(ctx, pool, s, cup.ID, RecipeDraft{Yield: "1",
		Lines: []LineDraft{{InputID: flour.ID, Quantity: "10", Unit: UnitGram}}}, now); !errors.Is(err, ErrConsumableRecipe) {
		t.Errorf("a recipe on a consumable: error %v, want %v", err, ErrConsumableRecipe)
	}
	if _, err := SaveRecipe(ctx, pool, s, cup.ID, RecipeDraft{}, now); err != nil {
		t.Errorf("no recipe on a consumable: %v", err)
	}
	if _, err := SaveRecipe(ctx, pool, s, coffee.ID, RecipeDraft{Yield: "1",
		Lines: []LineDraft{{InputID: cup.ID, Quantity: "1", Unit: UnitPiece}}}, now); !errors.Is(err, ErrRecipeNotIngredient) {
		t.Errorf("a consumable as a recipe line: error %v, want %v", err, ErrRecipeNotIngredient)
	}
	if n := count(t, pool, `SELECT count(*) FROM recipe_lines`); n != 0 {
		t.Errorf("%d recipe lines were written", n)
	}
	mira := uuid(t, vilnius)
	if _, err := SetPrice(ctx, pool, s, cup.ID, mira, PriceExternal, "1.00", now); !errors.Is(err, ErrPriceNeedsProduct) {
		t.Errorf("an external price of a consumable: error %v, want %v", err, ErrPriceNeedsProduct)
	}
	if _, err := SetPrice(ctx, pool, s, cup.ID, mira, PriceInternal, "1.00", now); !errors.Is(err, ErrPriceNeedsRecipe) {
		t.Errorf("an internal price of a consumable: error %v, want %v", err, ErrPriceNeedsRecipe)
	}
	if n := count(t, pool, `SELECT count(*) FROM product_point_prices WHERE product_id = $1`, cup.ID); n != 0 {
		t.Errorf("%d prices of the consumable were written", n)
	}
}

// A consumable's card shows what is in stock and at how many points, as an ingredient's does, and the
// products it goes with.
func TestAConsumablesCard(t *testing.T) {
	pool, s, cups := consumableFixture(t)
	ctx := context.Background()
	cup, err := CreateProduct(ctx, pool, s, Draft{Name: "Cup", CategoryID: cups.ID, BaseUnit: UnitPiece,
		Consumables: true, Consumable: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	var products []Product
	for _, name := range []string{"Latte", "cappuccino"} {
		p, err := CreateProduct(ctx, pool, s, Draft{Name: name, CategoryID: cups.ID, BaseUnit: UnitPiece, Sold: true,
			Consumables: true}, now)
		if err != nil {
			t.Fatal(err)
		}
		products = append(products, p)
	}
	for _, c := range []struct {
		product pgtype.UUID
		kind    string
	}{{products[0].ID, "takeaway"}, {products[0].ID, "delivery"}, {products[1].ID, "takeaway"}} {
		exec(t, pool, `INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, $3, 1, now(), now())`, c.product, c.kind, cup.ID)
	}
	exec(t, pool, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 0.05, 300, now(), now(), now()),
		                   (gen_random_uuid(), $3, $2, 0.06, 200, now(), now(), now())`, vilnius, cup.ID, london)

	exec(t, pool, `UPDATE products SET is_active = false WHERE id = $1`, products[0].ID)

	card, err := ReadCard(ctx, pool, subject(t, pool, viewer), cup.ID, pgtype.UUID{}, now, noHour, WithConsumables())
	if err != nil {
		t.Fatal(err)
	}
	if !card.Consumable || card.OnHand != "500.0000" || card.OnHandPoints != 2 || card.Recipe != nil ||
		card.Sale != SaleNotSold {
		t.Errorf("card = %+v", card)
	}
	if len(card.GoesWith) != 2 || card.GoesWith[0].Name != "cappuccino" || card.GoesWith[1].Name != "Latte" {
		t.Fatalf("goes with %+v, want cappuccino and Latte", card.GoesWith)
	}
	// Each says its category and whether it is hidden (#1246); the hidden latte is among them.
	if a, b := card.GoesWith[0], card.GoesWith[1]; a.CategoryName != "Packaging" || a.Hidden ||
		b.CategoryName != "Packaging" || !b.Hidden {
		t.Errorf("goes with %+v, want both in Packaging and only the latte hidden", card.GoesWith)
	}
	latte, err := ReadCard(ctx, pool, subject(t, pool, viewer), products[0].ID, pgtype.UUID{}, now, noHour,
		WithConsumables())
	if err != nil || latte.GoesWith == nil || len(latte.GoesWith) != 0 {
		t.Errorf("a product's card goes with %+v, %v; want none", latte.GoesWith, err)
	}
	without, err := ReadCard(ctx, pool, subject(t, pool, viewer), cup.ID, pgtype.UUID{}, now, noHour)
	if err != nil || without.GoesWith != nil {
		t.Errorf("without the feature the card goes with %+v, %v; want nothing", without.GoesWith, err)
	}
	// A consumable that goes with a product is in use, and every product is named, beside its stock at two points; the product itself is deleted, and
	// what goes with it too (#1392).
	var used *InUseError
	if err := DeleteProduct(ctx, pool, s, cup.ID, now); !errors.As(err, &used) || len(used.Places) != 4 ||
		used.Places[2].Kind != "goes_with" || used.Places[2].Name != card.GoesWith[0].Name {
		t.Errorf("deleting a consumable that goes with products: error %v", err)
	}
	if err := DeleteProduct(ctx, pool, s, products[1].ID, now); err != nil {
		t.Errorf("deleting a product with consumables: error %v", err)
	}
	if got, err := Places(ctx, pool, s, cup.ID); err != nil || len(got) != 3 {
		t.Errorf("the consumable is then at %+v, %v; want two points and one product", got, err)
	}
}

// An ingredient that is not a product becomes a consumable and back whatever its balance; a balance or
// a recipe stands in the way of anything else.
func TestSwitchingAnIngredientAndAConsumable(t *testing.T) {
	pool, s, cups := consumableFixture(t)
	ctx := context.Background()
	create := func(name string, ingredient, sold, consumable bool) Product {
		t.Helper()
		p, err := CreateProduct(ctx, pool, s, Draft{Name: name, CategoryID: cups.ID, BaseUnit: UnitPiece,
			Ingredient: ingredient, Sold: sold, Consumables: true, Consumable: consumable}, now)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	balance := func(p Product) {
		t.Helper()
		exec(t, pool, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.05, 100, now(), now(), now())`, vilnius, p.ID)
	}
	change := func(p Product, ingredient, sold, consumable bool) error {
		t.Helper()
		_, err := UpdateProduct(ctx, pool, s, p.ID, Draft{Name: p.Name, CategoryID: cups.ID, BaseUnit: UnitPiece,
			Ingredient: ingredient, Sold: sold, Consumables: true, Consumable: consumable}, now)
		return err
	}

	cup := create("Cup", true, false, false)
	balance(cup)
	if err := change(cup, false, false, true); err != nil {
		t.Errorf("an ingredient with a balance becomes a consumable: %v", err)
	}
	if err := change(cup, false, true, false); !errors.Is(err, ErrConsumableInStock) {
		t.Errorf("a consumable with a balance becomes a product: error %v, want %v", err, ErrConsumableInStock)
	}
	if err := change(cup, true, false, false); err != nil {
		t.Errorf("a consumable with a balance becomes an ingredient again: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM stock_balances WHERE product_id = $1`, cup.ID); n != 1 {
		t.Errorf("the balance did not stay: %d", n)
	}

	cola := create("Cola", true, true, false)
	balance(cola)
	if err := change(cola, false, false, true); !errors.Is(err, ErrIngredientInStock) {
		t.Errorf("a product with a balance becomes a consumable: error %v, want %v", err, ErrIngredientInStock)
	}

	sugar := create("Sugar stick", true, false, false)
	latte := create("Latte", false, true, false)
	dough := create("Dough", true, false, false)
	if _, err := SaveRecipe(ctx, pool, s, latte.ID, RecipeDraft{Yield: "1",
		Lines: []LineDraft{{InputID: sugar.ID, Quantity: "1", Unit: UnitPiece}}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveRecipe(ctx, pool, s, dough.ID, RecipeDraft{Yield: "1",
		Lines: []LineDraft{{InputID: cup.ID, Quantity: "1", Unit: UnitPiece}}}, now); err != nil {
		t.Fatal(err)
	}
	err := change(sugar, false, false, true)
	var in *InRecipesError
	if !errors.As(err, &in) || !errors.Is(err, ErrConsumableInRecipes) || len(in.Recipes) != 1 ||
		in.Recipes[0].Name != "Latte" || in.Recipes[0].ID != uuidString(latte.ID) {
		t.Errorf("an ingredient in a recipe becomes a consumable: error %v", err)
	}
	if err := change(dough, false, false, true); !errors.Is(err, ErrConsumableRecipe) {
		t.Errorf("a card with a recipe becomes a consumable: error %v, want %v", err, ErrConsumableRecipe)
	}

	lid := create("Lid", false, false, true)
	exec(t, pool, `INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, 'takeaway', $2, 1, now(), now())`, latte.ID, lid.ID)
	err = change(lid, true, false, false)
	var with *GoesWithError
	if !errors.As(err, &with) || !errors.Is(err, ErrConsumableGoesWith) || len(with.Products) != 1 ||
		with.Products[0].Name != "Latte" {
		t.Errorf("a consumable that goes with a product becomes an ingredient: error %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM products WHERE is_consumable AND name IN ('Lid', 'Cup')`); n != 1 {
		t.Errorf("%d consumables after refused changes, want the lid alone", n)
	}
}

// What goes with a product (#1106): saved whole for each type of order, read back by type and name.
// See docs/operations/catalog/consumables.md#what-goes-with-a-product-is-said-on-its-card.
func TestWhatGoesWithAProduct(t *testing.T) {
	pool, s, cups := consumableFixture(t)
	ctx := context.Background()
	create := func(name, unit string, ingredient, sold, consumable bool) Product {
		t.Helper()
		p, err := CreateProduct(ctx, pool, s, Draft{Name: name, CategoryID: cups.ID, BaseUnit: unit,
			Ingredient: ingredient, Sold: sold, Consumables: true, Consumable: consumable}, now)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	cup := create("Paper cup", UnitPiece, false, false, true)
	lid := create("Lid", UnitPiece, false, false, true)
	bag := create("Bag", UnitPiece, false, false, true)
	cappuccino := create("Cappuccino", UnitPiece, false, true, false)
	flour := create("Flour", UnitGram, true, false, false)
	brownie := create("Brownie", UnitPiece, true, true, false)

	saved, err := SaveConsumables(ctx, pool, s, cappuccino.ID, []ConsumableLineDraft{
		{OrderType: OrderDelivery, ConsumableID: cup.ID, Quantity: "1"},
		{OrderType: OrderTakeaway, ConsumableID: lid.ID, Quantity: "1"},
		{OrderType: OrderTakeaway, ConsumableID: cup.ID, Quantity: "1.5"},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	describe := func(lines []ConsumableLine) []string {
		var out []string
		for _, l := range lines {
			out = append(out, l.OrderType+":"+l.ConsumableName+":"+l.Quantity+":"+l.BaseUnit)
		}
		return out
	}
	want := []string{"takeaway:Lid:1.0000:pcs", "takeaway:Paper cup:1.5000:pcs", "delivery:Paper cup:1.0000:pcs"}
	if got := describe(saved); !equal(got, want) {
		t.Errorf("saved = %v, want %v", got, want)
	}
	read, err := ReadConsumables(ctx, pool, subject(t, pool, viewer), cappuccino.ID)
	if err != nil || !equal(describe(read), want) {
		t.Errorf("read = %v, %v", describe(read), err)
	}
	// A product without a recipe has them too.
	if _, err := SaveConsumables(ctx, pool, s, brownie.ID, []ConsumableLineDraft{
		{OrderType: OrderToStock, ConsumableID: bag.ID, Quantity: "1"}}, now); err != nil {
		t.Errorf("a bought product: %v", err)
	}

	for _, c := range []struct {
		what  string
		card  pgtype.UUID
		lines []ConsumableLineDraft
		want  error
	}{
		{"an unknown type", cappuccino.ID, []ConsumableLineDraft{{OrderType: "shipment", ConsumableID: cup.ID,
			Quantity: "1"}}, ErrConsumablesOrderType},
		{"zero", cappuccino.ID, []ConsumableLineDraft{{OrderType: OrderOnSite, ConsumableID: cup.ID, Quantity: "0"}},
			ErrConsumablesQuantity},
		{"five decimals", cappuccino.ID, []ConsumableLineDraft{{OrderType: OrderOnSite, ConsumableID: cup.ID,
			Quantity: "1.00001"}}, ErrConsumablesQuantity},
		{"twice for one type", cappuccino.ID, []ConsumableLineDraft{
			{OrderType: OrderOnSite, ConsumableID: cup.ID, Quantity: "1"},
			{OrderType: OrderOnSite, ConsumableID: cup.ID, Quantity: "2"}}, ErrConsumablesTwice},
		{"an ingredient as a consumable", cappuccino.ID, []ConsumableLineDraft{{OrderType: OrderOnSite,
			ConsumableID: flour.ID, Quantity: "1"}}, ErrConsumablesNotConsumable},
		{"a card that is not a product", flour.ID, []ConsumableLineDraft{{OrderType: OrderOnSite,
			ConsumableID: cup.ID, Quantity: "1"}}, ErrConsumablesNotProduct},
		{"a consumable on a consumable", lid.ID, []ConsumableLineDraft{{OrderType: OrderOnSite,
			ConsumableID: cup.ID, Quantity: "1"}}, ErrConsumablesNotProduct},
	} {
		if _, err := SaveConsumables(ctx, pool, s, c.card, c.lines, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	if got, _ := ReadConsumables(ctx, pool, s, cappuccino.ID); !equal(describe(got), want) {
		t.Errorf("a refused save changed the lines: %v", describe(got))
	}
	// A card without the Product mark has none; another organisation's card is not found, as a product
	// or as a consumable.
	if got, err := ReadConsumables(ctx, pool, s, flour.ID); err != nil || len(got) != 0 {
		t.Errorf("an ingredient's consumables = %v, %v; want none", got, err)
	}
	var foreign pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_consumable,
		created_at, updated_at) SELECT gen_random_uuid(), $1, id, 'Their cup', 'pcs', true, now(), now()
		FROM product_categories WHERE org_id = $1 LIMIT 1 RETURNING id`, otherID).Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadConsumables(ctx, pool, s, foreign); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("reading another organisation's card: error %v, want not found", err)
	}
	if _, err := SaveConsumables(ctx, pool, s, cappuccino.ID, []ConsumableLineDraft{{OrderType: OrderOnSite,
		ConsumableID: foreign, Quantity: "1"}}, now); !errors.Is(err, ErrConsumablesNotConsumable) {
		t.Errorf("another organisation's consumable: error %v, want %v", err, ErrConsumablesNotConsumable)
	}
	// Saved with no lines: none.
	if got, err := SaveConsumables(ctx, pool, s, cappuccino.ID, []ConsumableLineDraft{}, now); err != nil ||
		len(got) != 0 {
		t.Errorf("cleared = %v, %v", got, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionSaveConsumables); n != 3 {
		t.Errorf("%d records of a save, want 3", n)
	}
	// catalog.edit is needed to save, catalog.view to read.
	if _, err := SaveConsumables(ctx, pool, subject(t, pool, viewer), cappuccino.ID, nil, now); err == nil {
		t.Error("saved without catalog.edit")
	}
	if _, err := ReadConsumables(ctx, pool, subject(t, pool, nobody), cappuccino.ID); err == nil {
		t.Error("read without catalog.view")
	}
}

// A card that loses the Product mark loses what goes with it, in the same write and recorded; giving the mark
// back does not bring it back, and the consumable and its stock stay (#1175).
// See docs/operations/catalog/consumables.md#what-goes-with-a-product-is-said-on-its-card.
func TestWithoutTheProductMarkWhatGoesWithACardIsDeleted(t *testing.T) {
	pool, s, cups := consumableFixture(t)
	ctx := context.Background()
	cup, err := CreateProduct(ctx, pool, s, Draft{Name: "Paper cup", CategoryID: cups.ID, BaseUnit: UnitPiece,
		Consumables: true, Consumable: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	cola, err := CreateProduct(ctx, pool, s, Draft{Name: "Cola", CategoryID: cups.ID, BaseUnit: UnitPiece,
		Ingredient: true, Sold: true, Consumables: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveConsumables(ctx, pool, s, cola.ID, []ConsumableLineDraft{
		{OrderType: OrderTakeaway, ConsumableID: cup.ID, Quantity: "1"},
		{OrderType: OrderDelivery, ConsumableID: cup.ID, Quantity: "1"}}, now); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 0.05, 300, now(), now(), now())`, vilnius, cup.ID)
	change := func(sold bool, consumables bool) error {
		t.Helper()
		_, err := UpdateProduct(ctx, pool, s, cola.ID, Draft{Name: "Cola", CategoryID: cups.ID, BaseUnit: UnitPiece,
			Ingredient: true, Sold: sold, Consumables: consumables}, now)
		return err
	}
	// Saving the card with the mark kept keeps them; without the feature taking the mark off keeps them too.
	if err := change(true, true); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM product_consumables WHERE product_id = $1`, cola.ID); n != 2 {
		t.Fatalf("%d lines after a change that keeps the mark, want 2", n)
	}
	if err := change(false, false); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM product_consumables WHERE product_id = $1`, cola.ID); n != 2 {
		t.Fatalf("%d lines after taking the mark off without the feature, want 2", n)
	}
	if err := change(true, false); err != nil {
		t.Fatal(err)
	}
	// The confirmation names only the prices that end: Cola has none, so nothing, consumables or not.
	if ending, err := EndingPrices(ctx, pool, s, cola.ID, true, false, now); err != nil || len(ending) != 0 {
		t.Errorf("ending prices = %+v, %v; want none", ending, err)
	}
	if err := change(false, true); err != nil {
		t.Fatalf("taking the Product mark off: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM product_consumables WHERE product_id = $1`, cola.ID); n != 0 {
		t.Errorf("%d lines left without the Product mark, want none", n)
	}
	var deleted int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records, jsonb_object_keys(payload->'before') k
		WHERE action = $1 AND target_id = $2 AND k LIKE 'product_consumables/%'`, ActionUpdateProduct,
		cola.ID).Scan(&deleted); err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Errorf("%d deleted lines in the record of the change, want 2", deleted)
	}
	// Giving the mark back brings nothing back; the consumable and its stock stay.
	if err := change(true, true); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM product_consumables WHERE product_id = $1`, cola.ID); n != 0 {
		t.Errorf("giving the mark back brought back %d lines", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM products p JOIN stock_balances b ON b.product_id = p.id
		WHERE p.id = $1 AND p.is_consumable AND b.quantity = 300`, cup.ID); n != 1 {
		t.Error("the consumable or its stock changed")
	}
}
