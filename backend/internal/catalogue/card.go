package catalogue

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What a sale of a card takes, by its marks and recipe. See
// docs/operations/catalog/product.md#what-the-marks-decide.
const (
	// SaleItself — an ingredient with the Product mark: a sale takes the item itself from stock.
	SaleItself = "itself"
	// SaleRecipe — a product that is not an ingredient: a sale runs its recipe at that moment.
	SaleRecipe = "recipe"
	// SaleNeedsRecipe — without the sales feature, a product that is not an ingredient and has no recipe
	// yet: it cannot be sold.
	SaleNeedsRecipe = "needs_recipe"
	// SaleNoIngredients — with the sales feature (#1127), a product that is not an ingredient and has no
	// recipe: it is sold like any other and a sale takes no ingredients, only its consumables.
	SaleNoIngredients = "no_ingredients"
	// SaleNotSold — no Product mark.
	SaleNotSold = "not_sold"
)

// How a line of a recipe is priced at a point. See
// docs/operations/catalog/pricing.md#what-an-ingredient-costs-in-a-calculation.
const (
	// PricedByStock — its price in the stock of the point: the internal price its last batch carries,
	// or the last price when the batch carries none.
	PricedByStock = "stock"
	// PricedByInternal — the point never had it: its internal price in force there.
	PricedByInternal = "internal"
	// PricedByRecipe — the point never had it, has no internal price for it and it has a recipe: its
	// own material cost.
	PricedByRecipe = "recipe"
)

// What a production price misses when it is absent. See
// docs/operations/catalog/pricing.md#the-production-price-goes-by-the-time-of-making.
const (
	// MissingRecipe — the card has no recipe.
	MissingRecipe = "recipe"
	// MissingPrices — an ingredient has no price at the point, so there is no material cost.
	MissingPrices = "prices"
	// MissingMinutes — the card's recipe says no minutes.
	MissingMinutes = "minutes"
	// MissingMonth — the point has no ended month to take the hour from.
	MissingMonth = "month"
)

// HoursOf answers what an hour of each point cost in a month; a point the month gives no hour is absent.
type HoursOf func(ctx context.Context, year int, month time.Month) (map[pgtype.UUID]decimal.Decimal, error)

// Named is a card by its id and name.
type Named struct {
	ID   pgtype.UUID
	Name string
}

// Use is a card that another goes into or with: its id and name, its category's name and whether it is
// hidden (#1246). See docs/web/catalogue.md#a-card.
type Use struct {
	Named
	CategoryName string
	Hidden       bool
}

// PricedLine is a line of a card's recipe priced at a point: its quantities as the recipe answers them,
// the input's price per kilogram, litre or piece (empty without a price), how it was priced and what
// it costs for the whole yield.
type PricedLine struct {
	RecipeLine
	Price    string
	PricedBy string
	Cost     string
}

// PricedRecipe is a card's recipe priced at a point: its lines, and the material cost of one kilogram,
// litre or piece, or which ingredients have no price there.
type PricedRecipe struct {
	PointID        pgtype.UUID
	Lines          []PricedLine
	MaterialCost   string
	MissingPrices  []Named
	WithoutMinutes []Named
}

// PointFigures are a card's four figures at a point, per kilogram, litre or piece: what it costs the
// point and its material cost by the recipe there, the production price with the minutes and the hour
// it is made of, and the internal and external prices in force today with their markups in whole
// percent. An empty figure is absent.
type PointFigures struct {
	PointID   pgtype.UUID
	PointName string
	// CostsPoint is the last price at the point, or the material cost while the point never had it.
	CostsPoint      string
	MaterialCost    string
	MissingPrices   []Named
	ProductionPrice string
	// ProductionMissing says what the production price misses, when it is absent.
	ProductionMissing []string
	WithoutMinutes    []Named
	Minutes           string
	Hour              string
	Internal          string
	InternalMarkup    string
	External          string
	ExternalMarkup    string
}

// Card is a card as it is opened: its details, its recipe priced at the chosen point and its figures
// at each point the reader sees prices at. Recipe is nil without a recipe; its prices are empty
// without a point.
type Card struct {
	Product
	RecipeMinutes string
	OnHand        string
	OnHandPoints  int64
	// GoesInto are the cards whose recipe takes it, hidden ones among them, by name.
	GoesInto []Use
	// GoesWith is, on a consumable's card, the products it goes with, by name; nil without the
	// consumables feature (#1104). See docs/web/catalogue.md#a-card.
	GoesWith []Use
	Sale     string
	Recipe   *PricedRecipe
	Points   []PointFigures
	// Fields are those of its category, then those kept unseen; nil without the category_fields feature
	// (#1333).
	Fields []CardField
}

