package catalogue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What goes with a product, the consumables feature (#1106): a card with the mark Product says, for each
// type of order, which consumables go with it and how many. See
// docs/operations/catalog/consumables.md#what-goes-with-a-product-is-said-on-its-card.

// ActionSaveConsumables is the operationId of saving what goes with a product, recorded as its action.
const ActionSaveConsumables = "saveProductConsumables"

// The types of order a consumable goes with a product for.
const (
	OrderOnSite   = "on_site"
	OrderTakeaway = "takeaway"
	OrderDelivery = "delivery"
	OrderToStock  = "to_stock"
)

var (
	// ErrConsumablesNotProduct is returned for saving consumables on a card without the Product mark.
	ErrConsumablesNotProduct = errors.New("catalogue: only a product has consumables")
	// ErrConsumablesOrderType is returned for a type of order other than on site, takeaway, delivery and to
	// stock.
	ErrConsumablesOrderType = errors.New("catalogue: a consumable goes with on site, takeaway, delivery or to stock")
	// ErrConsumablesQuantity is returned for a quantity that is not above zero with up to four decimals.
	ErrConsumablesQuantity = errors.New("catalogue: a consumable's quantity is above zero with up to four decimals")
	// ErrConsumablesTwice is returned for one consumable on two lines of one type of order.
	ErrConsumablesTwice = errors.New("catalogue: a consumable is on two lines of one type of order")
	// ErrConsumablesNotConsumable is returned for a line whose card is not a consumable of the organisation.
	ErrConsumablesNotConsumable = errors.New("catalogue: a line's card is not a consumable of the organisation")
)

// ConsumableLine is a consumable that goes with a product for a type of order, in its base unit.
type ConsumableLine struct {
	OrderType      string
	ConsumableID   pgtype.UUID
	ConsumableName string
	BaseUnit       string
	Quantity       string
}

// ConsumableLineDraft is a line as it is saved: the quantity in the consumable's base unit.
type ConsumableLineDraft struct {
	OrderType    string
	ConsumableID pgtype.UUID
	Quantity     string
}

func consumableLines(ctx context.Context, q *db.Queries, id pgtype.UUID) ([]ConsumableLine, error) {
	rows, err := q.ProductConsumableLines(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("catalogue: read the consumables: %w", err)
	}
	out := make([]ConsumableLine, 0, len(rows))
	for _, r := range rows {
		out = append(out, ConsumableLine{OrderType: r.OrderType, ConsumableID: r.ConsumableID,
			ConsumableName: r.ConsumableName, BaseUnit: r.ConsumableBaseUnit, Quantity: r.Quantity})
	}
	return out, nil
}

// ReadConsumables answers what goes with a card, by type of order and the consumable's name: none for a
// card without the Product mark, whatever it once had. It needs org.catalog.view.
func ReadConsumables(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID) ([]ConsumableLine, error) {
	if err := canRead(s); err != nil {
		return nil, err
	}
	q := db.New(conn)
	product, err := q.CardIsProduct(ctx, db.CardIsProductParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, access.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("catalogue: find the card: %w", err)
	}
	if !product {
		return []ConsumableLine{}, nil
	}
	return consumableLines(ctx, q, id)
}

// SaveConsumables saves what goes with a product whole: for each type of order, which consumables and how
// many, each in its base unit and above zero. Only a card with the Product mark has them, and only a
// consumable of the organisation goes with it; with no lines it has none. A change applies from now: an
// open order takes what the card says when it is completed, so nothing is copied onto it. It needs
// org.catalog.edit and is recorded.
func SaveConsumables(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID,
	lines []ConsumableLineDraft, now time.Time) ([]ConsumableLine, error) {
	g, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return nil, err
	}
	type checked struct {
		orderType  string
		consumable pgtype.UUID
		quantity   decimal.Decimal
	}
	out := make([]checked, 0, len(lines))
	seen := map[string]bool{}
	ids := make([]pgtype.UUID, 0, len(lines))
	requested := make([]map[string]any, 0, len(lines))
	for _, l := range lines {
		switch l.OrderType {
		case OrderOnSite, OrderTakeaway, OrderDelivery, OrderToStock:
		default:
			return nil, ErrConsumablesOrderType
		}
		n, ok := amount(l.Quantity, 4, 10, true)
		if !ok {
			return nil, ErrConsumablesQuantity
		}
		key := l.OrderType + "/" + uuidString(l.ConsumableID)
		if seen[key] {
			return nil, ErrConsumablesTwice
		}
		seen[key] = true
		ids = append(ids, l.ConsumableID)
		out = append(out, checked{orderType: l.OrderType, consumable: l.ConsumableID, quantity: n})
		requested = append(requested, map[string]any{"order_type": l.OrderType, "consumable_id": l.ConsumableID,
			"quantity": l.Quantity})
	}
	op := audit.Operation{Action: ActionSaveConsumables, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"product_id": id, "lines": requested}}
	var saved []ConsumableLine
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		// The organisation's lock, as a card's marks change under it: a consumable cannot lose its mark
		// while it is put on a product.
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		card, err := lockProduct(ctx, q, s, id)
		if err != nil {
			return err
		}
		if !card.IsSold && len(out) > 0 {
			return ErrConsumablesNotProduct
		}
		cards, err := q.ConsumableCards(ctx, db.ConsumableCardsParams{OrgID: s.OrgID, Ids: ids})
		if err != nil {
			return fmt.Errorf("catalogue: find the consumables: %w", err)
		}
		consumable := make(map[pgtype.UUID]bool, len(cards))
		for _, c := range cards {
			consumable[c.ID] = c.IsConsumable
		}
		for _, l := range out {
			if !consumable[l.consumable] {
				return ErrConsumablesNotConsumable
			}
		}
		old, err := q.ProductConsumableLines(ctx, id)
		if err != nil {
			return fmt.Errorf("catalogue: read the consumables: %w", err)
		}
		if err := q.DeleteProductConsumables(ctx, id); err != nil {
			return fmt.Errorf("catalogue: remove the consumables: %w", err)
		}
		change.Target("products", id)
		for _, o := range old {
			change.Deleted("product_consumables", o.ID, audit.Fields{"product_id": id, "order_type": o.OrderType,
				"consumable_id": o.ConsumableID, "quantity": o.Quantity})
		}
		for _, l := range out {
			n, err := numeric(l.quantity, 4)
			if err != nil {
				return err
			}
			lineID, err := q.InsertProductConsumable(ctx, db.InsertProductConsumableParams{ProductID: id,
				OrderType: l.orderType, ConsumableID: l.consumable, Quantity: n, Now: ts(now)})
			if err != nil {
				return fmt.Errorf("catalogue: add a consumable: %w", err)
			}
			change.Created("product_consumables", lineID, audit.Fields{"product_id": id, "order_type": l.orderType,
				"consumable_id": l.consumable, "quantity": l.quantity.StringFixed(4)})
		}
		saved, err = consumableLines(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}
