package report

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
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
	// CardFee is the percentage in force of what guests paid by card at the point (#1315); a refund does not lower it.
	// For the organisation the sum of its points' in cents, as its costs are: it is charged where they paid, and so
	// meets the row of the costs by category.
	CardFee decimal.Decimal
	// BeforeCommon is the profit before common costs.
	BeforeCommon *decimal.Decimal
	// Common is the point's share of what is common; for the organisation its own costs and the write-off of common
	// equipment, since all pay stands in its Labour. Tax is the tax of the month (#1315), zero without one: of the
	// revenue, without the VAT in it, each one's own; of the profit, after VAT, the organisation's, divided between the
	// points as common costs are. Net is the profit after both. Nil in a point reader's report too.
	Common, Tax, Net *decimal.Decimal
	// VAT is the VAT of a month in which the organisation pays it (#1321), nil in any other and where Common is.
	VAT *VATLine
	// Expenses are everything between the revenue and the profit the tax is taken of; only of the organisation.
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
	WithLabour bool
	// WithVAT says the organisation pays VAT in the month: every sum is with it.
	WithVAT bool
	// Tax is the tax in force in the month, nil without one and wherever the lines have no Tax.
	Tax          *economics.Tax
	Organisation *Lines
	Points       []PointLines
	Categories   []Category
}

// beforeCommon is the profit before common costs, from the rounded lines.
func (l Lines) beforeCommon() decimal.Decimal {
	p := l.Revenue.Sub(l.Ingredients).Sub(l.Consumables).Sub(l.Costs).Sub(l.CardFee).Sub(l.WriteOff)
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
		l.GoodsFromOwnPoints, &l.Consumables, l.Labour, &l.Costs, &l.CardFee, &l.WriteOff, l.Common, l.Tax} {
		if d != nil && !d.IsZero() {
			return false
		}
	}
	return l.VAT == nil || l.VAT.Sales.IsZero() && l.VAT.Suppliers.IsZero()
}

// goodsAndSales are what stock and orders say of a month, unrounded: by the point's id, and of the organisation.
type goodsAndSales struct {
	fullPrice, discounts, refunds, internal, ingredients, fromPoints, consumables map[string]decimal.Decimal
	// orgGoods is what the organisation's goods cost it.
	orgGoods decimal.Decimal
	// vat is the VAT in the ingredients and the consumables of each point, orgVAT in those of the organisation (#1321).
	vat    map[string]decimal.Decimal
	orgVAT decimal.Decimal
}

