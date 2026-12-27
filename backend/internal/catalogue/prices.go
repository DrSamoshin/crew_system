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

// ActionSetPrice is the operationId of setting a card's price at a point, recorded as its action.
const ActionSetPrice = "setProductPrice"

// The two kinds of a price at a point. See docs/operations/catalog/pricing.md#four-figures-of-one-thing.
const (
	PriceExternal = "external"
	PriceInternal = "internal"
)

var (
	// ErrPriceAmount is returned for a price below zero, or with more than two decimals or eight
	// digits before the point.
	ErrPriceAmount = errors.New("catalogue: a price is zero or more with up to two decimals")
	// ErrPriceNeedsProduct is returned for an external price of a card without the Product mark.
	ErrPriceNeedsProduct = errors.New("catalogue: an external price needs the Product mark")
	// ErrPriceNeedsRecipe is returned for an internal price of a card that is not an ingredient with
	// a recipe.
	ErrPriceNeedsRecipe = errors.New("catalogue: an internal price needs the Ingredient mark and a recipe")
)

// PriceRow is one row of a card's prices at a point: its kind, the price from its day, empty for no
// price, and the day.
type PriceRow struct {
	Kind     string
	Price    string
	StartsOn time.Time
}

// PointPrices is a card's prices at a point: the row of each kind in force today, nil when there is
// none, and every row, the latest first within each kind — the history.
type PointPrices struct {
	ProductID pgtype.UUID
	PointID   pgtype.UUID
	Today     time.Time
	External  *PriceRow
	Internal  *PriceRow
	History   []PriceRow
}

// point finds the organisation's point and its today in its own timezone.
func point(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID, now time.Time) (time.Time, error) {
	p, err := q.GetPoint(ctx, db.GetPointParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, access.ErrNotFound
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("catalogue: find the point: %w", err)
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		return time.Time{}, fmt.Errorf("catalogue: the point's timezone %q: %w", p.Timezone, err)
	}
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC), nil
}

func readPrices(ctx context.Context, q *db.Queries, productID, pointID pgtype.UUID, today time.Time) (PointPrices, error) {
	rows, err := q.ProductPointPrices(ctx, db.ProductPointPricesParams{ProductID: productID, PointID: pointID})
	if err != nil {
		return PointPrices{}, fmt.Errorf("catalogue: read the prices: %w", err)
	}
	out := PointPrices{ProductID: productID, PointID: pointID, Today: today, History: make([]PriceRow, 0, len(rows))}
	for _, r := range rows {
		row := PriceRow{Kind: r.Kind, Price: r.Price, StartsOn: r.StartsOn.Time}
		out.History = append(out.History, row)
		// The rows of a kind come latest first: the first not after today is in force.
		if row.StartsOn.After(today) {
			continue
		}
		switch {
		case r.Kind == PriceExternal && out.External == nil:
			out.External = &row
		case r.Kind == PriceInternal && out.Internal == nil:
			out.Internal = &row
		}
	}
	return out, nil
}

// cardOf finds the organisation's card without locking it.
func cardOf(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) error {
	if _, err := q.ProductRecipe(ctx, db.ProductRecipeParams{OrgID: s.OrgID, ID: id}); errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotFound
	} else if err != nil {
		return fmt.Errorf("catalogue: find the card: %w", err)
	}
	return nil
}

// Prices answers a card's external and internal prices at a point: the ones in force today, in the
// point's timezone, and every earlier row. It needs point.prices.view at the point.
// See docs/operations/catalog/product-point-prices.md.
func Prices(ctx context.Context, conn db.DBTX, s *access.Subject, productID, pointID pgtype.UUID,
	now time.Time) (PointPrices, error) {
	if _, err := s.Can(access.PointPricesView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return PointPrices{}, err
	}
	q := db.New(conn)
	today, err := point(ctx, q, s, pointID, now)
	if err != nil {
		return PointPrices{}, err
	}
	if err := cardOf(ctx, q, s, productID); err != nil {
		return PointPrices{}, err
	}
	return readPrices(ctx, q, productID, pointID, today)
}

