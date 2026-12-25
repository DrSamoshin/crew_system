// Package costs holds what a point or an organisation spends that is neither goods nor wages: one-off
// and recurring costs, each in a category the organisation names itself.
//
// See docs/operations/economics/costs.md and docs/operations/economics/costs-tables.md.
package costs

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

// The operationIds of the cost categories endpoints, recorded as their actions.
const (
	ActionCreateCategory = "createCostCategory"
	ActionUpdateCategory = "updateCostCategory"
	ActionDeleteCategory = "deleteCostCategory"
)

const maxCategoryName = 100

var (
	// ErrCategoryName is returned for an empty or too long name of a category.
	ErrCategoryName = errors.New("costs: a category needs a name of 1 to 100 characters")
	// ErrCategoryNameTaken is returned for a name another category of the organisation has, in any
	// letter case.
	ErrCategoryNameTaken = errors.New("costs: another category of the organisation has the name")
	// ErrCategoryHasCosts is returned for deleting a category a cost has: nothing changes, and it can
	// be hidden instead.
	ErrCategoryHasCosts = errors.New("costs: a cost has the category")
)

// Category is a cost category of the organisation: its name as entered, whether it is hidden and how
// many costs have it.
type Category struct {
	ID     pgtype.UUID
	Name   string
	Hidden bool
	Costs  int64
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// categoryName trims a name and checks its length. Otherwise it is kept as entered: each
// organisation names its categories in its own language.
// See docs/operations/economics/costs.md#categories.
func categoryName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxCategoryName {
		return "", ErrCategoryName
	}
	return name, nil
}

// canRead reports whether the subject holds costs.view anywhere in the organisation: on the
// organisation, or at any point.
func canRead(s *access.Subject) error {
	if _, err := s.Can(access.OrgCostsView, access.OrgResource{ID: s.OrgID}); err == nil {
		return nil
	} else if !errors.Is(err, access.ErrNotFound) {
		return err
	}
	if all, points, _ := s.PointsWith(access.PointCostsView); all || len(points) > 0 {
		return nil
	}
	return access.ErrNotFound
}

// Categories lists the organisation's categories, shown ones first and hidden ones last, each by
// name. It needs costs.view anywhere in the organisation: whoever enters costs of a point picks from
// the list.
func Categories(ctx context.Context, conn db.DBTX, s *access.Subject) ([]Category, error) {
	if err := canRead(s); err != nil {
		return nil, err
	}
	rows, err := db.New(conn).CostCategories(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("costs: list the categories: %w", err)
	}
	out := make([]Category, 0, len(rows))
	for _, r := range rows {
		out = append(out, Category{ID: r.ID, Name: r.Name, Hidden: !r.IsActive, Costs: r.Costs})
	}
	return out, nil
}

// lockOrganisation serialises changes to the organisation's categories, so two categories cannot
// take one name at once.
func lockOrganisation(ctx context.Context, q *db.Queries, orgID pgtype.UUID) error {
	if _, err := q.LockOrganisationCostCategories(ctx, orgID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		return fmt.Errorf("costs: lock the organisation: %w", err)
	}
	return nil
}

// nameTaken refuses a name another category of the organisation has, in any letter case.
func nameTaken(ctx context.Context, q *db.Queries, orgID pgtype.UUID, name string, except pgtype.UUID) error {
	taken, err := q.CostCategoryNameTaken(ctx, db.CostCategoryNameTakenParams{OrgID: orgID, Name: name,
		ExceptID: except})
	if err != nil {
		return fmt.Errorf("costs: check the name: %w", err)
	}
	if taken {
		return ErrCategoryNameTaken
	}
	return nil
}

// CreateCategory creates a shown category with no costs. It needs org.costs.edit and is recorded.
func CreateCategory(ctx context.Context, conn audit.Beginner, s *access.Subject, name string,
	now time.Time) (Category, error) {
	g, err := s.Can(access.OrgCostsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Category{}, err
	}
	name, err = categoryName(name)
	if err != nil {
		return Category{}, err
	}
	op := audit.Operation{Action: ActionCreateCategory, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"name": name}}
	var created Category
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		if err := nameTaken(ctx, q, s.OrgID, name, pgtype.UUID{}); err != nil {
			return err
		}
		id, err := q.InsertCostCategory(ctx, db.InsertCostCategoryParams{OrgID: s.OrgID, Name: name, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("costs: create the category: %w", err)
		}
		change.Target("cost_categories", id)
		change.Created("cost_categories", id, audit.Fields{"org_id": s.OrgID, "name": name, "is_active": true})
		created = Category{ID: id, Name: name}
		return nil
	})
	if err != nil {
		return Category{}, err
	}
	return created, nil
}

// lockCategory finds and locks the category of the subject's organisation; another organisation's
// is not found.
func lockCategory(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (db.LockCostCategoryRow, error) {
	c, err := q.LockCostCategory(ctx, db.LockCostCategoryParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockCostCategoryRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockCostCategoryRow{}, fmt.Errorf("costs: find the category: %w", err)
	}
	return c, nil
}

// UpdateCategory renames a category, hides it or shows it again. A hidden category is no longer
// offered and stays on its costs; a new name shows in past months too. It needs org.costs.edit and
// is recorded.
func UpdateCategory(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, name string,
	hidden bool, now time.Time) (Category, error) {
	g, err := s.Can(access.OrgCostsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Category{}, err
	}
	name, err = categoryName(name)
	if err != nil {
		return Category{}, err
	}
	op := audit.Operation{Action: ActionUpdateCategory, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"category_id": id, "name": name, "hidden": hidden}}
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
		if err := nameTaken(ctx, q, s.OrgID, name, id); err != nil {
			return err
		}
		if err := q.UpdateCostCategory(ctx, db.UpdateCostCategoryParams{ID: id, Name: name, IsActive: !hidden,
			Now: ts(now)}); err != nil {
			return fmt.Errorf("costs: change the category: %w", err)
		}
		change.Target("cost_categories", id)
		if err := change.Updated("cost_categories", id,
			audit.Fields{"name": before.Name, "is_active": before.IsActive},
			audit.Fields{"name": name, "is_active": !hidden}); err != nil {
			return err
		}
		updated = Category{ID: id, Name: name, Hidden: hidden, Costs: before.Costs}
		return nil
	})
	if err != nil {
		return Category{}, err
	}
	return updated, nil
}

// DeleteCategory deletes a category no cost has; one a cost has is refused, to be hidden instead.
// It needs org.costs.edit and is recorded.
func DeleteCategory(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID) error {
	g, err := s.Can(access.OrgCostsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDeleteCategory, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"category_id": id}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		before, err := lockCategory(ctx, q, s, id)
		if err != nil {
			return err
		}
		if before.Costs > 0 {
			return ErrCategoryHasCosts
		}
		if err := q.DeleteCostCategory(ctx, id); err != nil {
			return fmt.Errorf("costs: delete the category: %w", err)
		}
		change.Target("cost_categories", id)
		change.Deleted("cost_categories", id, audit.Fields{"org_id": s.OrgID, "name": before.Name,
			"is_active": before.IsActive})
		return nil
	})
}
