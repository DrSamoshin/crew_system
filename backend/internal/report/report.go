// Package report holds the month report: what each point and the organisation cost in a month —
// labour, costs and the write-off of equipment, before and after the shared costs are distributed.
// Nothing of it is stored; it is calculated when it is read.
//
// See docs/operations/economics/costs.md#what-a-month-costs.
package report

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
	"github.com/DrSamoshin/crew_system/backend/internal/equipment"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// Point is a point's line of the month. Labour is nil when the report is without labour; WorkingDays,
// Share and After are nil in a point reader's report, which has no shared costs.
type Point struct {
	ID       pgtype.UUID
	Name     string
	Labour   *decimal.Decimal
	Costs    decimal.Decimal
	WriteOff decimal.Decimal
	// Before is what the point cost before distribution: labour, costs and write-off (fact).
	Before      decimal.Decimal
	WorkingDays *int
	// Share is its share of the shared costs, by working days or WithOpeningHours; After is Before plus Share (estimate).
	Share *decimal.Decimal
	After *decimal.Decimal
	// LabourTakeHome and LabourTaxes open Labour, which is with taxes, while the month has a list of
	// taxes on pay; nil otherwise and without labour.
	LabourTakeHome, LabourTaxes *decimal.Decimal
	// Of the ingredients_report feature (#821), nil and empty without it: Ingredients are the goods that left
	// the point's stock for good in the month, at cost, in Before; LastCount is the day of its last count on
	// or before the month's last day, nil when not counted yet; NoPrice names the products taken at no price
	// in the month.
	Ingredients *decimal.Decimal
	// Consumables, of the consumables feature with ingredients (#1145), nil without it: what orders took of
	// consumables and count shortages less surpluses of consumable cards, at cost, in Before.
	Consumables *decimal.Decimal
	LastCount   *time.Time
	NoPrice     []Named
	// What the point earned, of the same feature (#822), on the day each order was completed and less refunds on
	// their own day: Shipped is what it sent to other points at internal prices, ShippedCost what that cost
	// and ShipmentProfit the difference; Deliveries its deliveries to guests, the goods at external prices and
	// the delivery price; Earned the profit on shipments and the deliveries. ProfitBefore and ProfitAfter are
	// what it earned less what it cost, before and after distribution, only for a point with To stock and
	// neither On site nor Takeaway and only with labour; ProfitAfter also needs the organisation's view.
	Shipped, ShippedCost, ShipmentProfit, Deliveries, Earned *decimal.Decimal
	ProfitBefore, ProfitAfter                                *decimal.Decimal
	// Of the sales feature with ingredients (#1150), nil without it: Sales is what the point sold to guests — on
	// site, to go and delivered, with the delivery price — on the day each was paid, less refunds on their own day,
	// and WithoutRecipe what of it was sold without a recipe, the lines that took neither goods nor ingredients.
	// With it Deliveries is nil: deliveries are in Sales, and Earned is the profit on shipments and Sales.
	Sales, WithoutRecipe *decimal.Decimal
	// GoodsFromOwnPoints, of the sales feature with ingredients (#1151), nil without it: the part of the goods the
	// point sold, delivered or found missing by a count that came from other points, at the internal price it
	// received them at, in Before; Ingredients keeps the rest. What it made or converted of them is its own, and
	// counts whole in Ingredients.
	GoodsFromOwnPoints *decimal.Decimal
}

// Named is a product named in the report.
type Named struct {
	ID   pgtype.UUID
	Name string
}

