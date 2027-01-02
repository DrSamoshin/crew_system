package catalogue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The operationIds of the products endpoints, recorded as their actions.
const (
	ActionCreateProduct = "createProduct"
	ActionUpdateProduct = "updateProduct"
	ActionDeleteProduct = "deleteProduct"
)

// The three base units: constants the code owns, validated on write. Kilograms and litres are units
// of entry and display. See docs/operations/catalog/units.md#three-base-units.
const (
	UnitGram       = "g"
	UnitMillilitre = "ml"
	UnitPiece      = "pcs"
)

var (
	// ErrName is returned for an empty or too long name of a card.
	ErrName = errors.New("catalogue: a card needs a name of 1 to 100 characters")
	// ErrNameTaken is returned for a name another card of the organisation has, in any letter case.
	ErrNameTaken = errors.New("catalogue: another card of the organisation has the name")
	// ErrUnit is returned for a base unit other than g, ml or pcs.
	ErrUnit = errors.New("catalogue: a card's unit is g, ml or pcs")
	// ErrMarks is returned for a card with no mark, or with the Consumable mark while the consumables
	// feature is off.
	ErrMarks = errors.New("catalogue: a card is an ingredient, a product or both")
	// ErrConsumableAlone is returned for the Consumable mark with the Ingredient or the Product mark
	// (#1104). See docs/operations/catalog/product.md#three-marks.
	ErrConsumableAlone = errors.New("catalogue: a consumable is neither an ingredient nor a product")
	// ErrConsumableRecipe is returned for a recipe on a consumable, and for making a card with a recipe
	// a consumable (#1104). See docs/operations/catalog/consumables.md#a-mark-of-its-own.
	ErrConsumableRecipe = errors.New("catalogue: a consumable has no recipe")
	// ErrConsumableInStock is returned for taking the Consumable mark off, other than to make it an
	// ingredient, while a point holds a balance of the card (#1104).
	ErrConsumableInStock = errors.New("catalogue: a point holds a balance of the consumable")
	// ErrConsumableShipped is returned for taking the Consumable mark off, other than to make it an
	// ingredient, while an open shipment carries the card (#1104).
	ErrConsumableShipped = errors.New("catalogue: an open shipment carries the consumable")
	// ErrConsumableInRecipes stands for InRecipesError: making a card that stands in recipes a
	// consumable.
	ErrConsumableInRecipes = errors.New("catalogue: the card stands in recipes")
	// ErrConsumableGoesWith stands for GoesWithError: taking the Consumable mark off a card that goes
	// with products.
	ErrConsumableGoesWith = errors.New("catalogue: the consumable goes with products")
	// ErrCategoryUnknown is returned for a category that is not one of the organisation's.
	ErrCategoryUnknown = errors.New("catalogue: the category is not one of the organisation's")
	// ErrCategoryHidden is returned for putting a card into a hidden category.
	ErrCategoryHidden = errors.New("catalogue: the category is hidden")
	// ErrUnitFixed is returned for changing the unit of a card that was used.
	ErrUnitFixed = errors.New("catalogue: the unit of a card that was used does not change")
	// ErrIngredientInStock is returned for removing the Ingredient mark while a point holds a balance
	// of the card.
	ErrIngredientInStock = errors.New("catalogue: a point holds a balance of the card")
	// ErrIngredientShipped is returned for removing the Ingredient mark while an open shipment — ready
	// or on the way — carries the card (#812).
	ErrIngredientShipped = errors.New("catalogue: an open shipment carries the card")
	// ErrContents is returned for what is inside one piece that is not a quantity above zero with up to
	// four decimals in g, ml or pcs, one of the two given without the other, or given on a card not in pcs
	// (#989). See docs/operations/catalog/products.md#rules.
	ErrContents = errors.New("catalogue: what is inside one is a quantity above zero in g, ml or pcs, on a card in pcs")
	// ErrUsed is returned for deleting a card that was used: nothing changes, and it can be hidden
	// instead.
	ErrUsed = errors.New("catalogue: the card was used")
)

// NamedCard is a card named in a refusal: its id and name.
type NamedCard struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func namedCards(list []Named) []NamedCard {
	out := make([]NamedCard, 0, len(list))
	for _, n := range list {
		out = append(out, NamedCard{ID: uuidString(n.ID), Name: n.Name})
	}
	return out
}