func readGoodsAndSales(ctx context.Context, q *db.Queries, org pgtype.UUID, first time.Time) (goodsAndSales, error) {
	g := goodsAndSales{fullPrice: map[string]decimal.Decimal{}, discounts: map[string]decimal.Decimal{},
		refunds: map[string]decimal.Decimal{}, internal: map[string]decimal.Decimal{},
		ingredients: map[string]decimal.Decimal{}, fromPoints: map[string]decimal.Decimal{},
		consumables: map[string]decimal.Decimal{}, vat: map[string]decimal.Decimal{}}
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
	sent, err := q.MonthInternalIncome(ctx, db.MonthInternalIncomeParams{OrgID: org, FromDay: from, ToDay: to})
	if err != nil {
		return g, fmt.Errorf("report: read the internal income: %w", err)
	}
	for _, r := range sent {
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
		if err := add(g.vat, r.PointID, r.Vat); err != nil {
			return g, err
		}
		d, err := decimal.NewFromString(r.OrgCost)
		if err != nil {
			return g, err
		}
		v, err := decimal.NewFromString(r.OrgVat)
		if err != nil {
			return g, err
		}
		g.orgGoods, g.orgVAT = g.orgGoods.Add(d), g.orgVAT.Add(v)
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
	l, err := decimal.NewFromString(lost.Amount)
	if err != nil {
		return g, err
	}
	lostVAT, err := decimal.NewFromString(lost.Vat)
	if err != nil {
		return g, err
	}
	o, err := decimal.NewFromString(onePrice.Amount)
	if err != nil {
		return g, err
	}
	onePriceVAT, err := decimal.NewFromString(onePrice.Vat)
	if err != nil {
		return g, err
	}
	g.orgGoods, g.orgVAT = g.orgGoods.Add(l).Sub(o), g.orgVAT.Add(lostVAT).Sub(onePriceVAT)
	packed, err := q.MonthConsumables(ctx, db.MonthConsumablesParams{OrgID: org, FromDay: from, ToDay: to})
	if err != nil {
		return g, fmt.Errorf("report: read the consumables: %w", err)
	}
	for _, r := range packed {
		if err := add(g.consumables, r.PointID, r.Consumables); err != nil {
			return g, err
		}
		if err := add(g.vat, r.PointID, r.Vat); err != nil {
			return g, err
		}
		v, err := decimal.NewFromString(r.OrgVat)
		if err != nil {
			return g, err
		}
		g.orgVAT = g.orgVAT.Add(v)
	}
	return g, nil
}

// readCardFees is the card fee of each point in a month, by its id, rounded to cents: the percentage in force of what
// guests paid by card there. on is false in a month with no fee in force. See
// docs/operations/economics/point-economics.md#the-card-fee.
func readCardFees(ctx context.Context, conn db.DBTX, org pgtype.UUID, first time.Time) (fees map[string]decimal.Decimal,
	on bool, err error) {
	fees = map[string]decimal.Decimal{}
	rate, err := economics.CardFeeIn(ctx, conn, org, first)
	if err != nil || rate.IsZero() {
		return fees, false, err
	}
	rows, err := db.New(conn).MonthPaidByCard(ctx, db.MonthPaidByCardParams{OrgID: org,
		FromDay: pgtype.Date{Time: first, Valid: true}, ToDay: pgtype.Date{Time: first.AddDate(0, 1, -1), Valid: true}})
	if err != nil {
		return fees, false, fmt.Errorf("report: read what was paid by card: %w", err)
	}
	for _, r := range rows {
		paid, err := decimal.NewFromString(r.Paid)
		if err != nil {
			return fees, false, fmt.Errorf("report: the amount %q: %w", r.Paid, err)
		}
		fees[payroll.IDOf(r.PointID)] = payroll.HalfUp(economics.Of(rate, paid))
	}
	return fees, true, nil
}

// all adds up a figure of every point and rounds the sum: the organisation's own, not made of the points' lines.
func all(byPoint map[string]decimal.Decimal) decimal.Decimal { return payroll.HalfUp(total(byPoint)) }

// ReadProfit calculates the profit of a month within the reader's reach. With org.costs.view the organisation and
// every point, down to the net profit. With point.costs.view only, the points the role reaches, down to the profit
// before common costs, and no organisation. Without payroll.view over the same reach there is no labour and no
// figure it is in, the tax too. A point that was not open in the month and has nothing in it is left out. By
// category is a table with the same points: a row for each category with a cost in the month, one for the card fee
// while one is in force, and one for the write-off of equipment. With
// taxes (the pay_taxes feature) pay is with the taxes of the list in force in the month, and with vat (the vat feature) a
// month in which the organisation pays VAT has the line VAT wherever it has the tax. Without costs.view anywhere it is not
// found. See docs/web/economics.md#profit.
func ReadProfit(ctx context.Context, conn db.DBTX, s *access.Subject, year int, month time.Month,
	taxes, vat bool) (Profit, error) {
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
		pay, err := payroll.OrgMonth(ctx, conn, s, year, month, taxes)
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
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	g, err := readGoodsAndSales(ctx, db.New(conn), s.OrgID, first)
	if err != nil {
		return Profit{}, err
	}
	cardFees, withCardFee, err := readCardFees(ctx, conn, s.OrgID, first)
	if err != nil {
		return Profit{}, err
	}

	var ofVAT monthVAT
	if vat {
		rate, err := economics.RateOn(ctx, db.New(conn), s.OrgID, first)
		if err != nil {
			return Profit{}, err
		}
		out.WithVAT = rate != nil
	}
	// Read by whoever sees the lines around it alone.
	if out.WithVAT && reach.org && out.WithLabour {
		if ofVAT, err = readMonthVAT(ctx, conn, s.OrgID, byCreation, first, g, entered); err != nil {
			return Profit{}, err
		}
	}

	// What is common besides pay: the organisation's own costs and the write-off of common equipment.
	otherCommon := entered.shared.Add(writeOff[payroll.Shared])
	// The organisation first: a tax on the profit is a rate of its own.
	var shares, taxShares, commonSales, commonSuppliers map[string]decimal.Decimal
	sharedWriteOff := decimal.Zero
	if reach.org {
		sharedWriteOff = writeOff[payroll.Shared]
		org := Lines{FullPrice: all(g.fullPrice), Discounts: all(g.discounts), Refunds: all(g.refunds),
			Ingredients: payroll.HalfUp(g.orgGoods), Consumables: all(g.consumables), Costs: all(entered.own),
			CardFee: all(cardFees)}
		for _, p := range points {
			org.WriteOff = org.WriteOff.Add(writeOff[p.ID])
		}
		org.Revenue = org.FullPrice.Sub(org.Discounts).Sub(org.Refunds)
		if out.WithLabour {
			if out.Tax, err = economics.TaxIn(ctx, conn, s.OrgID, first); err != nil {
				return Profit{}, err
			}
			org.Labour = &orgLabour
			before, common := org.beforeCommon(), payroll.HalfUp(otherCommon)
			profit := before.Sub(common)
			if out.WithVAT {
				line := ofVAT.organisation()
				org.VAT, profit = &line, profit.Sub(line.Amount())
				commonSales = divided(ofVAT.sold[payroll.Shared], points, year, month)
				commonSuppliers = divided(ofVAT.others[payroll.Shared], points, year, month)
			}
			tax := decimal.Zero
			if out.Tax != nil && out.Tax.Base == economics.OfRevenue {
				tax = payroll.HalfUp(economics.Of(out.Tax.Rate, org.Revenue.Sub(all(ofVAT.revenue))))
			}
			if out.Tax != nil && out.Tax.Base == economics.OfProfit && profit.IsPositive() {
				tax = payroll.HalfUp(economics.Of(out.Tax.Rate, profit))
				taxShares = divided(tax, points, year, month)
			}
			net, expenses := profit.Sub(tax), org.Revenue.Sub(profit)
			org.BeforeCommon, org.Common, org.Tax, org.Net, org.Expenses = &before, &common, &tax, &net, &expenses
			shares = divided(commonPay.Add(otherCommon), points, year, month)
		}
		out.Organisation = &org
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
			Consumables: payroll.HalfUp(g.consumables[p.ID]), Costs: entered.own[p.ID],
			CardFee: cardFees[p.ID], WriteOff: writeOff[p.ID]}}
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
				common, tax := shares[p.ID], taxShares[p.ID]
				if out.Tax != nil && out.Tax.Base == economics.OfRevenue {
					// A tax on the revenue is each point's own.
					own := payroll.HalfUp(ofVAT.revenue[p.ID])
					tax = payroll.HalfUp(economics.Of(out.Tax.Rate, line.Revenue.Sub(own)))
				}
				net := before.Sub(common).Sub(tax)
				if out.WithVAT {
					v := ofVAT.point(p.ID, commonSales, commonSuppliers)
					line.VAT, net = &v, net.Sub(v.Amount())
				}
				line.Common, line.Tax, line.Net = &common, &tax, &net
			}
		}
		if line.nothing() && payroll.OpeningMinutes(p, year, month) == 0 {
			continue
		}
		out.Points = append(out.Points, line)
		shown = append(shown, p.ID)
	}
	if !withCardFee {
		cardFees = nil
	}
	out.Categories = entered.table(shown, reach.org, cardFees, writeOff, sharedWriteOff)
	return out, nil
}