// Totals are the organisation's figures: what the month cost, the points' own part, the shared
// costs, and of those what no point could carry — a month in which no point has a working day.
// Shared and Undistributed are nil in a point reader's report.
type Totals struct {
	Total, Own            decimal.Decimal
	Shared, Undistributed *decimal.Decimal
	// LabourTakeHome and LabourTaxes are the labour within the report's reach, shared pay included in
	// the organisation's view, opened into take-home and taxes while the month has a list of taxes on
	// pay; nil otherwise and without labour.
	LabourTakeHome, LabourTaxes *decimal.Decimal
	// Of the ingredients_report feature, in the organisation's view (#822): the points' ingredients, and the
	// profit on shipments, which the total takes off them — it stayed inside the organisation. With the sales
	// feature the ingredients include the points' goods from own points: the organisation shows no such line (#1151).
	Ingredients, ShipmentProfit *decimal.Decimal
	// Consumables are the points' consumables, of the consumables feature, in the organisation's view (#1145).
	Consumables *decimal.Decimal
	// Sales and WithoutRecipe are the points' sales to guests and what of them was sold without a recipe, of the
	// sales feature with ingredients (#1150), in every view.
	Sales, WithoutRecipe *decimal.Decimal
}

// Option is a feature the report runs with.
type Option func(*options)

type options struct {
	consumables  bool
	sales        bool
	openingHours bool
	cardFee      bool
}

// WithConsumables is the consumables feature (#1145): with ingredients, each point has Consumables, a cost
// line in what it costs before distribution and in every total, and the count differences of a consumable stand
// there and not in Ingredients. See docs/operations/economics/costs.md#ingredients-in-the-month-report.
func WithConsumables() Option {
	return func(o *options) { o.consumables = true }
}

// WithSales is the sales feature (#1150): with ingredients, each point has Sales — its sales to guests on the day
// each was paid, deliveries included, less refunds on their own day — and WithoutRecipe, what of them took neither
// goods nor ingredients; deliveries leave Deliveries for Sales, and a workshop's profit counts its sales with the
// profit on shipments. Each point also has GoodsFromOwnPoints apart from Ingredients (#1151). See
// docs/operations/economics/costs.md#ingredients-in-the-month-report and #between-own-points.
func WithSales() Option {
	return func(o *options) { o.sales = true }
}

// WithOpeningHours is the month_economics feature (#1312): the shared costs are distributed by the hours each
// point was open in the month in place of its working days, as payroll.WithOpeningHours does, so one month never
// shows two shares of one cost. WorkingDays stay the point's working days.
// See docs/operations/economics/point-economics.md#common-costs-go-by-working-hours.
func WithOpeningHours() Option {
	return func(o *options) { o.openingHours = true }
}

// WithCardFee is the card fee of the month_economics feature (#1315): it is a cost of the point where guests paid by
// card, so it is in what the point cost before distribution and in every total. The month report has no line for it,
// since the profit of the month takes its place: it is for the hour of a point. See
// docs/operations/economics/point-economics.md#the-card-fee.
func WithCardFee() Option {
	return func(o *options) { o.cardFee = true }
}

// Category is a row of the table by category: a category with a cost in the month, the card fee when CardFee is
// set (only in the profit of a month, #1315), or the write-off of equipment when Equipment is set. Points holds an amount for each point of the report, in its
// order; Shared is nil in a point reader's report.
type Category struct {
	ID        pgtype.UUID
	Name      string
	CardFee   bool
	Equipment bool
	Points    []decimal.Decimal
	Shared    *decimal.Decimal
	Total     decimal.Decimal
}

// Month is the month report. WithLabour says whether labour is in it: without payroll.view in the
// reader's reach the labour line is absent, and so is the shared part of payroll.
type Month struct {
	WithLabour bool
	Points     []Point
	Categories []Category
	Totals     Totals
}

// readerReach is where the reader reads the report: the organisation's view with org.costs.view, or
// the points where point.costs.view is held; and whether payroll.view covers that reach.
type readerReach struct {
	org    bool
	points map[string]bool
	labour bool
}

