package catalogue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// The card of a category, its fields and their values (#1332), the category_fields feature. The values of the
// products are written here; filling them in on a card is in fill_test.go.
// See docs/operations/catalog/product-fields.md.

type fieldsWorld struct {
	t       *testing.T
	pool    *pgxpool.Pool
	s       *access.Subject
	foreign pgtype.UUID
	beans   Category
	drip    Category
}

func fieldsFixture(t *testing.T) *fieldsWorld {
	t.Helper()
	pool, foreign := fixture(t)
	w := &fieldsWorld{t: t, pool: pool, s: subject(t, pool, owner), foreign: foreign}
	w.beans, w.drip = w.category("Coffee beans"), w.category("Drip bags")
	return w
}

func (w *fieldsWorld) category(name string) Category {
	w.t.Helper()
	c, err := CreateCategory(context.Background(), w.pool, w.s, name, now)
	if err != nil {
		w.t.Fatal(err)
	}
	return c
}

func (w *fieldsWorld) product(name string, c Category) Product {
	w.t.Helper()
	p, err := CreateProduct(context.Background(), w.pool, w.s, Draft{Name: name, CategoryID: c.ID, BaseUnit: UnitPiece,
		Ingredient: true, Contents: true, ContentQuantity: "250", ContentUnit: UnitGram}, now)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *fieldsWorld) field(name, kind, unit string, c Category) Field {
	w.t.Helper()
	f, err := CreateField(context.Background(), w.pool, w.s, NewField{Name: name, Kind: kind, Unit: unit, CategoryID: c.ID}, now)
	if err != nil {
		w.t.Fatal(err)
	}
	return f
}

// option enters a value and answers its id.
func (w *fieldsWorld) option(f Field, name string) pgtype.UUID {
	w.t.Helper()
	d, err := CreateFieldOption(context.Background(), w.pool, w.s, f.ID, name, now)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, o := range d.Options {
		if o.Name == name {
			return o.ID
		}
	}
	w.t.Fatalf("%s is not among the values: %v", name, d.Options)
	return pgtype.UUID{}
}

func (w *fieldsWorld) gives(p Product, f Field, option pgtype.UUID) {
	w.t.Helper()
	exec(w.t, w.pool, `INSERT INTO product_field_values (id, product_id, field_id, option_id, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, now(), now())`, p.ID, f.ID, option)
}

func (w *fieldsWorld) number(p Product, f Field, number string) {
	w.t.Helper()
	exec(w.t, w.pool, `INSERT INTO product_field_values (id, product_id, field_id, number, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3::text::numeric, now(), now())`, p.ID, f.ID, number)
}

func (w *fieldsWorld) hide(p Product, c Category) {
	w.t.Helper()
	if _, err := UpdateProduct(context.Background(), w.pool, w.s, p.ID, Draft{Name: p.Name, CategoryID: c.ID,
		BaseUnit: UnitPiece, Ingredient: true, Hidden: true}, now); err != nil {
		w.t.Fatal(err)
	}
}

func (w *fieldsWorld) card(c Category) CategoryCard {
	w.t.Helper()
	card, err := ReadCategory(context.Background(), w.pool, w.s, c.ID)
	if err != nil {
		w.t.Fatal(err)
	}
	return card
}

func (w *fieldsWorld) detail(f Field) FieldDetail {
	w.t.Helper()
	d, err := ReadField(context.Background(), w.pool, w.s, f.ID)
	if err != nil {
		w.t.Fatal(err)
	}
	return d
}

func namesOf(list []Named) string {
	var out []string
	for _, n := range list {
		out = append(out, n.Name)
	}
	return strings.Join(out, ",")
}

// filledLine is a product's filled in fields: "Bold Roast · Brazil,Ethiopia".
func filledLine(p CategoryProduct) string {
	var out []string
	for _, f := range p.Fields {
		if f.Number != "" {
			out = append(out, f.Number+f.Unit)
			continue
		}
		out = append(out, namesOf(f.Values))
	}
	return strings.Join(out, " · ")
}

