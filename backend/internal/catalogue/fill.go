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
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The fields of a card (#1333), the category_fields feature: what it has in them, what its form asks, and
// filling them in with the card in one write. See docs/operations/catalog/product-fields.md.

var (
	// ErrFieldValue is returned for what does not fit the kind of a field: more than one value where there is
	// one, a number that is not from 0 with up to four decimals, a field given twice.
	ErrFieldValue = errors.New("catalogue: what is given does not fit the field")
	// ErrFieldsChanged is returned for a field or a value that is not there any more.
	ErrFieldsChanged = errors.New("catalogue: a field or its value is there no more")
)

// CardField is a field as a card has it: its values by name or its number, both empty when not filled in.
type CardField struct {
	ID   pgtype.UUID
	Name string
	Kind string
	Unit string
	// InCategory is false for a field the card's category has not: its value is kept unseen.
	InCategory bool
	Values     []Named
	Number     string
}

// FieldToFill is a field as the form of a card asks it.
type FieldToFill struct {
	ID      pgtype.UUID
	Name    string
	Kind    string
	Unit    string
	Options []Named
}

// FieldEntry is what a card gets in one field in place of what it had: values chosen from those entered and
// new ones by name, or a number. With none of them the field is emptied.
type FieldEntry struct {
	FieldID   pgtype.UUID
	OptionIDs []pgtype.UUID
	NewValues []string
	Number    string
}

// entriesRequest are the fields given, as a write records its request.
func entriesRequest(entries []FieldEntry) []map[string]any {
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		r := map[string]any{"field_id": e.FieldID}
		if len(e.OptionIDs) > 0 {
			r["option_ids"] = e.OptionIDs
		}
		if len(e.NewValues) > 0 {
			r["new_values"] = e.NewValues
		}
		if e.Number != "" {
			r["number"] = e.Number
		}
		out = append(out, r)
	}
	return out
}

// cardFields answers the fields of a card's category in its order, filled in or not, then those kept unseen.
func cardFields(ctx context.Context, q *db.Queries, productID, categoryID pgtype.UUID) ([]CardField, error) {
	rows, err := q.ProductCardFields(ctx, db.ProductCardFieldsParams{CategoryID: categoryID, ProductID: productID})
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the fields of the card: %w", err)
	}
	values, err := q.ProductCardValues(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the values of the card: %w", err)
	}
	chosen, numbers := map[pgtype.UUID][]Named{}, map[pgtype.UUID]string{}
	for _, v := range values {
		if v.OptionID.Valid {
			chosen[v.FieldID] = append(chosen[v.FieldID], Named{ID: v.OptionID, Name: v.OptionName})
		} else {
			numbers[v.FieldID] = v.Number
		}
	}
	out := make([]CardField, 0, len(rows))
	for _, r := range rows {
		out = append(out, CardField{ID: r.ID, Name: r.Name, Kind: r.Kind, Unit: r.Unit, InCategory: r.InCategory,
			Values: chosen[r.ID], Number: numbers[r.ID]})
	}
	return out, nil
}

// FieldsToFill lists the fields of a category in its order, each with its values to choose from. It needs
// org.catalog.view. See docs/web/catalogue.md#a-similar-card.
func FieldsToFill(ctx context.Context, conn db.DBTX, s *access.Subject, categoryID pgtype.UUID) ([]FieldToFill, error) {
	if err := canRead(s); err != nil {
		return nil, err
	}
	q := db.New(conn)
	if _, err := q.ProductCategory(ctx, db.ProductCategoryParams{OrgID: s.OrgID, ID: categoryID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, access.ErrNotFound
		}
		return nil, fmt.Errorf("catalogue: find the category: %w", err)
	}
	rows, err := q.CategoryFields(ctx, categoryID)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the fields of the category: %w", err)
	}
	ids := make([]pgtype.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	options, err := q.FieldOptions(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the values of the fields: %w", err)
	}
	named := map[pgtype.UUID][]Named{}
	for _, o := range options {
		named[o.FieldID] = append(named[o.FieldID], Named{ID: o.ID, Name: o.Name})
	}
	out := make([]FieldToFill, 0, len(rows))
	for _, r := range rows {
		out = append(out, FieldToFill{ID: r.ID, Name: r.Name, Kind: r.Kind, Unit: r.Unit, Options: named[r.ID]})
	}
	return out, nil
}

