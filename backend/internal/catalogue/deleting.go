package catalogue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Deleting a card for good, used or not, unless the thing is in use now, and its emptied category with it (#1392).
// See docs/operations/catalog/product.md#deleting-a-card and docs/operations/catalog/product-categories.md.

var (
	// ErrInUse stands for InUseError: deleting a card that is in use now.
	ErrInUse = errors.New("catalogue: the card is in use")
	// ErrCategoryCounted stands for CategoryCountedError: deleting a category while a count of it is open.
	ErrCategoryCounted = errors.New("catalogue: a count of the category is open")
)

// Place is a place where a card is in use now. Kind says which of the others it has: the stock of a point; the recipe
// of another card, or a product it goes with, by its id and name; an open order; a restocking of a point that is not
// finished; an open count; a request that waits for an answer; a shipment that has not ended; unsettled, a completed
// order whose shipment was cancelled or not accepted and that was not refunded whole. ID is the card, order, count,
// request or shipment, and Number and Day of a shipment are its order's. The other point is who asked for a request, or
// whom an order or a shipment is for.
type Place struct {
	Kind           string `json:"kind"`
	PointID        string `json:"point_id,omitempty"`
	PointName      string `json:"point_name,omitempty"`
	ID             string `json:"id,omitempty"`
	Name           string `json:"name,omitempty"`
	Number         int32  `json:"number,omitempty"`
	Day            string `json:"day,omitempty"`
	OrderType      string `json:"order_type,omitempty"`
	Customer       string `json:"customer,omitempty"`
	OtherPointID   string `json:"other_point_id,omitempty"`
	OtherPointName string `json:"other_point_name,omitempty"`
}

// InUseError refuses deleting a card that is in use now, naming every place.
type InUseError struct {
	Places []Place
}

func (e *InUseError) Error() string { return fmt.Sprintf("%s: %+v", ErrInUse, e.Places) }

func (e *InUseError) Unwrap() error { return ErrInUse }

// Params are the error's parameters for the answer with a code: the places.
func (e *InUseError) Params() map[string]any { return map[string]any{"uses": e.Places} }

// OpenCount is a count of a category that is not applied: the point and the day it is for.
type OpenCount struct {
	ID        string `json:"id"`
	PointID   string `json:"point_id"`
	PointName string `json:"point_name"`
	Day       string `json:"day"`
}

// CategoryCountedError refuses deleting a category while a count of it is open at any point, naming the counts.
type CategoryCountedError struct {
	Counts []OpenCount
}

func (e *CategoryCountedError) Error() string {
	return fmt.Sprintf("%s: %+v", ErrCategoryCounted, e.Counts)
}

func (e *CategoryCountedError) Unwrap() error { return ErrCategoryCounted }

// Params are the error's parameters for the answer with a code: the counts.
func (e *CategoryCountedError) Params() map[string]any { return map[string]any{"counts": e.Counts} }

func optionalID(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return uuidString(id)
}

// places reads every place where a card is in use now.
func places(ctx context.Context, q *db.Queries, id pgtype.UUID) ([]Place, error) {
	rows, err := q.ProductUses(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("catalogue: read where the card is in use: %w", err)
	}
	out := make([]Place, 0, len(rows))
	for _, r := range rows {
		p := Place{Kind: r.Kind, PointID: optionalID(r.PointID), PointName: r.PointName, ID: optionalID(r.ItemID),
			Name: r.Name, Number: r.Number, OrderType: r.OrderType, Customer: r.Customer,
			OtherPointID: optionalID(r.OtherPointID), OtherPointName: r.OtherPointName}
		if r.Day.Valid {
			p.Day = r.Day.Time.Format(time.DateOnly)
		}
		out = append(out, p)
	}
	return out, nil
}

// Places answers where a card is in use now, every place at once: none when it can be deleted. It is asked before the
// question of deleting, and needs org.catalog.edit as deleting does. See docs/web/catalogue.md#a-card.
func Places(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID) ([]Place, error) {
	if _, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID}); err != nil {
		return nil, err
	}
	q := db.New(conn)
	if err := cardOf(ctx, q, s, id); err != nil {
		return nil, err
	}
	return places(ctx, q, id)
}

