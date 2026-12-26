package paytaxes

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// InForce reads the taxes of the list in force in the month, in the order they were entered; none
// when no list is. It checks no right: the taxes are read with the pay, under the pay's rights.
func InForce(ctx context.Context, conn db.DBTX, orgID pgtype.UUID, year int, month time.Month) ([]Rate, error) {
	rows, err := db.New(conn).PayTaxRatesInForce(ctx, db.PayTaxRatesInForceParams{
		OrgID: orgID, Day: pgtype.Date{Time: time.Date(year, month, 1, 0, 0, 0, 0, time.UTC), Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("paytaxes: read the list in force: %w", err)
	}
	out := make([]Rate, 0, len(rows))
	for _, r := range rows {
		out = append(out, Rate{Name: r.Name, Kind: r.Kind, Percent: r.Percent})
	}
	return out, nil
}

// Line is one tax of an employee's month: its rate and its amount, rounded to cents half-up.
type Line struct {
	Rate
	Amount decimal.Decimal
}

// Taxes are the taxes on an employee's month.
type Taxes struct {
	TakeHome decimal.Decimal
	// BeforeTaxes is take-home / (1 − the sum of the withheld rates), rounded to cents half-up; the
	// payroll's CSV gives it.
	BeforeTaxes decimal.Decimal
	// Lines are in the order the taxes were entered.
	Lines []Line
	// Total is take-home plus every rounded tax.
	Total decimal.Decimal
}

// Calculate calculates the taxes on take-home pay from the rates of a list:
//
//	before taxes = take-home / (1 − the sum of the withheld rates)
//	each tax     = before taxes × its rate
//	total        = take-home + every tax
//
// Each tax is calculated exactly from take-home and rounded once, to cents half-up; the total is the
// sum of the rounded figures. The rates are as stored: a list's withheld rates add up to less than
// 100. See docs/operations/staff/pay-taxes.md#the-calculation and
// docs/operations/staff/pay.md#rounding.
func Calculate(takeHome decimal.Decimal, rates []Rate) Taxes {
	withheld := decimal.Zero
	percents := make([]decimal.Decimal, len(rates))
	for i, r := range rates {
		// Stored as NUMERIC(5,2) and checked when the list was saved, so it always reads.
		percents[i], _ = decimal.NewFromString(r.Percent)
		if r.Kind == Withheld {
			withheld = withheld.Add(percents[i])
		}
	}
	// take-home / (1 − w/100) × p/100 = take-home × p / (100 − w), divided once and rounded.
	left := hundred.Sub(withheld)
	out := Taxes{TakeHome: takeHome, BeforeTaxes: takeHome.Mul(hundred).DivRound(left, 2), Total: takeHome,
		Lines: make([]Line, 0, len(rates))}
	for i, r := range rates {
		amount := takeHome.Mul(percents[i]).DivRound(left, 2)
		out.Lines = append(out.Lines, Line{Rate: r, Amount: amount})
		out.Total = out.Total.Add(amount)
	}
	return out
}