// node is a recipe in the calculation: how much it makes, the minutes it takes (nil — not said) and
// its lines.
type node struct {
	name    string
	yield   decimal.Decimal
	minutes *decimal.Decimal
	lines   []edge
}

type edge struct {
	input    pgtype.UUID
	name     string
	base     string
	quantity decimal.Decimal
}

// calc prices recipes at one point: the recipes reachable from a card and the prices of the point. A
// figure is per base unit and exact; it is rounded only when it is answered.
type calc struct {
	recipes map[pgtype.UUID]*node
	// last is the last price of each card the point ever had: what the card itself costs the point.
	last map[pgtype.UUID]decimal.Decimal
	// stock is the price in the stock of the point of each card it ever had, as an ingredient is
	// counted: the internal price its last batch carries, else its last price.
	stock map[pgtype.UUID]decimal.Decimal
	// internal is the internal price in force at the point today, per base unit.
	internal map[pgtype.UUID]decimal.Decimal
	// madeHere says the card last came to the point from an order to stock of that point (#847): it
	// costs the point its material cost by the recipe today.
	madeHere bool
}

// unitPrice is what a base unit of an ingredient costs in a calculation at the point. Only what the
// recipe names is counted, at its price in the stock of the point; while the point never had it, its
// internal price in force there, else its material cost by its own recipe; otherwise none, and the
// card is named as missing. See docs/operations/catalog/pricing.md#what-an-ingredient-costs-in-a-calculation.
func (c *calc) unitPrice(id pgtype.UUID, name string, depth int) (decimal.Decimal, string, []Named) {
	if p, ok := c.stock[id]; ok {
		return p, PricedByStock, nil
	}
	if p, ok := c.internal[id]; ok {
		return p, PricedByInternal, nil
	}
	if _, ok := c.recipes[id]; ok {
		cost, missing := c.material(id, depth+1)
		if len(missing) > 0 {
			return decimal.Zero, "", missing
		}
		return cost, PricedByRecipe, nil
	}
	return decimal.Zero, "", []Named{{ID: id, Name: name}}
}

// material is the material cost of one base unit of a card with a recipe: what its lines cost for the
// whole yield over the yield. missing names the ingredients without a price, at any depth.
func (c *calc) material(id pgtype.UUID, depth int) (decimal.Decimal, []Named) {
	n := c.recipes[id]
	if n == nil || depth > maxDepth {
		return decimal.Zero, nil
	}
	total := decimal.Zero
	var missing []Named
	for _, l := range n.lines {
		p, _, m := c.unitPrice(l.input, l.name, depth)
		missing = append(missing, m...)
		total = total.Add(l.quantity.Mul(p))
	}
	if len(missing) > 0 {
		return decimal.Zero, unique(missing)
	}
	return total.Div(n.yield), nil
}

// minutes is how many minutes one base unit of a card with a recipe takes: the minutes of its own
// recipe over its yield. The minutes of an ingredient are never added: they are inside its internal
// price. without names the card when its recipe says no minutes. See
// docs/operations/catalog/pricing.md#the-production-price-goes-by-the-time-of-making.
func (c *calc) minutes(id pgtype.UUID) (decimal.Decimal, []Named) {
	n := c.recipes[id]
	if n == nil {
		return decimal.Zero, nil
	}
	if n.minutes == nil {
		return decimal.Zero, []Named{{ID: id, Name: n.name}}
	}
	return n.minutes.Div(n.yield), nil
}

// maxDepth guards the calculation against a cycle, which saving a recipe refuses.
const maxDepth = 64

func unique(list []Named) []Named {
	seen := map[pgtype.UUID]bool{}
	out := make([]Named, 0, len(list))
	for _, n := range list {
		if !seen[n.ID] {
			seen[n.ID] = true
			out = append(out, n)
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if x, y := strings.ToLower(out[a].Name), strings.ToLower(out[b].Name); x != y {
			return x < y
		}
		return bytes.Compare(out[a].ID.Bytes[:], out[b].ID.Bytes[:]) < 0
	})
	return out
}

