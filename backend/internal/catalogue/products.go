package catalogue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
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
	// ErrMarks is returned for a card with neither the Ingredient nor the Product mark.
	ErrMarks = errors.New("catalogue: a card is an ingredient, a product or both")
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
	// four decimals in g or ml, one of the two given without the other, or given on a card not in pcs
	// (#989). See docs/operations/catalog/products.md#rules.
	ErrContents = errors.New("catalogue: what is inside one is a quantity above zero in g or ml, on a card in pcs")
	// ErrUsed is returned for deleting a card that was used: nothing changes, and it can be hidden
	// instead.
	ErrUsed = errors.New("catalogue: the card was used")
)

// Product is a card of the catalogue as the list answers it.
type Product struct {
	ID           pgtype.UUID
	CategoryID   pgtype.UUID
	CategoryName string
	Name         string
	// BaseUnit is g, ml or pcs.
	BaseUnit string
	// Ingredient is the Ingredient mark (is_stored), Sold the Product mark (is_sold).
	Ingredient bool
	Sold       bool
	// RecipeYield is how much its recipe makes, in the base unit; empty without a recipe.
	RecipeYield string
	Hidden      bool
	// PointsSold is at how many points an external price is in force today.
	PointsSold int64
	// ContentQuantity is what is inside one piece, four decimals, in ContentUnit (g or ml); both empty
	// when not said (#989). See docs/operations/catalog/units.md#what-is-inside-a-pack.
	ContentQuantity string
	ContentUnit     string
}

// Kind filters the list by a mark.
type Kind string

// The filters of the list: All, Ingredients, Products.
const (
	KindAll         Kind = "all"
	KindIngredients Kind = "ingredients"
	KindProducts    Kind = "products"
)

// Filter narrows the list: a part of the name, a category, a mark, and hidden cards too.
type Filter struct {
	Search     string
	CategoryID pgtype.UUID
	Kind       Kind
	WithHidden bool
}

// Draft is a card as it is created or changed. Hidden is read only on a change.
type Draft struct {
	Name       string
	CategoryID pgtype.UUID
	BaseUnit   string
	Ingredient bool
	Sold       bool
	Hidden     bool
	// Contents says whether the draft carries what is inside one piece: the pack_contents feature
	// (#989). Without it a new card has none and a changed one keeps its own, untouched.
	// ContentQuantity and ContentUnit are both empty for none.
	// See docs/operations/catalog/units.md#what-is-inside-a-pack.
	Contents        bool
	ContentQuantity string
	ContentUnit     string
}