// openCounts reads the counts of a category that are not applied, at every point.
func openCounts(ctx context.Context, q *db.Queries, categoryID pgtype.UUID) ([]OpenCount, error) {
	rows, err := q.OpenCountsOfCategory(ctx, categoryID)
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the open counts of the category: %w", err)
	}
	out := make([]OpenCount, 0, len(rows))
	for _, r := range rows {
		out = append(out, OpenCount{ID: uuidString(r.ID), PointID: uuidString(r.PointID), PointName: r.PointName,
			Day: r.CountedOn.Time.Format(time.DateOnly)})
	}
	return out, nil
}

// OpenCounts answers the counts of a category that are not applied, which stop deleting it: asked before the question.
// It needs org.catalog.edit, as deleting does. See docs/web/catalogue.md#a-category.
func OpenCounts(ctx context.Context, conn db.DBTX, s *access.Subject, categoryID pgtype.UUID) ([]OpenCount, error) {
	if _, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID}); err != nil {
		return nil, err
	}
	q := db.New(conn)
	if _, err := q.ProductCategory(ctx, db.ProductCategoryParams{OrgID: s.OrgID, ID: categoryID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, access.ErrNotFound
		}
		return nil, fmt.Errorf("catalogue: find the category: %w", err)
	}
	return openCounts(ctx, q, categoryID)
}

// DeleteProduct deletes a card for good, used or not; one in use now is refused with every place. What was its own goes
// in the same write — its recipe, its limits, its values of fields, what goes with it — and its prices in force end from
// each point's today. The row of a card that the history holds stays, marked; of one used nowhere it is removed. It
// needs org.catalog.edit alone and is recorded with everything that went.
func DeleteProduct(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, now time.Time) error {
	g, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDeleteProduct, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"product_id": id}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		// The organisation's lock, as recipes and what goes with a product are saved under it.
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		// Then the card's: whoever puts it somewhere holds its row, so the places are read after they are done, and who
		// comes later finds it no more.
		before, err := lockProduct(ctx, q, s, id)
		if err != nil {
			return err
		}
		in, err := places(ctx, q, id)
		if err != nil {
			return err
		}
		if len(in) > 0 {
			return &InUseError{Places: in}
		}
		card, err := q.ProductRecipe(ctx, db.ProductRecipeParams{OrgID: s.OrgID, ID: id})
		if err != nil {
			return fmt.Errorf("catalogue: read the card: %w", err)
		}
		if err := dropRecipe(ctx, q, change, id); err != nil {
			return err
		}
		if err := dropConsumables(ctx, q, change, id); err != nil {
			return err
		}
		if err := dropFieldValues(ctx, q, change, id); err != nil {
			return err
		}
		if err := dropLimits(ctx, q, change, id); err != nil {
			return err
		}
		if err := endPrices(ctx, q, change, id, []string{PriceExternal, PriceInternal}, now); err != nil {
			return err
		}
		held, err := q.ProductInHistory(ctx, id)
		if err != nil {
			return fmt.Errorf("catalogue: look for the card in the history: %w", err)
		}
		if held {
			err = q.MarkProductDeleted(ctx, db.MarkProductDeletedParams{ID: id, Now: ts(now)})
		} else {
			err = q.DeleteProduct(ctx, id)
		}
		if err != nil {
			return fmt.Errorf("catalogue: delete the card: %w", err)
		}
		row := fields(Draft{Name: before.Name, CategoryID: before.CategoryID, BaseUnit: before.BaseUnit,
			Ingredient: before.IsStored, Sold: before.IsSold, Hidden: !before.IsActive,
			Consumables: before.IsConsumable, Consumable: before.IsConsumable})
		row["org_id"] = s.OrgID
		// What else the card said, when it did: a card used nowhere leaves no other trace of it.
		if before.ContentQuantity != "" {
			row["content_quantity"], row["content_unit"] = before.ContentQuantity, before.ContentUnit
		}
		rate, err := economics.ReadRate(before.VatRate)
		if err != nil {
			return err
		}
		if rate != nil {
			row["vat_rate"] = economics.RateText(rate)
		}
		if card.RecipeYield != "" {
			row["recipe_yield"], row["recipe_minutes"] = card.RecipeYield, orNil(card.RecipeMinutes)
		}
		change.Target("products", id)
		change.Deleted("products", id, row)
		return nil
	})
}