// perPriceUnit is the factor from a base unit to the unit a price is said in: a kilogram is 1000 g,
// a litre 1000 ml. See docs/operations/catalog/pricing.md#set-by-the-base-unit-of-the-card.
func perPriceUnit(base string) decimal.Decimal {
	if base == UnitGram || base == UnitMillilitre {
		return decimal.NewFromInt(1000)
	}
	return decimal.NewFromInt(1)
}

// money is an amount answered with two decimals, rounded half up.
func money(d decimal.Decimal) string { return d.Round(2).StringFixed(2) }

// markup is a price over a base in whole percent, rounded half up; none over a base of zero.
func markup(price string, base decimal.Decimal) string {
	p, err := decimal.NewFromString(price)
	if err != nil || !base.IsPositive() {
		return ""
	}
	return p.Div(base).Sub(decimal.NewFromInt(1)).Mul(decimal.NewFromInt(100)).Round(0).StringFixed(0)
}

// sale is what a sale of a card takes, by its marks and recipe. With the sales feature a product without a
// recipe that is not an ingredient takes no ingredients; without it, it cannot be sold yet.
func sale(stored, sold, recipe, sales bool) string {
	switch {
	case !sold:
		return SaleNotSold
	case stored:
		return SaleItself
	case recipe:
		return SaleRecipe
	case sales:
		return SaleNoIngredients
	}
	return SaleNeedsRecipe
}

// figures are a card's figures at a point from the calculation, before the prices are added.
func (c *calc) figures(id pgtype.UUID, base string, hour *decimal.Decimal) PointFigures {
	f := perPriceUnit(base)
	var out PointFigures
	_, hasRecipe := c.recipes[id]
	var material *decimal.Decimal
	if hasRecipe {
		m, missing := c.material(id, 0)
		if len(missing) > 0 {
			out.MissingPrices = missing
		} else {
			material = &m
			out.MaterialCost = money(m.Mul(f))
		}
	}
	switch last, ok := c.last[id]; {
	case c.madeHere && material != nil:
		out.CostsPoint = out.MaterialCost
	case ok:
		out.CostsPoint = money(last.Mul(f))
	case material != nil:
		out.CostsPoint = out.MaterialCost
	}
	if !hasRecipe {
		out.ProductionMissing = []string{MissingRecipe}
		return out
	}
	minutes, without := c.minutes(id)
	if material == nil {
		out.ProductionMissing = append(out.ProductionMissing, MissingPrices)
	}
	if len(without) > 0 {
		out.ProductionMissing = append(out.ProductionMissing, MissingMinutes)
		out.WithoutMinutes = without
	} else {
		out.Minutes = minutes.Mul(f).Round(2).StringFixed(2)
	}
	if hour == nil {
		out.ProductionMissing = append(out.ProductionMissing, MissingMonth)
	} else {
		out.Hour = money(*hour)
	}
	if len(out.ProductionMissing) == 0 {
		out.ProductionPrice = money(material.Add(minutes.Mul(*hour).Div(decimal.NewFromInt(60))).Mul(f))
	}
	return out
}

// withPrices adds the internal and external prices in force with their markups: over the production
// price, or over the material cost while there is none, or over what the card costs the point while
// there is no material cost either — a coffee shop's markup over what it accepted the card at.
func (p *PointFigures) withPrices(internal, external string) {
	base := p.ProductionPrice
	if base == "" {
		base = p.MaterialCost
	}
	if base == "" {
		base = p.CostsPoint
	}
	b, err := decimal.NewFromString(base)
	p.Internal, p.External = internal, external
	if err != nil {
		return
	}
	if internal != "" {
		p.InternalMarkup = markup(internal, b)
	}
	if external != "" {
		p.ExternalMarkup = markup(external, b)
	}
}

// lastMonth is the last month that has ended at a point: the month before the one today is in.
func lastMonth(today time.Time) (int, time.Month) {
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	return first.Year(), first.Month()
}

func parse(s string) (decimal.Decimal, error) {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return d, fmt.Errorf("catalogue: the number %q: %w", s, err)
	}
	return d, nil
}

