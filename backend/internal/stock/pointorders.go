package stock

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Orders for other points in Sales (#1367): whatever a point does for somebody else is the right sales, for a guest and
// for another point, so reading, writing, changing, completing, cancelling, refunding and shipping again an order for a
// point need point.sales at the point; point.stock alone gives neither. An order to stock stays with point.stock.
// Without the sales feature both are point.stock, as before. They stand in Sales beside the orders of guests: in
// progress while open, and on the day they were completed or cancelled. See
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue and docs/web/sales.md.

// SaleTypePoint is the filter of a day in Sales that leaves the orders for other points only.
const SaleTypePoint = "point"

// shipView and shipEdit are the rights an order to ship is read and written with.
func shipView(ctx context.Context) access.Right {
	if salesOn(ctx) {
		return access.PointSalesView
	}
	return access.PointStockView
}

func shipEdit(ctx context.Context) access.Right {
	if salesOn(ctx) {
		return access.PointSalesEdit
	}
	return access.PointStockEdit
}

// orderView says which orders of a point the subject reads: those to stock, and those to ship.
type orderView struct {
	toStock, toShip bool
}

func (v orderView) sees(kind string) bool {
	if kind == OrderTypeShipment {
		return v.toShip
	}
	return v.toStock
}

// orderViews checks both rights at the point; whoever reads neither kind is not found.
func orderViews(ctx context.Context, s *access.Subject, pointID pgtype.UUID) (orderView, error) {
	var out orderView
	var err error
	if out.toStock, err = holds(s, access.PointStockView, pointID); err != nil {
		return orderView{}, err
	}
	if out.toShip, err = holds(s, shipView(ctx), pointID); err != nil {
		return orderView{}, err
	}
	if !out.toStock && !out.toShip {
		return orderView{}, access.ErrNotFound
	}
	return out, nil
}

// allowOrder refuses an order of a type the subject may not write: with sales one to ship needs point.sales.edit, one
// to stock point.stock.edit. Which right is used is known only once the order is found, so it is here that the record
// learns whether that right came from a platform role.
func (r requestAccess) allowOrder(ctx context.Context, change *audit.Change, kind string) error {
	grant, err := r.stockGrant, r.stockErr
	if salesOn(ctx) && kind == OrderTypeShipment {
		grant, err = r.salesGrant, r.salesErr
	}
	if err == nil && grant.ViaPlatformRole {
		change.ViaPlatformRole()
	}
	return err
}

// ShippedLine is a product of an order's shipment, in the base unit: how much was sent and, once it was received, how
// much came; empty before that.
type ShippedLine struct {
	ProductID pgtype.UUID
	Name      string
	BaseUnit  string
	Sent      string
	Came      string
}

// shippedOf answers what a shipment carries.
func shippedOf(ctx context.Context, q *db.Queries, shipmentID pgtype.UUID) ([]ShippedLine, error) {
	rows, err := q.ShipmentLines(ctx, []pgtype.UUID{shipmentID})
	if err != nil {
		return nil, fmt.Errorf("stock: read the shipment's lines: %w", err)
	}
	out := make([]ShippedLine, 0, len(rows))
	for _, r := range rows {
		sent, err := parseDec(r.Quantity)
		if err != nil {
			return nil, err
		}
		line := ShippedLine{ProductID: r.ProductID, Name: r.Name, BaseUnit: r.BaseUnit, Sent: sent.StringFixed(4)}
		if r.AcceptedQuantity != "" {
			came, err := parseDec(r.AcceptedQuantity)
			if err != nil {
				return nil, err
			}
			line.Came = came.StringFixed(4)
		}
		out = append(out, line)
	}
	return out, nil
}

// readPointOrders reads the orders to ship given, in their order.
func readPointOrders(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID, ids []pgtype.UUID,
	today time.Time) ([]Order, error) {
	out := make([]Order, 0, len(ids))
	for _, id := range ids {
		o, err := readShipmentOrder(ctx, q, s, pointID, id, today)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

// PointOrdersInProgress answers the open orders of the point for other points, the oldest first, each as ReadOrder
// answers it. It needs point.sales.view. See docs/web/sales.md#in-progress.
func PointOrdersInProgress(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID,
	now time.Time) ([]Order, error) {
	q := db.New(conn)
	today, err := salesAt(ctx, q, s, access.PointSalesView, pointID, now)
	if err != nil {
		return nil, err
	}
	ids, err := q.PointOrdersInProgress(ctx, pointID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the orders for other points: %w", err)
	}
	return readPointOrders(ctx, q, s, pointID, ids, today)
}

// pointOrdersOfDay answers the orders for other points completed on the day, and those cancelled while open on it, the
// latest first.
func pointOrdersOfDay(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID, day time.Time,
	number pgtype.Int4, today time.Time) ([]Order, error) {
	ids, err := q.PointOrdersOfDay(ctx, db.PointOrdersOfDayParams{PointID: pointID,
		Day: pgtype.Date{Time: day, Valid: true}, Number: number})
	if err != nil {
		return nil, fmt.Errorf("stock: read the day's orders for other points: %w", err)
	}
	return readPointOrders(ctx, q, s, pointID, ids, today)
}

// ForPointProduct is a product an order for another point may hold: one kept in stock, with its category and how much
// is available at the point, in the base unit.
type ForPointProduct struct {
	ID           pgtype.UUID
	Name         string
	BaseUnit     string
	CategoryID   pgtype.UUID
	CategoryName string
	Available    string
}

// ForPoint is what an order for another point is written from: the other open points of the organisation, and the
// products.
type ForPoint struct {
	Points   []NamedPoint
	Products []ForPointProduct
}

// ReadForPoint answers what an order of the point for another point is written from: the other points of the
// organisation that are open, by name, and its shown products kept in stock, by name, with how much of each is available
// here. It needs point.sales.edit and neither point.stock.view nor points.view, and shows no other balances: not what
// is on hand nor what is reserved. See docs/web/sales.md#new-order.
func ReadForPoint(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID,
	now time.Time) (ForPoint, error) {
	q := db.New(conn)
	if _, err := salesAt(ctx, q, s, access.PointSalesEdit, pointID, now); err != nil {
		return ForPoint{}, err
	}
	points, err := q.StockPoints(ctx, s.OrgID)
	if err != nil {
		return ForPoint{}, fmt.Errorf("stock: read the points: %w", err)
	}
	out := ForPoint{Points: []NamedPoint{}, Products: []ForPointProduct{}}
	for _, p := range points {
		if p.ID == pointID {
			continue
		}
		if p.ClosesOn.Valid {
			day, err := today(p.Timezone, now)
			if err != nil {
				return ForPoint{}, err
			}
			if !p.ClosesOn.Time.After(day) {
				continue
			}
		}
		out.Points = append(out.Points, NamedPoint{ID: p.ID, Name: p.Name, Shipment: p.OrdersShipment})
	}
	cards, err := q.StockCards(ctx, db.StockCardsParams{OrgID: s.OrgID, Consumables: consumablesOn(ctx)})
	if err != nil {
		return ForPoint{}, fmt.Errorf("stock: read the cards: %w", err)
	}
	ids := make([]pgtype.UUID, 0, len(cards))
	for _, c := range cards {
		ids = append(ids, c.ID)
	}
	avail, err := available(ctx, q, pointID, pgtype.UUID{}, ids)
	if err != nil {
		return ForPoint{}, err
	}
	for _, c := range cards {
		out.Products = append(out.Products, ForPointProduct{ID: c.ID, Name: c.Name, BaseUnit: c.BaseUnit,
			CategoryID: c.CategoryID, CategoryName: c.CategoryName, Available: avail[c.ID].StringFixed(4)})
	}
	return out, nil
}
