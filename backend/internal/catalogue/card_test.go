package catalogue

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func cardID(n byte) pgtype.UUID { return pgtype.UUID{Bytes: [16]byte{15: n}, Valid: true} }

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func decp(s string) *decimal.Decimal { d := dec(s); return &d }

// The croissant of the mock-up: 40 pieces in 60 minutes from flour, butter, milk, eggs, sugar, yeast
// and a box each, priced at a kitchen. 21.05 for 40 is 0.53 a piece; 1.5 minutes at 18.00 an hour add
// 0.45, so the production price is 0.98.
func croissantCalc() (*calc, pgtype.UUID) {
	croissant := cardID(1)
	lines := []struct {
		n        byte
		name     string
		quantity string
		price    string // per base unit
	}{
		{2, "Flour", "2400", "0.0009"},
		{3, "Butter", "1600", "0.0084"},
		{4, "Milk", "1200", "0.00105"},
		{5, "Eggs", "6", "0.22"},
		{6, "Sugar", "300", "0.0011"},
		{7, "Yeast", "90", "0.006"},
		{8, "Box", "40", "0.05"},
	}
	n := &node{name: "Croissant", yield: dec("40"), minutes: decp("60")}
	c := &calc{recipes: map[pgtype.UUID]*node{croissant: n}, last: map[pgtype.UUID]decimal.Decimal{}}
	for _, l := range lines {
		n.lines = append(n.lines, edge{input: cardID(l.n), name: l.name, quantity: dec(l.quantity)})
		c.last[cardID(l.n)] = dec(l.price)
	}
	return c, croissant
}

func TestTheProductionPriceIsTheMaterialCostAndTheTimeAtTheHourOfThePoint(t *testing.T) {
	c, croissant := croissantCalc()
	f := c.figures(croissant, UnitPiece, decp("18"))
	if f.MaterialCost != "0.53" || f.CostsPoint != "0.53" || f.Minutes != "1.50" || f.Hour != "18.00" ||
		f.ProductionPrice != "0.98" || len(f.ProductionMissing) != 0 {
		t.Fatalf("figures = %+v", f)
	}
	// The markup is over the production price.
	f.withPrices("1.10", "")
	if f.InternalMarkup != "12" || f.ExternalMarkup != "" {
		t.Errorf("markups = %+v", f)
	}
	// Without an ended month there is no production price, and it says so.
	f = c.figures(croissant, UnitPiece, nil)
	if f.ProductionPrice != "" || len(f.ProductionMissing) != 1 || f.ProductionMissing[0] != MissingMonth ||
		f.MaterialCost != "0.53" {
		t.Errorf("without a month = %+v", f)
	}
	// The markup then goes over the material cost: 1.10 over 0.53 is 108 %.
	f.withPrices("1.10", "")
	if f.InternalMarkup != "108" {
		t.Errorf("markup over the material cost = %+v", f)
	}
	// Without minutes in the recipe neither.
	c.recipes[croissant].minutes = nil
	f = c.figures(croissant, UnitPiece, decp("18"))
	if f.ProductionPrice != "" || len(f.ProductionMissing) != 1 || f.ProductionMissing[0] != MissingMinutes ||
		len(f.WithoutMinutes) != 1 || f.WithoutMinutes[0].Name != "Croissant" {
		t.Errorf("without minutes = %+v", f)
	}
}

