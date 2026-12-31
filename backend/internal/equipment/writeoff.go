// Package equipment holds the equipment an organisation bought: where each item stands and what it
// costs a month. The write-off is not stored; it follows from the item and its places and is
// calculated when it is read.
//
// See docs/operations/economics/equipment.md and docs/operations/economics/costs-tables.md#equipment.
package equipment

import (
	"sort"
	"time"

	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// Item is what the write-off of an equipment row needs.
type Item struct {
	BoughtOn         time.Time
	Price            decimal.Decimal
	UsefulLifeMonths int
	// OutOfUseOn is nil while the item is in use.
	OutOfUseOn *time.Time
	// SalePrice is nil unless the item was sold.
	SalePrice *decimal.Decimal
	// VATRate is the percentage of VAT within the price and SaleVATRate within the sale price, nil without one; the
	// write-off is of the whole price whatever they are.
	VATRate, SaleVATRate *decimal.Decimal
}

// Place is one row of equipment_points: where the item stood, and when.
type Place struct {
	// PointID is "" when the item is shared.
	PointID  string
	StartsOn time.Time
	// EndsOn is nil for the current place. Inclusive.
	EndsOn *time.Time
}

// Share is what a month writes off at one place.
type Share struct {
	// PointID is "" for a shared item: a shared cost.
	PointID string
	Amount  decimal.Decimal
}

func day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func firstOf(year int, month time.Month) time.Time {
	return time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
}

func daysIn(first time.Time) int {
	return first.AddDate(0, 1, -1).Day()
}

// monthIndex is how many months after the month bought the month starting on first is.
func monthIndex(bought, first time.Time) int {
	return (first.Year()-bought.Year())*12 + int(first.Month()) - int(bought.Month())
}

// Month returns the write-off of the item in a month, rounded to cents: the price divided by the
// useful life, the first month counted by calendar days from the date bought, the last month
// taking what is left so the whole comes to the price exactly, and nothing after. In the month the
// item goes out of use, the rest of the price less the sale price is written off at once, and
// nothing after; a sale above the rest makes the figure negative. See
// docs/operations/economics/equipment.md#the-price-is-written-off-evenly and #out-of-use.
func Month(item Item, year int, month time.Month) decimal.Decimal {
	first := firstOf(year, month)
	bought := day(item.BoughtOn)
	target := monthIndex(bought, first)
	if target < 0 || item.UsefulLifeMonths <= 0 {
		return decimal.Zero
	}
	outIndex := -1
	if item.OutOfUseOn != nil {
		outIndex = monthIndex(bought, firstOf(item.OutOfUseOn.Year(), item.OutOfUseOn.Month()))
		if target > outIndex {
			return decimal.Zero
		}
	}

	price := payroll.HalfUp(item.Price)
	monthly := item.Price.Div(decimal.NewFromInt(int64(item.UsefulLifeMonths)))
	boughtMonth := firstOf(bought.Year(), bought.Month())
	firstDays := daysIn(boughtMonth) - bought.Day() + 1
	// The month that takes what is left: the last of the useful life when the first month is
	// whole, the one after it when the first month is counted from a later day.
	last := item.UsefulLifeMonths
	if firstDays == daysIn(boughtMonth) {
		last = item.UsefulLifeMonths - 1
	}

	written := decimal.Zero
	for i := 0; i <= target; i++ {
		left := price.Sub(written)
		if i == outIndex {
			sale := decimal.Zero
			if item.SalePrice != nil {
				sale = payroll.HalfUp(*item.SalePrice)
			}
			return left.Sub(sale)
		}
		var figure decimal.Decimal
		switch {
		case i > last:
			figure = decimal.Zero
		case i == last:
			figure = left
		case i == 0:
			figure = payroll.HalfUp(monthly.Mul(decimal.NewFromInt(int64(firstDays))).
				Div(decimal.NewFromInt(int64(daysIn(boughtMonth)))))
		default:
			figure = payroll.HalfUp(monthly)
		}
		// Rounding never writes off more than the price: with a tiny price, a month rounded up
		// ends the write-off before the useful life does.
		if figure.GreaterThan(left) {
			figure = left
		}
		if i == target {
			return figure
		}
		written = written.Add(figure)
	}
	return decimal.Zero
}

// placeOn returns the place the item stands at on d, and false if none.
func placeOn(places []Place, d time.Time) (Place, bool) {
	for _, p := range places {
		if !d.Before(day(p.StartsOn)) && (p.EndsOn == nil || !d.After(day(*p.EndsOn))) {
			return p, true
		}
	}
	return Place{}, false
}

// WriteOff returns what the item writes off at each place in a month. A month divided by a move is
// divided by calendar days between the places, keeping every cent: a tie of the largest remainder
// goes to the point created first, and a shared place comes after every point
// (docs/operations/staff/pay.md#rounding). byCreation lists the organisation's points first created
// first. The month the item goes out of use writes the rest off at the place where it stands on
// that date. Places with nothing written off are left out; a month with nothing written off returns
// nil. See docs/operations/economics/equipment.md#an-item-moves-with-its-costs.
//
// The places of an item never overlap and leave no gap from the day bought, and the last stays open
// when it goes out of use (costs-tables.md#equipment_points), so every day written off has a place.
func WriteOff(item Item, places []Place, byCreation []string, year int, month time.Month) []Share {
	figure := Month(item, year, month)
	if figure.IsZero() {
		return nil
	}
	first := firstOf(year, month)
	if out := item.OutOfUseOn; out != nil && out.Year() == year && out.Month() == month {
		p, ok := placeOn(places, day(*out))
		if !ok {
			return nil
		}
		return []Share{{PointID: p.PointID, Amount: figure}}
	}

	// Calendar days of the month at each place, from the day bought.
	from := first
	if bought := day(item.BoughtOn); bought.After(from) {
		from = bought
	}
	var ids []string
	weights := map[string]int64{}
	for d := from; d.Month() == month; d = d.AddDate(0, 0, 1) {
		p, ok := placeOn(places, d)
		if !ok {
			continue
		}
		if _, seen := weights[p.PointID]; !seen {
			ids = append(ids, p.PointID)
		}
		weights[p.PointID]++
	}
	if len(ids) == 0 {
		return nil
	}
	ids = order(ids, byCreation)
	w := make([]int64, len(ids))
	for i, id := range ids {
		w[i] = weights[id]
	}
	// Only the month out of use can be negative, so the figure here never is.
	amounts := payroll.Split(figure, w)
	out := make([]Share, 0, len(ids))
	for i, id := range ids {
		if !amounts[i].IsZero() {
			out = append(out, Share{PointID: id, Amount: amounts[i]})
		}
	}
	return out
}

// VAT returns the VAT in what the item writes off in a month at each place, and in the price it was sold at, not rounded:
// the write-off goes by the rate of the price. In the month the item goes out of use the whole rest of the price is an
// expense, and the sale price has a VAT of its own, that of a sale, where the item stands on that date. See
// docs/operations/economics/point-economics.md#vat.
func VAT(item Item, places []Place, byCreation []string, year int, month time.Month) (writtenOff, sold []Share) {
	if out := item.OutOfUseOn; out != nil && out.Year() == year && out.Month() == month {
		p, ok := placeOn(places, day(*out))
		if !ok {
			return nil, nil
		}
		unsold := item
		unsold.SalePrice = nil
		writtenOff = []Share{{PointID: p.PointID, Amount: economics.VATWithin(Month(unsold, year, month), item.VATRate)}}
		if item.SalePrice != nil {
			sold = []Share{{PointID: p.PointID,
				Amount: economics.VATWithin(payroll.HalfUp(*item.SalePrice), item.SaleVATRate)}}
		}
		return writtenOff, sold
	}
	for _, sh := range WriteOff(item, places, byCreation, year, month) {
		writtenOff = append(writtenOff, Share{PointID: sh.PointID, Amount: economics.VATWithin(sh.Amount, item.VATRate)})
	}
	return writtenOff, nil
}

// order puts the places' point ids in the order of the points' creation, first created first; a
// shared place ("") and any id byCreation does not list come after, by id.
func order(ids []string, byCreation []string) []string {
	rank := make(map[string]int, len(byCreation))
	for i, p := range byCreation {
		rank[p] = i
	}
	out := append([]string(nil), ids...)
	sort.SliceStable(out, func(a, b int) bool {
		ra, oka := rank[out[a]]
		rb, okb := rank[out[b]]
		switch {
		case oka && okb:
			return ra < rb
		case oka != okb:
			return oka
		default:
			return out[a] < out[b]
		}
	})
	return out
}
