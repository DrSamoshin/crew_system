package paytaxes

import (
	"context"
	"fmt"
	"strings"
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
	// BeforeTaxes is take-home plus the rounded withheld taxes: take-home / (1 − the sum of the
	// withheld rates) as the sum of rounded figures.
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
	out := Taxes{TakeHome: takeHome, BeforeTaxes: takeHome, Total: takeHome, Lines: make([]Line, 0, len(rates))}
	for i, r := range rates {
		amount := takeHome.Mul(percents[i]).DivRound(left, 2)
		out.Lines = append(out.Lines, Line{Rate: r, Amount: amount})
		out.Total = out.Total.Add(amount)
		if r.Kind == Withheld {
			out.BeforeTaxes = out.BeforeTaxes.Add(amount)
		}
	}
	return out
}

// Key is what a tax's name is compared by: a name standing on both sides of a list is one tax,
// whatever its case.
func Key(name string) string { return strings.ToLower(name) }

// Names are the taxes of a list by name, in the order first entered: a name on both sides is one.
func Names(rates []Rate) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range rates {
		if k := Key(r.Name); !seen[k] {
			seen[k] = true
			out = append(out, r.Name)
		}
	}
	return out
}