func fieldNames(c CategoryCard) string {
	var out []string
	for _, f := range c.Fields {
		out = append(out, f.Name)
	}
	return strings.Join(out, ",")
}

func optionLine(d FieldDetail) string {
	var out []string
	for _, o := range d.Options {
		out = append(out, fmt.Sprintf("%s:%d", o.Name, o.Products))
	}
	return strings.Join(out, ",")
}

func TestTheCardOfACategory(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	roaster := w.field("Roaster", FieldOne, "", w.beans)
	country := w.field("Country", FieldMany, "", w.beans)
	roast := w.field("Roast", FieldOne, "", w.beans)
	height := w.field("Grown at", FieldNumber, " m ", w.beans)
	if err := AddCategoryField(ctx, w.pool, w.s, w.drip.ID, country.ID, now); err != nil {
		t.Fatal(err)
	}
	bold, brazil, ethiopia := w.option(roaster, "Bold Roast"), w.option(country, "Brazil"), w.option(country, "Ethiopia")
	w.option(country, "Rwanda")
	filter := w.option(roast, "Filter")

	blend, plain, hidden := w.product("House blend", w.beans), w.product("a plain one", w.beans), w.product("Hidden", w.beans)
	bag := w.product("Bag", w.drip)
	w.gives(blend, roaster, bold)
	w.gives(blend, country, ethiopia)
	w.gives(blend, country, brazil)
	w.gives(blend, roast, filter)
	w.number(blend, height, "1900.5")
	w.number(hidden, height, "1100")
	w.gives(hidden, roaster, bold)
	w.number(plain, height, "2100")
	w.gives(bag, country, ethiopia)
	w.hide(hidden, w.beans)
	exec(t, w.pool, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $3, 1, 30, now(), now(), now()),
		(gen_random_uuid(), $2, $3, 1, 4, now(), now(), now())`, vilnius, london, blend.ID)
	if _, err := CreateProduct(ctx, w.pool, w.s, Draft{Name: "Espresso", CategoryID: w.beans.ID, BaseUnit: UnitPiece,
		Sold: true}, now); err != nil {
		t.Fatal(err)
	}

	card := w.card(w.beans)
	if card.Category.Products != 4 {
		t.Errorf("the category has %d cards, want 4 with the hidden one", card.Category.Products)
	}
	if got := fieldNames(card); got != "Roaster,Country,Roast,Grown at" {
		t.Errorf("fields = %s", got)
	}
	c, h := card.Fields[1], card.Fields[3]
	if c.Kind != FieldMany || strings.Join(c.Options, ",") != "Brazil,Ethiopia,Rwanda" || c.Filled != 1 ||
		namesOf(c.AlsoIn) != "Drip bags" {
		t.Errorf("country = %+v", c)
	}
	if h.Unit != "m" || h.Least != "1100.0000" || h.Greatest != "2100.0000" || h.Filled != 2 || len(h.AlsoIn) != 0 {
		t.Errorf("grown at = %+v", h)
	}
	if len(card.Products) != 3 {
		t.Fatalf("products = %+v, want 3 without the hidden one", card.Products)
	}
	one, drink, two := card.Products[0], card.Products[1], card.Products[2]
	if one.Name != "a plain one" || filledLine(one) != "2100.0000m" || one.OnHand != "0" || one.ContentQuantity != "250.0000" {
		t.Errorf("the first product = %+v", one)
	}
	if drink.Name != "Espresso" || drink.OnHand != "" || len(drink.Fields) != 0 {
		t.Errorf("a drink made for the guest = %+v, want no stock and no fields", drink)
	}
	if filledLine(two) != "Bold Roast · Brazil,Ethiopia · Filter" || two.OnHand != "34.0000" {
		t.Errorf("the blend = %+v (%s), want its first three fields", two, filledLine(two))
	}

	// Standing in a recipe, it shows its stock all the same.
	exec(t, w.pool, `INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, 1, now(), now())`, blend.ID, drink.ID)
	if got := w.card(w.beans).Products[1]; got.OnHand != "0" {
		t.Errorf("a drink in a recipe = %+v, want its stock", got)
	}

	// The order of the fields is that of the line under a name.
	order := []pgtype.UUID{height.ID, roast.ID, country.ID, roaster.ID}
	if err := OrderCategoryFields(ctx, w.pool, w.s, w.beans.ID, order, now); err != nil {
		t.Fatal(err)
	}
	card = w.card(w.beans)
	if got := fieldNames(card); got != "Grown at,Roast,Country,Roaster" {
		t.Errorf("fields after ordering = %s", got)
	}
	if got := filledLine(card.Products[2]); got != "1900.5000m · Filter · Brazil,Ethiopia" {
		t.Errorf("the line after ordering = %s", got)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionOrderCategoryFields); n != 1 {
		t.Errorf("%d records of the order, want 1", n)
	}
	for what, ids := range map[string][]pgtype.UUID{"one missing": order[:3], "one twice": {height.ID, height.ID, country.ID,
		roaster.ID}, "a stranger": {height.ID, roast.ID, country.ID, w.drip.ID}} {
		if err := OrderCategoryFields(ctx, w.pool, w.s, w.beans.ID, ids, now); !errors.Is(err, ErrFieldsOrder) {
			t.Errorf("%s: error %v, want %v", what, err, ErrFieldsOrder)
		}
	}
}

func TestAFieldIsCreatedAndRenamed(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	country := w.field(" Country ", FieldMany, "", w.beans)
	if country.Name != "Country" || namesOf(country.Categories) != "Coffee beans" {
		t.Errorf("created = %+v", country)
	}
	for _, c := range []struct {
		n    NewField
		want error
	}{
		{NewField{Name: " ", Kind: FieldOne}, ErrFieldName},
		{NewField{Name: strings.Repeat("ф", 101), Kind: FieldOne}, ErrFieldName},
		{NewField{Name: "COUNTRY", Kind: FieldOne}, ErrFieldNameTaken},
		{NewField{Name: "Taste", Kind: "text"}, ErrFieldKind},
		{NewField{Name: "Taste", Kind: FieldOne, Unit: "m"}, ErrFieldUnit},
		{NewField{Name: "Height", Kind: FieldNumber, Unit: strings.Repeat("m", 21)}, ErrFieldUnit},
	} {
		c.n.CategoryID = w.beans.ID
		if _, err := CreateField(ctx, w.pool, w.s, c.n, now); !errors.Is(err, c.want) {
			t.Errorf("%+v: error %v, want %v", c.n, err, c.want)
		}
	}
	w.field("Roast", FieldOne, "", w.beans)
	if _, err := RenameField(ctx, w.pool, w.s, country.ID, "roast", now); !errors.Is(err, ErrFieldNameTaken) {
		t.Errorf("a name taken: %v", err)
	}
	d, err := RenameField(ctx, w.pool, w.s, country.ID, "COUNTRY", now)
	if err != nil || d.Name != "COUNTRY" || d.Kind != FieldMany {
		t.Errorf("renamed = %+v, %v", d, err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionUpdateField); n != 1 {
		t.Errorf("%d records of the rename, want 1", n)
	}
	// Switched on twice it stays where it is.
	if err := AddCategoryField(ctx, w.pool, w.s, w.beans.ID, country.ID, now); err != nil {
		t.Fatal(err)
	}
	if got := fieldNames(w.card(w.beans)); got != "COUNTRY,Roast" {
		t.Errorf("fields = %s", got)
	}
}

func TestAValueRenamedToOneThatExistsBecomesIt(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	country := w.field("Country", FieldMany, "", w.beans)
	ethiopia, typo := w.option(country, "Ethiopia"), w.option(country, "Etiopia")
	a, b, c := w.product("A", w.beans), w.product("B", w.beans), w.product("C", w.drip)
	w.gives(a, country, ethiopia)
	w.gives(b, country, typo)
	w.gives(b, country, ethiopia)
	w.gives(c, country, typo)

	_, err := RenameFieldOption(ctx, w.pool, w.s, country.ID, typo, "ETHIOPIA", false, now)
	var exists *OptionExistsError
	if !errors.As(err, &exists) || exists.Name != "Ethiopia" || exists.Products != 2 {
		t.Fatalf("without merge: %v, want Ethiopia and the 2 cards that change", err)
	}
	if got := optionLine(w.detail(country)); got != "Ethiopia:2,Etiopia:2" {
		t.Errorf("a refused rename changed the values: %s", got)
	}
	d, err := RenameFieldOption(ctx, w.pool, w.s, country.ID, typo, "ETHIOPIA", true, now)
	if err != nil || optionLine(d) != "Ethiopia:3" {
		t.Fatalf("merged = %s, %v", optionLine(d), err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM product_field_values WHERE field_id = $1`, country.ID); n != 3 {
		t.Errorf("%d rows of values, want one for each of 3 cards", n)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionUpdateFieldOption); n != 1 {
		t.Errorf("%d records of the rename, want 1", n)
	}

	// Its own name in other letters is a rename.
	d, err = RenameFieldOption(ctx, w.pool, w.s, country.ID, ethiopia, "ethiopia", false, now)
	if err != nil || optionLine(d) != "ethiopia:3" {
		t.Errorf("renamed = %s, %v", optionLine(d), err)
	}
	if _, err := CreateFieldOption(ctx, w.pool, w.s, country.ID, "Ethiopia", now); !errors.Is(err, ErrOptionExists) {
		t.Errorf("entered twice: %v", err)
	}
	if _, err := CreateFieldOption(ctx, w.pool, w.s, country.ID, " ", now); !errors.Is(err, ErrOptionName) {
		t.Errorf("an empty value: %v", err)
	}
	rwanda := w.option(country, "Rwanda")
	if d, err := DeleteFieldOption(ctx, w.pool, w.s, country.ID, rwanda); err != nil || optionLine(d) != "ethiopia:3" {
		t.Errorf("deleted = %s, %v", optionLine(d), err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionDeleteFieldOption); n != 1 {
		t.Errorf("%d records of the deleted value, want 1", n)
	}
	height := w.field("Grown at", FieldNumber, "", w.beans)
	if _, err := CreateFieldOption(ctx, w.pool, w.s, height.ID, "high", now); !errors.Is(err, ErrFieldIsNumber) {
		t.Errorf("a value of a number: %v", err)
	}
	if _, err := RenameFieldOption(ctx, w.pool, w.s, height.ID, ethiopia, "x", false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a value of another field: %v", err)
	}
}

