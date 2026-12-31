package stock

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

// The limits of a product at a point (#1016, the stock_limits feature): a minimum below which it is
// low and the figure a restock brings it up to, both in the base unit, set with point.purchasing.edit.
// Both or neither; no limits is no row. A change is in the audit log and has no history of its own.
// See docs/operations/supply/restocking.md#limits and docs/operations/supply/restocks.md#stock_limits.

// The operationIds of setting and removing limits, recorded as their actions.
const (
	ActionSetStockLimits    = "setStockLimits"
	ActionRemoveStockLimits = "removeStockLimits"
)

var (
	// ErrLimitsBoth is returned when one figure is given without the other, or neither.
	ErrLimitsBoth = errors.New("stock: limits are both a minimum and an upper figure")
	// ErrLimitsMinimum is returned for a minimum not above zero or with more than four decimals.
	ErrLimitsMinimum = errors.New("stock: a minimum is above zero with up to four decimals")
	// ErrLimitsUpTo is returned for an upper figure not above the minimum or with more than four decimals.
	ErrLimitsUpTo = errors.New("stock: the upper figure is above the minimum with up to four decimals")
	// ErrLimitsNotIngredient is returned for a card that is not an ingredient (is_stored), nor a consumable
	// with the consumables feature (#1105).
	ErrLimitsNotIngredient = errors.New("stock: limits are set for an ingredient")
)

// Limits are the two figures of a product at a point, in its base unit with four decimals.
type Limits struct {
	Minimum string
	UpTo    string
}

// SetLimits sets or changes the limits of a product at a point. Both figures are given, in the base
// unit: the minimum above zero and the upper figure above it.
func SetLimits(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, productID pgtype.UUID,
	minimum, upTo *string, now time.Time) (Limits, error) {
	g, err := s.Can(access.PointPurchasingEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Limits{}, err
	}
	if minimum == nil || upTo == nil || strings.TrimSpace(*minimum) == "" || strings.TrimSpace(*upTo) == "" {
		return Limits{}, ErrLimitsBoth
	}
	low, ok := number(*minimum, 4, 10, true)
	if !ok {
		return Limits{}, ErrLimitsMinimum
	}
	high, ok := number(*upTo, 4, 10, true)
	if !ok || !high.GreaterThan(low) {
		return Limits{}, ErrLimitsUpTo
	}
	op := audit.Operation{Action: ActionSetStockLimits, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "product_id": productID,
			"minimum": strings.TrimSpace(*minimum), "up_to": strings.TrimSpace(*upTo)}}
	out := Limits{Minimum: low.StringFixed(4), UpTo: high.StringFixed(4)}
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := limitsCard(ctx, q, s, pointID, productID, now); err != nil {
			return err
		}
		mn, err := numeric(low, 4)
		if err != nil {
			return err
		}
		mx, err := numeric(high, 4)
		if err != nil {
			return err
		}
		after := audit.Fields{"point_id": pointID, "product_id": productID, "minimum": out.Minimum,
			"up_to": out.UpTo}
		found, err := q.LockStockLimit(ctx, db.LockStockLimitParams{PointID: pointID, ProductID: productID})
		if errors.Is(err, pgx.ErrNoRows) {
			id, err := q.InsertStockLimit(ctx, db.InsertStockLimitParams{PointID: pointID, ProductID: productID,
				Minimum: mn, UpTo: mx, Now: ts(now)})
			if err != nil {
				return fmt.Errorf("stock: set the limits: %w", err)
			}
			change.Target("stock_limits", id)
			change.Created("stock_limits", id, after)
			return nil
		}
		if err != nil {
			return fmt.Errorf("stock: find the limits: %w", err)
		}
		if err := q.UpdateStockLimit(ctx, db.UpdateStockLimitParams{ID: found.ID, Minimum: mn, UpTo: mx,
			Now: ts(now)}); err != nil {
			return fmt.Errorf("stock: change the limits: %w", err)
		}
		change.Target("stock_limits", found.ID)
		return change.Updated("stock_limits", found.ID,
			audit.Fields{"point_id": pointID, "product_id": productID, "minimum": fixed4(found.Minimum),
				"up_to": fixed4(found.UpTo)}, after)
	})
	if err != nil {
		return Limits{}, err
	}
	return out, nil
}

// RemoveLimits deletes the limits of a product at a point; a product without them is left as it is.
func RemoveLimits(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, productID pgtype.UUID,
	now time.Time) error {
	g, err := s.Can(access.PointPurchasingEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionRemoveStockLimits, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "product_id": productID}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := limitsCard(ctx, q, s, pointID, productID, now); err != nil {
			return err
		}
		found, err := q.LockStockLimit(ctx, db.LockStockLimitParams{PointID: pointID, ProductID: productID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("stock: find the limits: %w", err)
		}
		if err := q.DeleteStockLimit(ctx, found.ID); err != nil {
			return fmt.Errorf("stock: remove the limits: %w", err)
		}
		change.Target("stock_limits", found.ID)
		change.Deleted("stock_limits", found.ID, audit.Fields{"point_id": pointID, "product_id": productID,
			"minimum": fixed4(found.Minimum), "up_to": fixed4(found.UpTo)})
		return nil
	})
}