func uuidString(id pgtype.UUID) string {
	b := id.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func joinNames(list []NamedCard) string {
	names := make([]string, 0, len(list))
	for _, n := range list {
		names = append(names, n.Name)
	}
	return strings.Join(names, "; ")
}

// InRecipesError refuses making a card a consumable while it stands in recipes: they are named, and
// it is taken out of them first (#1104). See docs/operations/catalog/product.md#changing-a-card.
type InRecipesError struct {
	Recipes []NamedCard
}

func (e *InRecipesError) Error() string {
	return fmt.Sprintf("%s: %s", ErrConsumableInRecipes, joinNames(e.Recipes))
}

func (e *InRecipesError) Unwrap() error { return ErrConsumableInRecipes }

// Params are the error's parameters for the answer with a code: the recipes it stands in.
func (e *InRecipesError) Params() map[string]any { return map[string]any{"recipes": e.Recipes} }

// GoesWithError refuses taking the Consumable mark off a card while it goes with products: they are
// named, and it is taken off them first (#1104). See docs/operations/catalog/product.md#changing-a-card.
type GoesWithError struct {
	Products []NamedCard
}

func (e *GoesWithError) Error() string {
	return fmt.Sprintf("%s: %s", ErrConsumableGoesWith, joinNames(e.Products))
}

func (e *GoesWithError) Unwrap() error { return ErrConsumableGoesWith }

// Params are the error's parameters for the answer with a code: the products it goes with.
func (e *GoesWithError) Params() map[string]any { return map[string]any{"products": e.Products} }

// Product is a card of the catalogue as the list answers it.
type Product struct {
	ID           pgtype.UUID
	CategoryID   pgtype.UUID
	CategoryName string
	Name         string
	// BaseUnit is g, ml or pcs.
	BaseUnit string
	// Ingredient is the Ingredient mark (is_stored), Sold the Product mark (is_sold), Consumable the
	// Consumable mark (is_consumable, #1104).
	Ingredient bool
	Sold       bool
	Consumable bool
	// RecipeYield is how much its recipe makes, in the base unit; empty without a recipe.
	RecipeYield string
	Hidden      bool
	// PointsSold is at how many points an external price is in force today.
	PointsSold int64
	// ContentQuantity is what is inside one piece, four decimals, in ContentUnit (g, ml or pcs); both empty
	// when not said (#989). See docs/operations/catalog/units.md#what-is-inside-a-pack.
	ContentQuantity string
	ContentUnit     string
	// VATRate is the percentage of VAT within the price it is sold at (#1321), nil while it follows the
	// organisation's. See docs/operations/economics/point-economics.md#vat.
	VATRate *decimal.Decimal
}

// Kind filters the list by a mark.
type Kind string

// The filters of the list: All, Ingredients, Products, and Consumables with the consumables feature
// (#1104).
const (
	KindAll         Kind = "all"
	KindIngredients Kind = "ingredients"
	KindProducts    Kind = "products"
	KindConsumables Kind = "consumables"
)

// Filter narrows the list: a part of the name, a category, a mark. It lists the shown cards, or with
// OnlyHidden the hidden ones alone.
type Filter struct {
	Search     string
	CategoryID pgtype.UUID
	Kind       Kind
	OnlyHidden bool
}

// Draft is a card as it is created or changed. Hidden is read only on a change.
type Draft struct {
	Name       string
	CategoryID pgtype.UUID
	BaseUnit   string
	Ingredient bool
	Sold       bool
	Hidden     bool
	// Consumables says whether the draft may carry the Consumable mark: the consumables feature
	// (#1104). Without it Consumable is refused: no card is a consumable while the feature is off.
	// See docs/operations/catalog/consumables.md.
	Consumables bool
	Consumable  bool
	// Contents says whether the draft carries what is inside one piece: the pack_contents feature
	// (#989). Without it a new card has none and a changed one keeps its own, untouched.
	// ContentQuantity and ContentUnit are both empty for none.
	// See docs/operations/catalog/units.md#what-is-inside-a-pack.
	Contents        bool
	ContentQuantity string
	ContentUnit     string
	// Fields are the fields to fill in, change or empty: the category_fields feature (#1333). One not
	// named keeps what it has. See docs/operations/catalog/product-fields.md.
	Fields []FieldEntry
	// VAT is the rate of its sales: the vat feature (#1321). With none given it follows the organisation's; a card
	// without the Product mark keeps none, and without the feature a changed one keeps its own, untouched.
	VAT     economics.Entry
	vatRate *decimal.Decimal
}

// Products lists the organisation's cards by name, filtered. It needs org.catalog.view.
// See docs/web/catalogue.md#the-list.
func Products(ctx context.Context, conn db.DBTX, s *access.Subject, f Filter, now time.Time) ([]Product, error) {
	if err := canRead(s); err != nil {
		return nil, err
	}
	p := db.ProductsParams{Now: ts(now), OrgID: s.OrgID, CategoryID: f.CategoryID, OnlyHidden: f.OnlyHidden,
		OnlyStored: f.Kind == KindIngredients, OnlySold: f.Kind == KindProducts,
		OnlyConsumable: f.Kind == KindConsumables}
	if search := strings.TrimSpace(f.Search); search != "" {
		p.NameLike = pgtype.Text{String: "%" + access.EscapeLike(search) + "%", Valid: true}
	}
	rows, err := db.New(conn).Products(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the cards: %w", err)
	}
	out := make([]Product, 0, len(rows))
	for _, r := range rows {
		rate, err := economics.ReadRate(r.VatRate)
		if err != nil {
			return nil, err
		}
		out = append(out, Product{ID: r.ID, CategoryID: r.CategoryID, CategoryName: r.CategoryName, Name: r.Name,
			BaseUnit: r.BaseUnit, Ingredient: r.IsStored, Sold: r.IsSold, Consumable: r.IsConsumable,
			RecipeYield: r.RecipeYield, Hidden: !r.IsActive, PointsSold: r.PointsSold, ContentQuantity: r.ContentQuantity,
			ContentUnit: r.ContentUnit, VATRate: rate})
	}
	return out, nil
}

// check validates a draft's own fields: its name, unit and marks.
func check(d *Draft) error {
	n, err := name(d.Name, ErrName)
	if err != nil {
		return err
	}
	d.Name = n
	switch d.BaseUnit {
	case UnitGram, UnitMillilitre, UnitPiece:
	default:
		return ErrUnit
	}
	if d.Consumable && !d.Consumables {
		return ErrMarks
	}
	if !d.Ingredient && !d.Sold && !d.Consumable {
		return ErrMarks
	}
	if d.Consumable && (d.Ingredient || d.Sold) {
		return ErrConsumableAlone
	}
	if d.vatRate, err = economics.RateOfSales(d.VAT); err != nil {
		return err
	}
	if !d.Sold {
		d.vatRate = nil
	}
	if d.Contents {
		return checkContents(d)
	}
	d.ContentQuantity, d.ContentUnit = "", ""
	return nil
}

// checkContents validates what is inside one piece: none, or a quantity above zero with up to four
// decimals in g, ml or pcs, on a card in pcs. The quantity is kept with four decimals.
// See docs/operations/catalog/products.md#rules.
func checkContents(d *Draft) error {
	d.ContentQuantity, d.ContentUnit = strings.TrimSpace(d.ContentQuantity), strings.TrimSpace(d.ContentUnit)
	if d.ContentQuantity == "" && d.ContentUnit == "" {
		return nil
	}
	if d.BaseUnit != UnitPiece ||
		(d.ContentUnit != UnitGram && d.ContentUnit != UnitMillilitre && d.ContentUnit != UnitPiece) {
		return ErrContents
	}
	q, ok := amount(d.ContentQuantity, 4, 10, true)
	if !ok {
		return ErrContents
	}
	d.ContentQuantity = q.StringFixed(4)
	return nil
}

// contentParams answers what is inside one piece as the columns hold it: null for none.
func contentParams(quantity, unit string) (pgtype.Numeric, pgtype.Text, error) {
	if quantity == "" {
		return pgtype.Numeric{}, pgtype.Text{}, nil
	}
	var n pgtype.Numeric
	if err := n.Scan(quantity); err != nil {
		return n, pgtype.Text{}, fmt.Errorf("catalogue: what is inside one %s: %w", quantity, err)
	}
	return n, pgtype.Text{String: unit, Valid: true}, nil
}

// productNameTaken refuses a name another card of the organisation has, in any letter case.
func productNameTaken(ctx context.Context, q *db.Queries, orgID pgtype.UUID, name string, except pgtype.UUID) error {
	taken, err := q.ProductNameTaken(ctx, db.ProductNameTakenParams{OrgID: orgID, Name: name, ExceptID: except})
	if err != nil {
		return fmt.Errorf("catalogue: check the card's name: %w", err)
	}
	if taken {
		return ErrNameTaken
	}
	return nil
}

// category finds the organisation's category for a card: unknown when it is another organisation's
// or none, refused when it is hidden unless the card keeps the one it has.
func category(ctx context.Context, q *db.Queries, s *access.Subject, id, current pgtype.UUID) (db.LockProductCategoryRow, error) {
	c, err := lockCategory(ctx, q, s, id)
	if errors.Is(err, access.ErrNotFound) {
		return c, ErrCategoryUnknown
	}
	if err != nil {
		return c, err
	}
	if !c.IsActive && id != current {
		return c, ErrCategoryHidden
	}
	return c, nil
}

// fields are a card's columns as recorded; what is inside one piece only with the pack_contents
// feature, the Consumable mark only with the consumables feature, and the rate of its sales only with vat, so that the records stay as they
// were without them.
func fields(d Draft) audit.Fields {
	f := audit.Fields{"category_id": d.CategoryID, "name": d.Name, "base_unit": d.BaseUnit,
		"is_stored": d.Ingredient, "is_sold": d.Sold, "is_active": !d.Hidden}
	if d.Consumables {
		f["is_consumable"] = d.Consumable
	}
	if d.Contents {
		f["content_quantity"], f["content_unit"] = orNil(d.ContentQuantity), orNil(d.ContentUnit)
	}
	if d.VAT.On {
		f["vat_rate"] = economics.RateText(d.vatRate)
	}
	return f
}

// request adds what is inside one piece to a write's request, with the pack_contents feature, the
// Consumable mark with the consumables feature, the fields given with the category_fields feature, and the
// rate of its sales given with the vat feature.
func request(r map[string]any, d Draft) map[string]any {
	if d.Consumables {
		r["consumable"] = d.Consumable
	}
	if d.Contents {
		r["content_quantity"], r["content_unit"] = orNil(d.ContentQuantity), orNil(d.ContentUnit)
	}
	if len(d.Fields) > 0 {
		r["fields"] = entriesRequest(d.Fields)
	}
	if d.VAT.On && d.VAT.Rate != nil {
		r["vat_rate"] = *d.VAT.Rate
	}
	return r
}

// CreateProduct creates a shown card with no recipe and no prices. It needs org.catalog.edit and is
// recorded. See docs/operations/catalog/product.md#two-marks.
func CreateProduct(ctx context.Context, conn audit.Beginner, s *access.Subject, d Draft, now time.Time) (Product, error) {
	g, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Product{}, err
	}
	d.Hidden = false
	if err := check(&d); err != nil {
		return Product{}, err
	}
	op := audit.Operation{Action: ActionCreateProduct, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: request(map[string]any{"name": d.Name, "category_id": d.CategoryID, "base_unit": d.BaseUnit,
			"ingredient": d.Ingredient, "product": d.Sold}, d)}
	var created Product
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		c, err := category(ctx, q, s, d.CategoryID, pgtype.UUID{})
		if err != nil {
			return err
		}
		if err := productNameTaken(ctx, q, s.OrgID, d.Name, pgtype.UUID{}); err != nil {
			return err
		}
		cq, cu, err := contentParams(d.ContentQuantity, d.ContentUnit)
		if err != nil {
			return err
		}
		rate, err := economics.StoredRate(d.vatRate)
		if err != nil {
			return err
		}
		id, err := q.InsertProduct(ctx, db.InsertProductParams{OrgID: s.OrgID, CategoryID: d.CategoryID, Name: d.Name,
			BaseUnit: d.BaseUnit, IsStored: d.Ingredient, IsSold: d.Sold, IsConsumable: d.Consumable,
			ContentQuantity: cq, ContentUnit: cu, VatRate: rate, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("catalogue: create the card: %w", err)
		}
		after := fields(d)
		after["org_id"] = s.OrgID
		change.Target("products", id)
		change.Created("products", id, after)
		if err := fillFields(ctx, q, change, s, id, d.Fields, now); err != nil {
			return err
		}
		created = Product{ID: id, CategoryID: d.CategoryID, CategoryName: c.Name, Name: d.Name, BaseUnit: d.BaseUnit,
			Ingredient: d.Ingredient, Sold: d.Sold, Consumable: d.Consumable, ContentQuantity: d.ContentQuantity,
			ContentUnit: d.ContentUnit, VATRate: d.vatRate}
		return nil
	})
	if err != nil {
		return Product{}, err
	}
	return created, nil
}

