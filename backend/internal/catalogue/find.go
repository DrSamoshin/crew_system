package catalogue

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What the catalogue and the balances of a point are searched and filtered by (#1334), the category_fields
// feature: the fields of categories with their values, and what cards have in them. Neither function checks a
// right: whoever may read a list, of the catalogue or of a point's stock, reads the fields of what is in it. See
// docs/operations/catalog/product-fields.md#finding-by-a-field and
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

// FilledFields answers what each of the cards has in the fields of its category, in the order of the category.
// The caller has read the cards under its own right.
func FilledFields(ctx context.Context, conn db.DBTX, productIDs []pgtype.UUID) (map[pgtype.UUID][]FilledField, error) {
	return filledFields(ctx, db.New(conn), productIDs)
}

func filledFields(ctx context.Context, q *db.Queries, productIDs []pgtype.UUID) (map[pgtype.UUID][]FilledField, error) {
	rows, err := q.FilledFields(ctx, productIDs)
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the fields of the cards: %w", err)
	}
	// The values of a card come together, those of one field one after another.
	out := map[pgtype.UUID][]FilledField{}
	for _, r := range rows {
		list := out[r.ProductID]
		value := Named{ID: r.OptionID, Name: r.OptionName}
		if last := len(list) - 1; last >= 0 && list[last].FieldID == r.FieldID {
			list[last].Values = append(list[last].Values, value)
			continue
		}
		f := FilledField{FieldID: r.FieldID}
		if r.Kind == FieldNumber {
			f.Number, f.Unit = r.Number, r.Unit
		} else {
			f.Values = []Named{value}
		}
		out[r.ProductID] = append(list, f)
	}
	return out, nil
}

// FieldsOfCategories answers the fields of each of the categories in its order, each with its values to choose
// from. The caller has read the categories under its own right.
func FieldsOfCategories(ctx context.Context, conn db.DBTX, categoryIDs []pgtype.UUID) (map[pgtype.UUID][]FieldToFill,
	error) {
	return fieldsOfCategories(ctx, db.New(conn), categoryIDs)
}

func fieldsOfCategories(ctx context.Context, q *db.Queries, categoryIDs []pgtype.UUID) (map[pgtype.UUID][]FieldToFill,
	error) {
	rows, err := q.FieldsOfCategories(ctx, categoryIDs)
	if err != nil {
		return nil, fmt.Errorf("catalogue: list the fields of the categories: %w", err)
	}
	// A field of several categories is among the ids once for each; its values are read once.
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
	out := map[pgtype.UUID][]FieldToFill{}
	for _, r := range rows {
		out[r.CategoryID] = append(out[r.CategoryID], FieldToFill{ID: r.ID, Name: r.Name, Kind: r.Kind, Unit: r.Unit,
			Options: named[r.ID]})
	}
	return out, nil
}