// limitsCard checks the point and the card for limits: either unknown in the organisation is not
// found, a card that is not an ingredient is refused.
func limitsCard(ctx context.Context, q *db.Queries, s *access.Subject, pointID, productID pgtype.UUID,
	now time.Time) error {
	if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
		return err
	}
	p, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: productID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("stock: find the card: %w", err)
	}
	if !stocked(ctx, p.IsStored, p.IsConsumable) {
		return ErrLimitsNotIngredient
	}
	return nil
}

// fixed4 is a stored figure with four decimals, as the audit log records it.
func fixed4(s string) string {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return s
	}
	return d.StringFixed(4)
}

// PointLimit is an ingredient of a point as the Limits screen reads it: its card, what is available in
// the base unit with four decimals (on hand less reserved, may be negative) and its limits, nil when not
// set (#1031).
type PointLimit struct {
	ProductID    pgtype.UUID
	Name         string
	CategoryName string
	BaseUnit     string
	Available    string
	Limits       *Limits
}

// PointLimits answers the shown ingredients of a point by name with what is available and their limits.
// It needs point.purchasing.view at the point. See docs/web/stock.md#limits.
func PointLimits(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID,
	now time.Time) ([]PointLimit, error) {
	if _, err := s.Can(access.PointPurchasingView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return nil, err
	}
	q := db.New(conn)
	// The point is found in the organisation; its day is not needed.
	if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
		return nil, err
	}
	cards, err := q.StockCards(ctx, db.StockCardsParams{OrgID: s.OrgID, Consumables: consumablesOn(ctx)})
	if err != nil {
		return nil, fmt.Errorf("stock: read the ingredients: %w", err)
	}
	ids := make([]pgtype.UUID, 0, len(cards))
	for _, c := range cards {
		ids = append(ids, c.ID)
	}
	onHand, err := q.OnHandOf(ctx, db.OnHandOfParams{PointID: pointID, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("stock: read what is on hand: %w", err)
	}
	have := make(map[pgtype.UUID]decimal.Decimal, len(onHand))
	for _, r := range onHand {
		d, err := parseDec(r.OnHand)
		if err != nil {
			return nil, err
		}
		have[r.ProductID] = d
	}
	reserved, err := reservedAt(ctx, q, pointID, pgtype.UUID{})
	if err != nil {
		return nil, err
	}
	limits, err := pointLimits(ctx, q, pointID)
	if err != nil {
		return nil, err
	}
	out := make([]PointLimit, 0, len(cards))
	for _, c := range cards {
		p := PointLimit{ProductID: c.ID, Name: c.Name, CategoryName: c.CategoryName, BaseUnit: c.BaseUnit,
			Available: have[c.ID].Sub(reserved[c.ID]).StringFixed(4)}
		if l, ok := limits[c.ID]; ok {
			p.Limits = &l
		}
		out = append(out, p)
	}
	return out, nil
}

// ProductLimit is a point as the block Limits on a catalogue card reads it: what is available of the product
// there in the base unit with four decimals (may be negative), its limits, nil when not set, and what is
// coming, by kind (#1232).
type ProductLimit struct {
	PointID   pgtype.UUID
	PointName string
	Available string
	Limits    *Limits
	Coming    []Coming
}

// ProductLimits answers the points not closed today where the subject holds point.stock.view, by name, with
// what is available of the product there, its limits and what is coming; none for a card not kept in stock.
// It needs org.catalog.view, as the card does. See docs/web/catalogue.md#a-card.
func ProductLimits(ctx context.Context, conn db.DBTX, s *access.Subject, productID pgtype.UUID,
	now time.Time) ([]ProductLimit, error) {
	if _, err := s.Can(access.OrgCatalogView, access.OrgResource{ID: s.OrgID}); err != nil {
		return nil, err
	}
	q := db.New(conn)
	card, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: productID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, access.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("stock: find the card: %w", err)
	}
	out := []ProductLimit{}
	if !stocked(ctx, card.IsStored, card.IsConsumable) {
		return out, nil
	}
	points, err := q.StockPoints(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the points: %w", err)
	}
	for _, p := range points {
		ok, err := holds(s, access.PointStockView, p.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if p.ClosesOn.Valid {
			day, err := today(p.Timezone, now)
			if err != nil {
				return nil, err
			}
			if !p.ClosesOn.Time.After(day) {
				continue
			}
		}
		avail, err := availableAt(ctx, q, p.ID, []pgtype.UUID{productID})
		if err != nil {
			return nil, err
		}
		limits, err := pointLimits(ctx, q, p.ID)
		if err != nil {
			return nil, err
		}
		coming, _, err := comingAt(ctx, q, p.ID)
		if err != nil {
			return nil, err
		}
		row := ProductLimit{PointID: p.ID, PointName: p.Name, Available: avail[productID].StringFixed(4),
			Coming: coming[productID]}
		if l, ok := limits[productID]; ok {
			row.Limits = &l
		}
		out = append(out, row)
	}
	return out, nil
}