// dropRecipe deletes the recipe lines of a card that is deleted, in the same write, each recorded.
func dropRecipe(ctx context.Context, q *db.Queries, change *audit.Change, id pgtype.UUID) error {
	lines, err := q.RecipeLines(ctx, id)
	if err != nil {
		return fmt.Errorf("catalogue: read the recipe: %w", err)
	}
	if err := q.DeleteRecipeLines(ctx, id); err != nil {
		return fmt.Errorf("catalogue: remove the recipe: %w", err)
	}
	for _, l := range lines {
		change.Deleted("recipe_lines", l.ID, audit.Fields{"product_id": id, "input_product_id": l.InputProductID,
			"quantity": l.Quantity})
	}
	return nil
}

// dropLimits deletes the limits of a card that is deleted, at every point, in the same write, each recorded.
func dropLimits(ctx context.Context, q *db.Queries, change *audit.Change, id pgtype.UUID) error {
	rows, err := q.DeleteProductLimits(ctx, id)
	if err != nil {
		return fmt.Errorf("catalogue: remove the limits: %w", err)
	}
	for _, r := range rows {
		change.Deleted("stock_limits", r.ID, audit.Fields{"point_id": r.PointID, "product_id": id, "minimum": r.Minimum,
			"up_to": r.UpTo})
	}
	return nil
}

// DeleteCategory deletes a category no card has, hidden ones included and deleted ones not, taking its fields off it
// (#1332); one a card has is refused, to be hidden instead, and so is one that is being counted at any point, the counts
// named. Its deleted cards are left without a category and its past counts with its name, in the same write. It needs
// org.catalog.edit and is recorded. See docs/operations/catalog/product-categories.md.
func DeleteCategory(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, now time.Time) error {
	g, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDeleteCategory, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"category_id": id}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		// The organisation's lock first, as a card is created under it: no card enters the category
		// between counting and deleting.
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		before, err := lockCategory(ctx, q, s, id)
		if err != nil {
			return err
		}
		if before.Products > 0 {
			return ErrCategoryHasProducts
		}
		// Whoever starts a count of it holds its row, so a count started meanwhile is read here.
		counts, err := openCounts(ctx, q, id)
		if err != nil {
			return err
		}
		if len(counts) > 0 {
			return &CategoryCountedError{Counts: counts}
		}
		if err := dropCategoryFields(ctx, q, change, id); err != nil {
			return err
		}
		if err := leaveCategory(ctx, q, change, id, before.Name, now); err != nil {
			return err
		}
		if err := q.DeleteProductCategory(ctx, id); err != nil {
			return fmt.Errorf("catalogue: delete the category: %w", err)
		}
		change.Target("product_categories", id)
		change.Deleted("product_categories", id, audit.Fields{"org_id": s.OrgID, "name": before.Name,
			"is_active": before.IsActive})
		return nil
	})
}

// leaveCategory takes a category that is deleted off its deleted cards, and leaves its name on its past counts, in the
// same write, each recorded.
func leaveCategory(ctx context.Context, q *db.Queries, change *audit.Change, id pgtype.UUID, name string,
	now time.Time) error {
	cards, err := q.LeaveDeletedProductsWithoutCategory(ctx, db.LeaveDeletedProductsWithoutCategoryParams{CategoryID: id,
		Now: ts(now)})
	if err != nil {
		return fmt.Errorf("catalogue: take the category off its deleted cards: %w", err)
	}
	for _, c := range cards {
		if err := change.Updated("products", c, audit.Fields{"category_id": id}, audit.Fields{"category_id": nil}); err != nil {
			return err
		}
	}
	counts, err := q.LeaveCategoryNameOnCounts(ctx, db.LeaveCategoryNameOnCountsParams{CategoryID: id, Name: name,
		Now: ts(now)})
	if err != nil {
		return fmt.Errorf("catalogue: leave the category's name on its counts: %w", err)
	}
	for _, c := range counts {
		if err := change.Updated("inventories", c, audit.Fields{"category_id": id, "category_name": nil},
			audit.Fields{"category_id": nil, "category_name": name}); err != nil {
			return err
		}
	}
	return nil
}