func TestAValueDeletedIsTakenOffEveryCard(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	country, roast := w.field("Country", FieldMany, "", w.beans), w.field("Roast", FieldOne, "", w.beans)
	brazil, kenya := w.option(country, "Brazil"), w.option(country, "Kenya")
	filter := w.option(roast, "Filter")
	blend, hidden, unseen := w.product("Blend", w.beans), w.product("Hidden", w.beans), w.product("Unseen", w.drip)
	w.gives(blend, country, brazil)
	w.gives(blend, country, kenya)
	w.gives(blend, roast, filter)
	w.gives(hidden, country, brazil)
	w.hide(hidden, w.beans)
	// The category of this card has not the field: the value is kept unseen.
	w.gives(unseen, country, brazil)

	d, err := DeleteFieldOption(ctx, w.pool, w.s, country.ID, brazil)
	if err != nil || optionLine(d) != "Kenya:1" || d.Products != 1 {
		t.Fatalf("deleted = %s, %d cards, %v", optionLine(d), d.Products, err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM product_field_values`); n != 2 {
		t.Errorf("%d values are left, want Kenya and Filter of the blend", n)
	}
	if got := filledLine(w.card(w.beans).Products[0]); got != "Kenya · Filter" {
		t.Errorf("the blend = %s", got)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionDeleteFieldOption); n != 1 {
		t.Errorf("%d records of the deleted value, want 1", n)
	}
	for _, p := range []Product{blend, hidden, unseen} {
		if n := count(t, w.pool, `SELECT count(*) FROM audit_records, jsonb_each(payload->'before') e
			WHERE action = $1 AND e.key LIKE 'product_field_values%' AND e.value->>'product_id' = $2::uuid::text
			AND e.value->>'option_id' = $3::uuid::text`, ActionDeleteFieldOption, p.ID, brazil); n != 1 {
			t.Errorf("%s is not in the record of the deleted value", p.Name)
		}
	}

	// The only value of a field leaves it empty, and the field can go then.
	if _, err := DeleteFieldOption(ctx, w.pool, w.s, roast.ID, filter); err != nil {
		t.Fatal(err)
	}
	if got := filledLine(w.card(w.beans).Products[0]); got != "Kenya" {
		t.Errorf("the blend without its roast = %s", got)
	}
	if err := DeleteField(ctx, w.pool, w.s, country.ID); !errors.Is(err, ErrFieldHasValues) {
		t.Errorf("a field with a value deleted: %v", err)
	}
	if err := DeleteField(ctx, w.pool, w.s, roast.ID); err != nil {
		t.Errorf("a field left without values: %v", err)
	}
}

func TestAFieldIsTakenOffAndDeleted(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	roast := w.field("Roast", FieldOne, "", w.beans)
	w.field("Country", FieldMany, "", w.beans)
	filter := w.option(roast, "Filter")
	w.option(roast, "Espresso")
	p := w.product("Huila", w.beans)
	w.gives(p, roast, filter)

	if err := RemoveCategoryField(ctx, w.pool, w.s, w.beans.ID, roast.ID); err != nil {
		t.Fatal(err)
	}
	if card := w.card(w.beans); fieldNames(card) != "Country" || filledLine(card.Products[0]) != "" {
		t.Errorf("after taking off: %s, %q", fieldNames(card), filledLine(card.Products[0]))
	}
	if err := RemoveCategoryField(ctx, w.pool, w.s, w.beans.ID, roast.ID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("taken off twice: %v", err)
	}
	// In no category it is still offered, and not deleted while an unseen value is there.
	list, err := Fields(ctx, w.pool, w.s)
	if err != nil || len(list) != 2 || list[1].Name != "Roast" || len(list[1].Categories) != 0 || list[1].Products != 1 {
		t.Errorf("fields = %+v, %v", list, err)
	}
	if err := DeleteField(ctx, w.pool, w.s, roast.ID); !errors.Is(err, ErrFieldHasValues) {
		t.Errorf("deleted with an unseen value: %v", err)
	}
	if err := AddCategoryField(ctx, w.pool, w.s, w.beans.ID, roast.ID, now); err != nil {
		t.Fatal(err)
	}
	if card := w.card(w.beans); fieldNames(card) != "Country,Roast" || filledLine(card.Products[0]) != "Filter" {
		t.Errorf("switched on again: %s, %q", fieldNames(card), filledLine(card.Products[0]))
	}

	// A card deleted takes its values with it, and the field can go, from both categories.
	if err := AddCategoryField(ctx, w.pool, w.s, w.drip.ID, roast.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := DeleteProduct(ctx, w.pool, w.s, p.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := DeleteField(ctx, w.pool, w.s, roast.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, w.pool, `SELECT (SELECT count(*) FROM product_field_options) + (SELECT count(*) FROM product_field_values)
		+ (SELECT count(*) FROM category_fields WHERE field_id = $1)`, roast.ID); n != 0 {
		t.Errorf("%d rows of the field are left", n)
	}
	// A category deleted takes its fields off, and they stay with the organisation.
	if err := DeleteCategory(ctx, w.pool, w.s, w.beans.ID, now); err != nil {
		t.Fatal(err)
	}
	if list, err := Fields(ctx, w.pool, w.s); err != nil || len(list) != 1 || len(list[0].Categories) != 0 {
		t.Errorf("fields after the category = %+v, %v", list, err)
	}
	for _, action := range []string{ActionCreateField, ActionAddCategoryField, ActionRemoveCategoryField,
		ActionDeleteField, ActionCreateFieldOption} {
		if n := count(t, w.pool, `SELECT count(*) FROM audit_records WHERE action = $1`, action); n == 0 {
			t.Errorf("%s is not in the audit log", action)
		}
	}
}

func TestFieldsRightsAndOrganisations(t *testing.T) {
	w := fieldsFixture(t)
	ctx := context.Background()
	country := w.field("Country", FieldMany, "", w.beans)
	brazil := w.option(country, "Brazil")
	var theirs pgtype.UUID
	if err := w.pool.QueryRow(ctx, `INSERT INTO product_fields (id, org_id, name, kind, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Country', 'one', now(), now()) RETURNING id`, otherID).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	records := count(t, w.pool, `SELECT count(*) FROM audit_records`)

	writes := func(s *access.Subject, category, field, option pgtype.UUID) map[string]error {
		out := map[string]error{}
		_, out["create"] = CreateField(ctx, w.pool, s, NewField{Name: "New", Kind: FieldOne, CategoryID: category}, now)
		out["add"] = AddCategoryField(ctx, w.pool, s, category, field, now)
		out["remove"] = RemoveCategoryField(ctx, w.pool, s, category, field)
		out["order"] = OrderCategoryFields(ctx, w.pool, s, category, []pgtype.UUID{field}, now)
		_, out["rename"] = RenameField(ctx, w.pool, s, field, "Other", now)
		out["delete"] = DeleteField(ctx, w.pool, s, field)
		_, out["enter"] = CreateFieldOption(ctx, w.pool, s, field, "Kenya", now)
		_, out["rename a value"] = RenameFieldOption(ctx, w.pool, s, field, option, "Kenya", true, now)
		_, out["delete a value"] = DeleteFieldOption(ctx, w.pool, s, field, option)
		return out
	}
	chef := subject(t, w.pool, viewer)
	for what, err := range writes(chef, w.beans.ID, country.ID, brazil) {
		if !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s with catalog.view: %v", what, err)
		}
	}
	for what, err := range writes(w.s, w.foreign, theirs, brazil) {
		if !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s of another organisation: %v", what, err)
		}
	}
	if err := AddCategoryField(ctx, w.pool, w.s, w.beans.ID, theirs, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("another organisation's field for a category: %v", err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_records`); n != records {
		t.Errorf("refused writes left %d records", n-records)
	}

	if _, err := ReadCategory(ctx, w.pool, chef, w.beans.ID); err != nil {
		t.Errorf("the card with catalog.view: %v", err)
	}
	if list, err := Fields(ctx, w.pool, chef); err != nil || len(list) != 1 {
		t.Errorf("fields with catalog.view = %+v, %v, want the organisation's own", list, err)
	}
	if _, err := ReadCategory(ctx, w.pool, w.s, w.foreign); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("another organisation's category: %v", err)
	}
	if _, err := ReadField(ctx, w.pool, w.s, theirs); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("another organisation's field: %v", err)
	}
	hr := subject(t, w.pool, nobody)
	if _, err := ReadCategory(ctx, w.pool, hr, w.beans.ID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the card without catalog.view: %v", err)
	}
	if _, err := Fields(ctx, w.pool, hr); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("fields without catalog.view: %v", err)
	}
	if _, err := ReadField(ctx, w.pool, hr, country.ID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a field without catalog.view: %v", err)
	}
}
