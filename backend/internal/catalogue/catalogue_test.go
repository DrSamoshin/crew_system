package catalogue

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

// 2026-12-27 23:30 UTC: already the 28th in Vilnius, still the 27th in UTC.
var now = time.Date(2026, 12, 27, 23, 30, 0, 0, time.UTC)

const (
	orgID   = "00000000-0000-0000-0000-00000000ea01"
	otherID = "00000000-0000-0000-0000-00000000eb01"
	vilnius = "00000000-0000-0000-0000-00000000ea11" // a point in Europe/Vilnius
	london  = "00000000-0000-0000-0000-00000000ea12" // a point in UTC
	owner   = "00000000-0000-0000-0000-0000000000e1" // holds Owner
	viewer  = "00000000-0000-0000-0000-0000000000e2" // org.catalog.view only
	pricer  = "00000000-0000-0000-0000-0000000000e3" // point.prices.edit in an organisation role
	nobody  = "00000000-0000-0000-0000-0000000000e4" // org.staff.view only
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

// fixture: an organisation with two points and four employees, each holding one role since
// 2026-01-01, and another organisation with a category of its own, whose id it returns.
func fixture(t *testing.T) (*pgxpool.Pool, pgtype.UUID) {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, o := range []string{orgID, otherID} {
		exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Org', now(), now())`, o)
	}
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $3, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now()),
		       ($2, $3, 'Soho', 'UTC', '2026-01-01', now(), now())`, vilnius, london, orgID)
	give := func(user, name string, isOwner bool, rights []access.Right) {
		t.Helper()
		var roleID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, $2, $3, now(), now()) RETURNING id::text`,
			orgID, name, isOwner).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, string(r))
		}
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		var empID string
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`,
			orgID, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now())`, empID, roleID)
	}
	give(owner, "Owner", true, access.OwnerRights())
	give(viewer, "Chef", false, []access.Right{access.OrgCatalogView})
	give(pricer, "Pricer", false, []access.Right{access.PointPricesEdit})
	give(nobody, "HR", false, []access.Right{access.OrgStaffView})
	var foreign string
	if err := pool.QueryRow(ctx, `INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Theirs', now(), now()) RETURNING id::text`, otherID).Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	return pool, uuid(t, foreign)
}

