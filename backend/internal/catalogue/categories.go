// Package catalogue holds the organisation's catalogue: categories, and one card for everything a
// business handles with its two marks and a base unit. It runs only while the catalogue flag is on.
//
// See docs/operations/catalog/product.md, docs/operations/catalog/products.md and
// docs/operations/catalog/product-categories.md.
package catalogue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The operationIds of the product categories endpoints, recorded as their actions.
const (
	ActionCreateCategory = "createProductCategory"
	ActionUpdateCategory = "updateProductCategory"
	ActionDeleteCategory = "deleteProductCategory"
)

const maxName = 100

var (
	// ErrCategoryName is returned for an empty or too long name of a category.
	ErrCategoryName = errors.New("catalogue: a category needs a name of 1 to 100 characters")
	// ErrCategoryNameTaken is returned for a name another category of the organisation has, in any
	// letter case.
	ErrCategoryNameTaken = errors.New("catalogue: another category of the organisation has the name")
	// ErrCategoryHasProducts is returned for deleting a category a card has: nothing changes, and it
	// can be hidden instead.
	ErrCategoryHasProducts = errors.New("catalogue: a card has the category")
)

// Category is a product category of the organisation: its name as entered, whether it is hidden and
// how many cards have it.
type Category struct {
	ID       pgtype.UUID
	Name     string
	Hidden   bool
	Products int64
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// name trims a name and checks its length. Otherwise it is kept as entered: each organisation names
// its categories and cards in its own language.
func name(s string, err error) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > maxName {
		return "", err
	}
	return s, nil
}

// canRead checks catalog.view on the organisation.
func canRead(s *access.Subject) error {
	_, err := s.Can(access.OrgCatalogView, access.OrgResource{ID: s.OrgID})
	return err
}

// Categories lists the organisation's categories, shown ones first and hidden ones last, each by
// name in any letter case. It needs org.catalog.view.
func Categories(ctx context.Context, conn db.DBTX, s *access.Subject) ([]Category, error) {
	if err := canRead(s); err != nil {
		return nil, err
	}
	rows, err := db.New(conn).ProductCategories(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the categories: %w", err)
	}
	out := make([]Category, 0, len(rows))
	for _, r := range rows {
		out = append(out, Category{ID: r.ID, Name: r.Name, Hidden: !r.IsActive, Products: r.Products})
	}
	return out, nil
}

// lockOrganisation serialises changes to the organisation's categories and cards, so two of them
// cannot take one name at once.
func lockOrganisation(ctx context.Context, q *db.Queries, orgID pgtype.UUID) error {
	if _, err := q.LockOrganisationCatalogue(ctx, orgID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		return fmt.Errorf("catalogue: lock the organisation: %w", err)
	}
	return nil
}

// categoryNameTaken refuses a name another category of the organisation has, in any letter case.
func categoryNameTaken(ctx context.Context, q *db.Queries, orgID pgtype.UUID, name string, except pgtype.UUID) error {
	taken, err := q.ProductCategoryNameTaken(ctx, db.ProductCategoryNameTakenParams{OrgID: orgID, Name: name,
		ExceptID: except})
	if err != nil {
		return fmt.Errorf("catalogue: check the category's name: %w", err)
	}
	if taken {
		return ErrCategoryNameTaken
	}
	return nil
}

// CreateCategory creates a shown category with no cards. It needs org.catalog.edit and is recorded.
func CreateCategory(ctx context.Context, conn audit.Beginner, s *access.Subject, categoryName string,
	now time.Time) (Category, error) {
	g, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Category{}, err
	}
	categoryName, err = name(categoryName, ErrCategoryName)
	if err != nil {
		return Category{}, err
	}
	op := audit.Operation{Action: ActionCreateCategory, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"name": categoryName}}
	var created Category
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		if err := categoryNameTaken(ctx, q, s.OrgID, categoryName, pgtype.UUID{}); err != nil {
			return err
		}
		id, err := q.InsertProductCategory(ctx, db.InsertProductCategoryParams{OrgID: s.OrgID, Name: categoryName,
			Now: ts(now)})
		if err != nil {
			return fmt.Errorf("catalogue: create the category: %w", err)
		}
		change.Target("product_categories", id)
		change.Created("product_categories", id, audit.Fields{"org_id": s.OrgID, "name": categoryName,
			"is_active": true})
		created = Category{ID: id, Name: categoryName}
		return nil
	})
	if err != nil {
		return Category{}, err
	}
	return created, nil
}

// lockCategory finds and locks the category of the subject's organisation; another organisation's
// is not found.
func lockCategory(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (db.LockProductCategoryRow, error) {
	c, err := q.LockProductCategory(ctx, db.LockProductCategoryParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockProductCategoryRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockProductCategoryRow{}, fmt.Errorf("catalogue: find the category: %w", err)
	}
	return c, nil
}

// UpdateCategory renames a category, hides it or shows it again. A hidden category is no longer
// offered for a card and stays on its cards. It needs org.catalog.edit and is recorded.
func UpdateCategory(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID,
	categoryName string, hidden bool, now time.Time) (Category, error) {
	g, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Category{}, err
	}
	categoryName, err = name(categoryName, ErrCategoryName)
	if err != nil {
		return Category{}, err
	}
	op := audit.Operation{Action: ActionUpdateCategory, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"category_id": id, "name": categoryName, "hidden": hidden}}
	var updated Category
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		before, err := lockCategory(ctx, q, s, id)
		if err != nil {
			return err
		}
		if err := categoryNameTaken(ctx, q, s.OrgID, categoryName, id); err != nil {
			return err
		}
		if err := q.UpdateProductCategory(ctx, db.UpdateProductCategoryParams{ID: id, Name: categoryName,
			IsActive: !hidden, Now: ts(now)}); err != nil {
			return fmt.Errorf("catalogue: change the category: %w", err)
		}
		change.Target("product_categories", id)
		if err := change.Updated("product_categories", id,
			audit.Fields{"name": before.Name, "is_active": before.IsActive},
			audit.Fields{"name": categoryName, "is_active": !hidden}); err != nil {
			return err
		}
		updated = Category{ID: id, Name: categoryName, Hidden: hidden, Products: before.Products}
		return nil
	})
	if err != nil {
		return Category{}, err
	}
	return updated, nil
}

// DeleteCategory deletes a category no card has, taking its fields off it (#1332); one a card has is refused,
// to be hidden instead.
// It needs org.catalog.edit and is recorded.
func DeleteCategory(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID) error {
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
		if err := dropCategoryFields(ctx, q, change, id); err != nil {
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