// loadRecipes reads the recipes reachable from the cards, in one query.
func loadRecipes(ctx context.Context, q *db.Queries, ids []pgtype.UUID) (map[pgtype.UUID]*node, error) {
	rows, err := q.RecipeTree(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the recipes: %w", err)
	}
	out := map[pgtype.UUID]*node{}
	for _, r := range rows {
		n := out[r.ProductID]
		if n == nil {
			y, err := parse(r.RecipeYield)
			if err != nil {
				return nil, err
			}
			n = &node{name: r.ProductName, yield: y}
			if r.RecipeMinutes != "" {
				m, err := parse(r.RecipeMinutes)
				if err != nil {
					return nil, err
				}
				n.minutes = &m
			}
			out[r.ProductID] = n
		}
		qty, err := parse(r.Quantity)
		if err != nil {
			return nil, err
		}
		n.lines = append(n.lines, edge{input: r.InputProductID, name: r.InputName, base: r.InputBaseUnit,
			quantity: qty})
	}
	return out, nil
}

// pricesAt builds the calculation at a point on its day: the recipes, the last prices and the prices
// in stock of the card and of every card on the way, and the internal prices in force of the inputs.
func pricesAt(ctx context.Context, q *db.Queries, recipes map[pgtype.UUID]*node, id, pointID pgtype.UUID,
	day pgtype.Date) (*calc, error) {
	return pricesOf(ctx, q, recipes, []pgtype.UUID{id}, pointID, day)
}

// pricesOf is pricesAt for several cards: the last prices and the prices in stock of the cards and of
// every input on the way, and the internal prices in force of the inputs.
func pricesOf(ctx context.Context, q *db.Queries, recipes map[pgtype.UUID]*node, own []pgtype.UUID,
	pointID pgtype.UUID, day pgtype.Date) (*calc, error) {
	ids := append([]pgtype.UUID{}, own...)
	units := map[pgtype.UUID]string{}
	for _, n := range recipes {
		for _, l := range n.lines {
			ids = append(ids, l.input)
			units[l.input] = l.base
		}
	}
	rows, err := q.LastPrices(ctx, db.LastPricesParams{PointID: pointID, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the last prices: %w", err)
	}
	c := &calc{recipes: recipes, last: map[pgtype.UUID]decimal.Decimal{}, stock: map[pgtype.UUID]decimal.Decimal{},
		internal: map[pgtype.UUID]decimal.Decimal{}}
	for _, r := range rows {
		p, err := parse(r.UnitPrice)
		if err != nil {
			return nil, err
		}
		c.last[r.ProductID], c.stock[r.ProductID] = p, p
		if r.InternalPrice != "" {
			if c.stock[r.ProductID], err = parse(r.InternalPrice); err != nil {
				return nil, err
			}
		}
	}
	in, err := q.InternalPricesInForce(ctx, db.InternalPricesInForceParams{PointID: pointID, Ids: ids[len(own):],
		Day: day})
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the internal prices: %w", err)
	}
	for _, r := range in {
		if r.Price == "" {
			continue
		}
		p, err := parse(r.Price)
		if err != nil {
			return nil, err
		}
		// A price is said per kilogram, litre or piece; the calculation goes per base unit.
		c.internal[r.ProductID] = p.Div(perPriceUnit(units[r.ProductID]))
	}
	return c, nil
}

// offered is a point the reader sees prices at, with its today in its own timezone.
type offered struct {
	id    pgtype.UUID
	name  string
	today time.Time
}

// pricePoints are the organisation's points not closed today where the reader holds
// point.prices.view, by name.
func pricePoints(ctx context.Context, q *db.Queries, s *access.Subject, now time.Time) ([]offered, error) {
	all, listed, _ := s.PointsWith(access.PointPricesView)
	if !all && len(listed) == 0 {
		return nil, nil
	}
	held := map[pgtype.UUID]bool{}
	for _, p := range listed {
		held[p] = true
	}
	rows, err := q.StockPoints(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the points: %w", err)
	}
	var out []offered
	for _, r := range rows {
		if !all && !held[r.ID] {
			continue
		}
		loc, err := time.LoadLocation(r.Timezone)
		if err != nil {
			return nil, fmt.Errorf("catalogue: the point's timezone %q: %w", r.Timezone, err)
		}
		local := now.In(loc)
		today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
		if r.ClosesOn.Valid && !r.ClosesOn.Time.After(today) {
			continue
		}
		out = append(out, offered{id: r.ID, name: r.Name, today: today})
	}
	return out, nil
}

// CardOption changes what ReadCard answers.
type CardOption func(*cardOptions)

type cardOptions struct {
	ordersToStock bool
	consumables   bool
	sales         bool
	fields        bool
}

