package catalogue

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Making prices what cards take when they are made at a point (#796, orders to stock): their recipes
// and each ingredient at its price in the stock of the point, as a calculation counts it. See
// docs/operations/catalog/pricing.md#what-an-ingredient-costs-in-a-calculation.
type Making struct {
	c *calc
}

// MakingLine is a line of a card's recipe: the input, its name and unit, and how much of it one base
// unit of the card takes.
type MakingLine struct {
	Input    pgtype.UUID
	Name     string
	BaseUnit string
	PerUnit  decimal.Decimal
}

// MakingAt reads the recipes of the cards, and of their inputs at any depth, and the prices of the
// point on its day.
func MakingAt(ctx context.Context, q *db.Queries, cards []pgtype.UUID, pointID pgtype.UUID,
	day pgtype.Date) (*Making, error) {
	recipes := map[pgtype.UUID]*node{}
	for _, id := range cards {
		tree, err := loadRecipes(ctx, q, id)
		if err != nil {
			return nil, err
		}
		for k, v := range tree {
			recipes[k] = v
		}
	}
	c, err := pricesOf(ctx, q, recipes, cards, pointID, day)
	if err != nil {
		return nil, err
	}
	return &Making{c: c}, nil
}

// Recipe is what one base unit of a card takes, line by line in the recipe's order; ok is false when
// the card has no recipe.
func (m *Making) Recipe(card pgtype.UUID) ([]MakingLine, bool) {
	n := m.c.recipes[card]
	if n == nil {
		return nil, false
	}
	out := make([]MakingLine, 0, len(n.lines))
	for _, l := range n.lines {
		out = append(out, MakingLine{Input: l.input, Name: l.name, BaseUnit: l.base, PerUnit: l.quantity.Div(n.yield)})
	}
	return out, true
}

// UnitPrice is what a base unit of an ingredient costs in a calculation at the point; ok is false when
// it has none.
func (m *Making) UnitPrice(card pgtype.UUID, name string) (decimal.Decimal, bool) {
	p, _, missing := m.c.unitPrice(card, name, 0)
	return p, len(missing) == 0
}

// Material is the material cost of one base unit of a card by its recipe at the point, and the
// ingredients that have no price.
func (m *Making) Material(card pgtype.UUID) (decimal.Decimal, []Named) {
	return m.c.material(card, 0)
}
