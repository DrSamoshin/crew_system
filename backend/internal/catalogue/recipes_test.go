package catalogue

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// recipeCards makes a category with flour (g), milk (ml), a cup (pcs), dough (g, an ingredient),
// a croissant (pcs, ingredient and product) and a cappuccino (pcs, only a product).
func recipeCards(t *testing.T) (*pgxpool.Pool, *access.Subject, map[string]Product) {
	t.Helper()
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	c, err := CreateCategory(ctx, pool, s, "Kitchen", now)
	if err != nil {
		t.Fatal(err)
	}
	cards := map[string]Product{}
	for _, d := range []Draft{
		{Name: "Flour", BaseUnit: UnitGram, Ingredient: true},
		{Name: "Milk", BaseUnit: UnitMillilitre, Ingredient: true},
		{Name: "Cup", BaseUnit: UnitPiece, Ingredient: true},
		{Name: "Dough", BaseUnit: UnitGram, Ingredient: true},
		{Name: "Croissant", BaseUnit: UnitPiece, Ingredient: true, Sold: true},
		{Name: "Cappuccino", BaseUnit: UnitPiece, Sold: true},
	} {
		d.CategoryID = c.ID
		p, err := CreateProduct(ctx, pool, s, d, now)
		if err != nil {
			t.Fatal(err)
		}
		cards[d.Name] = p
	}
	return pool, s, cards
}

func lineOf(p Product, quantity, unit string) LineDraft {
	return LineDraft{InputID: p.ID, Quantity: quantity, Unit: unit}
}

