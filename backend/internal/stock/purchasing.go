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

// What Purchasing reads (#1026, the restocking feature), over every point where the reader holds
// point.purchasing.view, or the one a filter names: to decide — the waiting lines, the same product under
// one name with its sum, each line with what is available at its point and its limits, and beside the
// product what is available at the points that ship —; coming — ordered and requested lines that have not
// come —; and done — received and declined lines. No price is in any of it. See docs/web/stock.md#purchasing
// and docs/operations/supply/restocking.md#deciding.

// PurchasingLine is a restock line as Purchasing reads it: its point, product, what was asked and decided
// (or, coming, what has not come yet), in the base unit with four decimals, its status, who asked and when,
// when it was decided, the point a requested line was requested from, and the reason.
type PurchasingLine struct {
	ID               pgtype.UUID
	PointID          pgtype.UUID
	PointName        string
	ProductID        pgtype.UUID
	ProductName      string
	CategoryName     string
	BaseUnit         string
	Quantity         string
	DecidedQuantity  string
	Status           string
	Reason           string
	AskedByName      string
	AskedAt          time.Time
	DecidedAt        *time.Time
	RequestPointName string
	// RequestStatus, OrderStatus and ShipmentStatus say how far a requested line's request has got; empty for
	// any other line, and the last two while there is none.
	RequestStatus  string
	OrderStatus    string
	ShipmentStatus string
	// Available and Limits are, to decide, what is available at the line's point and its limits there.
	Available string
	Limits    *Limits
}

// PointAvailable is what is available of a product at a point that ships.
type PointAvailable struct {
	PointID   pgtype.UUID
	PointName string
	Available string
}

// ToDecide is a product with waiting lines: the sum asked, its lines, and what is available at the points
// that ship.
type ToDecide struct {
	ProductID    pgtype.UUID
	Name         string
	CategoryName string
	BaseUnit     string
	Sum          string
	Lines        []PurchasingLine
	Shipping     []PointAvailable
}

// purchasingPoints answers the points of the organisation where the subject holds purchasing.view, by name,
// or only the one named; a named point outside them, or unknown, is not found.
func purchasingPoints(ctx context.Context, q *db.Queries, s *access.Subject, only pgtype.UUID) ([]db.StockPointsRow,
	[]db.StockPointsRow, error) {
	rows, err := q.StockPoints(ctx, s.OrgID)
	if err != nil {
		return nil, nil, fmt.Errorf("stock: read the points: %w", err)
	}
	var held []db.StockPointsRow
	for _, p := range rows {
		ok, err := holds(s, access.PointPurchasingView, p.ID)
		if err != nil {
			return nil, nil, err
		}
		if ok && (!only.Valid || p.ID == only) {
			held = append(held, p)
		}
	}
	if only.Valid && len(held) == 0 {
		return nil, nil, access.ErrNotFound
	}
	return held, rows, nil
}

// availableAt is what is available of each product at a point: on hand less reserved, not held at zero.
func availableAt(ctx context.Context, q *db.Queries, pointID pgtype.UUID,
	products []pgtype.UUID) (map[pgtype.UUID]decimal.Decimal, error) {
	rows, err := q.OnHandOf(ctx, db.OnHandOfParams{PointID: pointID, Ids: products})
	if err != nil {
		return nil, fmt.Errorf("stock: read what is on hand: %w", err)
	}
	reserved, err := reservedAt(ctx, q, pointID, pgtype.UUID{})
	if err != nil {
		return nil, err
	}
	out := make(map[pgtype.UUID]decimal.Decimal, len(products))
	for _, p := range products {
		out[p] = reserved[p].Neg()
	}
	for _, r := range rows {
		n, err := parseDec(r.OnHand)
		if err != nil {
			return nil, err
		}
		out[r.ProductID] = out[r.ProductID].Add(n)
	}
	return out, nil
}

func purchasingLine(r db.PurchasingLinesRow) PurchasingLine {
	l := PurchasingLine{ID: r.ID, PointID: r.PointID, PointName: r.PointName, ProductID: r.ProductID,
		ProductName: r.ProductName, CategoryName: r.CategoryName, BaseUnit: r.BaseUnit, Quantity: fixed4(r.Quantity),
		Status: r.Status, Reason: r.Reason, AskedByName: r.AskedByName, AskedAt: r.CreatedAt.Time,
		RequestPointName: r.RequestPointName, RequestStatus: r.RequestStatus, OrderStatus: r.OrderStatus,
		ShipmentStatus: r.ShipmentStatus}
	if r.DecidedQuantity != "" {
		l.DecidedQuantity = fixed4(r.DecidedQuantity)
	}
	if r.DecidedAt.Valid {
		at := r.DecidedAt.Time
		l.DecidedAt = &at
	}
	return l
}

func purchasingRows(ctx context.Context, q *db.Queries, points []db.StockPointsRow,
	statuses ...string) ([]db.PurchasingLinesRow, error) {
	if len(points) == 0 {
		return nil, nil
	}
	ids := make([]pgtype.UUID, 0, len(points))
	for _, p := range points {
		ids = append(ids, p.ID)
	}
	rows, err := q.PurchasingLines(ctx, db.PurchasingLinesParams{PointIds: ids, Statuses: statuses})
	if err != nil {
		return nil, fmt.Errorf("stock: read the restock lines: %w", err)
	}
	return rows, nil
}