// Products lists the organisation's cards by name, filtered. It needs org.catalog.view.
// See docs/web/catalogue.md#the-list.
func Products(ctx context.Context, conn db.DBTX, s *access.Subject, f Filter, now time.Time) ([]Product, error) {
	if err := canRead(s); err != nil {
		return nil, err
	}
	p := db.ProductsParams{Now: ts(now), OrgID: s.OrgID, CategoryID: f.CategoryID, WithHidden: f.WithHidden,
		OnlyStored: f.Kind == KindIngredients, OnlySold: f.Kind == KindProducts}
	if search := strings.TrimSpace(f.Search); search != "" {
		p.NameLike = pgtype.Text{String: "%" + access.EscapeLike(search) + "%", Valid: true}
	}
	rows, err := db.New(conn).Products(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the cards: %w", err)
	}
	out := make([]Product, 0, len(rows))
	for _, r := range rows {
		out = append(out, Product{ID: r.ID, CategoryID: r.CategoryID, CategoryName: r.CategoryName, Name: r.Name,
			BaseUnit: r.BaseUnit, Ingredient: r.IsStored, Sold: r.IsSold, RecipeYield: r.RecipeYield,
			Hidden: !r.IsActive, PointsSold: r.PointsSold, ContentQuantity: r.ContentQuantity,
			ContentUnit: r.ContentUnit})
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
	if !d.Ingredient && !d.Sold {
		return ErrMarks
	}
	if d.Contents {
		return checkContents(d)
	}
	d.ContentQuantity, d.ContentUnit = "", ""
	return nil
}

// checkContents validates what is inside one piece: none, or a quantity above zero with up to four
// decimals in g or ml, on a card in pcs. The quantity is kept with four decimals.
// See docs/operations/catalog/products.md#rules.
func checkContents(d *Draft) error {
	d.ContentQuantity, d.ContentUnit = strings.TrimSpace(d.ContentQuantity), strings.TrimSpace(d.ContentUnit)
	if d.ContentQuantity == "" && d.ContentUnit == "" {
		return nil
	}
	if d.BaseUnit != UnitPiece || (d.ContentUnit != UnitGram && d.ContentUnit != UnitMillilitre) {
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
// feature, so that the records stay as they were without it.
func fields(d Draft) audit.Fields {
	f := audit.Fields{"category_id": d.CategoryID, "name": d.Name, "base_unit": d.BaseUnit,
		"is_stored": d.Ingredient, "is_sold": d.Sold, "is_active": !d.Hidden}
	if d.Contents {
		f["content_quantity"], f["content_unit"] = orNil(d.ContentQuantity), orNil(d.ContentUnit)
	}
	return f
}

// request adds what is inside one piece to a write's request, with the pack_contents feature.
func request(r map[string]any, d Draft) map[string]any {
	if d.Contents {
		r["content_quantity"], r["content_unit"] = orNil(d.ContentQuantity), orNil(d.ContentUnit)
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
		id, err := q.InsertProduct(ctx, db.InsertProductParams{OrgID: s.OrgID, CategoryID: d.CategoryID, Name: d.Name,
			BaseUnit: d.BaseUnit, IsStored: d.Ingredient, IsSold: d.Sold, ContentQuantity: cq, ContentUnit: cu,
			Now: ts(now)})
		if err != nil {
			return fmt.Errorf("catalogue: create the card: %w", err)
		}
		after := fields(d)
		after["org_id"] = s.OrgID
		change.Target("products", id)
		change.Created("products", id, after)
		created = Product{ID: id, CategoryID: d.CategoryID, CategoryName: c.Name, Name: d.Name, BaseUnit: d.BaseUnit,
			Ingredient: d.Ingredient, Sold: d.Sold, ContentQuantity: d.ContentQuantity, ContentUnit: d.ContentUnit}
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
// write: without the Product mark the external price, without the Ingredient mark the internal one.
// What is inside one piece is changed or cleared whatever the unit, fixed or not, and a card no longer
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
		// A balance is a point's batches of the card adding up to anything but zero, below zero
		// included: it would be lost with the mark. See docs/operations/catalog/product.md#changing-a-card.
		if before.IsStored && !d.Ingredient && before.InStock {
			return ErrIngredientInStock
		}
		if before.IsStored && !d.Ingredient && before.Shipped {
			return ErrIngredientShipped
		}
		// Without the feature the card keeps what it says: nothing of the feature runs while it is off.
		if !d.Contents {
			d.ContentQuantity, d.ContentUnit = before.ContentQuantity, before.ContentUnit
		}
		cq, cu, err := contentParams(d.ContentQuantity, d.ContentUnit)
		if err != nil {
			return err
		}
		if err := q.UpdateProduct(ctx, db.UpdateProductParams{ID: id, CategoryID: d.CategoryID, Name: d.Name,
			BaseUnit: d.BaseUnit, IsStored: d.Ingredient, IsSold: d.Sold, IsActive: !d.Hidden, ContentQuantity: cq,
			ContentUnit: cu, Now: ts(now)}); err != nil {
			return fmt.Errorf("catalogue: change the card: %w", err)
		}
		change.Target("products", id)
		// Before and after carry the same keys: the contents only with the feature, as fields says.
		if err := change.Updated("products", id, fields(Draft{Name: before.Name, CategoryID: before.CategoryID,
			BaseUnit: before.BaseUnit, Ingredient: before.IsStored, Sold: before.IsSold, Hidden: !before.IsActive,
			Contents: d.Contents, ContentQuantity: before.ContentQuantity, ContentUnit: before.ContentUnit}),
			fields(d)); err != nil {
			return err
		}
		if err := endPrices(ctx, q, change, id, endingKinds(d.Ingredient, d.Sold),
			now); err != nil {
			return err
		}
		updated = Product{ID: id, CategoryID: d.CategoryID, CategoryName: c.Name, Name: d.Name, BaseUnit: d.BaseUnit,
			Ingredient: d.Ingredient, Sold: d.Sold, RecipeYield: before.RecipeYield, Hidden: d.Hidden,
			ContentQuantity: d.ContentQuantity, ContentUnit: d.ContentUnit}
		return nil
	})
	if err != nil {
		return Product{}, err
	}
	return updated, nil
}

// DeleteProduct deletes a card used nowhere; one used in a recipe, a price or stock is refused, to
// be hidden instead. It needs org.catalog.edit and is recorded.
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
		if err := q.DeleteProduct(ctx, id); err != nil {
			return fmt.Errorf("catalogue: delete the card: %w", err)
		}
		after := fields(Draft{Name: before.Name, CategoryID: before.CategoryID, BaseUnit: before.BaseUnit,
			Ingredient: before.IsStored, Sold: before.IsSold, Hidden: !before.IsActive})
		after["org_id"] = s.OrgID
		change.Target("products", id)
		change.Deleted("products", id, after)
		return nil
	})
}