func reachOf(s *access.Subject) (readerReach, error) {
	r := readerReach{points: map[string]bool{}}
	if _, err := s.Can(access.OrgCostsView, access.OrgResource{ID: s.OrgID}); err == nil {
		r.org = true
	} else if !errors.Is(err, access.ErrNotFound) {
		return r, err
	}
	orgPay := false
	if _, err := s.Can(access.OrgPayrollView, access.OrgResource{ID: s.OrgID}); err == nil {
		orgPay = true
	} else if !errors.Is(err, access.ErrNotFound) {
		return r, err
	}
	if r.org {
		r.labour = orgPay
		return r, nil
	}
	all, points, _ := s.PointsWith(access.PointCostsView)
	if !all && len(points) == 0 {
		return r, access.ErrNotFound
	}
	if all {
		r.points = nil
	}
	for _, p := range points {
		r.points[payroll.IDOf(p)] = true
	}
	// Labour is in the report when payroll.view reaches every point the report shows: a reader of every
	// point needs it at every point, a reader of listed points at each of them.
	payAll, payPoints, _ := s.PointsWith(access.PointPayrollView)
	r.labour = orgPay || payAll
	if !r.labour && !all {
		held := map[string]bool{}
		for _, p := range payPoints {
			held[payroll.IDOf(p)] = true
		}
		r.labour = true
		for p := range r.points {
			r.labour = r.labour && held[p]
		}
	}
	return r, nil
}

// has reports whether the report shows the point; a nil set is every point.
func (r readerReach) has(point string) bool { return r.org || r.points == nil || r.points[point] }

