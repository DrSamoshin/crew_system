package report

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/equipment"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// The profit of a month (#1313, the month_economics feature): the same lines for the organisation and for each
// point. The organisation is counted first, from everything its points did and what is common, and is not put
// together from the points; then each point by itself, with its share of what is common by opening hours. The two
// need not add up. Calculated when read; nothing is stored. See
// docs/operations/economics/point-economics.md and docs/web/economics.md#profit.

// Lines are the lines of the profit of a month, for the organisation or for a point. Every line is rounded to
// cents, and a figure made of lines is made of the rounded ones. Discounts, refunds and every expense are positive.
type Lines struct {
	// What was sold to guests on the days it was paid, at the prices before discounts, deliveries with their
	// price; what discounts took off it; what was given back, on its own day; and what guests paid.
	FullPrice, Discounts, Refunds, Revenue decimal.Decimal
	// InternalIncome is the goods sent to other points at internal prices, on the day the order was completed, less
	// what was refunded of them; nil for the organisation.
	InternalIncome *decimal.Decimal
	// Ingredients are the goods that left the stock for good, at cost. For a point what it bought or made, what it
	// sent to other points included; for the organisation all of them, goods from own points at what they really cost.
	Ingredients decimal.Decimal
	// GoodsFromOwnPoints are the same of what other points sent, at internal prices; nil for the organisation.
	GoodsFromOwnPoints *decimal.Decimal
	Consumables        decimal.Decimal
	// Labour is the pay charged to the point with the taxes on it; for the organisation all pay, the common too. Nil
	// without payroll.view, and so is every figure below that it is in.
	Labour *decimal.Decimal
	// Costs and WriteOff are those of the point; for the organisation those of its points.
	Costs, WriteOff decimal.Decimal
	// BeforeCommon is the profit before common costs.
	BeforeCommon *decimal.Decimal
	// Common is the point's share of what is common; for the organisation its own costs and the write-off of common
	// equipment, since all pay stands in its Labour. Net is the profit after it. Nil in a point reader's report too.
	Common, Net *decimal.Decimal
	// Expenses are everything between the revenue and the net profit; only of the organisation.
	Expenses *decimal.Decimal
}

// PointLines are the lines of a point.
type PointLines struct {
	ID   pgtype.UUID
	Name string
	Lines
}

// Profit is the profit of a month. Organisation is nil in a point reader's report. WithLabour says whether pay
// is in it: without payroll.view nothing is answered from which pay could be worked out.
type Profit struct {
	WithLabour   bool
	Organisation *Lines
	Points       []PointLines
	Categories   []Category
}

// beforeCommon is the profit before common costs, from the rounded lines.
func (l Lines) beforeCommon() decimal.Decimal {
	p := l.Revenue.Sub(l.Ingredients).Sub(l.Consumables).Sub(l.Costs).Sub(l.WriteOff)
	if l.InternalIncome != nil {
		p = p.Add(*l.InternalIncome)
	}
	if l.GoodsFromOwnPoints != nil {
		p = p.Sub(*l.GoodsFromOwnPoints)
	}
	if l.Labour != nil {
		p = p.Sub(*l.Labour)
	}
	return p
}

// nothing says every line of the point is empty.
func (l Lines) nothing() bool {
	for _, d := range []*decimal.Decimal{&l.FullPrice, &l.Discounts, &l.Refunds, l.InternalIncome, &l.Ingredients,
		l.GoodsFromOwnPoints, &l.Consumables, l.Labour, &l.Costs, &l.WriteOff, l.Common} {
		if d != nil && !d.IsZero() {
			return false
		}
	}
	return true
}

// goodsAndSales are what stock and orders say of a month, unrounded: by the point's id, and of the organisation.
type goodsAndSales struct {
	fullPrice, discounts, refunds, internal, ingredients, fromPoints, consumables map[string]decimal.Decimal
	// orgGoods is what the organisation's goods cost it.
	orgGoods decimal.Decimal
}