func TestABoughtIngredientThePointNeverHadLeavesNoMaterialCost(t *testing.T) {
	c, croissant := croissantCalc()
	delete(c.last, cardID(3))
	delete(c.last, cardID(2))
	f := c.figures(croissant, UnitPiece, decp("18"))
	if f.MaterialCost != "" || f.CostsPoint != "" || f.ProductionPrice != "" ||
		len(f.ProductionMissing) != 1 || f.ProductionMissing[0] != MissingPrices {
		t.Fatalf("figures = %+v", f)
	}
	// The ingredients without a price are named, by name.
	if len(f.MissingPrices) != 2 || f.MissingPrices[0].Name != "Butter" || f.MissingPrices[1].Name != "Flour" {
		t.Errorf("missing = %+v", f.MissingPrices)
	}
	// What it costs a point that had it is its last price there, and the markup goes over it.
	c.last[croissant] = dec("1.1")
	f = c.figures(croissant, UnitPiece, decp("18"))
	f.withPrices("", "2.60")
	if f.CostsPoint != "1.10" || f.ExternalMarkup != "136" || f.ProductionPrice != "" {
		t.Errorf("at a coffee shop = %+v", f)
	}
}

func TestASemiFinishedOneIsPricedByItsRecipeAndCarriesItsTime(t *testing.T) {
	// Dough: 10 000 g from 6000 g of flour at 0.001 in 120 minutes. Croissants: 40 from 2000 g of dough
	// in 60 minutes. The point never had dough: it costs 0.0006 a gram, 1.20 for the 2000 g.
	croissant, dough, flour := cardID(1), cardID(2), cardID(3)
	c := &calc{
		recipes: map[pgtype.UUID]*node{
			croissant: {name: "Croissant", yield: dec("40"), minutes: decp("60"),
				lines: []edge{{input: dough, name: "Dough", quantity: dec("2000")}}},
			dough: {name: "Dough", yield: dec("10000"), minutes: decp("120"),
				lines: []edge{{input: flour, name: "Flour", quantity: dec("6000")}}},
		},
		last: map[pgtype.UUID]decimal.Decimal{flour: dec("0.001")},
	}
	price, by, missing := c.unitPrice(dough, "Dough", 0)
	if by != PricedByRecipe || len(missing) != 0 || !price.Equal(dec("0.0006")) {
		t.Fatalf("dough = %s %s %v", price, by, missing)
	}
	// One croissant: 0.03 of materials; 1.5 minutes of its own and 2000 / 40 × 120 / 10 000 = 0.6 of dough.
	f := c.figures(croissant, UnitPiece, decp("60"))
	if f.MaterialCost != "0.03" || f.Minutes != "2.10" || f.ProductionPrice != "2.13" {
		t.Errorf("croissant = %+v", f)
	}
	// A recipe on the way without minutes leaves no production price, and is named.
	c.recipes[dough].minutes = nil
	f = c.figures(croissant, UnitPiece, decp("60"))
	if f.ProductionPrice != "" || len(f.WithoutMinutes) != 1 || f.WithoutMinutes[0].Name != "Dough" {
		t.Errorf("without the dough's minutes = %+v", f)
	}
	// Once the point has dough, its last price is taken.
	c.last[dough] = dec("0.0008")
	if price, by, _ = c.unitPrice(dough, "Dough", 0); by != PricedByStock || !price.Equal(dec("0.0008")) {
		t.Errorf("dough in stock = %s %s", price, by)
	}
	// Dough the point had — accepted from another point — adds no minutes, so the dough's missing minutes
	// no longer matter: 2000 × 0.0008 / 40 = 0.04 of materials and 1.5 minutes of its own at 60 an hour.
	f = c.figures(croissant, UnitPiece, decp("60"))
	if f.MaterialCost != "0.04" || f.Minutes != "1.50" || f.ProductionPrice != "1.54" || len(f.WithoutMinutes) != 0 {
		t.Errorf("croissant from dough in stock = %+v", f)
	}
}

func TestFiguresOfACardInGramsArePerKilogram(t *testing.T) {
	syrup, sugar := cardID(1), cardID(2)
	c := &calc{
		recipes: map[pgtype.UUID]*node{syrup: {name: "Syrup", yield: dec("1000"), minutes: decp("30"),
			lines: []edge{{input: sugar, name: "Sugar", quantity: dec("500")}}}},
		last: map[pgtype.UUID]decimal.Decimal{sugar: dec("0.0011")},
	}
	// 0.55 a kilogram of materials; 30 minutes a kilogram at 12.00 add 6.00.
	f := c.figures(syrup, UnitGram, decp("12"))
	if f.MaterialCost != "0.55" || f.Minutes != "30.00" || f.ProductionPrice != "6.55" {
		t.Errorf("syrup = %+v", f)
	}
}