// Read calculates the month report within the reader's reach. With org.costs.view the organisation's
// view: each point's labour as payroll charges it, its costs, the write-off of its equipment, the total
// before distribution, its working days, its share of the shared costs — the shared part of payroll,
// the organisation's costs and the write-off of shared equipment, distributed together by working
// days — and the total after; a point with no working days, such as one not open yet, carries no
// share. With point.costs.view only, the points the role reaches: labour, costs, equipment and total,
// and no shared costs or shares. Labour needs payroll.view over the same reach; without it the report
// is without labour. The table by category has a row for each category with a cost in the month and
// one for the write-off of equipment, a column for each point, shared and a total, and no labour. Each
// line is rounded to cents and every total is the sum of its lines. Without costs.view anywhere it is
// not found. See docs/operations/economics/costs.md#what-a-month-costs, #rights and
// docs/web/costs.md#month-report.
//
// With taxes (the pay_taxes feature) and a list in force in the month, labour is with taxes — a
// point's pay and the taxes on it, and the shared part of payroll with its taxes — and opens into
// take-home and taxes. See docs/operations/staff/pay-taxes.md#where-it-is-seen.
//
// With ingredients (the ingredients_report feature) each point's ingredients — count shortages less surpluses
// and the goods delivered to guests on the day their orders were completed, less what refunds returned on
// their own day — are in what it costs before distribution, with the day of its last count and the products
// taken at no price. With WithConsumables also their consumables, a line of their own in the same totals.
// With WithSales each point's sales to guests on the day each was paid and what of them was sold without a recipe,
// deliveries counted there and not as deliveries; the organisation has its points' sales. With it too each point's
// goods from own points stand apart from its ingredients, and the organisation's ingredients hold both (#1151).
// With WithOpeningHours the shared costs are distributed by opening hours in place of working days.
// See docs/operations/economics/costs.md#ingredients-in-the-month-report.
func Read(ctx context.Context, conn db.DBTX, s *access.Subject, year int, month time.Month,
	taxes, ingredients bool, opts ...Option) (Month, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	consumables := ingredients && o.consumables
	sales := ingredients && o.sales
	reach, err := reachOf(s)
	if err != nil {
		return Month{}, err
	}
	out := Month{WithLabour: reach.labour}

	points, names, err := payroll.OrgPoints(ctx, conn, s.OrgID)
	if err != nil {
		return Month{}, err
	}
	byCreation := make([]string, len(points))
	for i, p := range points {
		byCreation[i] = p.ID
	}

	labour := map[string]decimal.Decimal{}
	labourTaxes := map[string]decimal.Decimal{}
	shared := decimal.Zero
	taxed := false
	// The organisation's labour opened: its take-home and its taxes.
	var orgTakeHome, orgTaxes decimal.Decimal
	if out.WithLabour {
		var payOpts []payroll.Option
		if o.openingHours {
			payOpts = append(payOpts, payroll.WithOpeningHours())
		}
		pay, err := payroll.OrgMonth(ctx, conn, s, year, month, taxes, payOpts...)
		if err != nil {
			return Month{}, err
		}
		taxed = pay.TaxNames != nil
		for _, p := range pay.Points {
			labour[p.ID] = p.Labour
			if p.Taxes != nil {
				labourTaxes[p.ID] = *p.Taxes
			}
		}
		if reach.org && pay.Totals != nil {
			shared = shared.Add(pay.Totals.Shared)
			// The whole payroll: the points' labour and the shared part of payroll, opened.
			orgTakeHome, orgTaxes = pay.Totals.Payroll, pay.Totals.Taxes
		}
	}

	entered, err := readCosts(ctx, conn, s, year, month)
	if err != nil {
		return Month{}, err
	}
	own := entered.own
	shared = shared.Add(entered.shared)

	writeOff, err := equipment.MonthWriteOff(ctx, conn, s.OrgID, byCreation, year, month)
	if err != nil {
		return Month{}, err
	}
	sharedWriteOff := decimal.Zero
	if reach.org {
		sharedWriteOff = writeOff[payroll.Shared]
		shared = shared.Add(sharedWriteOff)
	}

	cardFees := map[string]decimal.Decimal{}
	if o.cardFee {
		if cardFees, _, err = readCardFees(ctx, conn, s.OrgID, time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)); err != nil {
			return Month{}, err
		}
	}

	used := map[string]decimal.Decimal{}
	fromPoints := map[string]decimal.Decimal{}
	packed := map[string]decimal.Decimal{}
	counted := map[string]time.Time{}
	noPrice := map[string][]Named{}
	type earning struct{ shipped, cost, deliveries, sales, bare decimal.Decimal }
	earned := map[string]*earning{}
	workshop := map[string]bool{}
	if ingredients {
		first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
		days := db.MonthIngredientsParams{OrgID: s.OrgID, FromDay: pgtype.Date{Time: first, Valid: true},
			ToDay: pgtype.Date{Time: first.AddDate(0, 1, -1), Valid: true}, Consumables: consumables}
		q := db.New(conn)
		rows, err := q.MonthIngredients(ctx, days)
		if err != nil {
			return Month{}, fmt.Errorf("report: read the ingredients: %w", err)
		}
		for _, r := range rows {
			d, err := decimal.NewFromString(r.Ingredients)
			if err != nil {
				return Month{}, err
			}
			k := payroll.IDOf(r.PointID)
			if sales {
				// Goods from own points are a line apart; Ingredients keeps the rest (#1151).
				f, err := decimal.NewFromString(r.FromPoints)
				if err != nil {
					return Month{}, err
				}
				fromPoints[k] = payroll.HalfUp(f)
				d = d.Sub(f)
			}
			// Each line is rounded to cents; a total is the sum of its lines.
			used[k] = payroll.HalfUp(d)
		}
		if consumables {
			rows, err := q.MonthConsumables(ctx, db.MonthConsumablesParams{OrgID: s.OrgID, FromDay: days.FromDay,
				ToDay: days.ToDay})
			if err != nil {
				return Month{}, fmt.Errorf("report: read the consumables: %w", err)
			}
			for _, r := range rows {
				d, err := decimal.NewFromString(r.Consumables)
				if err != nil {
					return Month{}, err
				}
				packed[payroll.IDOf(r.PointID)] = payroll.HalfUp(d)
			}
		}
		last, err := q.LastCountsOn(ctx, db.LastCountsOnParams{OrgID: s.OrgID, ToDay: days.ToDay})
		if err != nil {
			return Month{}, fmt.Errorf("report: read the last counts: %w", err)
		}
		for _, r := range last {
			counted[payroll.IDOf(r.PointID)] = r.CountedOn.Time
		}
		free, err := q.TakenAtNoPrice(ctx, db.TakenAtNoPriceParams{OrgID: s.OrgID, FromDay: days.FromDay,
			ToDay: days.ToDay})
		if err != nil {
			return Month{}, fmt.Errorf("report: read the products taken at no price: %w", err)
		}
		for _, r := range free {
			k := payroll.IDOf(r.PointID)
			noPrice[k] = append(noPrice[k], Named{ID: r.ProductID, Name: r.Name})
		}
		gains, err := q.MonthEarned(ctx, db.MonthEarnedParams{OrgID: s.OrgID, FromDay: days.FromDay, ToDay: days.ToDay})
		if err != nil {
			return Month{}, fmt.Errorf("report: read what the points earned: %w", err)
		}
		for _, r := range gains {
			amount, err := decimal.NewFromString(r.Amount)
			if err != nil {
				return Month{}, err
			}
			cost, err := decimal.NewFromString(r.Cost)
			if err != nil {
				return Month{}, err
			}
			k := payroll.IDOf(r.PointID)
			e := earned[k]
			if e == nil {
				e = &earning{}
				earned[k] = e
			}
			if r.Customer == "guest" {
				// With sales a guest's delivery is in Sales, on the day it was paid.
				if !sales {
					e.deliveries = e.deliveries.Add(amount)
				}
			} else {
				e.shipped, e.cost = e.shipped.Add(amount), e.cost.Add(cost)
			}
		}
		if sales {
			sold, err := q.MonthSales(ctx, db.MonthSalesParams{OrgID: s.OrgID, FromDay: days.FromDay, ToDay: days.ToDay})
			if err != nil {
				return Month{}, fmt.Errorf("report: read what the points sold: %w", err)
			}
			for _, r := range sold {
				amount, err := decimal.NewFromString(r.Sales)
				if err != nil {
					return Month{}, err
				}
				bare, err := decimal.NewFromString(r.Bare)
				if err != nil {
					return Month{}, err
				}
				k := payroll.IDOf(r.PointID)
				e := earned[k]
				if e == nil {
					e = &earning{}
					earned[k] = e
				}
				e.sales, e.bare = e.sales.Add(amount), e.bare.Add(bare)
			}
		}
		ids := make([]pgtype.UUID, 0, len(points))
		for _, p := range points {
			var id pgtype.UUID
			if err := id.Scan(p.ID); err != nil {
				return Month{}, err
			}
			ids = append(ids, id)
		}
		types, err := q.PointOrderTypes(ctx, ids)
		if err != nil {
			return Month{}, fmt.Errorf("report: read the order types: %w", err)
		}
		for _, t := range types {
			// A workshop: it works to stock and sells nothing to guests on site or takeaway (#822).
			workshop[payroll.IDOf(t.ID)] = t.OrdersToStock && !t.OrdersOnSite && !t.OrdersTakeaway
		}
	}

	shares := map[string]decimal.Decimal{}
	undistributed := decimal.Zero
	if reach.org && !shared.IsZero() {
		for _, x := range payroll.Distribute(shared, points, year, month, o.openingHours) {
			// With no working day at any point the shared costs stay on the organisation.
			if x.PointID == payroll.Shared {
				undistributed = x.Amount
				continue
			}
			shares[x.PointID] = x.Amount
		}
	}

	out.Points = []Point{}
	var shown []string
	totalUsed, totalProfit, totalPacked := decimal.Zero, decimal.Zero, decimal.Zero
	totalSales, totalBare := decimal.Zero, decimal.Zero
	for _, p := range points {
		if !reach.has(p.ID) {
			continue
		}
		line := Point{Name: names[p.ID], Costs: own[p.ID], WriteOff: writeOff[p.ID]}
		if err := line.ID.Scan(p.ID); err != nil {
			return Month{}, err
		}
		line.Before = line.Costs.Add(line.WriteOff).Add(cardFees[p.ID])
		if ingredients {
			u := used[p.ID]
			line.Ingredients, line.NoPrice = &u, noPrice[p.ID]
			if line.NoPrice == nil {
				line.NoPrice = []Named{}
			}
			if d, ok := counted[p.ID]; ok {
				line.LastCount = &d
			}
			line.Before = line.Before.Add(u)
			if sales {
				f := fromPoints[p.ID]
				line.GoodsFromOwnPoints = &f
				line.Before = line.Before.Add(f)
			}
			if consumables {
				c := packed[p.ID]
				line.Consumables = &c
				line.Before = line.Before.Add(c)
			}
		}
		if out.WithLabour {
			l := labour[p.ID]
			line.Labour = &l
			line.Before = line.Before.Add(l)
			if taxed {
				t := labourTaxes[p.ID]
				home := l.Sub(t)
				line.LabourTakeHome, line.LabourTaxes = &home, &t
			}
		}
		days := 0
		if ingredients {
			e := earned[p.ID]
			if e == nil {
				e = &earning{}
			}
			shipped, cost, deliveries := payroll.HalfUp(e.shipped), payroll.HalfUp(e.cost), payroll.HalfUp(e.deliveries)
			profit := shipped.Sub(cost)
			total := profit.Add(deliveries)
			line.Shipped, line.ShippedCost, line.ShipmentProfit = &shipped, &cost, &profit
			if sales {
				// Deliveries are in Sales; what the point earned is the profit on shipments and its sales (#1150). It is
				// a profit only of a workshop, below; any other point shows its sales and no profit yet.
				sold, bare := payroll.HalfUp(e.sales), payroll.HalfUp(e.bare)
				total = profit.Add(sold)
				line.Sales, line.WithoutRecipe, line.Earned = &sold, &bare, &total
			} else {
				line.Deliveries, line.Earned = &deliveries, &total
			}
			if out.WithLabour && workshop[p.ID] {
				before := total.Sub(line.Before)
				line.ProfitBefore = &before
			}
		}
		if reach.org {
			days = payroll.WorkingDays(p, year, month)
			share := shares[p.ID]
			after := line.Before.Add(share)
			line.WorkingDays, line.Share, line.After = &days, &share, &after
			if line.ProfitBefore != nil {
				pa := line.Earned.Sub(after)
				line.ProfitAfter = &pa
			}
			// A point with products taken at no price keeps its line, to name them.
			if days == 0 && line.Before.IsZero() && share.IsZero() && len(line.NoPrice) == 0 &&
				(line.Earned == nil || line.Earned.IsZero()) {
				continue
			}
		} else if line.Before.IsZero() && len(line.NoPrice) == 0 && (line.Earned == nil || line.Earned.IsZero()) {
			// A point with nothing in the month is left out, as in the organisation's view.
			continue
		}
		out.Points = append(out.Points, line)
		shown = append(shown, p.ID)
		out.Totals.Own = out.Totals.Own.Add(line.Before)
		if ingredients {
			totalUsed = totalUsed.Add(*line.Ingredients)
			if sales {
				// The organisation's ingredients are its points' ingredients and goods from own points (#1151).
				totalUsed = totalUsed.Add(*line.GoodsFromOwnPoints)
			}
			totalProfit = totalProfit.Add(*line.ShipmentProfit)
			if sales {
				totalSales, totalBare = totalSales.Add(*line.Sales), totalBare.Add(*line.WithoutRecipe)
			}
			if consumables {
				totalPacked = totalPacked.Add(*line.Consumables)
			}
		}
		if taxed && !reach.org {
			// A point reader's labour is that of their points.
			orgTakeHome, orgTaxes = orgTakeHome.Add(*line.LabourTakeHome), orgTaxes.Add(*line.LabourTaxes)
		}
	}
	if taxed {
		out.Totals.LabourTakeHome, out.Totals.LabourTaxes = &orgTakeHome, &orgTaxes
	}
	// The organisation has its points' sales (#1150).
	if sales {
		out.Totals.Sales, out.Totals.WithoutRecipe = &totalSales, &totalBare
	}
	out.Totals.Total = out.Totals.Own
	if reach.org {
		sh := payroll.HalfUp(shared)
		out.Totals.Shared, out.Totals.Undistributed = &sh, &undistributed
		out.Totals.Total = out.Totals.Own.Add(sh)
		// In the organisation's total the profit on shipments is taken off the ingredients: it stayed inside
		// the organisation. The lines by point stay unreduced (#822).
		if ingredients {
			out.Totals.Ingredients, out.Totals.ShipmentProfit = &totalUsed, &totalProfit
			out.Totals.Total = out.Totals.Total.Sub(totalProfit)
			if consumables {
				out.Totals.Consumables = &totalPacked
			}
		}
	}

	out.Categories = entered.table(shown, reach.org, nil, writeOff, sharedWriteOff)
	return out, nil
}