// SetPrice sets a card's external or internal price at a point from today, in the point's timezone:
// a new row, and the earlier rows stay; a second change on the same day corrects that day's row. An
// empty price means not sold here, or ships at cost. An external price needs the Product mark; an
// internal one the Ingredient mark and a recipe. It needs point.prices.edit at the point and is
// recorded. See docs/operations/catalog/product-point-prices.md#a-change-is-a-new-row.
func SetPrice(ctx context.Context, conn audit.Beginner, s *access.Subject, productID, pointID pgtype.UUID,
	kind, price string, now time.Time) (PointPrices, error) {
	if kind != PriceExternal && kind != PriceInternal {
		return PointPrices{}, fmt.Errorf("catalogue: an unknown kind of price %q", kind)
	}
	var value pgtype.Numeric
	stored := any(nil)
	if price != "" {
		d, ok := amount(price, 2, 8, false)
		if !ok {
			return PointPrices{}, ErrPriceAmount
		}
		n, err := numeric(d, 2)
		if err != nil {
			return PointPrices{}, err
		}
		value, stored = n, d.StringFixed(2)
	}
	// The right first; the point is then found in the organisation inside the transaction. Either
	// missing answers not found.
	g, err := s.Can(access.PointPricesEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return PointPrices{}, err
	}
	op := audit.Operation{Action: ActionSetPrice, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"product_id": productID, "point_id": pointID, "kind": kind,
			"price": stored}}
	var out PointPrices
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := point(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		day := pgtype.Date{Time: today, Valid: true}
		card, err := lockProduct(ctx, q, s, productID)
		if err != nil {
			return err
		}
		if kind == PriceExternal && !card.IsSold {
			return ErrPriceNeedsProduct
		}
		// An internal price left in force on a card without a recipe may still be ended by hand; a new
		// one needs the recipe. See docs/operations/catalog/product-point-prices.md.
		endsLeftOver := stored == nil && card.IsStored && card.RecipeYield == ""
		if kind == PriceInternal && (!card.IsStored || card.RecipeYield == "") && !endsLeftOver {
			return ErrPriceNeedsRecipe
		}
		before, err := q.ProductPointPriceOn(ctx, db.ProductPointPriceOnParams{ProductID: productID,
			PointID: pointID, Kind: kind, StartsOn: day})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			id, err := q.InsertProductPointPrice(ctx, db.InsertProductPointPriceParams{ProductID: productID,
				PointID: pointID, Kind: kind, Price: value, StartsOn: day, Now: ts(now)})
			if err != nil {
				return fmt.Errorf("catalogue: add the price: %w", err)
			}
			change.Target("product_point_prices", id)
			change.Created("product_point_prices", id, audit.Fields{"product_id": productID, "point_id": pointID,
				"kind": kind, "price": stored, "starts_on": today.Format(time.DateOnly)})
		case err != nil:
			return fmt.Errorf("catalogue: find today's price: %w", err)
		default:
			if err := q.CorrectProductPointPrice(ctx, db.CorrectProductPointPriceParams{ID: before.ID, Price: value,
				Now: ts(now)}); err != nil {
				return fmt.Errorf("catalogue: correct today's price: %w", err)
			}
			change.Target("product_point_prices", before.ID)
			if err := change.Updated("product_point_prices", before.ID, audit.Fields{"price": orNil(before.Price)},
				audit.Fields{"price": stored}); err != nil {
				return err
			}
		}
		out, err = readPrices(ctx, q, productID, pointID, today)
		return err
	})
	if err != nil {
		return PointPrices{}, err
	}
	return out, nil
}

// Ending is a price in force that a change of a card would end, or ended: the point, the kind and
// the price, empty where the reader does not see prices.
type Ending struct {
	PointID   pgtype.UUID
	PointName string
	Kind      string
	Price     string
}

// ending is a price in force at a point with its row and the point's today.
type ending struct {
	Ending
	rowID    pgtype.UUID
	startsOn time.Time
	today    time.Time
}

