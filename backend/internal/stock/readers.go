// Package stock holds every point's stock. It runs only while the stock flag is on.
//
// See docs/operations/stock/_index.md and docs/web/stock.md.
package stock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Point is a point the subject may open in Stock: whether they hold stock there — the Balances,
// Requests, Orders and Shipments tabs — inventory — Counts — and purchasing — Limits — and its closing
// date, nil while it is not closed.
type Point struct {
	ID        pgtype.UUID
	Name      string
	Stock     bool
	Inventory bool
	// Purchasing is answered only with the limits_tab_and_card feature (#1231).
	Purchasing bool
	// ToStock says whether the point works with "to stock", so Orders is shown there (#795).
	ToStock  bool
	ClosesOn *time.Time
}

// Card is a shown ingredient of the organisation as whoever works with stock reads it: its name,
// category and unit, and nothing else about it.
type Card struct {
	ID           pgtype.UUID
	Name         string
	CategoryID   pgtype.UUID
	CategoryName string
	BaseUnit     string
	// Recipe says it has a recipe, so it can be made by an order to stock.
	Recipe bool
}

// Category is a category of the catalogue by its name only.
type Category struct {
	ID   pgtype.UUID
	Name string
}

// NamedPoint is a point of the organisation by its name, and whether it has the order type shipment, so
// a request may ask it (#937).
type NamedPoint struct {
	ID       pgtype.UUID
	Name     string
	Shipment bool
}

// Directory is what whoever works with a point's stock reads without catalog.view or points.view:
// the organisation's shown ingredients, the shown categories that hold one, and the names of its
// points that are not closed.
type Directory struct {
	Cards      []Card
	Categories []Category
	Points     []NamedPoint
}

// holds reports whether the subject holds a right at a point.
func holds(s *access.Subject, r access.Right, point pgtype.UUID) (bool, error) {
	_, err := s.Can(r, access.PointResource{ID: point, OrgID: s.OrgID})
	if errors.Is(err, access.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// Points answers the points the subject may open in Stock, by name: those where they hold stock or
// inventory, view or edit, closed ones included with their closing date. With purchasing, the
// limits_tab_and_card feature (#1231), each also says whether they hold purchasing there, and a point
// where they hold only that is answered too. Whoever holds none of them at any point is not found.
// See docs/web/stock.md.
func Points(ctx context.Context, conn db.DBTX, s *access.Subject, purchasing bool) ([]Point, error) {
	rows, err := db.New(conn).StockPoints(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the points: %w", err)
	}
	out := []Point{}
	for _, r := range rows {
		st, err := holds(s, access.PointStockView, r.ID)
		if err != nil {
			return nil, err
		}
		inv, err := holds(s, access.PointInventoryView, r.ID)
		if err != nil {
			return nil, err
		}
		buys := false
		if purchasing {
			if buys, err = holds(s, access.PointPurchasingView, r.ID); err != nil {
				return nil, err
			}
		}
		if !st && !inv && !buys {
			continue
		}
		p := Point{ID: r.ID, Name: r.Name, Stock: st, Inventory: inv, Purchasing: buys,
			ToStock: r.OrdersToStock}
		if r.ClosesOn.Valid {
			d := r.ClosesOn.Time
			p.ClosesOn = &d
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, access.ErrNotFound
	}
	return out, nil
}

// today is a point's date now, in its own timezone.
func today(timezone string, now time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Time{}, fmt.Errorf("stock: the point's timezone %q: %w", timezone, err)
	}
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC), nil
}

// ReadDirectory answers the organisation's shown ingredients — names, categories and units — the shown
// categories that hold one (#880: a count of one category is chosen from them), and the names of its
// points not closed today, each by its own timezone, to whoever holds stock or inventory
// at any point, without catalog.view or points.view. Purchasing alone does not open it (#1231).
// See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
func ReadDirectory(ctx context.Context, conn db.DBTX, s *access.Subject, now time.Time) (Directory, error) {
	if _, err := Points(ctx, conn, s, false); err != nil {
		return Directory{}, err
	}
	q := db.New(conn)
	cards, err := q.StockCards(ctx, db.StockCardsParams{OrgID: s.OrgID, Consumables: consumablesOn(ctx)})
	if err != nil {
		return Directory{}, fmt.Errorf("stock: read the cards: %w", err)
	}
	categories, err := q.StockCategories(ctx, db.StockCategoriesParams{OrgID: s.OrgID, Consumables: consumablesOn(ctx)})
	if err != nil {
		return Directory{}, fmt.Errorf("stock: read the categories: %w", err)
	}
	points, err := q.StockPoints(ctx, s.OrgID)
	if err != nil {
		return Directory{}, fmt.Errorf("stock: read the points: %w", err)
	}
	out := Directory{Cards: make([]Card, 0, len(cards)), Categories: make([]Category, 0, len(categories)),
		Points: []NamedPoint{}}
	for _, c := range cards {
		out.Cards = append(out.Cards, Card{ID: c.ID, Name: c.Name, CategoryID: c.CategoryID,
			CategoryName: c.CategoryName, BaseUnit: c.BaseUnit, Recipe: c.HasRecipe})
	}
	for _, c := range categories {
		out.Categories = append(out.Categories, Category{ID: c.ID, Name: c.Name})
	}
	for _, p := range points {
		if p.ClosesOn.Valid {
			day, err := today(p.Timezone, now)
			if err != nil {
				return Directory{}, err
			}
			if !p.ClosesOn.Time.After(day) {
				continue
			}
		}
		out.Points = append(out.Points, NamedPoint{ID: p.ID, Name: p.Name, Shipment: p.OrdersShipment})
	}
	return out, nil
}