func readGoodsAndSales(ctx context.Context, q *db.Queries, org pgtype.UUID, first time.Time) (goodsAndSales, error) {
	g := goodsAndSales{fullPrice: map[string]decimal.Decimal{}, discounts: map[string]decimal.Decimal{},
		refunds: map[string]decimal.Decimal{}, internal: map[string]decimal.Decimal{},
		ingredients: map[string]decimal.Decimal{}, fromPoints: map[string]decimal.Decimal{},
		consumables: map[string]decimal.Decimal{}}
	from := pgtype.Date{Time: first, Valid: true}
	to := pgtype.Date{Time: first.AddDate(0, 1, -1), Valid: true}
	add := func(into map[string]decimal.Decimal, point pgtype.UUID, text string) error {
		d, err := decimal.NewFromString(text)
		if err != nil {
			return fmt.Errorf("report: the amount %q: %w", text, err)
		}
		k := payroll.IDOf(point)
		into[k] = into[k].Add(d)
		return nil
	}
	sold, err := q.MonthRevenue(ctx, db.MonthRevenueParams{OrgID: org, FromDay: from, ToDay: to})
	if err != nil {
		return g, fmt.Errorf("report: read the revenue: %w", err)
	}
	for _, r := range sold {
		if err := add(g.fullPrice, r.PointID, r.FullPrice); err != nil {
			return g, err
		}
		if err := add(g.discounts, r.PointID, r.Discounts); err != nil {
			return g, err
		}
		if err := add(g.refunds, r.PointID, r.Refunds); err != nil {
			return g, err
		}
	}
	earned, err := q.MonthEarned(ctx, db.MonthEarnedParams{OrgID: org, FromDay: from, ToDay: to})
	if err != nil {
		return g, fmt.Errorf("report: read the internal income: %w", err)
	}
	for _, r := range earned {
		// A guest's delivery is in the revenue, on the day it was paid.
		if r.Customer == "guest" {
			continue
		}
		if err := add(g.internal, r.PointID, r.Amount); err != nil {
			return g, err
		}
	}
	goods, err := q.MonthGoods(ctx, db.MonthGoodsParams{OrgID: org, FromDay: from, ToDay: to})
	if err != nil {
		return g, fmt.Errorf("report: read the goods used: %w", err)
	}
	for _, r := range goods {
		if err := add(g.ingredients, r.PointID, r.Ingredients); err != nil {
			return g, err
		}
		if err := add(g.fromPoints, r.PointID, r.FromPoints); err != nil {
			return g, err
		}
		d, err := decimal.NewFromString(r.OrgCost)
		if err != nil {
			return g, err
		}
		g.orgGoods = g.orgGoods.Add(d)
	}
	// Lost between two points: it left the stock for good and reached no other.
	lost, err := q.MonthLostOnTheWay(ctx, db.MonthLostOnTheWayParams{OrgID: org, FromDay: from, ToDay: to})
	if err != nil {
		return g, fmt.Errorf("report: read the goods lost on the way: %w", err)
	}
	// Goods received with one price are counted the former way: less the month's profit on their shipments.
	onePrice, err := q.MonthOnePriceProfit(ctx, db.MonthOnePriceProfitParams{OrgID: org, FromDay: from, ToDay: to})
	if err != nil {
		return g, fmt.Errorf("report: read the profit on shipments at one price: %w", err)
	}
	l, err := decimal.NewFromString(lost)
	if err != nil {
		return g, err
	}
	o, err := decimal.NewFromString(onePrice)
	if err != nil {
		return g, err
	}
	g.orgGoods = g.orgGoods.Add(l).Sub(o)
	packed, err := q.MonthConsumables(ctx, db.MonthConsumablesParams{OrgID: org, FromDay: from, ToDay: to})
	if err != nil {
		return g, fmt.Errorf("report: read the consumables: %w", err)
	}
	for _, r := range packed {
		if err := add(g.consumables, r.PointID, r.Consumables); err != nil {
			return g, err
		}
	}
	return g, nil
}

// all adds up a figure of every point and rounds the sum: the organisation's own, not made of the points' lines.
func all(byPoint map[string]decimal.Decimal) decimal.Decimal {
	sum := decimal.Zero
	for _, d := range byPoint {
		sum = sum.Add(d)
	}
	return payroll.HalfUp(sum)
}