// endingKinds are the kinds of a price a card no longer allows with these marks: the external one
// without the Product mark, the internal one without the Ingredient mark. A change of the recipe, its
// removal included, ends no price. See docs/operations/catalog/product.md#changing-a-card.
func endingKinds(ingredient, sold bool) []string {
	var kinds []string
	if !sold {
		kinds = append(kinds, PriceExternal)
	}
	if !ingredient {
		kinds = append(kinds, PriceInternal)
	}
	return kinds
}

// endingPrices are the card's prices of the kinds in force today at each point, by the point's
// timezone; a row with no price in force is left alone.
func endingPrices(ctx context.Context, q *db.Queries, productID pgtype.UUID, kinds []string,
	now time.Time) ([]ending, error) {
	if len(kinds) == 0 {
		return nil, nil
	}
	points, err := q.PricedPoints(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the points with prices: %w", err)
	}
	var out []ending
	for _, p := range points {
		loc, err := time.LoadLocation(p.Timezone)
		if err != nil {
			return nil, fmt.Errorf("catalogue: the point's timezone %q: %w", p.Timezone, err)
		}
		local := now.In(loc)
		today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
		for _, kind := range kinds {
			row, err := q.ProductPointPriceInForce(ctx, db.ProductPointPriceInForceParams{ProductID: productID,
				PointID: p.ID, Kind: kind, Day: pgtype.Date{Time: today, Valid: true}})
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("catalogue: read the price in force: %w", err)
			}
			if row.Price == "" {
				continue
			}
			out = append(out, ending{Ending: Ending{PointID: p.ID, PointName: p.Name, Kind: kind, Price: row.Price},
				rowID: row.ID, startsOn: row.StartsOn.Time, today: today})
		}
	}
	return out, nil
}

// endPrices ends, from each point's today, the card's prices in force of the kinds: a new row with no
// price, or today's row corrected to none. The earlier rows stay, and each is recorded in the same
// change. See docs/operations/catalog/product.md#changing-a-card.
func endPrices(ctx context.Context, q *db.Queries, change *audit.Change, productID pgtype.UUID, kinds []string,
	now time.Time) error {
	rows, err := endingPrices(ctx, q, productID, kinds, now)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.startsOn.Equal(r.today) {
			if err := q.CorrectProductPointPrice(ctx, db.CorrectProductPointPriceParams{ID: r.rowID,
				Now: ts(now)}); err != nil {
				return fmt.Errorf("catalogue: end today's price: %w", err)
			}
			if err := change.Updated("product_point_prices", r.rowID, audit.Fields{"price": r.Price},
				audit.Fields{"price": nil}); err != nil {
				return err
			}
			continue
		}
		id, err := q.InsertProductPointPrice(ctx, db.InsertProductPointPriceParams{ProductID: productID,
			PointID: r.PointID, Kind: r.Kind, StartsOn: pgtype.Date{Time: r.today, Valid: true}, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("catalogue: end the price: %w", err)
		}
		change.Created("product_point_prices", id, audit.Fields{"product_id": productID, "point_id": r.PointID,
			"kind": r.Kind, "price": nil, "starts_on": r.today.Format(time.DateOnly)})
	}
	return nil
}

// EndingPrices answers which of a card's prices in force today would end with these marks: each point
// and kind, by the point's name, with the figure only where the reader holds point.prices.view. The
// recipe takes no part: removing it ends no price. It needs org.catalog.view. See
// docs/web/catalogue.md#a-card.
func EndingPrices(ctx context.Context, conn db.DBTX, s *access.Subject, productID pgtype.UUID,
	ingredient, sold bool, now time.Time) ([]Ending, error) {
	if err := canRead(s); err != nil {
		return nil, err
	}
	q := db.New(conn)
	if err := cardOf(ctx, q, s, productID); err != nil {
		return nil, err
	}
	rows, err := endingPrices(ctx, q, productID, endingKinds(ingredient, sold), now)
	if err != nil {
		return nil, err
	}
	all, listed, _ := s.PointsWith(access.PointPricesView)
	sees := map[pgtype.UUID]bool{}
	for _, p := range listed {
		sees[p] = true
	}
	out := make([]Ending, 0, len(rows))
	for _, r := range rows {
		e := r.Ending
		if !all && !sees[e.PointID] {
			e.Price = ""
		}
		out = append(out, e)
	}
	return out, nil
}
