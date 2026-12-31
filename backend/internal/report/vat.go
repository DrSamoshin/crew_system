package report

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/equipment"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// The VAT of a month (#1321, the vat feature): an expense of its own beside the tax, the VAT in the revenue less the VAT
// in the expenses that stand in the lines above it. So the VAT of goods counts in the month they are used, that of
// equipment by the month's write-off and that of a cost by its part in the month. It is read only for a month in which the
// organisation pays VAT: any other month is read without it, whatever rates its sums have. See
// docs/operations/economics/point-economics.md#vat.

// VATLine is the VAT of a month, of the organisation or of a point.
type VATLine struct {
	// Sales is the VAT in the revenue and in the price of equipment sold; Suppliers that in the expenses.
	Sales, Suppliers decimal.Decimal
}

// Amount is what the line VAT takes off the profit; below zero it adds to it, as at a workshop.
func (v VATLine) Amount() decimal.Decimal { return v.Sales.Sub(v.Suppliers) }

// monthVAT is the VAT in the figures of a month, unrounded: by the point's id, payroll.Shared for what is common.
type monthVAT struct {
	// revenue is the VAT in what guests paid, which a tax of the revenue is taken without.
	revenue map[string]decimal.Decimal
	// sold is the VAT in the price of equipment sold.
	sold map[string]decimal.Decimal
	// goods is the VAT in the ingredients and the consumables of each point; orgGoods in those of the organisation.
	goods    map[string]decimal.Decimal
	orgGoods decimal.Decimal
	// others is the VAT in the costs and in the write-off of equipment.
	others map[string]decimal.Decimal
}

func readMonthVAT(ctx context.Context, conn db.DBTX, org pgtype.UUID, byCreation []string, first time.Time,
	g goodsAndSales, entered monthCosts) (monthVAT, error) {
	v := monthVAT{revenue: map[string]decimal.Decimal{}, goods: g.vat, orgGoods: g.orgVAT,
		others: map[string]decimal.Decimal{}}
	rows, err := db.New(conn).MonthSalesByRate(ctx, db.MonthSalesByRateParams{OrgID: org,
		FromDay: pgtype.Date{Time: first, Valid: true}, ToDay: pgtype.Date{Time: first.AddDate(0, 1, -1), Valid: true}})
	if err != nil {
		return v, fmt.Errorf("report: read the sales by their VAT: %w", err)
	}
	for _, r := range rows {
		rate, err := decimal.NewFromString(r.Rate)
		if err != nil {
			return v, fmt.Errorf("report: the rate %q: %w", r.Rate, err)
		}
		amount, err := decimal.NewFromString(r.Amount)
		if err != nil {
			return v, fmt.Errorf("report: the amount %q: %w", r.Amount, err)
		}
		k := payroll.IDOf(r.PointID)
		v.revenue[k] = v.revenue[k].Add(economics.VATWithin(amount, &rate))
	}
	writtenOff, sold, err := equipment.MonthVAT(ctx, conn, org, byCreation, first.Year(), first.Month())
	if err != nil {
		return v, err
	}
	v.sold = sold
	for _, part := range []map[string]decimal.Decimal{entered.vat, writtenOff} {
		for k, d := range part {
			v.others[k] = v.others[k].Add(d)
		}
	}
	return v, nil
}

// organisation is the VAT of the organisation, counted first and by itself.
func (v monthVAT) organisation() VATLine {
	return VATLine{Sales: payroll.HalfUp(total(v.revenue).Add(total(v.sold))),
		Suppliers: payroll.HalfUp(v.orgGoods.Add(total(v.others)))}
}

// point is the VAT of a point: of its own revenue and expenses, and its share of what is common.
func (v monthVAT) point(id string, commonSales, commonSuppliers map[string]decimal.Decimal) VATLine {
	return VATLine{Sales: payroll.HalfUp(v.revenue[id].Add(v.sold[id])).Add(commonSales[id]),
		Suppliers: payroll.HalfUp(v.goods[id].Add(v.others[id])).Add(commonSuppliers[id])}
}

// total adds up a figure of every point and of what is common, unrounded.
func total(byPoint map[string]decimal.Decimal) decimal.Decimal {
	sum := decimal.Zero
	for _, d := range byPoint {
		sum = sum.Add(d)
	}
	return sum
}
