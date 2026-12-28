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

// OfferedLine is a line of an offered shipment, in the base unit: what the request asked and what is
// offered — filled as far as it is available, zero when nothing is; for a guest the external price kept on the request's line.
type OfferedLine struct {
	ProductID pgtype.UUID
	Name      string
	BaseUnit  string
	Asked     string
	Quantity  string
	UnitPrice string
}

// OfferedShipment is a shipment offered once an order is completed: the request it is made from, the day
// it is needed, and to whom — a point, or a guest as a delivery, its name, telephone, address, delivery
// price and the way it was paid copied from the request — with its lines.
type OfferedShipment struct {
	RequestID         pgtype.UUID
	NeededOn          time.Time
	Customer          string
	CustomerPointID   pgtype.UUID
	CustomerPointName string
	GuestName         string
	GuestPhone        string
	GuestAddress      string
	DeliveryPrice     string
	PaymentMethod     string
	Comment           string
	Lines             []OfferedLine
}

// OfferShipments answers the shipments offered once an order of the point is completed: one for each
// accepted request asked of it with no shipment that holds a product of the order and is needed by the
// order's day or earlier. All of a request's lines are filled from what is available now, those the
// order did not make included; when goods are short the request needed earlier is filled first, and of
// two for one day the one accepted earlier. Every request and every line is offered, a line with nothing
// left available at zero: which to make, and with what, is chosen when they are made. Nothing is written:
// making them is createShipment. It needs point.stock.edit at the point.
func OfferShipments(ctx context.Context, conn db.DBTX, s *access.Subject, o Order) ([]OfferedShipment, error) {
	if _, err := s.Can(access.PointStockEdit, access.PointResource{ID: o.PointID, OrgID: s.OrgID}); err != nil {
		return nil, err
	}
	out := []OfferedShipment{}
	if o.Status != OrderCompleted || len(o.Lines) == 0 {
		return out, nil
	}
	q := db.New(conn)
	made := make([]pgtype.UUID, 0, len(o.Lines))
	for _, l := range o.Lines {
		made = append(made, l.ProductID)
	}
	requests, err := q.WaitingRequests(ctx, db.WaitingRequestsParams{PointID: o.PointID,
		Day: pgtype.Date{Time: o.Day, Valid: true}, Products: made})
	if err != nil {
		return nil, fmt.Errorf("stock: read the requests waiting: %w", err)
	}
	if len(requests) == 0 {
		return out, nil
	}
	ids := make([]pgtype.UUID, 0, len(requests))
	for _, r := range requests {
		ids = append(ids, r.ID)
	}
	lines, err := q.WaitingRequestLines(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("stock: read the requests' lines: %w", err)
	}
	byRequest := map[pgtype.UUID][]db.WaitingRequestLinesRow{}
	products := []pgtype.UUID{}
	seen := map[pgtype.UUID]bool{}
	for _, l := range lines {
		byRequest[l.RequestID] = append(byRequest[l.RequestID], l)
		if !seen[l.ProductID] {
			seen[l.ProductID] = true
			products = append(products, l.ProductID)
		}
	}
	available, err := availableAt(ctx, q, o.PointID, products)
	if err != nil {
		return nil, err
	}
	for _, r := range requests {
		offer := OfferedShipment{RequestID: r.ID, NeededOn: r.NeededOn.Time, Customer: r.Customer,
			CustomerPointID: r.CustomerPointID, CustomerPointName: r.CustomerPointName, Comment: r.Comment,
			Lines: []OfferedLine{}}
		if r.Customer == "guest" {
			offer.GuestName, offer.GuestPhone, offer.GuestAddress = r.GuestName, r.GuestPhone, r.GuestAddress
			offer.DeliveryPrice, offer.PaymentMethod = r.DeliveryPrice, r.PaymentMethod
		}
		for _, l := range byRequest[r.ID] {
			asked, err := parseDec(l.Quantity)
			if err != nil {
				return nil, err
			}
			give := decimal.Min(asked, available[l.ProductID])
			if give.IsNegative() {
				give = decimal.Zero
			}
			available[l.ProductID] = available[l.ProductID].Sub(give)
			line := OfferedLine{ProductID: l.ProductID, Name: l.Name, BaseUnit: l.BaseUnit,
				Asked: asked.StringFixed(4), Quantity: give.StringFixed(4)}
			if r.Customer == "guest" {
				line.UnitPrice = l.UnitPrice
			}
			offer.Lines = append(offer.Lines, line)
		}
		out = append(out, offer)
	}
	return out, nil
}