// PurchasingToDecide answers the waiting lines of the points where the subject holds purchasing.view, or of
// the one named, grouped by product by name with the sum asked; each line with what is available at its
// point and its limits there; beside each product what is available at the organisation's points that ship
// and are not closed by today, as the stock directory offers them to be asked.
func PurchasingToDecide(ctx context.Context, conn db.DBTX, s *access.Subject, only pgtype.UUID,
	now time.Time) ([]ToDecide, error) {
	q := db.New(conn)
	held, all, err := purchasingPoints(ctx, q, s, only)
	if err != nil {
		return nil, err
	}
	rows, err := purchasingRows(ctx, q, held, RestockWaiting)
	if err != nil {
		return nil, err
	}
	byProduct := map[pgtype.UUID]*ToDecide{}
	var products []pgtype.UUID
	atPoint := map[pgtype.UUID][]pgtype.UUID{}
	for _, r := range rows {
		d, ok := byProduct[r.ProductID]
		if !ok {
			d = &ToDecide{ProductID: r.ProductID, Name: r.ProductName, CategoryName: r.CategoryName, BaseUnit: r.BaseUnit}
			byProduct[r.ProductID] = d
			products = append(products, r.ProductID)
		}
		d.Lines = append(d.Lines, purchasingLine(r))
		atPoint[r.PointID] = append(atPoint[r.PointID], r.ProductID)
	}
	if len(products) == 0 {
		return []ToDecide{}, nil
	}
	// What is available and the limits at each asking point.
	for pointID, ids := range atPoint {
		avail, err := availableAt(ctx, q, pointID, ids)
		if err != nil {
			return nil, err
		}
		limits, err := pointLimits(ctx, q, pointID)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			for i := range byProduct[id].Lines {
				l := &byProduct[id].Lines[i]
				if l.PointID != pointID {
					continue
				}
				l.Available = avail[id].StringFixed(4)
				if lim, ok := limits[id]; ok {
					l.Limits = &lim
				}
			}
		}
	}
	// What is available at the points that ship.
	for _, p := range all {
		if !p.OrdersShipment {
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
		avail, err := availableAt(ctx, q, p.ID, products)
		if err != nil {
			return nil, err
		}
		for _, id := range products {
			byProduct[id].Shipping = append(byProduct[id].Shipping, PointAvailable{PointID: p.ID, PointName: p.Name,
				Available: avail[id].StringFixed(4)})
		}
	}
	out := make([]ToDecide, 0, len(products))
	for _, id := range products {
		d := byProduct[id]
		sum := decimal.Zero
		for _, l := range d.Lines {
			n, err := parseDec(l.Quantity)
			if err != nil {
				return nil, err
			}
			sum = sum.Add(n)
		}
		d.Sum = sum.StringFixed(4)
		out = append(out, *d)
	}
	sort.SliceStable(out, func(a, b int) bool {
		return strings.ToLower(out[a].Name) < strings.ToLower(out[b].Name)
	})
	return out, nil
}

// PurchasingComing answers the ordered and requested lines of the points where the subject holds
// purchasing.view, or of the one named, that have not come: an ordered line with what has not come by it,
// a requested one with what was requested and how far its request has got; by point by name, the line
// changed last first.
func PurchasingComing(ctx context.Context, conn db.DBTX, s *access.Subject, only pgtype.UUID) ([]PurchasingLine, error) {
	q := db.New(conn)
	held, _, err := purchasingPoints(ctx, q, s, only)
	if err != nil {
		return nil, err
	}
	rows, err := purchasingRows(ctx, q, held, RestockOrdered, RestockRequested)
	if err != nil {
		return nil, err
	}
	out := []PurchasingLine{}
	for _, r := range rows {
		l := purchasingLine(r)
		if r.Status == RestockOrdered {
			decided, err := parseDec(r.DecidedQuantity)
			if err != nil {
				return nil, err
			}
			came, err := parseDec(r.Came)
			if err != nil {
				return nil, err
			}
			left := decided.Sub(came)
			if !left.IsPositive() {
				continue
			}
			l.Quantity = left.StringFixed(4)
		} else {
			l.Quantity = l.DecidedQuantity
		}
		out = append(out, l)
	}
	sort.SliceStable(out, func(a, b int) bool {
		na, nb := strings.ToLower(out[a].PointName), strings.ToLower(out[b].PointName)
		if na != nb {
			return na < nb
		}
		return string(out[a].PointID.Bytes[:]) < string(out[b].PointID.Bytes[:])
	})
	return out, nil
}

// PurchasingDone answers the received and declined lines of the points where the subject holds
// purchasing.view, or of the one named, the latest first.
func PurchasingDone(ctx context.Context, conn db.DBTX, s *access.Subject, only pgtype.UUID) ([]PurchasingLine, error) {
	q := db.New(conn)
	held, _, err := purchasingPoints(ctx, q, s, only)
	if err != nil {
		return nil, err
	}
	rows, err := purchasingRows(ctx, q, held, RestockReceived, RestockDeclined)
	if err != nil {
		return nil, err
	}
	out := make([]PurchasingLine, 0, len(rows))
	for _, r := range rows {
		out = append(out, purchasingLine(r))
	}
	return out, nil
}