// ReadProfit calculates the profit of a month within the reader's reach. With org.costs.view the organisation and
// every point, down to the net profit. With point.costs.view only, the points the role reaches, down to the profit
// before common costs, and no organisation. Without payroll.view over the same reach there is no labour and no
// figure it is in. A point that had no working day in the month and has nothing in it is left out. By category is the
// month report's table, with the same points. With taxes (the pay_taxes feature) pay is with the taxes of the list in
// force in the month. Without costs.view anywhere it is not found. See docs/web/economics.md#profit.
func ReadProfit(ctx context.Context, conn db.DBTX, s *access.Subject, year int, month time.Month,
	taxes bool) (Profit, error) {
	reach, err := reachOf(s)
	if err != nil {
		return Profit{}, err
	}
	out := Profit{WithLabour: reach.labour, Points: []PointLines{}}
	points, names, err := payroll.OrgPoints(ctx, conn, s.OrgID)
	if err != nil {
		return Profit{}, err
	}
	byCreation := make([]string, len(points))
	for i, p := range points {
		byCreation[i] = p.ID
	}

	labour := map[string]decimal.Decimal{}
	commonPay, orgLabour := decimal.Zero, decimal.Zero
	if out.WithLabour {
		pay, err := payroll.OrgMonth(ctx, conn, s, year, month, taxes, payroll.WithOpeningHours())
		if err != nil {
			return Profit{}, err
		}
		for _, p := range pay.Points {
			labour[p.ID] = p.Labour
		}
		if pay.Totals != nil {
			// Take-home and the taxes, zero while the month has no list of them.
			commonPay, orgLabour = pay.Totals.Shared, pay.Totals.Payroll.Add(pay.Totals.Taxes)
		}
	}
	entered, err := readCosts(ctx, conn, s, year, month)
	if err != nil {
		return Profit{}, err
	}
	writeOff, err := equipment.MonthWriteOff(ctx, conn, s.OrgID, byCreation, year, month)
	if err != nil {
		return Profit{}, err
	}
	g, err := readGoodsAndSales(ctx, db.New(conn), s.OrgID, time.Date(year, month, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return Profit{}, err
	}

	// What is common besides pay: the organisation's own costs and the write-off of common equipment.
	otherCommon := entered.shared.Add(writeOff[payroll.Shared])
	shares := map[string]decimal.Decimal{}
	if reach.org && out.WithLabour {
		// In a month when no point works, what is common stays with the organisation.
		for _, x := range payroll.Distribute(commonPay.Add(otherCommon), points, year, month, true) {
			shares[x.PointID] = x.Amount
		}
		delete(shares, payroll.Shared)
	}

	var shown []string
	for _, p := range points {
		if !reach.has(p.ID) {
			continue
		}
		internal, fromPoints := payroll.HalfUp(g.internal[p.ID]), payroll.HalfUp(g.fromPoints[p.ID])
		line := PointLines{Name: names[p.ID], Lines: Lines{FullPrice: payroll.HalfUp(g.fullPrice[p.ID]),
			Discounts: payroll.HalfUp(g.discounts[p.ID]), Refunds: payroll.HalfUp(g.refunds[p.ID]),
			InternalIncome: &internal, Ingredients: payroll.HalfUp(g.ingredients[p.ID]), GoodsFromOwnPoints: &fromPoints,
			Consumables: payroll.HalfUp(g.consumables[p.ID]), Costs: entered.own[p.ID], WriteOff: writeOff[p.ID]}}
		if err := line.ID.Scan(p.ID); err != nil {
			return Profit{}, err
		}
		line.Revenue = line.FullPrice.Sub(line.Discounts).Sub(line.Refunds)
		if out.WithLabour {
			l := labour[p.ID]
			line.Labour = &l
			before := line.beforeCommon()
			line.BeforeCommon = &before
			if reach.org {
				common := shares[p.ID]
				net := before.Sub(common)
				line.Common, line.Net = &common, &net
			}
		}
		if line.nothing() && payroll.WorkingDays(p, year, month) == 0 {
			continue
		}
		out.Points = append(out.Points, line)
		shown = append(shown, p.ID)
	}
	sharedWriteOff := decimal.Zero
	if reach.org {
		sharedWriteOff = writeOff[payroll.Shared]
		org := Lines{FullPrice: all(g.fullPrice), Discounts: all(g.discounts), Refunds: all(g.refunds),
			Ingredients: payroll.HalfUp(g.orgGoods), Consumables: all(g.consumables), Costs: all(entered.own)}
		for _, p := range points {
			org.WriteOff = org.WriteOff.Add(writeOff[p.ID])
		}
		org.Revenue = org.FullPrice.Sub(org.Discounts).Sub(org.Refunds)
		if out.WithLabour {
			org.Labour = &orgLabour
			before, common := org.beforeCommon(), payroll.HalfUp(otherCommon)
			net := before.Sub(common)
			expenses := org.Revenue.Sub(net)
			org.BeforeCommon, org.Common, org.Net, org.Expenses = &before, &common, &net, &expenses
		}
		out.Organisation = &org
	}
	out.Categories = entered.table(shown, reach.org, writeOff, sharedWriteOff)
	return out, nil
}
