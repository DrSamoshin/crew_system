package stock

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What is coming and what is offered (#1025, the restocking feature): beside what is low, what is already
// on its way — asked and not decided, asked from a point, ordered less what came by it — and what a restock
// request is offered: a product whose available and coming together are below its minimum, with what is
// missing up to the upper figure. Both are calculated when read and stored nowhere. See
// docs/operations/supply/restocking.md#low.

// The kinds of what is coming.
const (
	ComingAsked   = "asked"
	ComingPoint   = "point"
	ComingOrdered = "ordered"
)

// Coming is what is coming of a product by one kind: asked and not decided, requested from a point (named),
// or ordered and not come yet; in the base unit with four decimals.
type Coming struct {
	Kind      string
	PointName string
	Quantity  string
}

type comingKey struct{}

// WithComing marks a request made while the restocking feature is on: the balances carry what is coming
// (#1025). Without it they are read as before.
func WithComing(ctx context.Context) context.Context {
	return context.WithValue(ctx, comingKey{}, true)
}

func comingShown(ctx context.Context) bool {
	on, _ := ctx.Value(comingKey{}).(bool)
	return on
}

// comingAt reads what is coming to a point, by product: by kind — asked, then each point in name order,
// then ordered — and in total.
func comingAt(ctx context.Context, q *db.Queries, pointID pgtype.UUID) (map[pgtype.UUID][]Coming,
	map[pgtype.UUID]decimal.Decimal, error) {
	rows, err := q.ComingAtPoint(ctx, pointID)
	if err != nil {
		return nil, nil, fmt.Errorf("stock: read what is coming: %w", err)
	}
	type key struct {
		product pgtype.UUID
		kind    string
		point   string
	}
	sums := map[key]decimal.Decimal{}
	total := map[pgtype.UUID]decimal.Decimal{}
	for _, r := range rows {
		n, err := parseDec(r.Quantity)
		if err != nil {
			return nil, nil, err
		}
		if !n.IsPositive() {
			continue // an ordered line that came in full, or more
		}
		k := key{product: r.ProductID}
		switch r.Status {
		case RestockWaiting:
			k.kind = ComingAsked
		case RestockRequested:
			k.kind, k.point = ComingPoint, r.PointName
		case RestockOrdered:
			k.kind = ComingOrdered
		default:
			continue
		}
		sums[k] = sums[k].Add(n)
		total[r.ProductID] = total[r.ProductID].Add(n)
	}
	rank := map[string]int{ComingAsked: 0, ComingPoint: 1, ComingOrdered: 2}
	keys := make([]key, 0, len(sums))
	for k := range sums {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool {
		if rank[keys[a].kind] != rank[keys[b].kind] {
			return rank[keys[a].kind] < rank[keys[b].kind]
		}
		return keys[a].point < keys[b].point
	})
	out := map[pgtype.UUID][]Coming{}
	for _, k := range keys {
		out[k.product] = append(out[k.product], Coming{Kind: k.kind, PointName: k.point,
			Quantity: sums[k].StringFixed(4)})
	}
	return out, total, nil
}

// Offered is a product a restock request is offered: its card, what is available, what is coming and its
// limits, and the quantity missing up to the upper figure — whole pieces for a card in pieces — all in the
// base unit with four decimals.
type Offered struct {
	Card      StockCard
	Available string
	Coming    string
	Limits    Limits
	Quantity  string
}

// RestockOffer answers what a restock request of a point is offered: each product with limits whose
// available and coming together are below its minimum, with up to − available − coming, by name. It needs
// point.stock.view at the point. See docs/operations/supply/restocking.md#low.
func RestockOffer(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID,
	now time.Time) ([]Offered, error) {
	q := db.New(conn)
	if _, err := readable(ctx, q, s, pointID, now); err != nil {
		return nil, err
	}
	limits, err := pointLimits(ctx, q, pointID)
	if err != nil {
		return nil, err
	}
	if len(limits) == 0 {
		return []Offered{}, nil
	}
	ids := make([]pgtype.UUID, 0, len(limits))
	for id := range limits {
		ids = append(ids, id)
	}
	onHand, err := q.OnHandOf(ctx, db.OnHandOfParams{PointID: pointID, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("stock: read what is on hand: %w", err)
	}
	have := map[pgtype.UUID]decimal.Decimal{}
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
	_, coming, err := comingAt(ctx, q, pointID)
	if err != nil {
		return nil, err
	}
	out := []Offered{}
	for id, l := range limits {
		minimum, err := parseDec(l.Minimum)
		if err != nil {
			return nil, err
		}
		upTo, err := parseDec(l.UpTo)
		if err != nil {
			return nil, err
		}
		available := have[id].Sub(reserved[id])
		if !available.Add(coming[id]).LessThan(minimum) {
			continue
		}
		c, err := q.StockProductCard(ctx, db.StockProductCardParams{OrgID: s.OrgID, ID: id})
		if err != nil {
			return nil, fmt.Errorf("stock: find the card: %w", err)
		}
		missing := upTo.Sub(available).Sub(coming[id])
		if c.BaseUnit == "pcs" {
			missing = missing.Ceil()
		}
		out = append(out, Offered{Card: StockCard{ID: c.ID, Name: c.Name, CategoryName: c.CategoryName,
			BaseUnit: c.BaseUnit, Hidden: c.Hidden.Bool}, Available: available.StringFixed(4),
			Coming: coming[id].StringFixed(4), Limits: l, Quantity: missing.StringFixed(4)})
	}
	sort.Slice(out, func(a, b int) bool {
		na, nb := strings.ToLower(out[a].Card.Name), strings.ToLower(out[b].Card.Name)
		if na != nb {
			return na < nb
		}
		return string(out[a].Card.ID.Bytes[:]) < string(out[b].Card.ID.Bytes[:])
	})
	return out, nil
}