func TestACardWithoutARecipeHasNoProductionPrice(t *testing.T) {
	cola := cardID(1)
	c := &calc{recipes: map[pgtype.UUID]*node{}, last: map[pgtype.UUID]decimal.Decimal{cola: dec("0.8")}}
	f := c.figures(cola, UnitPiece, decp("18"))
	f.withPrices("", "2")
	if f.CostsPoint != "0.80" || f.MaterialCost != "" || f.ProductionPrice != "" ||
		len(f.ProductionMissing) != 1 || f.ProductionMissing[0] != MissingRecipe || f.ExternalMarkup != "150" {
		t.Errorf("cola = %+v", f)
	}
	// Nothing to go over: no markup.
	f = (&calc{recipes: map[pgtype.UUID]*node{}, last: map[pgtype.UUID]decimal.Decimal{}}).figures(cola, UnitPiece, nil)
	f.withPrices("", "2")
	if f.External != "2" || f.ExternalMarkup != "" {
		t.Errorf("without a cost = %+v", f)
	}
}

func TestWhatASaleTakes(t *testing.T) {
	for _, c := range []struct {
		stored, sold, recipe bool
		want                 string
	}{
		{true, false, false, SaleNotSold},
		{true, true, false, SaleItself},
		{true, true, true, SaleItself},
		{false, true, true, SaleRecipe},
		{false, true, false, SaleNeedsRecipe},
	} {
		if got := sale(c.stored, c.sold, c.recipe); got != c.want {
			t.Errorf("sale(%v, %v, %v) = %s, want %s", c.stored, c.sold, c.recipe, got, c.want)
		}
	}
}

func TestTheLastEndedMonth(t *testing.T) {
	for day, want := range map[string]string{"2026-12-28": "2026-11", "2026-01-01": "2025-12"} {
		d, _ := time.Parse(time.DateOnly, day)
		y, m := lastMonth(d)
		if got := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).Format("2006-01"); got != want {
			t.Errorf("lastMonth(%s) = %s, want %s", day, got, want)
		}
	}
}

