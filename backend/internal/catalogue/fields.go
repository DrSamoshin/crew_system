package catalogue

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The fields a category gives its products (#1332), the category_fields feature: a field belongs to the
// organisation and is switched on for the categories that need it; its values are stored once and products
// point to them. See docs/operations/catalog/product-fields.md.

// The operationIds of the fields endpoints, recorded as their actions.
const (
	ActionOrderCategoryFields = "orderCategoryFields"
	ActionAddCategoryField    = "addCategoryField"
	ActionRemoveCategoryField = "removeCategoryField"
	ActionCreateField         = "createProductField"
	ActionUpdateField         = "updateProductField"
	ActionDeleteField         = "deleteProductField"
	ActionCreateFieldOption   = "createProductFieldOption"
	ActionUpdateFieldOption   = "updateProductFieldOption"
	ActionDeleteFieldOption   = "deleteProductFieldOption"
)

// The three kinds of a field: constants the code owns, validated on write.
const (
	FieldOne    = "one"
	FieldMany   = "many"
	FieldNumber = "number"
)

const (
	maxFieldUnit = 20
	// lineFields is how many of the filled in fields stand under the name of a product.
	lineFields = 3
)

var (
	// ErrFieldName is returned for an empty or too long name of a field.
	ErrFieldName = errors.New("catalogue: a field needs a name of 1 to 100 characters")
	// ErrFieldNameTaken is returned for a name another field of the organisation has, in any letter case.
	ErrFieldNameTaken = errors.New("catalogue: another field of the organisation has the name")
	// ErrFieldKind is returned for a kind other than one, many or number.
	ErrFieldKind = errors.New("catalogue: a field has one value, several values or a number")
	// ErrFieldUnit is returned for a unit that is too long, or on a field that is not a number.
	ErrFieldUnit = errors.New("catalogue: only a number has a unit, of up to 20 characters")
	// ErrFieldHasValues is returned for deleting a field a card has a value of, seen or not.
	ErrFieldHasValues = errors.New("catalogue: a card has a value of the field")
	// ErrFieldIsNumber is returned for entering a value to choose from in a number.
	ErrFieldIsNumber = errors.New("catalogue: a number has no values to choose from")
	// ErrOptionName is returned for an empty or too long value.
	ErrOptionName = errors.New("catalogue: a value has 1 to 100 characters")
	// ErrOptionExists stands for OptionExistsError: the field has the value, in any letter case.
	ErrOptionExists = errors.New("catalogue: the field has the value")
	// ErrOptionUsed is returned for deleting a value a card has.
	ErrOptionUsed = errors.New("catalogue: a card has the value")
	// ErrFieldsOrder is returned for an order that does not name every field of the category once.
	ErrFieldsOrder = errors.New("catalogue: the order does not name every field of the category once")
)

// OptionExistsError refuses a value the field has already: the one that exists, and how many cards would
// change if the renamed value became it, which the screen says beforehand.
type OptionExistsError struct {
	Name     string
	Products int64
}

func (e *OptionExistsError) Error() string { return fmt.Sprintf("%s: %s", ErrOptionExists, e.Name) }

func (e *OptionExistsError) Unwrap() error { return ErrOptionExists }

// Params are the error's parameters for the answer with a code.
func (e *OptionExistsError) Params() map[string]any {
	return map[string]any{"name": e.Name, "products": e.Products}
}

// Field is a field of the organisation: its kind, the unit of a number, the categories that have it and how
// many cards have a value of it, hidden cards and values not seen among them.
type Field struct {
	ID         pgtype.UUID
	Name       string
	Kind       string
	Unit       string
	Categories []Named
	Products   int64
}

// FieldOption is a value to choose from and how many cards have it.
type FieldOption struct {
	ID       pgtype.UUID
	Name     string
	Products int64
}

// FieldDetail is a field with its values to choose from, or the least and the greatest of a number, empty
// while there is none.
type FieldDetail struct {
	Field
	Options  []FieldOption
	Least    string
	Greatest string
}

// CategoryField is a field as the card of a category lists it.
type CategoryField struct {
	ID       pgtype.UUID
	Name     string
	Kind     string
	Unit     string
	Options  []string
	Least    string
	Greatest string
	// Filled is in how many of the category's cards that are not hidden it is filled in.
	Filled int64
	AlsoIn []Named
}

// FilledField is a field a product has: the names of its values, or a number.
type FilledField struct {
	FieldID pgtype.UUID
	Values  []string
	Number  string
	Unit    string
}

// CategoryProduct is a product as the card of its category lists it.
type CategoryProduct struct {
	ID       pgtype.UUID
	Name     string
	BaseUnit string
	// ContentQuantity and ContentUnit are what is inside one piece of an ingredient in pieces, else empty.
	ContentQuantity string
	ContentUnit     string
	// OnHand is empty for a card with the mark Product alone that has nothing in stock and stands in no recipe.
	OnHand string
	// Fields are the first three that are filled in.
	Fields []FilledField
}

// CategoryCard is the card of a category.
type CategoryCard struct {
	Category Category
	Fields   []CategoryField
	Products []CategoryProduct
}

// ReadCategory answers the card of a category: its fields in its order and its cards without the hidden
// ones. It needs org.catalog.view. See docs/web/catalogue.md#a-category.
func ReadCategory(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID) (CategoryCard, error) {
	if err := canRead(s); err != nil {
		return CategoryCard{}, err
	}
	q := db.New(conn)
	c, err := q.ProductCategory(ctx, db.ProductCategoryParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return CategoryCard{}, access.ErrNotFound
	}
	if err != nil {
		return CategoryCard{}, fmt.Errorf("catalogue: find the category: %w", err)
	}
	out := CategoryCard{Category: Category{ID: c.ID, Name: c.Name, Hidden: !c.IsActive, Products: c.Products}}
	if out.Fields, err = categoryFields(ctx, q, id); err != nil {
		return CategoryCard{}, err
	}
	if out.Products, err = categoryProducts(ctx, q, id); err != nil {
		return CategoryCard{}, err
	}
	return out, nil
}

func categoryFields(ctx context.Context, q *db.Queries, id pgtype.UUID) ([]CategoryField, error) {
	rows, err := q.CategoryFields(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the fields of the category: %w", err)
	}
	ids := make([]pgtype.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	categories, err := fieldCategories(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	options, err := q.FieldOptions(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the values of the fields: %w", err)
	}
	names := map[pgtype.UUID][]string{}
	for _, o := range options {
		names[o.FieldID] = append(names[o.FieldID], o.Name)
	}
	numbers, err := q.FieldNumbers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the numbers of the fields: %w", err)
	}
	spans := map[pgtype.UUID]db.FieldNumbersRow{}
	for _, n := range numbers {
		spans[n.FieldID] = n
	}
	out := make([]CategoryField, 0, len(rows))
	for _, r := range rows {
		others := slices.DeleteFunc(slices.Clone(categories[r.ID]), func(c Named) bool { return c.ID == id })
		out = append(out, CategoryField{ID: r.ID, Name: r.Name, Kind: r.Kind, Unit: r.Unit, Options: names[r.ID],
			Least: spans[r.ID].Least, Greatest: spans[r.ID].Greatest, Filled: r.Filled, AlsoIn: others})
	}
	return out, nil
}

// fieldCategories answers the categories that have each of the fields, by name.
func fieldCategories(ctx context.Context, q *db.Queries, ids []pgtype.UUID) (map[pgtype.UUID][]Named, error) {
	rows, err := q.FieldCategories(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the categories of the fields: %w", err)
	}
	out := map[pgtype.UUID][]Named{}
	for _, r := range rows {
		out[r.FieldID] = append(out[r.FieldID], Named{ID: r.ID, Name: r.Name})
	}
	return out, nil
}

func categoryProducts(ctx context.Context, q *db.Queries, id pgtype.UUID) ([]CategoryProduct, error) {
	rows, err := q.CategoryProducts(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the cards of the category: %w", err)
	}
	values, err := q.CategoryProductValues(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the fields of the cards: %w", err)
	}
	// The values of a product come together, those of one field one after another.
	filled := map[pgtype.UUID][]FilledField{}
	for _, v := range values {
		list := filled[v.ProductID]
		if last := len(list) - 1; last >= 0 && list[last].FieldID == v.FieldID {
			list[last].Values = append(list[last].Values, v.OptionName)
			continue
		}
		f := FilledField{FieldID: v.FieldID}
		if v.Kind == FieldNumber {
			f.Number, f.Unit = v.Number, v.Unit
		} else {
			f.Values = []string{v.OptionName}
		}
		filled[v.ProductID] = append(list, f)
	}
	out := make([]CategoryProduct, 0, len(rows))
	for _, r := range rows {
		p := CategoryProduct{ID: r.ID, Name: r.Name, BaseUnit: r.BaseUnit, OnHand: r.OnHand, Fields: filled[r.ID]}
		p.Fields = p.Fields[:min(lineFields, len(p.Fields))]
		if r.IsStored && r.BaseUnit == UnitPiece {
			p.ContentQuantity, p.ContentUnit = r.ContentQuantity, r.ContentUnit
		}
		// A drink made for the guest has no balance: see docs/web/catalogue.md#a-card.
		if r.IsSold && !r.IsStored && !r.InRecipe && strings.Trim(r.OnHand, "0.") == "" {
			p.OnHand = ""
		}
		out = append(out, p)
	}
	return out, nil
}

// Fields lists the fields of the organisation by name. It needs org.catalog.view.
func Fields(ctx context.Context, conn db.DBTX, s *access.Subject) ([]Field, error) {
	if err := canRead(s); err != nil {
		return nil, err
	}
	q := db.New(conn)
	rows, err := q.ProductFields(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the fields: %w", err)
	}
	ids := make([]pgtype.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	categories, err := fieldCategories(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Field, 0, len(rows))
	for _, r := range rows {
		out = append(out, Field{ID: r.ID, Name: r.Name, Kind: r.Kind, Unit: r.Unit, Categories: categories[r.ID],
			Products: r.Products})
	}
	return out, nil
}

// ReadField answers a field with its values. It needs org.catalog.view.
func ReadField(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID) (FieldDetail, error) {
	if err := canRead(s); err != nil {
		return FieldDetail{}, err
	}
	return readField(ctx, db.New(conn), s, id)
}

func readField(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (FieldDetail, error) {
	f, err := q.ProductField(ctx, db.ProductFieldParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return FieldDetail{}, access.ErrNotFound
	}
	if err != nil {
		return FieldDetail{}, fmt.Errorf("catalogue: find the field: %w", err)
	}
	ids := []pgtype.UUID{id}
	categories, err := fieldCategories(ctx, q, ids)
	if err != nil {
		return FieldDetail{}, err
	}
	out := FieldDetail{Field: Field{ID: f.ID, Name: f.Name, Kind: f.Kind, Unit: f.Unit, Categories: categories[id],
		Products: f.Products}}
	options, err := q.FieldOptions(ctx, ids)
	if err != nil {
		return FieldDetail{}, fmt.Errorf("catalogue: list the values of the field: %w", err)
	}
	for _, o := range options {
		out.Options = append(out.Options, FieldOption{ID: o.ID, Name: o.Name, Products: o.Products})
	}
	numbers, err := q.FieldNumbers(ctx, ids)
	if err != nil {
		return FieldDetail{}, fmt.Errorf("catalogue: read the numbers of the field: %w", err)
	}
	for _, n := range numbers {
		out.Least, out.Greatest = n.Least, n.Greatest
	}
	return out, nil
}

// editOperation checks org.catalog.edit and answers the operation to record, its request still to be set.
func editOperation(s *access.Subject, action string) (audit.Operation, error) {
	g, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return audit.Operation{}, err
	}
	return audit.Operation{Action: action, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g)}, nil
}

// writeFields runs a write under the organisation's lock, as cards and categories are written: no card
// takes a value between counting and deleting.
func writeFields(ctx context.Context, conn audit.Beginner, s *access.Subject, op audit.Operation,
	fn func(ctx context.Context, q *db.Queries, change *audit.Change) error) error {
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		return fn(ctx, q, change)
	})
}