// monthCosts are the costs that reach a month within the reader's reach: each point's by its id, the
// organisation's own, and both by category.
type monthCosts struct {
	own        map[string]decimal.Decimal
	shared     decimal.Decimal
	categories map[pgtype.UUID]*categoryCosts
}

type categoryCosts struct {
	id     pgtype.UUID
	name   string
	points map[string]decimal.Decimal
	shared decimal.Decimal
}

// readCosts reads the costs by point and category; costs.MonthCosts already keeps to the reader's reach.
func readCosts(ctx context.Context, conn db.DBTX, s *access.Subject, year int, month time.Month) (monthCosts, error) {
	out := monthCosts{own: map[string]decimal.Decimal{}, categories: map[pgtype.UUID]*categoryCosts{}}
	m, err := costs.MonthCosts(ctx, conn, s, year, month, costs.Filter{})
	if err != nil {
		return out, err
	}
	for _, c := range m.Costs {
		row := out.categories[c.CategoryID]
		if row == nil {
			row = &categoryCosts{id: c.CategoryID, name: c.CategoryName, points: map[string]decimal.Decimal{}}
			out.categories[c.CategoryID] = row
		}
		if !c.PointID.Valid {
			out.shared = out.shared.Add(c.InMonth)
			row.shared = row.shared.Add(c.InMonth)
			continue
		}
		k := payroll.IDOf(c.PointID)
		out.own[k] = out.own[k].Add(c.InMonth)
		row.points[k] = row.points[k].Add(c.InMonth)
	}
	return out, nil
}

