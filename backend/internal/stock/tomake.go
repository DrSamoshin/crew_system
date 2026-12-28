package stock

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// What a point has to make and the shipments offered after an order (#811, the shipments feature). The
// plan of a point with "to stock" is calculated, never entered: for a day, each product asked by the
// accepted requests with no shipment yet, less what is available — on hand less the reserve. A product
// with no recipe is missing: it has to be bought. Once an order is completed, one shipment is offered
// for each accepted request with no shipment that holds a product of the order and is needed by the
// order's day or earlier, all its lines filled from what is available; making one is createShipment,
// which reserves the goods. See docs/operations/transfers/requests.md#what-a-point-has-to-make.

// ToMakeRequest is what one request asks of a product: who asks — a point or a guest — and how much.
type ToMakeRequest struct {
	RequestID         pgtype.UUID
	Customer          string
	CustomerPointID   pgtype.UUID
	CustomerPointName string
	GuestName         string
	Quantity          string
}

// ToMakeProduct is a product of a point's plan for a day, in its base unit: what is asked in all, by
// whom, what is available, and what is left to make — asked less available, never below zero. Missing
// says it has no recipe: it is not made but bought.
type ToMakeProduct struct {
	ProductID pgtype.UUID
	Name      string
	BaseUnit  string
	Asked     string
	Available string
	ToMake    string
	Missing   bool
	Requests  []ToMakeRequest
}

// ToMake is a point's plan for a day.
type ToMake struct {
	Day      time.Time
	Products []ToMakeProduct
}

// availableAt answers what is available at a point of each product: on hand less what the open shipments
// hold.
func availableAt(ctx context.Context, q *db.Queries, pointID pgtype.UUID, products []pgtype.UUID) (map[pgtype.UUID]decimal.Decimal, error) {
	out := make(map[pgtype.UUID]decimal.Decimal, len(products))
	if len(products) == 0 {
		return out, nil
	}
	onHand, err := q.OnHandOf(ctx, db.OnHandOfParams{PointID: pointID, Ids: products})
	if err != nil {
		return nil, fmt.Errorf("stock: read what is on hand: %w", err)
	}
	for _, h := range onHand {
		v, err := parseDec(h.OnHand)
		if err != nil {
			return nil, err
		}
		out[h.ProductID] = v
	}
	reserved, err := reservedAt(ctx, q, pointID, pgtype.UUID{})
	if err != nil {
		return nil, err
	}
	for _, p := range products {
		out[p] = out[p].Sub(reserved[p])
	}
	return out, nil
}

// ReadToMake answers what a point that works to stock has to make for a day — its today when nil: each
// product asked by the accepted requests needed that day that have no shipment yet, with the requests
// it comes from, what is available and what is left to make, by name. It needs point.stock.view at the
// point; the names of the asking points come with it.
func ReadToMake(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, day *time.Time,
	now time.Time) (ToMake, error) {
	if _, err := s.Can(access.PointStockView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return ToMake{}, err
	}
	q := db.New(conn)
	on, err := ordersAt(ctx, q, s, pointID, now)
	if err != nil {
		return ToMake{}, err
	}
	if day != nil {
		on = dateOf(*day)
	}
	rows, err := q.ToMakeLines(ctx, db.ToMakeLinesParams{PointID: pointID, Day: pgtype.Date{Time: on, Valid: true}})
	if err != nil {
		return ToMake{}, fmt.Errorf("stock: read the requests to make: %w", err)
	}
	out := ToMake{Day: on, Products: []ToMakeProduct{}}
	asked := []decimal.Decimal{}
	products := []pgtype.UUID{}
	for _, r := range rows {
		quantity, err := parseDec(r.Quantity)
		if err != nil {
			return ToMake{}, err
		}
		if n := len(out.Products); n == 0 || out.Products[n-1].ProductID != r.ProductID {
			out.Products = append(out.Products, ToMakeProduct{ProductID: r.ProductID, Name: r.Name,
				BaseUnit: r.BaseUnit, Missing: !r.HasRecipe, Requests: []ToMakeRequest{}})
			asked = append(asked, decimal.Zero)
			products = append(products, r.ProductID)
		}
		i := len(out.Products) - 1
		asked[i] = asked[i].Add(quantity)
		out.Products[i].Requests = append(out.Products[i].Requests, ToMakeRequest{RequestID: r.RequestID,
			Customer: r.Customer, CustomerPointID: r.CustomerPointID, CustomerPointName: r.CustomerPointName,
			GuestName: r.GuestName, Quantity: quantity.StringFixed(4)})
	}
	available, err := availableAt(ctx, q, pointID, products)
	if err != nil {
		return ToMake{}, err
	}
	for i := range out.Products {
		a := available[out.Products[i].ProductID]
		left := asked[i].Sub(a)
		if left.IsNegative() {
			left = decimal.Zero
		}
		out.Products[i].Asked = asked[i].StringFixed(4)
		out.Products[i].Available = a.StringFixed(4)
		out.Products[i].ToMake = left.StringFixed(4)
	}
	return out, nil
}