func TestACardIsOpenedWithItsRecipePricedAtAPoint(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	mira, soho := uuid(t, vilnius), uuid(t, london)
	croissant, dough, flour := cards["Croissant"], cards["Dough"], cards["Flour"]
	if _, err := SaveRecipe(ctx, pool, s, dough.ID, RecipeDraft{Yield: "10000", Minutes: "120",
		Lines: []LineDraft{lineOf(flour, "6", UnitKilogram)}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveRecipe(ctx, pool, s, croissant.ID, RecipeDraft{Yield: "40", Minutes: "60",
		Lines: []LineDraft{lineOf(dough, "2", UnitKilogram)}}, now); err != nil {
		t.Fatal(err)
	}
	// Mira bought flour at 1.00 a kilogram, twice: the later batch holds the last price. Soho accepted
	// croissants at 1.10.
	batch := func(point, product pgtype.UUID, price, quantity string, in time.Time) {
		exec(t, pool, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $5, $5)`, point, product, price,
			quantity, in)
	}
	batch(mira, flour.ID, "0.0012", "1000", now.Add(-48*time.Hour))
	batch(mira, flour.ID, "0.001", "4000", now.Add(-24*time.Hour))
	batch(soho, croissant.ID, "1.1", "10", now.Add(-24*time.Hour))
	if _, err := SetPrice(ctx, pool, s, croissant.ID, mira, PriceInternal, "2.50", now); err != nil {
		t.Fatal(err)
	}
	if _, err := SetPrice(ctx, pool, s, croissant.ID, soho, PriceExternal, "2.60", now); err != nil {
		t.Fatal(err)
	}
	// Mira's last ended month is November, by its own today; an hour there cost 60.00. Soho has none.
	hourOf := func(_ context.Context, point pgtype.UUID, year int, month time.Month) (decimal.Decimal, bool, error) {
		if point == mira && year == 2026 && month == time.November {
			return dec("60"), true, nil
		}
		return decimal.Zero, false, nil
	}

	c, err := ReadCard(ctx, pool, s, croissant.ID, pgtype.UUID{}, now, hourOf)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Croissant" || c.OnHand != "10.0000" || c.OnHandPoints != 1 || c.Sale != SaleItself ||
		len(c.GoesInto) != 0 || c.RecipeMinutes != "60.00" || c.RecipeYield != "40.0000" {
		t.Errorf("details = %+v", c)
	}
	// Priced at the first point by name, Mira: the dough it never had by its own recipe.
	r := c.Recipe
	if r == nil || r.PointID != mira || len(r.Lines) != 1 || r.MaterialCost != "0.03" || len(r.MissingPrices) != 0 {
		t.Fatalf("recipe = %+v", r)
	}
	if l := r.Lines[0]; l.InputName != "Dough" || l.Quantity != "2000.0000" || l.PerOne != "50.0000" ||
		l.Price != "0.60" || l.PricedBy != PricedByRecipe || l.Cost != "1.20" {
		t.Errorf("line = %+v", l)
	}
	if len(c.Points) != 2 {
		t.Fatalf("points = %+v", c.Points)
	}
	m, so := c.Points[0], c.Points[1]
	if m.PointName != "Mira" || m.CostsPoint != "0.03" || m.MaterialCost != "0.03" || m.Minutes != "2.10" ||
		m.Hour != "60.00" || m.ProductionPrice != "2.13" || m.Internal != "2.50" || m.InternalMarkup != "17" ||
		m.External != "" {
		t.Errorf("Mira = %+v", m)
	}
	if so.PointName != "Soho" || so.CostsPoint != "1.10" || so.MaterialCost != "" || so.ProductionPrice != "" ||
		len(so.MissingPrices) != 1 || so.MissingPrices[0].Name != "Flour" ||
		strings.Join(so.ProductionMissing, ",") != "prices,month" || so.External != "2.60" || so.ExternalMarkup != "136" {
		t.Errorf("Soho = %+v", so)
	}

	// Priced at Soho, the flour has no price and is named.
	c, err = ReadCard(ctx, pool, s, croissant.ID, soho, now, hourOf)
	if err != nil || c.Recipe.PointID != soho || c.Recipe.MaterialCost != "" || len(c.Recipe.MissingPrices) != 1 ||
		c.Recipe.Lines[0].Price != "" || c.Recipe.Lines[0].PricedBy != "" {
		t.Errorf("at Soho = %+v %v", c.Recipe, err)
	}
	// The flour goes into the dough, and is on hand at one point.
	c, err = ReadCard(ctx, pool, s, flour.ID, pgtype.UUID{}, now, hourOf)
	if err != nil || len(c.GoesInto) != 1 || c.GoesInto[0].Name != "Dough" || c.OnHand != "5000.0000" ||
		c.OnHandPoints != 1 || c.Recipe != nil || c.Sale != SaleNotSold ||
		strings.Join(c.Points[0].ProductionMissing, ",") != MissingRecipe || c.Points[0].CostsPoint != "1.00" {
		t.Errorf("flour = %+v %v", c, err)
	}
	if c, err = ReadCard(ctx, pool, s, cards["Cappuccino"].ID, pgtype.UUID{}, now, hourOf); err != nil ||
		c.Sale != SaleNeedsRecipe {
		t.Errorf("cappuccino = %+v %v", c, err)
	}
}

func TestACardWithoutThePricesRightHasQuantitiesOnly(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	croissant := cards["Croissant"]
	if _, err := SaveRecipe(ctx, pool, s, croissant.ID, RecipeDraft{Yield: "40",
		Lines: []LineDraft{lineOf(cards["Flour"], "3", UnitKilogram)}}, now); err != nil {
		t.Fatal(err)
	}
	none := func(context.Context, pgtype.UUID, int, time.Month) (decimal.Decimal, bool, error) {
		return decimal.Zero, false, nil
	}
	c, err := ReadCard(ctx, pool, subject(t, pool, viewer), croissant.ID, pgtype.UUID{}, now, none)
	if err != nil || len(c.Points) != 0 || c.Recipe == nil || c.Recipe.PointID.Valid ||
		c.Recipe.Lines[0].Quantity != "3000.0000" || c.Recipe.Lines[0].Price != "" || c.Recipe.MaterialCost != "" {
		t.Errorf("viewer = %+v %v", c, err)
	}
	if _, err := ReadCard(ctx, pool, subject(t, pool, viewer), croissant.ID, uuid(t, vilnius), now, none); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("viewer at a point: %v", err)
	}
	if _, err := ReadCard(ctx, pool, subject(t, pool, nobody), croissant.ID, pgtype.UUID{}, now, none); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without catalog.view: %v", err)
	}
	if _, err := ReadCard(ctx, pool, s, uuid(t, "00000000-0000-0000-0000-00000000ea99"), pgtype.UUID{}, now, none); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("no such card: %v", err)
	}
	// A closed point is not offered.
	exec(t, pool, `UPDATE points SET closes_on = '2026-12-01' WHERE id = $1`, london)
	if c, err := ReadCard(ctx, pool, s, croissant.ID, pgtype.UUID{}, now, none); err != nil || len(c.Points) != 1 ||
		c.Points[0].PointName != "Mira" {
		t.Errorf("with Soho closed: %+v %v", c.Points, err)
	}
}

func TestOnlyThePointsWithThePricesRightAreOffered(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	// A manager of Mira holds point.prices.view there only, through a point role.
	const manager = "00000000-0000-0000-0000-0000000000e5"
	var roleID, empID, rowID string
	if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
		VALUES (gen_random_uuid(), 'point', $1, 'Manager', false, now(), now()) RETURNING id::text`, orgID).Scan(&roleID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID,
		string(access.PointPricesView))
	exec(t, pool, `INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, manager)
	if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`, orgID, manager).Scan(&empID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now()) RETURNING id::text`, empID, roleID).Scan(&rowID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		VALUES (gen_random_uuid(), $1, $2, now())`, rowID, vilnius)
	// And catalog.view through the organisation role the viewer holds.
	exec(t, pool, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), $1, id, '2026-01-01', now(), now() FROM roles WHERE org_id = $2 AND name = 'Chef'`,
		empID, orgID)
	croissant := cards["Croissant"]
	if _, err := SaveRecipe(ctx, pool, s, croissant.ID, RecipeDraft{Yield: "40",
		Lines: []LineDraft{lineOf(cards["Flour"], "3", UnitKilogram)}}, now); err != nil {
		t.Fatal(err)
	}
	none := func(context.Context, pgtype.UUID, int, time.Month) (decimal.Decimal, bool, error) {
		return decimal.Zero, false, nil
	}
	ms := subject(t, pool, manager)
	c, err := ReadCard(ctx, pool, ms, croissant.ID, pgtype.UUID{}, now, none)
	if err != nil || len(c.Points) != 1 || c.Points[0].PointName != "Mira" || c.Recipe.PointID != uuid(t, vilnius) {
		t.Errorf("manager = %+v %v", c, err)
	}
	if _, err := ReadCard(ctx, pool, ms, croissant.ID, uuid(t, london), now, none); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("manager at Soho: %v", err)
	}
}