// table is the table by category, by name, then the card fee unless it is nil, then the write-off of equipment: a
// column for each point shown, and shared costs in the organisation's view.
func (m monthCosts) table(shown []string, org bool, cardFees, writeOff map[string]decimal.Decimal,
	sharedWriteOff decimal.Decimal) []Category {
	rows := make([]*categoryCosts, 0, len(m.categories))
	for _, r := range m.categories {
		rows = append(rows, r)
	}
	sort.Slice(rows, func(a, b int) bool {
		if x, y := strings.ToLower(rows[a].name), strings.ToLower(rows[b].name); x != y {
			return x < y
		}
		return payroll.IDOf(rows[a].id) < payroll.IDOf(rows[b].id)
	})
	column := func(byPoint map[string]decimal.Decimal, sharedPart decimal.Decimal) Category {
		c := Category{Points: make([]decimal.Decimal, len(shown)), Total: decimal.Zero}
		for i, id := range shown {
			c.Points[i] = byPoint[id]
			c.Total = c.Total.Add(byPoint[id])
		}
		if org {
			sp := sharedPart
			c.Shared = &sp
			c.Total = c.Total.Add(sp)
		}
		return c
	}
	out := make([]Category, 0, len(rows)+2)
	for _, r := range rows {
		c := column(r.points, r.shared)
		c.ID, c.Name = r.id, r.name
		out = append(out, c)
	}
	if cardFees != nil {
		fee := column(cardFees, decimal.Zero)
		fee.CardFee = true
		out = append(out, fee)
	}
	equip := column(writeOff, sharedWriteOff)
	equip.Equipment = true
	return append(out, equip)
}