func subject(t *testing.T, pool *pgxpool.Pool, user string) *access.Subject {
	t.Helper()
	s, err := access.Load(context.Background(), pool, uuid(t, user), uuid(t, orgID), now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func categoryNames(list []Category) string {
	var out []string
	for _, c := range list {
		out = append(out, c.Name)
	}
	return strings.Join(out, ",")
}

func productNames(list []Product) string {
	var out []string
	for _, p := range list {
		out = append(out, p.Name)
	}
	return strings.Join(out, ",")
}

func TestCategoriesAreReadWithCatalogView(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	if list, err := Categories(ctx, pool, s); err != nil || len(list) != 0 {
		t.Fatalf("a new organisation has categories: %+v %v", list, err)
	}
	dairy, err := CreateCategory(ctx, pool, s, " Молоко ", now)
	if err != nil || dairy.Name != "Молоко" || dairy.Hidden || dairy.Products != 0 {
		t.Fatalf("create: %+v %v", dairy, err)
	}
	for _, n := range []string{"cups", "Coffee"} {
		if _, err := CreateCategory(ctx, pool, s, n, now); err != nil {
			t.Fatal(err)
		}
	}
	old, err := CreateCategory(ctx, pool, s, "Archive", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateCategory(ctx, pool, s, old.ID, "Archive", true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateProduct(ctx, pool, s, Draft{Name: "Milk", CategoryID: dairy.ID, BaseUnit: UnitMillilitre,
		Ingredient: true}, now); err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{owner, viewer} {
		list, err := Categories(ctx, pool, subject(t, pool, user))
		if err != nil {
			t.Fatalf("%s reads: %v", user, err)
		}
		if got := categoryNames(list); got != "Coffee,cups,Молоко,Archive" {
			t.Errorf("%s reads %s", user, got)
		}
		if !list[3].Hidden || list[0].Hidden || list[2].Products != 1 {
			t.Errorf("%s reads %+v", user, list)
		}
	}
	for _, user := range []string{pricer, nobody} {
		if _, err := Categories(ctx, pool, subject(t, pool, user)); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s without catalog.view: error %v, want %v", user, err, access.ErrNotFound)
		}
		if _, err := Products(ctx, pool, subject(t, pool, user), Filter{Kind: KindAll}, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s lists cards without catalog.view: error %v, want %v", user, err, access.ErrNotFound)
		}
	}
}

func TestWritesNeedCatalogEdit(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	c, err := CreateCategory(ctx, pool, subject(t, pool, owner), "Dairy", now)
	if err != nil {
		t.Fatal(err)
	}
	p, err := CreateProduct(ctx, pool, subject(t, pool, owner), Draft{Name: "Milk", CategoryID: c.ID,
		BaseUnit: UnitMillilitre, Ingredient: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	d := Draft{Name: "Cream", CategoryID: c.ID, BaseUnit: UnitMillilitre, Ingredient: true}
	for _, user := range []string{viewer, pricer, nobody} {
		s := subject(t, pool, user)
		if _, err := CreateCategory(ctx, pool, s, "Other", now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s creates a category: error %v", user, err)
		}
		if _, err := UpdateCategory(ctx, pool, s, c.ID, "Other", true, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s changes a category: error %v", user, err)
		}
		if err := DeleteCategory(ctx, pool, s, c.ID, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s deletes a category: error %v", user, err)
		}
		if _, err := CreateProduct(ctx, pool, s, d, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s creates a card: error %v", user, err)
		}
		if _, err := UpdateProduct(ctx, pool, s, p.ID, d, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s changes a card: error %v", user, err)
		}
		if err := DeleteProduct(ctx, pool, s, p.ID, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s deletes a card: error %v", user, err)
		}
	}
}

func TestACategoryNameIsNotRepeatedWhateverItsCase(t *testing.T) {
	pool, foreign := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	dairy, err := CreateCategory(ctx, pool, s, "Dairy", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateCategory(ctx, pool, s, "DAIRY", now); !errors.Is(err, ErrCategoryNameTaken) {
		t.Errorf("the name in another case: error %v", err)
	}
	if _, err := CreateCategory(ctx, pool, s, "theirs", now); err != nil {
		t.Errorf("another organisation's name: %v", err)
	}
	if _, err := UpdateCategory(ctx, pool, s, dairy.ID, "THEIRS", false, now); !errors.Is(err, ErrCategoryNameTaken) {
		t.Errorf("renaming to a name taken: error %v", err)
	}
	if u, err := UpdateCategory(ctx, pool, s, dairy.ID, "dairy", false, now); err != nil || u.Name != "dairy" {
		t.Errorf("renaming in another case: %+v %v", u, err)
	}
	for _, n := range []string{"  ", strings.Repeat("я", 101)} {
		if _, err := CreateCategory(ctx, pool, s, n, now); !errors.Is(err, ErrCategoryName) {
			t.Errorf("name %q: error %v", n, err)
		}
	}
	if _, err := UpdateCategory(ctx, pool, s, foreign, "Mine", false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("changing another organisation's: error %v", err)
	}
	if err := DeleteCategory(ctx, pool, s, foreign, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting another organisation's: error %v", err)
	}
}

func TestACategoryWithCardsIsHiddenNotDeleted(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	dairy, err := CreateCategory(ctx, pool, s, "Dairy", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateProduct(ctx, pool, s, Draft{Name: "Milk", CategoryID: dairy.ID, BaseUnit: UnitMillilitre,
		Ingredient: true}, now); err != nil {
		t.Fatal(err)
	}
	if err := DeleteCategory(ctx, pool, s, dairy.ID, now); !errors.Is(err, ErrCategoryHasProducts) {
		t.Errorf("deleting a category with a card: error %v, want %v", err, ErrCategoryHasProducts)
	}
	if h, err := UpdateCategory(ctx, pool, s, dairy.ID, "Dairy", true, now); err != nil || !h.Hidden || h.Products != 1 {
		t.Errorf("hiding it: %+v %v", h, err)
	}
	empty, err := CreateCategory(ctx, pool, s, "Cups", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := DeleteCategory(ctx, pool, s, empty.ID, now); err != nil {
		t.Errorf("deleting an empty category: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM product_categories WHERE org_id = $1`, orgID); n != 1 {
		t.Errorf("categories left = %d, want 1", n)
	}
}

func TestACardHasANameAUnitAndAMark(t *testing.T) {
	pool, foreign := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	dairy, err := CreateCategory(ctx, pool, s, "Dairy", now)
	if err != nil {
		t.Fatal(err)
	}
	ok := Draft{Name: " Milk ", CategoryID: dairy.ID, BaseUnit: UnitMillilitre, Ingredient: true, Sold: true}
	milk, err := CreateProduct(ctx, pool, s, ok, now)
	if err != nil {
		t.Fatal(err)
	}
	if milk.Name != "Milk" || milk.CategoryName != "Dairy" || !milk.Ingredient || !milk.Sold || milk.Hidden ||
		milk.RecipeYield != "" {
		t.Errorf("created = %+v", milk)
	}
	for _, c := range []struct {
		what string
		d    Draft
		want error
	}{
		{"neither mark", Draft{Name: "Cup", CategoryID: dairy.ID, BaseUnit: UnitPiece}, ErrMarks},
		{"kilograms", Draft{Name: "Flour", CategoryID: dairy.ID, BaseUnit: "kg", Ingredient: true}, ErrUnit},
		{"litres", Draft{Name: "Water", CategoryID: dairy.ID, BaseUnit: "l", Ingredient: true}, ErrUnit},
		{"no name", Draft{Name: " ", CategoryID: dairy.ID, BaseUnit: UnitPiece, Ingredient: true}, ErrName},
		{"a long name", Draft{Name: strings.Repeat("я", 101), CategoryID: dairy.ID, BaseUnit: UnitPiece, Sold: true}, ErrName},
		{"the name in another case", Draft{Name: "MILK", CategoryID: dairy.ID, BaseUnit: UnitPiece, Sold: true}, ErrNameTaken},
		{"another organisation's category", Draft{Name: "Cup", CategoryID: foreign, BaseUnit: UnitPiece, Sold: true}, ErrCategoryUnknown},
	} {
		if _, err := CreateProduct(ctx, pool, s, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	for _, u := range []string{UnitGram, UnitPiece} {
		if _, err := CreateProduct(ctx, pool, s, Draft{Name: "Card " + u, CategoryID: dairy.ID, BaseUnit: u,
			Sold: true}, now); err != nil {
			t.Errorf("unit %s: %v", u, err)
		}
	}
	// A hidden category is not offered for a card; a card in it keeps it.
	if _, err := UpdateCategory(ctx, pool, s, dairy.ID, "Dairy", true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateProduct(ctx, pool, s, Draft{Name: "Cream", CategoryID: dairy.ID, BaseUnit: UnitMillilitre,
		Ingredient: true}, now); !errors.Is(err, ErrCategoryHidden) {
		t.Errorf("a card in a hidden category: error %v, want %v", err, ErrCategoryHidden)
	}
	ok.Name = "Milk 3.2%"
	if _, err := UpdateProduct(ctx, pool, s, milk.ID, ok, now); err != nil {
		t.Errorf("a card keeps its hidden category: %v", err)
	}
	cups, err := CreateCategory(ctx, pool, s, "Cups", now)
	if err != nil {
		t.Fatal(err)
	}
	ok.CategoryID = cups.ID
	if _, err := UpdateProduct(ctx, pool, s, milk.ID, ok, now); err != nil {
		t.Fatal(err)
	}
	ok.CategoryID = dairy.ID
	if _, err := UpdateProduct(ctx, pool, s, milk.ID, ok, now); !errors.Is(err, ErrCategoryHidden) {
		t.Errorf("moving a card into a hidden category: error %v, want %v", err, ErrCategoryHidden)
	}
}

func TestTheListFiltersAndCountsThePointsSelling(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	dairy, err := CreateCategory(ctx, pool, s, "Dairy", now)
	if err != nil {
		t.Fatal(err)
	}
	bakery, err := CreateCategory(ctx, pool, s, "Bakery", now)
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string, c Category, unit string, ingredient, sold bool) Product {
		t.Helper()
		p, err := CreateProduct(ctx, pool, s, Draft{Name: name, CategoryID: c.ID, BaseUnit: unit,
			Ingredient: ingredient, Sold: sold}, now)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	milk := add("milk", dairy, UnitMillilitre, true, false)
	add("Flour", bakery, UnitGram, true, false)
	croissant := add("Croissant", bakery, UnitPiece, true, true)
	cake := add("Cake 100%_off", bakery, UnitPiece, false, true)
	exec(t, pool, `UPDATE products SET recipe_yield = 10 WHERE id = $1`, croissant.ID)
	price := func(p Product, point, kind string, value any, day string) {
		t.Helper()
		exec(t, pool, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, now(), now())`, p.ID, point, kind, value, day)
	}
	// The croissant: sold at both points.
	price(croissant, vilnius, "external", "2.50", "2026-12-01")
	price(croissant, london, "external", "2.70", "2026-12-01")
	// The cake: at Mira from the 28th — today there by its timezone, tomorrow at Soho; and an
	// internal price, which does not make it sold.
	price(cake, vilnius, "external", "5", "2026-12-28")
	price(cake, london, "external", "5", "2026-12-28")
	price(cake, london, "internal", "3", "2026-12-01")
	// Milk: withdrawn at Mira by a row with no price.
	price(milk, vilnius, "external", "1", "2026-11-01")
	price(milk, vilnius, "external", nil, "2026-12-01")
	// Flour is sold at two points that do not work today: one closed from today in UTC, one opening
	// tomorrow.
	flour := list0(t, pool, "Flour")
	exec(t, pool, `INSERT INTO points (id, org_id, name, timezone, opens_on, closes_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Closed', 'UTC', '2026-01-01', '2026-12-27', now(), now()),
		       (gen_random_uuid(), $1, 'Soon', 'UTC', '2026-12-28', NULL, now(), now())`, orgID)
	exec(t, pool, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
		updated_at) SELECT gen_random_uuid(), $1, id, 'external', 1, '2026-12-01', now(), now() FROM points
		WHERE name IN ('Closed', 'Soon')`, flour)

	list, err := Products(ctx, pool, s, Filter{Kind: KindAll}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := productNames(list); got != "Cake 100%_off,Croissant,Flour,milk" {
		t.Errorf("all = %s", got)
	}
	sold := map[string]int64{}
	for _, p := range list {
		sold[p.Name] = p.PointsSold
	}
	if sold["Croissant"] != 2 || sold["Cake 100%_off"] != 1 || sold["milk"] != 0 || sold["Flour"] != 0 {
		t.Errorf("points selling = %v", sold)
	}
	if list[1].RecipeYield != "10.0000" || list[1].CategoryName != "Bakery" || list[0].RecipeYield != "" {
		t.Errorf("rows = %+v", list)
	}
	for _, c := range []struct {
		f    Filter
		want string
	}{
		{Filter{Kind: KindIngredients}, "Croissant,Flour,milk"},
		{Filter{Kind: KindProducts}, "Cake 100%_off,Croissant"},
		{Filter{Kind: KindAll, CategoryID: dairy.ID}, "milk"},
		{Filter{Kind: KindAll, Search: "  MIL "}, "milk"},
		{Filter{Kind: KindAll, Search: "%_"}, "Cake 100%_off"},
		{Filter{Kind: KindAll, Search: "_"}, "Cake 100%_off"},
		{Filter{Kind: KindProducts, CategoryID: bakery.ID, Search: "cro"}, "Croissant"},
	} {
		list, err := Products(ctx, pool, s, c.f, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := productNames(list); got != c.want {
			t.Errorf("%+v = %s, want %s", c.f, got, c.want)
		}
	}
	if _, err := UpdateProduct(ctx, pool, s, milk.ID, Draft{Name: "milk", CategoryID: dairy.ID,
		BaseUnit: UnitMillilitre, Ingredient: true, Hidden: true}, now); err != nil {
		t.Fatal(err)
	}
	if list, _ := Products(ctx, pool, s, Filter{Kind: KindAll}, now); productNames(list) != "Cake 100%_off,Croissant,Flour" {
		t.Errorf("a hidden card is listed: %s", productNames(list))
	}
	list, err = Products(ctx, pool, subject(t, pool, viewer), Filter{Kind: KindIngredients, OnlyHidden: true}, now)
	if err != nil || productNames(list) != "milk" || !list[0].Hidden {
		t.Errorf("only hidden on request: %+v %v", list, err)
	}
	// The other filters go on working on the hidden cards.
	if list, err := Products(ctx, pool, s, Filter{Kind: KindProducts, OnlyHidden: true}, now); err != nil || len(list) != 0 {
		t.Errorf("hidden products: %+v %v, want none", list, err)
	}
}

// list0 finds a card of the organisation by name.
func list0(t *testing.T, pool *pgxpool.Pool, name string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM products WHERE org_id = $1 AND name = $2`,
		orgID, name).Scan(&id); err != nil {
		t.Fatalf("card %s: %v", name, err)
	}
	return id
}

func TestACardUsedIsHiddenAndKeepsItsUnit(t *testing.T) {
	pool, foreign := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	bakery, err := CreateCategory(ctx, pool, s, "Bakery", now)
	if err != nil {
		t.Fatal(err)
	}
	add := func(name, unit string, ingredient, sold bool) Product {
		t.Helper()
		p, err := CreateProduct(ctx, pool, s, Draft{Name: name, CategoryID: bakery.ID, BaseUnit: unit,
			Ingredient: ingredient, Sold: sold}, now)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	draft := func(p Product) Draft {
		return Draft{Name: p.Name, CategoryID: p.CategoryID, BaseUnit: p.BaseUnit, Ingredient: p.Ingredient, Sold: p.Sold}
	}
	flour := add("Flour", UnitGram, true, false)
	bread := add("Bread", UnitPiece, false, true)
	sugar := add("Sugar", UnitGram, true, false)
	salt := add("Salt", UnitGram, true, false)
	spare := add("Spare", UnitGram, true, false)
	yeast := add("Yeast", UnitGram, true, false)
	oats := add("Oats", UnitGram, true, false)
	rye := add("Rye", UnitGram, true, false)

	// Bread is made of flour: both are used.
	exec(t, pool, `UPDATE products SET recipe_yield = 10 WHERE id = $1`, bread.ID)
	exec(t, pool, `INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 5000, now(), now())`, bread.ID, flour.ID)
	// Sugar has a price; salt a batch, empty.
	exec(t, pool, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 'internal', 1, '2026-12-01', now(), now())`, sugar.ID, vilnius)
	exec(t, pool, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 0.001, 0, now(), now(), now())`, vilnius, salt.ID)
	// Yeast only a movement: a card with a movement is used, whatever is left of its batches (#785).
	exec(t, pool, `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, occurred_on,
		created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 10, 0, '2026-12-01', now())`, vilnius, yeast.ID)
	// Oats only a line of an open count.
	exec(t, pool, `WITH u AS (SELECT user_id FROM employees WHERE org_id = $3 LIMIT 1),
		i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, created_at, updated_at)
			SELECT gen_random_uuid(), $1, '2026-12-01', u.user_id, now(), now() FROM u RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 1, now(), now(), now() FROM i`, vilnius, oats.ID, orgID)

	// Rye only a line of an order (#799).
	exec(t, pool, `WITH o AS (INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, 1, '2026-12-01', 'to_stock', 'point', 'open', now(), now()) RETURNING id)
		INSERT INTO order_lines (id, order_id, position, product_id, quantity, created_at)
		SELECT gen_random_uuid(), o.id, 1, $2, 1, now() FROM o`, vilnius, rye.ID)

	// In use now: in another card's recipe, in an open count, in an open order. The rest is only used, which stops no
	// deleting (#1392): see deleting_test.go.
	for _, p := range []Product{flour, oats, rye} {
		if err := DeleteProduct(ctx, pool, s, p.ID, now); !errors.Is(err, ErrInUse) {
			t.Errorf("deleting %s, in use: error %v, want %v", p.Name, err, ErrInUse)
		}
	}
	for _, p := range []Product{flour, bread, sugar, salt, yeast, oats, rye} {
		d := draft(p)
		d.BaseUnit = UnitMillilitre
		if _, err := UpdateProduct(ctx, pool, s, p.ID, d, now); !errors.Is(err, ErrUnitFixed) {
			t.Errorf("changing the unit of %s, used: error %v, want %v", p.Name, err, ErrUnitFixed)
		}
		d = draft(p)
		d.Hidden = true
		if h, err := UpdateProduct(ctx, pool, s, p.ID, d, now); err != nil || !h.Hidden {
			t.Errorf("hiding %s: %+v %v", p.Name, h, err)
		}
	}
	// An empty batch is no balance: salt may stop being an ingredient. A batch with goods keeps it one.
	d := draft(salt)
	d.Ingredient, d.Sold = false, true
	if _, err := UpdateProduct(ctx, pool, s, salt.ID, d, now); err != nil {
		t.Errorf("salt with an empty batch stops being an ingredient: %v", err)
	}
	exec(t, pool, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 0.002, -5, now(), now(), now())`, london, sugar.ID)
	d = draft(sugar)
	d.Ingredient, d.Sold = false, true
	if _, err := UpdateProduct(ctx, pool, s, sugar.ID, d, now); !errors.Is(err, ErrIngredientInStock) {
		t.Errorf("sugar with a balance stops being an ingredient: error %v, want %v", err, ErrIngredientInStock)
	}
	// A card used nowhere changes its unit and is deleted.
	d = draft(spare)
	d.BaseUnit = UnitPiece
	if u, err := UpdateProduct(ctx, pool, s, spare.ID, d, now); err != nil || u.BaseUnit != UnitPiece {
		t.Errorf("changing the unit of a card used nowhere: %+v %v", u, err)
	}
	if err := DeleteProduct(ctx, pool, s, spare.ID, now); err != nil {
		t.Errorf("deleting a card used nowhere: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM products WHERE id = $1`, spare.ID); n != 0 {
		t.Error("the card used nowhere is still there")
	}
	// Another organisation's card is not found.
	var theirs pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'Theirs', 'g', true, now(), now())
		RETURNING id`, otherID, foreign).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateProduct(ctx, pool, s, theirs, Draft{Name: "Mine", CategoryID: bakery.ID, BaseUnit: UnitGram,
		Ingredient: true}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("changing another organisation's card: error %v", err)
	}
	if err := DeleteProduct(ctx, pool, s, theirs, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting another organisation's card: error %v", err)
	}
}

func TestEveryWriteIsRecordedWithOldAndNewValues(t *testing.T) {
	pool, _ := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	dairy, err := CreateCategory(ctx, pool, s, "Dairy", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateCategory(ctx, pool, s, dairy.ID, "Milk things", false, now); err != nil {
		t.Fatal(err)
	}
	milk, err := CreateProduct(ctx, pool, s, Draft{Name: "Milk", CategoryID: dairy.ID, BaseUnit: UnitMillilitre,
		Ingredient: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateProduct(ctx, pool, s, milk.ID, Draft{Name: "Milk", CategoryID: dairy.ID, BaseUnit: UnitGram,
		Ingredient: true, Sold: true, Hidden: true}, now); err != nil {
		t.Fatal(err)
	}
	if err := DeleteProduct(ctx, pool, s, milk.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := DeleteCategory(ctx, pool, s, dairy.ID, now); err != nil {
		t.Fatal(err)
	}
	key := func(table string, id pgtype.UUID) string {
		v, _ := id.Value()
		return table + "/" + v.(string)
	}
	for action, c := range map[string]struct {
		key, where string
	}{
		ActionCreateCategory: {key("product_categories", dairy.ID), `payload->'after'->$3::text->>'name' = 'Dairy'`},
		ActionUpdateCategory: {key("product_categories", dairy.ID), `payload->'before'->$3::text->>'name' = 'Dairy'
			AND payload->'after'->$3::text->>'name' = 'Milk things'`},
		ActionDeleteCategory: {key("product_categories", dairy.ID), `payload->'before'->$3::text->>'name' = 'Milk things'`},
		ActionCreateProduct: {key("products", milk.ID), `payload->'after'->$3::text->>'base_unit' = 'ml'
			AND (payload->'after'->$3::text->>'is_stored')::boolean`},
		ActionUpdateProduct: {key("products", milk.ID), `payload->'before'->$3::text->>'base_unit' = 'ml'
			AND payload->'after'->$3::text->>'base_unit' = 'g'
			AND NOT (payload->'before'->$3::text->>'is_sold')::boolean
			AND (payload->'after'->$3::text->>'is_sold')::boolean
			AND NOT (payload->'after'->$3::text->>'is_active')::boolean`},
		ActionDeleteProduct: {key("products", milk.ID), `payload->'before'->$3::text->>'name' = 'Milk'`},
	} {
		if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND org_id = $2 AND `+c.where,
			action, orgID, c.key); n != 1 {
			t.Errorf("%s: %d records, want 1", action, n)
		}
	}
}