func TestARecipeIsSavedWholeAndAnswersWhatOneTakes(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	// Dough for 3000 g: 2.5 kg of flour and 1 l of milk.
	r, err := SaveRecipe(ctx, pool, s, cards["Dough"].ID, RecipeDraft{Yield: "3000", Minutes: "45.5",
		Lines: []LineDraft{lineOf(cards["Milk"], "1", UnitLitre), lineOf(cards["Flour"], "2.5", UnitKilogram)}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Yield != "3000.0000" || r.Minutes != "45.50" || r.BaseUnit != UnitGram || len(r.Lines) != 2 {
		t.Fatalf("saved = %+v", r)
	}
	// By the input's name; in its base unit.
	if l := r.Lines[0]; l.InputName != "Flour" || l.BaseUnit != UnitGram || l.Quantity != "2500.0000" ||
		l.PerOne != "0.8333" {
		t.Errorf("flour = %+v", l)
	}
	if l := r.Lines[1]; l.InputName != "Milk" || l.Quantity != "1000.0000" || l.PerOne != "0.3333" {
		t.Errorf("milk = %+v", l)
	}
	// One of six takes 1 / 6 = 0.16666… of a croissant, rounded half up once: 0.1667; and 0.0001 / 6 of
	// a cup rounds to nothing.
	r, err = SaveRecipe(ctx, pool, s, cards["Cappuccino"].ID, RecipeDraft{Yield: "6",
		Lines: []LineDraft{lineOf(cards["Croissant"], "1", UnitPiece), lineOf(cards["Cup"], "0.0001", UnitPiece)}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Minutes != "" || r.Lines[0].InputName != "Croissant" || r.Lines[0].PerOne != "0.1667" ||
		r.Lines[1].PerOne != "0.0000" {
		t.Errorf("cappuccino = %+v", r)
	}
	// Exactly on a half rounds up: 0.0001 / 2 = 0.00005 → 0.0001.
	if got := perOne("0.0001", "2.0000"); got != "0.0001" {
		t.Errorf("0.0001 / 2 = %s, want 0.0001 rounded half up", got)
	}
	if got := perOne("0.0003", "2.0000"); got != "0.0002" {
		t.Errorf("0.0003 / 2 = %s, want 0.0002 rounded half up", got)
	}
	// Saved again whole: the lines are replaced.
	r, err = SaveRecipe(ctx, pool, s, cards["Cappuccino"].ID, RecipeDraft{Yield: "1", Minutes: "2",
		Lines: []LineDraft{lineOf(cards["Milk"], "180", UnitMillilitre), lineOf(cards["Cup"], "1", UnitPiece)}}, now)
	if err != nil || len(r.Lines) != 2 || r.Lines[0].InputName != "Cup" || r.Lines[1].PerOne != "180.0000" {
		t.Errorf("saved again = %+v %v", r, err)
	}
	read, err := ReadRecipe(ctx, pool, subject(t, pool, viewer), cards["Cappuccino"].ID)
	if err != nil || read.Yield != "1.0000" || read.Minutes != "2.00" || len(read.Lines) != 2 {
		t.Errorf("read = %+v %v", read, err)
	}
	// No lines removes the recipe, its quantity and minutes with it.
	r, err = SaveRecipe(ctx, pool, s, cards["Cappuccino"].ID, RecipeDraft{Yield: "5", Minutes: "3"}, now)
	if err != nil || r.Yield != "" || r.Minutes != "" || len(r.Lines) != 0 {
		t.Errorf("removed = %+v %v", r, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM recipe_lines WHERE product_id = $1`, cards["Cappuccino"].ID); n != 0 {
		t.Errorf("lines left = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM products WHERE id = $1 AND recipe_yield IS NULL
		AND recipe_minutes IS NULL`, cards["Cappuccino"].ID); n != 1 {
		t.Error("the quantity and minutes stayed without a recipe")
	}
	// The list answers what the recipe is for.
	list, err := Products(ctx, pool, s, Filter{Kind: KindAll, Search: "dough"}, now)
	if err != nil || len(list) != 1 || list[0].RecipeYield != "3000.0000" {
		t.Errorf("list = %+v %v", list, err)
	}
}

func TestARecipeRefusesWhatCannotGoIntoIt(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	flour, milk, cup := cards["Flour"], cards["Milk"], cards["Cup"]
	dough := cards["Dough"].ID
	var theirs pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored,
		created_at, updated_at) SELECT gen_random_uuid(), $1, id, 'Theirs', 'g', true, now(), now()
		FROM product_categories WHERE org_id = $1 RETURNING id`, otherID).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		what string
		d    RecipeDraft
		want error
	}{
		{"no quantity it is for", RecipeDraft{Lines: []LineDraft{lineOf(flour, "1", UnitGram)}}, ErrRecipeYield},
		{"a quantity of zero", RecipeDraft{Yield: "0", Lines: []LineDraft{lineOf(flour, "1", UnitGram)}}, ErrRecipeYield},
		{"five decimals in the yield", RecipeDraft{Yield: "1.00001", Lines: []LineDraft{lineOf(flour, "1", UnitGram)}}, ErrRecipeYield},
		{"negative minutes", RecipeDraft{Yield: "1", Minutes: "-1", Lines: []LineDraft{lineOf(flour, "1", UnitGram)}}, ErrRecipeMinutes},
		{"three decimals in minutes", RecipeDraft{Yield: "1", Minutes: "1.005", Lines: []LineDraft{lineOf(flour, "1", UnitGram)}}, ErrRecipeMinutes},
		{"a quantity of zero on a line", RecipeDraft{Yield: "1", Lines: []LineDraft{lineOf(flour, "0", UnitGram)}}, ErrRecipeQuantity},
		{"a negative quantity", RecipeDraft{Yield: "1", Lines: []LineDraft{lineOf(flour, "-5", UnitGram)}}, ErrRecipeQuantity},
		{"five decimals on a line", RecipeDraft{Yield: "1", Lines: []LineDraft{lineOf(flour, "0.00001", UnitGram)}}, ErrRecipeQuantity},
		{"not a number", RecipeDraft{Yield: "1", Lines: []LineDraft{lineOf(flour, "1e3", UnitGram)}}, ErrRecipeQuantity},
		{"grams of milk", RecipeDraft{Yield: "1", Lines: []LineDraft{lineOf(milk, "100", UnitGram)}}, ErrRecipeUnit},
		{"litres of flour", RecipeDraft{Yield: "1", Lines: []LineDraft{lineOf(flour, "1", UnitLitre)}}, ErrRecipeUnit},
		{"kilograms of cups", RecipeDraft{Yield: "1", Lines: []LineDraft{lineOf(cup, "1", UnitKilogram)}}, ErrRecipeUnit},
		{"flour twice", RecipeDraft{Yield: "1", Lines: []LineDraft{lineOf(flour, "1", UnitGram), lineOf(flour, "1", UnitKilogram)}}, ErrRecipeInputTwice},
		{"itself", RecipeDraft{Yield: "1", Lines: []LineDraft{{InputID: dough, Quantity: "1", Unit: UnitGram}}}, ErrRecipeSelf},
		{"another organisation's card", RecipeDraft{Yield: "1", Lines: []LineDraft{{InputID: theirs, Quantity: "1", Unit: UnitGram}}}, ErrRecipeInputUnknown},
		{"a product that is not an ingredient", RecipeDraft{Yield: "1", Lines: []LineDraft{lineOf(cards["Cappuccino"], "1", UnitPiece)}}, ErrRecipeNotIngredient},
	} {
		if _, err := SaveRecipe(ctx, pool, s, dough, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM recipe_lines`); n != 0 {
		t.Errorf("a refused recipe left %d lines", n)
	}
	// Croissants take dough; dough taking croissants would contain itself through the croissant's
	// recipe, and so would flour's recipe taking croissants: croissant → dough → flour.
	if _, err := SaveRecipe(ctx, pool, s, cards["Croissant"].ID, RecipeDraft{Yield: "40",
		Lines: []LineDraft{lineOf(cards["Dough"], "3", UnitKilogram)}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveRecipe(ctx, pool, s, dough, RecipeDraft{Yield: "1000",
		Lines: []LineDraft{lineOf(flour, "800", UnitGram)}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveRecipe(ctx, pool, s, dough, RecipeDraft{Yield: "1000",
		Lines: []LineDraft{lineOf(cards["Croissant"], "1", UnitPiece)}}, now); !errors.Is(err, ErrRecipeCycle) {
		t.Errorf("dough taking croissants: error %v, want %v", err, ErrRecipeCycle)
	}
	if _, err := SaveRecipe(ctx, pool, s, flour.ID, RecipeDraft{Yield: "1000",
		Lines: []LineDraft{lineOf(cards["Croissant"], "1", UnitPiece)}}, now); !errors.Is(err, ErrRecipeCycle) {
		t.Errorf("flour taking croissants: error %v, want %v", err, ErrRecipeCycle)
	}
	// Rights: reading needs catalog.view, saving catalog.edit; another organisation's card is not found.
	if _, err := SaveRecipe(ctx, pool, subject(t, pool, viewer), dough, RecipeDraft{}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("saving without catalog.edit: error %v", err)
	}
	if _, err := ReadRecipe(ctx, pool, subject(t, pool, pricer), dough); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("reading without catalog.view: error %v", err)
	}
	if _, err := ReadRecipe(ctx, pool, s, theirs); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("reading another organisation's: error %v", err)
	}
	if _, err := SaveRecipe(ctx, pool, s, theirs, RecipeDraft{}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("saving another organisation's: error %v", err)
	}
}

func TestARecipeChangeIsRecorded(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	dough := cards["Dough"].ID
	if _, err := SaveRecipe(ctx, pool, s, dough, RecipeDraft{Yield: "1000", Minutes: "30",
		Lines: []LineDraft{lineOf(cards["Flour"], "800", UnitGram)}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveRecipe(ctx, pool, s, dough, RecipeDraft{Yield: "2000",
		Lines: []LineDraft{lineOf(cards["Milk"], "0.5", UnitLitre)}}, now); err != nil {
		t.Fatal(err)
	}
	v, _ := dough.Value()
	key := "products/" + v.(string)
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND org_id = $2
		AND payload->'before'->$3::text->>'recipe_yield' = '1000.0000'
		AND payload->'after'->$3::text->>'recipe_yield' = '2000.0000'
		AND payload->'before'->$3::text->>'recipe_minutes' = '30.00'
		AND payload->'after'->$3::text->'recipe_minutes' = 'null'::jsonb
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'before') k WHERE k LIKE 'recipe_lines/%') = 1
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'after') k WHERE k LIKE 'recipe_lines/%') = 1`,
		ActionSaveRecipe, orgID, key); n != 1 {
		t.Errorf("the change is recorded %d times with its old and new values, want 1", n)
	}
	// A card in the recipe of another is in use: it is hidden, not deleted, and keeps its unit.
	if err := DeleteProduct(ctx, pool, s, cards["Milk"].ID, now); !errors.Is(err, ErrInUse) {
		t.Errorf("deleting an input: error %v, want %v", err, ErrInUse)
	}
}
