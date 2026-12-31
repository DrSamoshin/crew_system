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

// WithMonthReport turns on the month_report feature: the economics of a month, which answers 404 without it.
// It is given only while the flag is on, and needs the costs endpoints (WithCosts) and month_economics
// (WithMonthEconomics). See docs/web/economics.md#profit.
func (s *Server) WithMonthReport() *Server {
	s.monthReport = true
	return s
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

// readMonthProfit is what getMonthProfit answers; Claude's get_month_report answers the same.
func (s *Server) readMonthProfit(ctx context.Context, subject *access.Subject, year int,
	month time.Month) (api.MonthProfit, error) {
	p, err := report.ReadProfit(ctx, s.orgs.Pool, subject, year, month, s.payTaxes, s.vat)
	if err != nil {
		return api.MonthProfit{}, err
	}
	out := api.MonthProfit{Month: monthText(year, month), WithLabour: p.WithLabour,
		Points: make([]api.MonthProfitPoint, 0, len(p.Points)), Categories: categoriesOf(p.Categories)}
	if p.WithVAT {
		with := true
		out.WithVat = &with
	}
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
	out := api.MonthProfitLines{FullPrice: l.FullPrice.StringFixed(2), Discounts: l.Discounts.StringFixed(2),
		Refunds: l.Refunds.StringFixed(2), Revenue: l.Revenue.StringFixed(2), InternalIncome: cents(l.InternalIncome),
		Ingredients: l.Ingredients.StringFixed(2), GoodsFromOwnPoints: cents(l.GoodsFromOwnPoints),
		Consumables: l.Consumables.StringFixed(2), Labour: cents(l.Labour), Costs: l.Costs.StringFixed(2),
		CardFee: l.CardFee.StringFixed(2), Tax: cents(l.Tax), WriteOff: l.WriteOff.StringFixed(2),
		BeforeCommon: cents(l.BeforeCommon), Common: cents(l.Common), Net: cents(l.Net), Expenses: cents(l.Expenses)}
	if l.VAT != nil {
		amount := l.VAT.Amount()
		out.Vat, out.VatOfSales, out.VatFromSuppliers = cents(&amount), cents(&l.VAT.Sales), cents(&l.VAT.Suppliers)
	}
	return out
}

// categoriesOf answers the table by category.
func categoriesOf(categories []report.Category) []api.MonthProfitCategory {
	out := make([]api.MonthProfitCategory, 0, len(categories))
	for _, c := range categories {
		row := api.MonthProfitCategory{Equipment: c.Equipment, Points: make([]string, 0, len(c.Points)),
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