// lockProduct finds and locks the card of the subject's organisation; another organisation's is not
// found.
func lockProduct(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (db.LockProductRow, error) {
	p, err := q.LockProduct(ctx, db.LockProductParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockProductRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockProductRow{}, fmt.Errorf("catalogue: find the card: %w", err)
	}
	return p, nil
}

// UpdateProduct changes a card: its name, category, unit and marks, and hides it or shows it again.
// The unit does not change once the card was used, and the Ingredient mark stays while a point holds
// a balance of it. A mark taken off ends the prices that need it from each point's today, in the same
// write: without the Product mark the external price, without the Ingredient mark the internal one;
// without the Product mark what goes with the card is deleted too (#1175). What is inside one piece is changed or cleared whatever the unit, fixed or not, and a card no longer
// in pcs keeps none (#989). It needs org.catalog.edit only and is recorded.
// See docs/operations/catalog/product.md#changing-a-card and units.md#what-is-inside-a-pack.
func UpdateProduct(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, d Draft,
	now time.Time) (Product, error) {
	g, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Product{}, err
	}
	if err := check(&d); err != nil {
		return Product{}, err
	}
	op := audit.Operation{Action: ActionUpdateProduct, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: request(map[string]any{"product_id": id, "name": d.Name, "category_id": d.CategoryID,
			"base_unit": d.BaseUnit, "ingredient": d.Ingredient, "product": d.Sold, "hidden": d.Hidden}, d)}
	var updated Product
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		before, err := lockProduct(ctx, q, s, id)
		if err != nil {
			return err
		}
		c, err := category(ctx, q, s, d.CategoryID, before.CategoryID)
		if err != nil {
			return err
		}
		if err := productNameTaken(ctx, q, s.OrgID, d.Name, id); err != nil {
			return err
		}
		if d.BaseUnit != before.BaseUnit && before.Used {
			return ErrUnitFixed
		}
		if err := keepsStock(ctx, q, before, d); err != nil {
			return err
		}
		// Without the feature the card keeps what it says: nothing of the feature runs while it is off.
		if !d.Contents {
			d.ContentQuantity, d.ContentUnit = before.ContentQuantity, before.ContentUnit
		}
		had, err := economics.ReadRate(before.VatRate)
		if err != nil {
			return err
		}
		if !d.VAT.On {
			d.vatRate = had
		}
		cq, cu, err := contentParams(d.ContentQuantity, d.ContentUnit)
		if err != nil {
			return err
		}
		rate, err := economics.StoredRate(d.vatRate)
		if err != nil {
			return err
		}
		if err := q.UpdateProduct(ctx, db.UpdateProductParams{ID: id, CategoryID: d.CategoryID, Name: d.Name,
			BaseUnit: d.BaseUnit, IsStored: d.Ingredient, IsSold: d.Sold, IsConsumable: d.Consumable,
			IsActive: !d.Hidden, ContentQuantity: cq,
			ContentUnit: cu, VatRate: rate, Now: ts(now)}); err != nil {
			return fmt.Errorf("catalogue: change the card: %w", err)
		}
		change.Target("products", id)
		// Before and after carry the same keys: the contents, the Consumable mark and the rate only with their
		// features, as fields says.
		if err := change.Updated("products", id, fields(Draft{Name: before.Name, CategoryID: before.CategoryID,
			BaseUnit: before.BaseUnit, Ingredient: before.IsStored, Sold: before.IsSold, Hidden: !before.IsActive,
			Consumables: d.Consumables, Consumable: before.IsConsumable, Contents: d.Contents,
			ContentQuantity: before.ContentQuantity, ContentUnit: before.ContentUnit, VAT: d.VAT,
			vatRate: had}),
			fields(d)); err != nil {
			return err
		}
		if err := fillFields(ctx, q, change, s, id, d.Fields, now); err != nil {
			return err
		}
		if err := endPrices(ctx, q, change, id, endingKinds(d.Ingredient, d.Sold),
			now); err != nil {
			return err
		}
		if d.Consumables && before.IsSold && !d.Sold {
			if err := dropConsumables(ctx, q, change, id); err != nil {
				return err
			}
		}
		updated = Product{ID: id, CategoryID: d.CategoryID, CategoryName: c.Name, Name: d.Name, BaseUnit: d.BaseUnit,
			Ingredient: d.Ingredient, Sold: d.Sold, Consumable: d.Consumable, RecipeYield: before.RecipeYield,
			Hidden:          d.Hidden,
			ContentQuantity: d.ContentQuantity, ContentUnit: d.ContentUnit, VATRate: d.vatRate}
		return nil
	})
	if err != nil {
		return Product{}, err
	}
	return updated, nil
}

