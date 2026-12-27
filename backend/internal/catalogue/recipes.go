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
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ActionSaveRecipe is the operationId of saving a recipe, recorded as its action.
const ActionSaveRecipe = "saveRecipe"

// The units of entry besides the base units: a kilogram is 1000 g, a litre 1000 ml.
// See docs/operations/catalog/units.md#three-base-units.
const (
	UnitKilogram = "kg"
	UnitLitre    = "l"
)

var (
	// ErrRecipeYield is returned for a recipe whose quantity is missing, not above zero, or has more
	// than four decimals or ten digits before the point.
	ErrRecipeYield = errors.New("catalogue: a recipe is for a quantity above zero with up to four decimals")
	// ErrRecipeMinutes is returned for minutes below zero, or with more than two decimals or six
	// digits before the point.
	ErrRecipeMinutes = errors.New("catalogue: a recipe's minutes are zero or more with up to two decimals")
	// ErrRecipeQuantity is returned for a line whose quantity is not above zero, or has more than four
	// decimals or ten digits before the point in the input's base unit.
	ErrRecipeQuantity = errors.New("catalogue: a line's quantity is above zero with up to four decimals")
	// ErrRecipeUnit is returned for a line in a unit that is not the input's: grams and kilograms for
	// grams, millilitres and litres for millilitres, pieces for pieces.
	ErrRecipeUnit = errors.New("catalogue: a line's unit is not the input's")
	// ErrRecipeInputTwice is returned for an input on two lines of one recipe.
	ErrRecipeInputTwice = errors.New("catalogue: an input is on two lines")
	// ErrRecipeSelf is returned for a recipe that takes its own card.
	ErrRecipeSelf = errors.New("catalogue: a recipe does not take its own card")
	// ErrRecipeInputUnknown is returned for an input that is not one of the organisation's cards.
	ErrRecipeInputUnknown = errors.New("catalogue: the input is not one of the organisation's cards")
	// ErrRecipeNotIngredient is returned for an input without the Ingredient mark.
	ErrRecipeNotIngredient = errors.New("catalogue: an input is not an ingredient")
	// ErrRecipeCycle is returned for a recipe that contains its own output through other recipes.
	ErrRecipeCycle = errors.New("catalogue: the recipe contains its own output through other recipes")
)

// RecipeLine is one input of a recipe as answered: its quantity for the whole recipe and for one, in
// the input's base unit, with four decimals.
type RecipeLine struct {
	InputID   pgtype.UUID
	InputName string
	BaseUnit  string
	Quantity  string
	PerOne    string
}

// Recipe is a card's recipe: how much it makes in the card's base unit and the minutes it takes,
// both empty without a recipe, and its lines by the input's name.
type Recipe struct {
	ProductID pgtype.UUID
	BaseUnit  string
	Yield     string
	Minutes   string
	Lines     []RecipeLine
}

// LineDraft is a line as entered: an input, a quantity and a unit of entry.
type LineDraft struct {
	InputID  pgtype.UUID
	Quantity string
	Unit     string
}

// RecipeDraft is a recipe as saved whole. With no lines the recipe is removed, and the quantity and
// minutes are ignored.
type RecipeDraft struct {
	Yield   string
	Minutes string
	Lines   []LineDraft
}

// amount parses a decimal entered as text: not below zero (above zero when positive), with at most
// scale decimals and digits before the point.
func amount(s string, scale int32, digits int, positive bool) (decimal.Decimal, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, "eE+") {
		return decimal.Decimal{}, false
	}
	d, err := decimal.NewFromString(s)
	if err != nil || d.IsNegative() || (positive && !d.IsPositive()) || !d.Equal(d.Round(scale)) ||
		d.GreaterThanOrEqual(decimal.New(1, int32(digits))) { //nolint:gosec // digits is a small constant
		return decimal.Decimal{}, false
	}
	return d, true
}

// perOne is what making one takes of an input: quantity × 1 / yield, rounded half up to four
// decimals once. See docs/operations/catalog/recipe-lines.md.
func perOne(quantity, yield string) string {
	q, err1 := decimal.NewFromString(quantity)
	y, err2 := decimal.NewFromString(yield)
	if err1 != nil || err2 != nil || !y.IsPositive() {
		return ""
	}
	return q.DivRound(y, 4).StringFixed(4)
}