// lockField finds and locks the field of the subject's organisation; another organisation's is not found.
func lockField(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (db.LockProductFieldRow, error) {
	f, err := q.LockProductField(ctx, db.LockProductFieldParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockProductFieldRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockProductFieldRow{}, fmt.Errorf("catalogue: find the field: %w", err)
	}
	return f, nil
}

func fieldNameTaken(ctx context.Context, q *db.Queries, orgID pgtype.UUID, name string, except pgtype.UUID) error {
	taken, err := q.ProductFieldNameTaken(ctx, db.ProductFieldNameTakenParams{OrgID: orgID, Name: name, ExceptID: except})
	if err != nil {
		return fmt.Errorf("catalogue: check the field's name: %w", err)
	}
	if taken {
		return ErrFieldNameTaken
	}
	return nil
}

func categoryFieldRow(categoryID, fieldID pgtype.UUID, position int32) audit.Fields {
	return audit.Fields{"category_id": categoryID, "field_id": fieldID, "position": position}
}

// switchOn gives the category the field, last in its order; one it has already stays where it is.
func switchOn(ctx context.Context, q *db.Queries, change *audit.Change, categoryID, fieldID pgtype.UUID,
	now time.Time) error {
	rows, err := q.CategoryFieldRows(ctx, categoryID)
	if err != nil {
		return fmt.Errorf("catalogue: read the order of the fields: %w", err)
	}
	position := int32(0)
	for _, r := range rows {
		if r.FieldID == fieldID {
			return nil
		}
		position = max(position, r.Position+1)
	}
	id, err := q.InsertCategoryField(ctx, db.InsertCategoryFieldParams{CategoryID: categoryID, FieldID: fieldID,
		Position: position, Now: ts(now)})
	if err != nil {
		return fmt.Errorf("catalogue: switch the field on: %w", err)
	}
	change.Created("category_fields", id, categoryFieldRow(categoryID, fieldID, position))
	return nil
}

// NewField is a field as it is created, for a category.
type NewField struct {
	Name       string
	Kind       string
	Unit       string
	CategoryID pgtype.UUID
}

// CreateField creates a field and switches it on for a category. Its kind and unit do not change
// afterwards. It needs org.catalog.edit and is recorded.
func CreateField(ctx context.Context, conn audit.Beginner, s *access.Subject, n NewField, now time.Time) (Field, error) {
	op, err := editOperation(s, ActionCreateField)
	if err != nil {
		return Field{}, err
	}
	if n.Name, err = name(n.Name, ErrFieldName); err != nil {
		return Field{}, err
	}
	switch n.Kind {
	case FieldOne, FieldMany, FieldNumber:
	default:
		return Field{}, ErrFieldKind
	}
	n.Unit = strings.TrimSpace(n.Unit)
	if n.Unit != "" && (n.Kind != FieldNumber || utf8.RuneCountInString(n.Unit) > maxFieldUnit) {
		return Field{}, ErrFieldUnit
	}
	op.Request = map[string]any{"name": n.Name, "kind": n.Kind, "unit": orNil(n.Unit), "category_id": n.CategoryID}
	var created Field
	err = writeFields(ctx, conn, s, op, func(ctx context.Context, q *db.Queries, change *audit.Change) error {
		c, err := lockCategory(ctx, q, s, n.CategoryID)
		if err != nil {
			return err
		}
		if err := fieldNameTaken(ctx, q, s.OrgID, n.Name, pgtype.UUID{}); err != nil {
			return err
		}
		id, err := q.InsertProductField(ctx, db.InsertProductFieldParams{OrgID: s.OrgID, Name: n.Name, Kind: n.Kind,
			Unit: pgtype.Text{String: n.Unit, Valid: n.Unit != ""}, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("catalogue: create the field: %w", err)
		}
		change.Target("product_fields", id)
		change.Created("product_fields", id, audit.Fields{"org_id": s.OrgID, "name": n.Name, "kind": n.Kind,
			"unit": orNil(n.Unit)})
		created = Field{ID: id, Name: n.Name, Kind: n.Kind, Unit: n.Unit, Categories: []Named{{ID: c.ID, Name: c.Name}}}
		return switchOn(ctx, q, change, c.ID, id, now)
	})
	if err != nil {
		return Field{}, err
	}
	return created, nil
}

// AddCategoryField switches a field of the organisation on for a category: it stands last, and the values
// the cards had are back. It needs org.catalog.edit and is recorded.
func AddCategoryField(ctx context.Context, conn audit.Beginner, s *access.Subject, categoryID, fieldID pgtype.UUID,
	now time.Time) error {
	op, err := editOperation(s, ActionAddCategoryField)
	if err != nil {
		return err
	}
	op.Request = map[string]any{"category_id": categoryID, "field_id": fieldID}
	return writeFields(ctx, conn, s, op, func(ctx context.Context, q *db.Queries, change *audit.Change) error {
		if _, err := lockCategory(ctx, q, s, categoryID); err != nil {
			return err
		}
		if _, err := lockField(ctx, q, s, fieldID); err != nil {
			return err
		}
		change.Target("product_categories", categoryID)
		return switchOn(ctx, q, change, categoryID, fieldID, now)
	})
}

// RemoveCategoryField takes a field off a category: the values of its cards are kept, unseen. It needs
// org.catalog.edit and is recorded.
func RemoveCategoryField(ctx context.Context, conn audit.Beginner, s *access.Subject, categoryID, fieldID pgtype.UUID) error {
	op, err := editOperation(s, ActionRemoveCategoryField)
	if err != nil {
		return err
	}
	op.Request = map[string]any{"category_id": categoryID, "field_id": fieldID}
	return writeFields(ctx, conn, s, op, func(ctx context.Context, q *db.Queries, change *audit.Change) error {
		if _, err := lockCategory(ctx, q, s, categoryID); err != nil {
			return err
		}
		rows, err := q.CategoryFieldRows(ctx, categoryID)
		if err != nil {
			return fmt.Errorf("catalogue: read the fields of the category: %w", err)
		}
		for _, r := range rows {
			if r.FieldID != fieldID {
				continue
			}
			if err := q.DeleteCategoryField(ctx, r.ID); err != nil {
				return fmt.Errorf("catalogue: take the field off: %w", err)
			}
			change.Target("product_categories", categoryID)
			change.Deleted("category_fields", r.ID, categoryFieldRow(categoryID, fieldID, r.Position))
			return nil
		}
		return access.ErrNotFound
	})
}

// dropCategoryFields takes every field off a category that is deleted, in the same write.
func dropCategoryFields(ctx context.Context, q *db.Queries, change *audit.Change, categoryID pgtype.UUID) error {
	rows, err := q.CategoryFieldRows(ctx, categoryID)
	if err != nil {
		return fmt.Errorf("catalogue: read the fields of the category: %w", err)
	}
	for _, r := range rows {
		if err := q.DeleteCategoryField(ctx, r.ID); err != nil {
			return fmt.Errorf("catalogue: take the field off: %w", err)
		}
		change.Deleted("category_fields", r.ID, categoryFieldRow(categoryID, r.FieldID, r.Position))
	}
	return nil
}

// OrderCategoryFields puts the fields of a category in the order given, which names every one of them once.
// It needs org.catalog.edit and is recorded.
func OrderCategoryFields(ctx context.Context, conn audit.Beginner, s *access.Subject, categoryID pgtype.UUID,
	order []pgtype.UUID, now time.Time) error {
	op, err := editOperation(s, ActionOrderCategoryFields)
	if err != nil {
		return err
	}
	op.Request = map[string]any{"category_id": categoryID, "field_ids": order}
	return writeFields(ctx, conn, s, op, func(ctx context.Context, q *db.Queries, change *audit.Change) error {
		if _, err := lockCategory(ctx, q, s, categoryID); err != nil {
			return err
		}
		rows, err := q.CategoryFieldRows(ctx, categoryID)
		if err != nil {
			return fmt.Errorf("catalogue: read the order of the fields: %w", err)
		}
		places := map[pgtype.UUID]int32{}
		for _, id := range order {
			places[id] = int32(len(places)) //nolint:gosec // as many as a category has fields
		}
		if len(order) != len(rows) || len(places) != len(rows) {
			return ErrFieldsOrder
		}
		change.Target("product_categories", categoryID)
		for _, r := range rows {
			place, ok := places[r.FieldID]
			if !ok {
				return ErrFieldsOrder
			}
			if place == r.Position {
				continue
			}
			if err := q.MoveCategoryField(ctx, db.MoveCategoryFieldParams{ID: r.ID, Position: place, Now: ts(now)}); err != nil {
				return fmt.Errorf("catalogue: move the field: %w", err)
			}
			if err := change.Updated("category_fields", r.ID, categoryFieldRow(categoryID, r.FieldID, r.Position),
				categoryFieldRow(categoryID, r.FieldID, place)); err != nil {
				return err
			}
		}
		return nil
	})
}

// RenameField renames a field; its kind and its unit do not change. It needs org.catalog.edit and is
// recorded.
func RenameField(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, fieldName string,
	now time.Time) (FieldDetail, error) {
	op, err := editOperation(s, ActionUpdateField)
	if err != nil {
		return FieldDetail{}, err
	}
	if fieldName, err = name(fieldName, ErrFieldName); err != nil {
		return FieldDetail{}, err
	}
	op.Request = map[string]any{"field_id": id, "name": fieldName}
	var out FieldDetail
	err = writeFields(ctx, conn, s, op, func(ctx context.Context, q *db.Queries, change *audit.Change) error {
		before, err := lockField(ctx, q, s, id)
		if err != nil {
			return err
		}
		if err := fieldNameTaken(ctx, q, s.OrgID, fieldName, id); err != nil {
			return err
		}
		if err := q.RenameProductField(ctx, db.RenameProductFieldParams{ID: id, Name: fieldName, Now: ts(now)}); err != nil {
			return fmt.Errorf("catalogue: rename the field: %w", err)
		}
		change.Target("product_fields", id)
		if err := change.Updated("product_fields", id, audit.Fields{"name": before.Name},
			audit.Fields{"name": fieldName}); err != nil {
			return err
		}
		out, err = readField(ctx, q, s, id)
		return err
	})
	if err != nil {
		return FieldDetail{}, err
	}
	return out, nil
}

// DeleteField deletes a field no card has a value of, one not seen included, with its unused values and from
// every category that has it. It needs org.catalog.edit and is recorded.
func DeleteField(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID) error {
	op, err := editOperation(s, ActionDeleteField)
	if err != nil {
		return err
	}
	op.Request = map[string]any{"field_id": id}
	return writeFields(ctx, conn, s, op, func(ctx context.Context, q *db.Queries, change *audit.Change) error {
		before, err := lockField(ctx, q, s, id)
		if err != nil {
			return err
		}
		if before.Products > 0 {
			return ErrFieldHasValues
		}
		change.Target("product_fields", id)
		categories, err := q.FieldCategoryRows(ctx, id)
		if err != nil {
			return fmt.Errorf("catalogue: read the categories of the field: %w", err)
		}
		for _, c := range categories {
			if err := q.DeleteCategoryField(ctx, c.ID); err != nil {
				return fmt.Errorf("catalogue: take the field off: %w", err)
			}
			change.Deleted("category_fields", c.ID, categoryFieldRow(c.CategoryID, id, c.Position))
		}
		options, err := q.FieldOptions(ctx, []pgtype.UUID{id})
		if err != nil {
			return fmt.Errorf("catalogue: list the values of the field: %w", err)
		}
		for _, o := range options {
			if err := q.DeleteProductFieldOption(ctx, o.ID); err != nil {
				return fmt.Errorf("catalogue: delete the value: %w", err)
			}
			change.Deleted("product_field_options", o.ID, audit.Fields{"field_id": id, "name": o.Name})
		}
		if err := q.DeleteProductField(ctx, id); err != nil {
			return fmt.Errorf("catalogue: delete the field: %w", err)
		}
		change.Deleted("product_fields", id, audit.Fields{"org_id": s.OrgID, "name": before.Name, "kind": before.Kind,
			"unit": orNil(before.Unit)})
		return nil
	})
}

// optionByName finds the value of the field with the name, in any letter case.
func optionByName(ctx context.Context, q *db.Queries, fieldID pgtype.UUID, name string) (db.ProductFieldOptionByNameRow, bool, error) {
	o, err := q.ProductFieldOptionByName(ctx, db.ProductFieldOptionByNameParams{FieldID: fieldID, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return o, false, nil
	}
	if err != nil {
		return o, false, fmt.Errorf("catalogue: find the value by its name: %w", err)
	}
	return o, true, nil
}

func lockOption(ctx context.Context, q *db.Queries, fieldID, id pgtype.UUID) (db.LockProductFieldOptionRow, error) {
	o, err := q.LockProductFieldOption(ctx, db.LockProductFieldOptionParams{FieldID: fieldID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return o, access.ErrNotFound
	}
	if err != nil {
		return o, fmt.Errorf("catalogue: find the value: %w", err)
	}
	return o, nil
}

// CreateFieldOption enters a value to choose from beforehand. It needs org.catalog.edit and is recorded.
func CreateFieldOption(ctx context.Context, conn audit.Beginner, s *access.Subject, fieldID pgtype.UUID,
	optionName string, now time.Time) (FieldDetail, error) {
	op, err := editOperation(s, ActionCreateFieldOption)
	if err != nil {
		return FieldDetail{}, err
	}
	if optionName, err = name(optionName, ErrOptionName); err != nil {
		return FieldDetail{}, err
	}
	op.Request = map[string]any{"field_id": fieldID, "name": optionName}
	var out FieldDetail
	err = writeFields(ctx, conn, s, op, func(ctx context.Context, q *db.Queries, change *audit.Change) error {
		f, err := lockField(ctx, q, s, fieldID)
		if err != nil {
			return err
		}
		if f.Kind == FieldNumber {
			return ErrFieldIsNumber
		}
		existing, found, err := optionByName(ctx, q, fieldID, optionName)
		if err != nil {
			return err
		}
		if found {
			return &OptionExistsError{Name: existing.Name, Products: existing.Products}
		}
		id, err := q.InsertProductFieldOption(ctx, db.InsertProductFieldOptionParams{FieldID: fieldID, Name: optionName,
			Now: ts(now)})
		if err != nil {
			return fmt.Errorf("catalogue: enter the value: %w", err)
		}
		change.Target("product_field_options", id)
		change.Created("product_field_options", id, audit.Fields{"field_id": fieldID, "name": optionName})
		out, err = readField(ctx, q, s, fieldID)
		return err
	})
	if err != nil {
		return FieldDetail{}, err
	}
	return out, nil
}

// RenameFieldOption renames a value in every card that has it. A name another value of the field has, in any
// letter case, is refused with how many cards would change; with merge the value becomes that one: the cards
// of both have the one value, once each. It needs org.catalog.edit and is recorded.
func RenameFieldOption(ctx context.Context, conn audit.Beginner, s *access.Subject, fieldID, id pgtype.UUID,
	optionName string, merge bool, now time.Time) (FieldDetail, error) {
	op, err := editOperation(s, ActionUpdateFieldOption)
	if err != nil {
		return FieldDetail{}, err
	}
	if optionName, err = name(optionName, ErrOptionName); err != nil {
		return FieldDetail{}, err
	}
	op.Request = map[string]any{"field_id": fieldID, "option_id": id, "name": optionName, "merge": merge}
	var out FieldDetail
	err = writeFields(ctx, conn, s, op, func(ctx context.Context, q *db.Queries, change *audit.Change) error {
		if _, err := lockField(ctx, q, s, fieldID); err != nil {
			return err
		}
		before, err := lockOption(ctx, q, fieldID, id)
		if err != nil {
			return err
		}
		change.Target("product_field_options", id)
		existing, found, err := optionByName(ctx, q, fieldID, optionName)
		if err != nil {
			return err
		}
		switch {
		case found && existing.ID != id && !merge:
			return &OptionExistsError{Name: existing.Name, Products: before.Products}
		case found && existing.ID != id:
			if err := becomes(ctx, q, change, fieldID, before, existing.ID, now); err != nil {
				return err
			}
		default:
			if err := q.RenameProductFieldOption(ctx, db.RenameProductFieldOptionParams{ID: id, Name: optionName,
				Now: ts(now)}); err != nil {
				return fmt.Errorf("catalogue: rename the value: %w", err)
			}
			if err := change.Updated("product_field_options", id, audit.Fields{"name": before.Name},
				audit.Fields{"name": optionName}); err != nil {
				return err
			}
		}
		out, err = readField(ctx, q, s, fieldID)
		return err
	})
	if err != nil {
		return FieldDetail{}, err
	}
	return out, nil
}

// becomes gives the cards of one value the other and deletes the first; a card that has both keeps one row.
func becomes(ctx context.Context, q *db.Queries, change *audit.Change, fieldID pgtype.UUID,
	option db.LockProductFieldOptionRow, other pgtype.UUID, now time.Time) error {
	values, err := q.ProductFieldOptionValues(ctx, db.ProductFieldOptionValuesParams{OptionID: option.ID, OtherID: other})
	if err != nil {
		return fmt.Errorf("catalogue: read the cards of the value: %w", err)
	}
	for _, v := range values {
		if v.HasOther {
			if err := q.DeleteProductFieldValue(ctx, v.ID); err != nil {
				return fmt.Errorf("catalogue: drop the second value of a card: %w", err)
			}
			change.Deleted("product_field_values", v.ID, audit.Fields{"product_id": v.ProductID, "field_id": fieldID,
				"option_id": option.ID, "number": nil})
			continue
		}
		if err := q.ReplaceProductFieldValue(ctx, db.ReplaceProductFieldValueParams{ID: v.ID, OptionID: other,
			Now: ts(now)}); err != nil {
			return fmt.Errorf("catalogue: change the value of a card: %w", err)
		}
		if err := change.Updated("product_field_values", v.ID, audit.Fields{"option_id": option.ID},
			audit.Fields{"option_id": other}); err != nil {
			return err
		}
	}
	return deleteOption(ctx, q, change, fieldID, option)
}

func deleteOption(ctx context.Context, q *db.Queries, change *audit.Change, fieldID pgtype.UUID,
	option db.LockProductFieldOptionRow) error {
	if err := q.DeleteProductFieldOption(ctx, option.ID); err != nil {
		return fmt.Errorf("catalogue: delete the value: %w", err)
	}
	change.Deleted("product_field_options", option.ID, audit.Fields{"field_id": fieldID, "name": option.Name})
	return nil
}

// DeleteFieldOption deletes a value no card has. It needs org.catalog.edit and is recorded.
func DeleteFieldOption(ctx context.Context, conn audit.Beginner, s *access.Subject, fieldID, id pgtype.UUID) (FieldDetail, error) {
	op, err := editOperation(s, ActionDeleteFieldOption)
	if err != nil {
		return FieldDetail{}, err
	}
	op.Request = map[string]any{"field_id": fieldID, "option_id": id}
	var out FieldDetail
	err = writeFields(ctx, conn, s, op, func(ctx context.Context, q *db.Queries, change *audit.Change) error {
		if _, err := lockField(ctx, q, s, fieldID); err != nil {
			return err
		}
		before, err := lockOption(ctx, q, fieldID, id)
		if err != nil {
			return err
		}
		if before.Products > 0 {
			return ErrOptionUsed
		}
		change.Target("product_field_options", id)
		if err := deleteOption(ctx, q, change, fieldID, before); err != nil {
			return err
		}
		out, err = readField(ctx, q, s, fieldID)
		return err
	})
	if err != nil {
		return FieldDetail{}, err
	}
	return out, nil
}

// dropFieldValues deletes the values of a card that is deleted, in the same write, each recorded.
func dropFieldValues(ctx context.Context, q *db.Queries, change *audit.Change, productID pgtype.UUID) error {
	values, err := q.ProductFieldValues(ctx, productID)
	if err != nil {
		return fmt.Errorf("catalogue: read the fields of the card: %w", err)
	}
	for _, v := range values {
		if err := q.DeleteProductFieldValue(ctx, v.ID); err != nil {
			return fmt.Errorf("catalogue: remove a field of the card: %w", err)
		}
		change.Deleted("product_field_values", v.ID, audit.Fields{"product_id": productID, "field_id": v.FieldID,
			"option_id": v.OptionID, "number": orNil(v.Number)})
	}
	return nil
}
