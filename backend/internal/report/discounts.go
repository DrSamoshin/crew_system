package report

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// The discounts of a month by name (#1314, the month_economics feature): what the line Discounts of the profit is
// made of, counted from the same orders. See docs/operations/discounts/bearers.md and
// docs/web/economics.md#discounts.

// DiscountFigures are in how many orders a discount was given, on how many pieces, and what it took off, positive.
// The total adds the discounts up, so an order with two different ones counts for each.
type DiscountFigures struct {
	Orders         int
	Pieces, Amount decimal.Decimal
}

func (f DiscountFigures) plus(g DiscountFigures) DiscountFigures {
	return DiscountFigures{Orders: f.Orders + g.Orders, Pieces: f.Pieces.Add(g.Pieces), Amount: f.Amount.Add(g.Amount)}
}

// Discount is a discount under the name it had in the orders.
type Discount struct {
	Name string
	DiscountFigures
}

// PointDiscounts is what discounts took off at a point, and its sales at full price.
type PointDiscounts struct {
	ID                pgtype.UUID
	Name              string
	FullPrice, Amount decimal.Decimal
}

// Discounts are the discounts of a month, the largest amount first; Points is nil for a point.
type Discounts struct {
	FullPrice decimal.Decimal
	List      []Discount
	Total     DiscountFigures
	Points    []PointDiscounts
}

// ReadDiscounts reads the discounts of a month: of the organisation, which needs org.costs.view, or of a point the
// reader's costs.view reaches. Anything else is not found.
func ReadDiscounts(ctx context.Context, conn db.DBTX, s *access.Subject, point *pgtype.UUID, year int,
	month time.Month) (Discounts, error) {
	reach, err := reachOf(s)
	if err != nil {
		return Discounts{}, err
	}
	if point == nil && !reach.org {
		return Discounts{}, access.ErrNotFound
	}
	points, names, err := payroll.OrgPoints(ctx, conn, s.OrgID)
	if err != nil {
		return Discounts{}, err
	}
	asked := ""
	if point != nil {
		asked = payroll.IDOf(*point)
		if _, ours := names[asked]; !ours || !reach.has(asked) {
			return Discounts{}, access.ErrNotFound
		}
	}

	q := db.New(conn)
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	from := pgtype.Date{Time: first, Valid: true}
	to := pgtype.Date{Time: first.AddDate(0, 1, -1), Valid: true}
	sold, err := q.MonthRevenue(ctx, db.MonthRevenueParams{OrgID: s.OrgID, FromDay: from, ToDay: to})
	if err != nil {
		return Discounts{}, fmt.Errorf("report: read the revenue: %w", err)
	}
	fullPrice := map[string]decimal.Decimal{}
	for _, r := range sold {
		if fullPrice[payroll.IDOf(r.PointID)], err = decimal.NewFromString(r.FullPrice); err != nil {
			return Discounts{}, err
		}
	}
	rows, err := q.MonthDiscounts(ctx, db.MonthDiscountsParams{OrgID: s.OrgID, FromDay: from, ToDay: to})
	if err != nil {
		return Discounts{}, fmt.Errorf("report: read the discounts: %w", err)
	}
	out := Discounts{FullPrice: all(fullPrice), List: []Discount{}}
	if point != nil {
		out.FullPrice = payroll.HalfUp(fullPrice[asked])
	}
	byName, byPoint := map[string]DiscountFigures{}, map[string]decimal.Decimal{}
	for _, r := range rows {
		at := payroll.IDOf(r.PointID)
		if point != nil && at != asked {
			continue
		}
		f := DiscountFigures{Orders: int(r.Orders)}
		if f.Pieces, err = decimal.NewFromString(r.Pieces); err != nil {
			return Discounts{}, err
		}
		if f.Amount, err = decimal.NewFromString(r.Amount); err != nil {
			return Discounts{}, err
		}
		// An order is of one point, so the orders of the points add up.
		byName[r.Name] = byName[r.Name].plus(f)
		byPoint[at] = byPoint[at].Add(f.Amount)
		out.Total = out.Total.plus(f)
	}
	for name, f := range byName {
		out.List = append(out.List, Discount{Name: name, DiscountFigures: f})
	}
	slices.SortFunc(out.List, func(a, b Discount) int {
		return cmp.Or(b.Amount.Cmp(a.Amount), cmp.Compare(a.Name, b.Name))
	})
	if point != nil {
		return out, nil
	}
	out.Points = []PointDiscounts{}
	for _, p := range points {
		amount := byPoint[p.ID]
		if amount.IsZero() {
			continue
		}
		line := PointDiscounts{Name: names[p.ID], FullPrice: payroll.HalfUp(fullPrice[p.ID]), Amount: amount}
		if err := line.ID.Scan(p.ID); err != nil {
			return Discounts{}, err
		}
		out.Points = append(out.Points, line)
	}
	slices.SortStableFunc(out.Points, func(a, b PointDiscounts) int { return b.Amount.Cmp(a.Amount) })
	return out, nil
}