// WithSales is the sales feature (#1127): a product without a recipe that is not an ingredient is sold like any
// other, and its card says a sale takes no ingredients. See docs/operations/catalog/product.md#what-the-marks-decide.
func WithSales() CardOption {
	return func(o *cardOptions) { o.sales = true }
}

// WithConsumables is the consumables feature (#1104): the card carries the Consumable mark, and a
// consumable's card the products it goes with. See docs/web/catalogue.md#a-card.
func WithConsumables() CardOption {
	return func(o *cardOptions) { o.consumables = true }
}

// WithOrdersToStock is the orders_to_stock feature (#847): a card that last came to a point from an
// order to stock of that point costs the point its material cost by the recipe today, not the price of
// its last batch. See docs/operations/catalog/pricing.md#what-an-ingredient-costs-in-a-calculation.
func WithOrdersToStock() CardOption {
	return func(o *cardOptions) { o.ordersToStock = true }
}

// WithFields answers the fields of the card: the category_fields feature (#1333).
func WithFields() CardOption {
	return func(o *cardOptions) { o.fields = true }
}

// ReadCard opens a card: its details — category, unit, marks, how much is on hand at all points and at
// how many, which recipes it goes into and what a sale takes — its recipe, each ingredient priced at
// the chosen point with the material cost of one, and, for each point the reader sees prices at, what
// it costs the point, its material cost, its production price and its internal and external prices
// with their markups. Every figure is per kilogram, litre or piece. Points are offered among those not
// closed today where the reader holds point.prices.view; the chosen point is pointID, or the first of
// them by name when it is not valid, and one outside them is not found. Without point.prices.view
// there are quantities only. It needs org.catalog.view. See docs/web/catalogue.md#a-card and
// docs/operations/catalog/pricing.md.
func ReadCard(ctx context.Context, conn db.DBTX, s *access.Subject, id, pointID pgtype.UUID, now time.Time,
	hoursOf HoursOf, options ...CardOption) (Card, error) {
	var opts cardOptions
	for _, o := range options {
		o(&opts)
	}
	if err := canRead(s); err != nil {
		return Card{}, err
	}
	q := db.New(conn)
	p, err := q.ProductCard(ctx, db.ProductCardParams{Now: ts(now), OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Card{}, access.ErrNotFound
	}
	if err != nil {
		return Card{}, fmt.Errorf("catalogue: find the card: %w", err)
	}
	rate, err := economics.ReadRate(p.VatRate)
	if err != nil {
		return Card{}, err
	}
	points, err := pricePoints(ctx, q, s, now)
	if err != nil {
		return Card{}, err
	}
	chosen := -1
	for i, o := range points {
		if o.id == pointID {
			chosen = i
		}
	}
	switch {
	case pointID.Valid && chosen < 0:
		return Card{}, access.ErrNotFound
	case !pointID.Valid && len(points) > 0:
		chosen = 0
	}

	out := Card{Product: Product{ID: p.ID, CategoryID: p.CategoryID, CategoryName: p.CategoryName, Name: p.Name,
		BaseUnit: p.BaseUnit, Ingredient: p.IsStored, Sold: p.IsSold, Consumable: p.IsConsumable,
		RecipeYield: p.RecipeYield, Hidden: !p.IsActive, PointsSold: p.PointsSold, ContentQuantity: p.ContentQuantity,
		ContentUnit: p.ContentUnit, VATRate: rate}, RecipeMinutes: p.RecipeMinutes,
		Sale: sale(p.IsStored, p.IsSold, p.RecipeYield != "", opts.sales), GoesInto: []Use{}, Points: []PointFigures{}}
	held, err := q.ProductOnHand(ctx, id)
	if err != nil {
		return Card{}, fmt.Errorf("catalogue: read what is on hand: %w", err)
	}
	onHand, err := parse(held.Quantity)
	if err != nil {
		return Card{}, err
	}
	out.OnHand, out.OnHandPoints = onHand.StringFixed(4), held.Points
	into, err := q.ProductGoesInto(ctx, id)
	if err != nil {
		return Card{}, fmt.Errorf("catalogue: read the recipes it goes into: %w", err)
	}
	for _, r := range into {
		out.GoesInto = append(out.GoesInto, Use{Named: Named{ID: r.ID, Name: r.Name},
			CategoryName: r.CategoryName, Hidden: !r.IsActive})
	}
	if opts.consumables {
		out.GoesWith = []Use{}
		if p.IsConsumable {
			with, err := q.ProductGoesWith(ctx, id)
			if err != nil {
				return Card{}, fmt.Errorf("catalogue: read the products it goes with: %w", err)
			}
			for _, r := range with {
				out.GoesWith = append(out.GoesWith, Use{Named: Named{ID: r.ID, Name: r.Name},
					CategoryName: r.CategoryName, Hidden: !r.IsActive})
			}
		}
	}
	if opts.fields {
		if out.Fields, err = cardFields(ctx, q, id, p.CategoryID); err != nil {
			return Card{}, err
		}
	}

	recipes, err := loadRecipes(ctx, q, []pgtype.UUID{id})
	if err != nil {
		return Card{}, err
	}
	if p.RecipeYield != "" {
		lines, err := q.RecipeLines(ctx, id)
		if err != nil {
			return Card{}, fmt.Errorf("catalogue: read the recipe: %w", err)
		}
		r := &PricedRecipe{Lines: make([]PricedLine, 0, len(lines))}
		var c *calc
		if chosen >= 0 {
			r.PointID = points[chosen].id
			day := pgtype.Date{Time: points[chosen].today, Valid: true}
			if c, err = pricesAt(ctx, q, recipes, id, r.PointID, day); err != nil {
				return Card{}, err
			}
		}
		for _, l := range lines {
			line := PricedLine{RecipeLine: RecipeLine{InputID: l.InputProductID, InputName: l.InputName,
				BaseUnit: l.InputBaseUnit, Quantity: l.Quantity, PerOne: perOne(l.Quantity, p.RecipeYield)}}
			if c != nil {
				price, by, _ := c.unitPrice(l.InputProductID, l.InputName, 0)
				if by != "" {
					qty, err := parse(l.Quantity)
					if err != nil {
						return Card{}, err
					}
					line.Price, line.PricedBy = money(price.Mul(perPriceUnit(l.InputBaseUnit))), by
					line.Cost = money(qty.Mul(price))
				}
			}
			r.Lines = append(r.Lines, line)
		}
		if c != nil {
			if m, missing := c.material(id, 0); len(missing) > 0 {
				r.MissingPrices = missing
			} else {
				r.MaterialCost = money(m.Mul(perPriceUnit(p.BaseUnit)))
			}
			_, r.WithoutMinutes = c.minutes(id)
		}
		out.Recipe = r
	}

	// Around midnight points in different time zones may have different last months: each is calculated once (#1396).
	type yearMonth struct {
		year  int
		month time.Month
	}
	months := map[yearMonth]map[pgtype.UUID]decimal.Decimal{}
	for _, o := range points {
		day := pgtype.Date{Time: o.today, Valid: true}
		c, err := pricesAt(ctx, q, recipes, id, o.id, day)
		if err != nil {
			return Card{}, err
		}
		if _, hasRecipe := recipes[id]; hasRecipe && opts.ordersToStock {
			if c.madeHere, err = q.LastCameMade(ctx, db.LastCameMadeParams{PointID: o.id, ProductID: id}); err != nil {
				return Card{}, fmt.Errorf("catalogue: read how the card last came: %w", err)
			}
		}
		var hour *decimal.Decimal
		if p.RecipeYield != "" {
			year, month := lastMonth(o.today)
			key := yearMonth{year, month}
			hours, read := months[key]
			if !read {
				if hours, err = hoursOf(ctx, year, month); err != nil {
					return Card{}, err
				}
				months[key] = hours
			}
			if h, ok := hours[o.id]; ok {
				hour = &h
			}
		}
		f := c.figures(id, p.BaseUnit, hour)
		f.PointID, f.PointName = o.id, o.name
		inForce := func(kind string) (string, error) {
			row, err := q.ProductPointPriceInForce(ctx, db.ProductPointPriceInForceParams{ProductID: id,
				PointID: o.id, Kind: kind, Day: day})
			if errors.Is(err, pgx.ErrNoRows) {
				return "", nil
			}
			if err != nil {
				return "", fmt.Errorf("catalogue: read the price in force: %w", err)
			}
			return row.Price, nil
		}
		internal, err := inForce(PriceInternal)
		if err != nil {
			return Card{}, err
		}
		external, err := inForce(PriceExternal)
		if err != nil {
			return Card{}, err
		}
		f.withPrices(internal, external)
		out.Points = append(out.Points, f)
	}
	return out, nil
}