// fillFields gives a card what is entered in its fields, in the write of the card; what did not change stays
// as it is, and a field not given keeps what it has. The organisation is locked, so a value entered meanwhile
// is found.
func fillFields(ctx context.Context, q *db.Queries, change *audit.Change, s *access.Subject, productID pgtype.UUID,
	entries []FieldEntry, now time.Time) error {
	if len(entries) == 0 {
		return nil
	}
	rows, err := q.ProductFieldValues(ctx, productID)
	if err != nil {
		return fmt.Errorf("catalogue: read the fields of the card: %w", err)
	}
	had := map[pgtype.UUID][]db.ProductFieldValuesRow{}
	for _, r := range rows {
		had[r.FieldID] = append(had[r.FieldID], r)
	}
	seen := map[pgtype.UUID]bool{}
	for _, e := range entries {
		if seen[e.FieldID] {
			return ErrFieldValue
		}
		seen[e.FieldID] = true
		f, err := lockField(ctx, q, s, e.FieldID)
		if errors.Is(err, access.ErrNotFound) {
			return ErrFieldsChanged
		}
		if err != nil {
			return err
		}
		wanted, err := wantedValues(ctx, q, change, f.Kind, e, now)
		if err != nil {
			return err
		}
		if err := replaceValues(ctx, q, change, productID, e.FieldID, had[e.FieldID], wanted, now); err != nil {
			return err
		}
	}
	return nil
}

// fieldValue is one value of a card in a field: an option, or a number with four decimals.
type fieldValue struct {
	option pgtype.UUID
	number string
}

// wantedValues checks an entry against the kind of its field and answers the values, each once. A new value is
// stored; one the field has already, in any letter case, is taken.
func wantedValues(ctx context.Context, q *db.Queries, change *audit.Change, kind string, e FieldEntry,
	now time.Time) ([]fieldValue, error) {
	count := len(e.OptionIDs) + len(e.NewValues)
	if kind == FieldNumber {
		if count > 0 {
			return nil, ErrFieldValue
		}
		if e.Number == "" {
			return nil, nil
		}
		n, ok := amount(e.Number, 4, 10, false)
		if !ok {
			return nil, ErrFieldValue
		}
		return []fieldValue{{number: n.StringFixed(4)}}, nil
	}
	if e.Number != "" || (kind == FieldOne && count > 1) {
		return nil, ErrFieldValue
	}
	var out []fieldValue
	seen := map[pgtype.UUID]bool{}
	add := func(id pgtype.UUID) {
		if !seen[id] {
			seen[id] = true
			out = append(out, fieldValue{option: id})
		}
	}
	for _, id := range e.OptionIDs {
		if _, err := lockOption(ctx, q, e.FieldID, id); err != nil {
			if errors.Is(err, access.ErrNotFound) {
				return nil, ErrFieldsChanged
			}
			return nil, err
		}
		add(id)
	}
	for _, v := range e.NewValues {
		v, err := name(v, ErrOptionName)
		if err != nil {
			return nil, err
		}
		existing, found, err := optionByName(ctx, q, e.FieldID, v)
		if err != nil {
			return nil, err
		}
		if found {
			add(existing.ID)
			continue
		}
		id, err := q.InsertProductFieldOption(ctx, db.InsertProductFieldOptionParams{FieldID: e.FieldID, Name: v,
			Now: ts(now)})
		if err != nil {
			return nil, fmt.Errorf("catalogue: enter the value: %w", err)
		}
		change.Created("product_field_options", id, audit.Fields{"field_id": e.FieldID, "name": v})
		add(id)
	}
	return out, nil
}

func valueRow(productID, fieldID pgtype.UUID, v fieldValue) audit.Fields {
	return audit.Fields{"product_id": productID, "field_id": fieldID, "option_id": v.option, "number": orNil(v.number)}
}

// replaceValues leaves the card the values wanted in a field: those it had and has no more are deleted, those
// it had not are added, each recorded.
func replaceValues(ctx context.Context, q *db.Queries, change *audit.Change, productID, fieldID pgtype.UUID,
	had []db.ProductFieldValuesRow, wanted []fieldValue, now time.Time) error {
	missing := map[fieldValue]bool{}
	for _, v := range wanted {
		missing[v] = true
	}
	for _, r := range had {
		v := fieldValue{option: r.OptionID, number: r.Number}
		if missing[v] {
			delete(missing, v)
			continue
		}
		if err := q.DeleteProductFieldValue(ctx, r.ID); err != nil {
			return fmt.Errorf("catalogue: remove a value of the card: %w", err)
		}
		change.Deleted("product_field_values", r.ID, valueRow(productID, fieldID, v))
	}
	for _, v := range wanted {
		if !missing[v] {
			continue
		}
		var number pgtype.Numeric
		if v.number != "" {
			if err := number.Scan(v.number); err != nil {
				return fmt.Errorf("catalogue: the number %s: %w", v.number, err)
			}
		}
		id, err := q.InsertProductFieldValue(ctx, db.InsertProductFieldValueParams{ProductID: productID, FieldID: fieldID,
			OptionID: v.option, Number: number, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("catalogue: fill in a field of the card: %w", err)
		}
		change.Created("product_field_values", id, valueRow(productID, fieldID, v))
	}
	return nil
}