// fits reports whether a unit of entry fits an input's base unit, and the factor to the base unit.
// Grams and millilitres never convert into each other. See docs/operations/catalog/units.md.
func fits(unit, base string) (decimal.Decimal, bool) {
	switch {
	case unit == base:
		return decimal.NewFromInt(1), true
	case unit == UnitKilogram && base == UnitGram, unit == UnitLitre && base == UnitMillilitre:
		return decimal.NewFromInt(1000), true
	}
	return decimal.Decimal{}, false
}

func numeric(d decimal.Decimal, scale int32) (pgtype.Numeric, error) {
	var n pgtype.Numeric
	if err := n.Scan(d.StringFixed(scale)); err != nil {
		return n, fmt.Errorf("catalogue: the number %s: %w", d, err)
	}
	return n, nil
}

// readRecipe answers a card's recipe with its lines.
func readRecipe(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (Recipe, error) {
	p, err := q.ProductRecipe(ctx, db.ProductRecipeParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Recipe{}, access.ErrNotFound
	}
	if err != nil {
		return Recipe{}, fmt.Errorf("catalogue: find the card: %w", err)
	}
	rows, err := q.RecipeLines(ctx, id)
	if err != nil {
		return Recipe{}, fmt.Errorf("catalogue: read the recipe: %w", err)
	}
	out := Recipe{ProductID: id, BaseUnit: p.BaseUnit, Yield: p.RecipeYield, Minutes: p.RecipeMinutes,
		Lines: make([]RecipeLine, 0, len(rows))}
	for _, r := range rows {
		out.Lines = append(out.Lines, RecipeLine{InputID: r.InputProductID, InputName: r.InputName,
			BaseUnit: r.InputBaseUnit, Quantity: r.Quantity, PerOne: perOne(r.Quantity, p.RecipeYield)})
	}
	return out, nil
}

// ReadRecipe answers a card's recipe: how much it makes, the minutes it takes and each input for
// that much and for one. It needs org.catalog.view.
func ReadRecipe(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID) (Recipe, error) {
	if err := canRead(s); err != nil {
		return Recipe{}, err
	}
	return readRecipe(ctx, db.New(conn), s, id)
}

// line is a line checked and converted to the input's base unit.
type line struct {
	input    pgtype.UUID
	quantity decimal.Decimal
}

// SaveRecipe saves a card's recipe whole — the quantity it is for, the minutes it takes and its lines
// — and applies from now: nothing already made is touched. With no lines the recipe is removed, and
// the quantity and minutes with it. Every input is an ingredient of the organisation, on one line,
// in its own unit or in kg / l, and no recipe contains its own output, directly or through others.
// A recipe removed ends the internal price at each point from its today. It needs org.catalog.edit
// only and is recorded. See docs/operations/catalog/recipes.md.
func SaveRecipe(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, d RecipeDraft,
	now time.Time) (Recipe, error) {
	g, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Recipe{}, err
	}
	var yield, minutes *decimal.Decimal
	if len(d.Lines) > 0 {
		y, ok := amount(d.Yield, 4, 10, true)
		if !ok {
			return Recipe{}, ErrRecipeYield
		}
		yield = &y
		if strings.TrimSpace(d.Minutes) != "" {
			m, ok := amount(d.Minutes, 2, 6, false)
			if !ok {
				return Recipe{}, ErrRecipeMinutes
			}
			minutes = &m
		}
	}
	ids := make([]pgtype.UUID, 0, len(d.Lines))
	seen := map[pgtype.UUID]bool{}
	for _, l := range d.Lines {
		if l.InputID == id {
			return Recipe{}, ErrRecipeSelf
		}
		if seen[l.InputID] {
			return Recipe{}, ErrRecipeInputTwice
		}
		seen[l.InputID] = true
		ids = append(ids, l.InputID)
	}
	requested := make([]map[string]any, 0, len(d.Lines))
	for _, l := range d.Lines {
		requested = append(requested, map[string]any{"input_product_id": l.InputID, "quantity": l.Quantity,
			"unit": l.Unit})
	}
	op := audit.Operation{Action: ActionSaveRecipe, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"product_id": id, "yield": d.Yield, "minutes": d.Minutes, "lines": requested}}
	var saved Recipe
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		// The organisation's lock serialises recipes, so two of them cannot close a cycle at once.
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		if _, err := lockProduct(ctx, q, s, id); err != nil {
			return err
		}
		inputs, err := q.RecipeInputs(ctx, db.RecipeInputsParams{OrgID: s.OrgID, Ids: ids})
		if err != nil {
			return fmt.Errorf("catalogue: find the inputs: %w", err)
		}
		byID := make(map[pgtype.UUID]db.RecipeInputsRow, len(inputs))
		for _, in := range inputs {
			byID[in.ID] = in
		}
		lines := make([]line, 0, len(d.Lines))
		for _, l := range d.Lines {
			in, ok := byID[l.InputID]
			if !ok {
				return ErrRecipeInputUnknown
			}
			if !in.IsStored {
				return ErrRecipeNotIngredient
			}
			factor, ok := fits(l.Unit, in.BaseUnit)
			if !ok {
				return ErrRecipeUnit
			}
			entered, ok := amount(l.Quantity, 4, 10, true)
			if !ok {
				return ErrRecipeQuantity
			}
			qty := entered.Mul(factor)
			if qty.GreaterThanOrEqual(decimal.New(1, 10)) {
				return ErrRecipeQuantity
			}
			lines = append(lines, line{input: l.InputID, quantity: qty})
		}
		if len(ids) > 0 {
			cycle, err := q.RecipeReaches(ctx, db.RecipeReachesParams{ProductID: id, Inputs: ids})
			if err != nil {
				return fmt.Errorf("catalogue: look for a cycle: %w", err)
			}
			if cycle {
				return ErrRecipeCycle
			}
		}

		old, err := q.RecipeLines(ctx, id)
		if err != nil {
			return fmt.Errorf("catalogue: read the recipe: %w", err)
		}
		if err := q.DeleteRecipeLines(ctx, id); err != nil {
			return fmt.Errorf("catalogue: remove the lines: %w", err)
		}
		change.Target("products", id)
		for _, o := range old {
			change.Deleted("recipe_lines", o.ID, audit.Fields{"product_id": id, "input_product_id": o.InputProductID,
				"quantity": o.Quantity})
		}
		for _, l := range lines {
			n, err := numeric(l.quantity, 4)
			if err != nil {
				return err
			}
			lineID, err := q.InsertRecipeLine(ctx, db.InsertRecipeLineParams{ProductID: id, InputProductID: l.input,
				Quantity: n, Now: ts(now)})
			if err != nil {
				return fmt.Errorf("catalogue: add a line: %w", err)
			}
			change.Created("recipe_lines", lineID, audit.Fields{"product_id": id, "input_product_id": l.input,
				"quantity": l.quantity.StringFixed(4)})
		}
		set := db.SetRecipeParams{ID: id, Now: ts(now)}
		after := audit.Fields{"recipe_yield": nil, "recipe_minutes": nil}
		if yield != nil {
			if set.RecipeYield, err = numeric(*yield, 4); err != nil {
				return err
			}
			after["recipe_yield"] = yield.StringFixed(4)
		}
		if minutes != nil {
			if set.RecipeMinutes, err = numeric(*minutes, 2); err != nil {
				return err
			}
			after["recipe_minutes"] = minutes.StringFixed(2)
		}
		current, err := q.ProductRecipe(ctx, db.ProductRecipeParams{OrgID: s.OrgID, ID: id})
		if err != nil {
			return fmt.Errorf("catalogue: read the card: %w", err)
		}
		if err := q.SetRecipe(ctx, set); err != nil {
			return fmt.Errorf("catalogue: save the recipe: %w", err)
		}
		if err := change.Updated("products", id, audit.Fields{"recipe_yield": orNil(current.RecipeYield),
			"recipe_minutes": orNil(current.RecipeMinutes)}, after); err != nil {
			return err
		}
		// A recipe removed ends the internal price, which needs it, from each point's today. See
		// docs/operations/catalog/product.md#changing-a-card.
		if yield == nil {
			if err := endPrices(ctx, q, change, id, []string{PriceInternal}, now); err != nil {
				return err
			}
		}
		saved, err = readRecipe(ctx, q, s, id)
		return err
	})
	if err != nil {
		return Recipe{}, err
	}
	return saved, nil
}

// orNil is a number read as text for the audit log: nil when it is empty.
func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}