// dropConsumables deletes what goes with a card that loses the Product mark, in the same write, each row
// recorded; giving the mark back does not bring them back, and the consumables and their stock are untouched
// (#1175). See docs/operations/catalog/consumables.md#what-goes-with-a-product-is-said-on-its-card.
func dropConsumables(ctx context.Context, q *db.Queries, change *audit.Change, id pgtype.UUID) error {
	old, err := q.ProductConsumableLines(ctx, id)
	if err != nil {
		return fmt.Errorf("catalogue: read the consumables: %w", err)
	}
	if len(old) == 0 {
		return nil
	}
	if err := q.DeleteProductConsumables(ctx, id); err != nil {
		return fmt.Errorf("catalogue: remove the consumables: %w", err)
	}
	for _, o := range old {
		change.Deleted("product_consumables", o.ID, audit.Fields{"product_id": id, "order_type": o.OrderType,
			"consumable_id": o.ConsumableID, "quantity": o.Quantity})
	}
	return nil
}

// keepsStock refuses a change of the marks that would lose what a point holds or what the card stands
// in. A balance is a point's batches of the card adding up to anything but zero, below zero included:
// it would be lost with the last mark that keeps one, Ingredient or Consumable, and so would what an
// open shipment carries. An ingredient that is not a product may become a consumable, and a consumable
// an ingredient, whatever its balance; a card with a recipe or in recipes does not become a consumable,
// and a consumable that goes with products stays one (#1104).
// See docs/operations/catalog/product.md#changing-a-card.
func keepsStock(ctx context.Context, q *db.Queries, before db.LockProductRow, d Draft) error {
	switched := (before.IsStored && !before.IsSold && d.Consumable) || (before.IsConsumable && d.Ingredient)
	if before.IsStored && !d.Ingredient && !switched {
		if before.InStock {
			return ErrIngredientInStock
		}
		if before.Shipped {
			return ErrIngredientShipped
		}
	}
	if before.IsConsumable && !d.Consumable && !switched {
		if before.InStock {
			return ErrConsumableInStock
		}
		if before.Shipped {
			return ErrConsumableShipped
		}
	}
	if !before.IsConsumable && d.Consumable {
		if before.RecipeYield != "" {
			return ErrConsumableRecipe
		}
		into, err := q.ProductGoesInto(ctx, before.ID)
		if err != nil {
			return fmt.Errorf("catalogue: read the recipes it goes into: %w", err)
		}
		if len(into) > 0 {
			list := make([]Named, 0, len(into))
			for _, r := range into {
				list = append(list, Named{ID: r.ID, Name: r.Name})
			}
			return &InRecipesError{Recipes: namedCards(list)}
		}
	}
	if before.IsConsumable && !d.Consumable {
		with, err := q.ProductGoesWith(ctx, before.ID)
		if err != nil {
			return fmt.Errorf("catalogue: read the products it goes with: %w", err)
		}
		if len(with) > 0 {
			list := make([]Named, 0, len(with))
			for _, r := range with {
				list = append(list, Named{ID: r.ID, Name: r.Name})
			}
			return &GoesWithError{Products: namedCards(list)}
		}
	}
	return nil
}

// DeleteProduct deletes a card used nowhere; one used in a recipe, a price or stock is refused, to
// be hidden instead. The values of its fields go with it (#1332). It needs org.catalog.edit and is recorded.
// See docs/operations/catalog/product.md#changing-a-card.
func DeleteProduct(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID) error {
	g, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDeleteProduct, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"product_id": id}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		before, err := lockProduct(ctx, q, s, id)
		if err != nil {
			return err
		}
		if before.Used {
			return ErrUsed
		}
		if err := dropFieldValues(ctx, q, change, id); err != nil {
			return err
		}
		if err := q.DeleteProduct(ctx, id); err != nil {
			return fmt.Errorf("catalogue: delete the card: %w", err)
		}
		after := fields(Draft{Name: before.Name, CategoryID: before.CategoryID, BaseUnit: before.BaseUnit,
			Ingredient: before.IsStored, Sold: before.IsSold, Hidden: !before.IsActive,
			Consumables: before.IsConsumable, Consumable: before.IsConsumable})
		after["org_id"] = s.OrgID
		change.Target("products", id)
		change.Deleted("products", id, after)
		return nil
	})
}
