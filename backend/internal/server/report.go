package server

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
	"github.com/DrSamoshin/crew_system/backend/internal/report"
)

// WithMonthReport turns on the month_report feature: the month report, which answers 404 without it.
// It is given only while the flag is on, and needs the costs endpoints (WithCosts). See
// docs/operations/economics/costs.md#what-a-month-costs.
func (s *Server) WithMonthReport() *Server {
	s.monthReport = true
	return s
}

// WithIngredientsReport turns on the ingredients_report feature: the ingredients of each point in the month
// report, with the day of its last count and the products taken at no price (#821). It needs the month report
// (WithMonthReport). See docs/operations/economics/costs.md#ingredients-in-the-month-report.
func (s *Server) WithIngredientsReport() *Server {
	s.ingredientsReport = true
	return s
}

// GetMonthReport answers what each point and the organisation cost in a month.
func (s *Server) GetMonthReport(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.GetMonthReportParams) {
	if !s.monthReport {
		notFound(w, r)
		return
	}
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	year, month, err := payroll.ParseMonth(params.Month)
	if err != nil {
		failed(w, r, err)
		return
	}
	out, err := s.readMonthReport(r.Context(), subject, year, month)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// cents is an amount as it is answered, two decimals; nil stays absent.
func cents(d *decimal.Decimal) *string {
	if d == nil {
		return nil
	}
	x := d.StringFixed(2)
	return &x
}

// GetMonthProfit answers the profit of a month, of the organisation and of each point (#1313). It is of the
// month_economics feature and answers 404 without it.
func (s *Server) GetMonthProfit(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.GetMonthProfitParams) {
	if !s.monthReport || !s.monthEconomics {
		notFound(w, r)
		return
	}
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	year, month, err := payroll.ParseMonth(params.Month)
	if err != nil {
		failed(w, r, err)
		return
	}
	out, err := s.readMonthProfit(r.Context(), subject, year, month)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// GetMonthDiscounts answers what each discount took off the sales of a month, of the organisation or of a point
// (#1314). It is of the month_economics feature and answers 404 without it.
func (s *Server) GetMonthDiscounts(w http.ResponseWriter, r *http.Request, orgID api.OrgId,
	params api.GetMonthDiscountsParams) {
	if !s.monthReport || !s.monthEconomics {
		notFound(w, r)
		return
	}
	subject := s.costsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	year, month, err := payroll.ParseMonth(params.Month)
	if err != nil {
		failed(w, r, err)
		return
	}
	var point *pgtype.UUID
	if params.Point != nil {
		point = &pgtype.UUID{Bytes: *params.Point, Valid: true}
	}
	d, err := report.ReadDiscounts(r.Context(), s.orgs.Pool, subject, point, year, month)
	if err != nil {
		fail(w, r, err)
		return
	}
	figures := func(f report.DiscountFigures) api.MonthDiscountFigures {
		return api.MonthDiscountFigures{Orders: f.Orders, Pieces: f.Pieces.String(), Amount: f.Amount.StringFixed(2)}
	}
	out := api.MonthDiscounts{Month: monthText(year, month), FullPrice: d.FullPrice.StringFixed(2),
		Discounts: make([]api.MonthDiscount, 0, len(d.List)), Total: figures(d.Total)}
	for _, x := range d.List {
		out.Discounts = append(out.Discounts, api.MonthDiscount{Name: x.Name, Figures: figures(x.DiscountFigures)})
	}
	if d.Points != nil {
		points := make([]api.MonthDiscountPoint, 0, len(d.Points))
		for _, p := range d.Points {
			points = append(points, api.MonthDiscountPoint{PointId: p.ID.Bytes, PointName: p.Name,
				FullPrice: p.FullPrice.StringFixed(2), Amount: p.Amount.StringFixed(2)})
		}
		out.Points = &points
	}
	writeJSON(w, http.StatusOK, out)
}

// readMonthProfit is what getMonthProfit answers; with month_economics Claude's get_month_report answers the same.
func (s *Server) readMonthProfit(ctx context.Context, subject *access.Subject, year int,
	month time.Month) (api.MonthProfit, error) {
	p, err := report.ReadProfit(ctx, s.orgs.Pool, subject, year, month, s.payTaxes)
	if err != nil {
		return api.MonthProfit{}, err
	}
	out := api.MonthProfit{Month: monthText(year, month), WithLabour: p.WithLabour,
		Points: make([]api.MonthProfitPoint, 0, len(p.Points)), Categories: categoriesOf(p.Categories)}
	if p.Tax != nil {
		out.Tax = &api.MonthProfitTax{Base: api.TaxBase(p.Tax.Base), Rate: p.Tax.Rate.StringFixed(2)}
	}
	if p.Organisation != nil {
		l := profitLines(*p.Organisation)
		out.Organisation = &l
	}
	for _, x := range p.Points {
		out.Points = append(out.Points, api.MonthProfitPoint{PointId: x.ID.Bytes, PointName: x.Name,
			Lines: profitLines(x.Lines)})
	}
	return out, nil
}

func profitLines(l report.Lines) api.MonthProfitLines {
	return api.MonthProfitLines{FullPrice: l.FullPrice.StringFixed(2), Discounts: l.Discounts.StringFixed(2),
		Refunds: l.Refunds.StringFixed(2), Revenue: l.Revenue.StringFixed(2), InternalIncome: cents(l.InternalIncome),
		Ingredients: l.Ingredients.StringFixed(2), GoodsFromOwnPoints: cents(l.GoodsFromOwnPoints),
		Consumables: l.Consumables.StringFixed(2), Labour: cents(l.Labour), Costs: l.Costs.StringFixed(2),
		CardFee: l.CardFee.StringFixed(2), Tax: cents(l.Tax), WriteOff: l.WriteOff.StringFixed(2),
		BeforeCommon: cents(l.BeforeCommon), Common: cents(l.Common), Net: cents(l.Net), Expenses: cents(l.Expenses)}
}

// readMonthReport is what getMonthReport answers; Claude's get_month_report answers the same.
func (s *Server) readMonthReport(ctx context.Context, subject *access.Subject, year int,
	month time.Month) (api.MonthReport, error) {
	var opts []report.Option
	if s.consumables {
		opts = append(opts, report.WithConsumables())
	}
	if s.sales {
		opts = append(opts, report.WithSales())
	}
	if s.monthEconomics {
		opts = append(opts, report.WithOpeningHours())
	}
	m, err := report.Read(ctx, s.orgs.Pool, subject, year, month, s.payTaxes, s.ingredientsReport, opts...)
	if err != nil {
		return api.MonthReport{}, err
	}
	fixed := cents
	out := api.MonthReport{Month: monthText(year, month), WithLabour: m.WithLabour,
		Points: make([]api.MonthReportPoint, 0, len(m.Points)),
		Totals: api.MonthReportTotals{Total: m.Totals.Total.StringFixed(2), Own: m.Totals.Own.StringFixed(2),
			Shared: fixed(m.Totals.Shared), Undistributed: fixed(m.Totals.Undistributed),
			LabourTakeHome: fixed(m.Totals.LabourTakeHome), LabourTaxes: fixed(m.Totals.LabourTaxes),
			Ingredients: fixed(m.Totals.Ingredients), ShipmentProfit: fixed(m.Totals.ShipmentProfit),
			Consumables: fixed(m.Totals.Consumables), Sales: fixed(m.Totals.Sales),
			WithoutRecipe: fixed(m.Totals.WithoutRecipe)}}
	for _, p := range m.Points {
		line := api.MonthReportPoint{PointId: p.ID.Bytes, PointName: p.Name,
			Labour: fixed(p.Labour), Costs: p.Costs.StringFixed(2), WriteOff: p.WriteOff.StringFixed(2),
			Before: p.Before.StringFixed(2), WorkingDays: p.WorkingDays, Share: fixed(p.Share), After: fixed(p.After),
			LabourTakeHome: fixed(p.LabourTakeHome), LabourTaxes: fixed(p.LabourTaxes), Ingredients: fixed(p.Ingredients),
			Consumables: fixed(p.Consumables),
			Shipped:     fixed(p.Shipped), ShippedCost: fixed(p.ShippedCost), ShipmentProfit: fixed(p.ShipmentProfit),
			Deliveries: fixed(p.Deliveries), Earned: fixed(p.Earned), ProfitBefore: fixed(p.ProfitBefore),
			ProfitAfter: fixed(p.ProfitAfter), Sales: fixed(p.Sales), WithoutRecipe: fixed(p.WithoutRecipe),
			GoodsFromOwnPoints: fixed(p.GoodsFromOwnPoints)}
		// Of the ingredients_report feature (#821): the last count and the products taken at no price.
		if p.Ingredients != nil {
			if p.LastCount != nil {
				line.LastCount = &openapi_types.Date{Time: *p.LastCount}
			}
			free := make([]api.NamedCard, 0, len(p.NoPrice))
			for _, n := range p.NoPrice {
				free = append(free, api.NamedCard{Id: n.ID.Bytes, Name: n.Name})
			}
			line.NoPrice = &free
		}
		out.Points = append(out.Points, line)
	}
	out.Categories = categoriesOf(m.Categories)
	return out, nil
}

// categoriesOf answers the table by category.
func categoriesOf(categories []report.Category) []api.MonthReportCategory {
	out := make([]api.MonthReportCategory, 0, len(categories))
	for _, c := range categories {
		row := api.MonthReportCategory{Equipment: c.Equipment, Points: make([]string, 0, len(c.Points)),
			Shared: cents(c.Shared), Total: c.Total.StringFixed(2)}
		if c.CardFee {
			fee := true
			row.CardFee = &fee
		}
		if !c.Equipment && !c.CardFee {
			id := openapi_types.UUID(c.ID.Bytes)
			name := c.Name
			row.CategoryId, row.CategoryName = &id, &name
		}
		for _, x := range c.Points {
			row.Points = append(row.Points, x.StringFixed(2))
		}
		out = append(out, row)
	}
	return out
}
