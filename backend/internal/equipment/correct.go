package equipment

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ActionCorrectEquipment is the operationId of correcting an item, recorded as its action.
const ActionCorrectEquipment = "correctEquipment"

// ErrDates is returned for a correction that breaks the order of an item's dates — bought, then the
// moves, then out of use, and the costs that name it not before the date bought; DateError names
// the date it meets. See docs/operations/economics/equipment.md#a-mistake-is-corrected.
var ErrDates = errors.New("equipment: an item's dates go in order: bought, the moves, out of use; its costs not before bought")

// PlaceDraft is a place an item is corrected to have stood at from a date: a point, or shared when
// PointID is not valid.
type PlaceDraft struct {
	PointID  pgtype.UUID
	StartsOn time.Time
}

// Correction is what an item is corrected to: everything about it, its places the earliest first.
// OutOfUseOn is nil for an item in use, so one taken out of use by mistake is put back in use;
// SalePrice is "" unless it was sold, and counts only for an item out of use.
type Correction struct {
	Name             string
	BoughtOn         time.Time
	Price            string
	UsefulLifeMonths int
	OutOfUseOn       *time.Time
	SalePrice        string
	// VAT is within the price; SaleVAT within the sale price, read only for an item sold.
	VAT     economics.Entry
	SaleVAT economics.Entry
	Places  []PlaceDraft
}

// check normalises the correction and refuses what is wrong in itself: the fields as on adding, and
// the order of the dates — the first place starts on the date bought, each next place after the one
// before and at another place, and out of use not before the last place's first day. It answers the
// price and the sale price, nil for an item in use.
func (c *Correction) check() (decimal.Decimal, *decimal.Decimal, error) {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" || utf8.RuneCountInString(c.Name) > maxName {
		return decimal.Zero, nil, ErrName
	}
	if !priceFormat.MatchString(c.Price) {
		return decimal.Zero, nil, ErrPrice
	}
	price, err := decimal.NewFromString(c.Price)
	if err != nil {
		return decimal.Zero, nil, ErrPrice
	}
	if c.UsefulLifeMonths <= 0 || c.UsefulLifeMonths > math.MaxInt16 {
		return decimal.Zero, nil, ErrUsefulLife
	}
	var sale *decimal.Decimal
	if c.OutOfUseOn != nil && c.SalePrice != "" {
		if !priceFormat.MatchString(c.SalePrice) {
			return decimal.Zero, nil, ErrPrice
		}
		d, err := decimal.NewFromString(c.SalePrice)
		if err != nil {
			return decimal.Zero, nil, ErrPrice
		}
		sale = &d
	}
	c.BoughtOn = day(c.BoughtOn)
	if len(c.Places) == 0 || !day(c.Places[0].StartsOn).Equal(c.BoughtOn) {
		return decimal.Zero, nil, &DateError{Reason: ErrDates, Date: c.BoughtOn}
	}
	for i := range c.Places {
		c.Places[i].StartsOn = day(c.Places[i].StartsOn)
		if i == 0 {
			continue
		}
		prev := c.Places[i-1]
		if !c.Places[i].StartsOn.After(prev.StartsOn) {
			return decimal.Zero, nil, &DateError{Reason: ErrDates, Date: prev.StartsOn}
		}
		if c.Places[i].PointID == prev.PointID {
			return decimal.Zero, nil, ErrSamePlace
		}
	}
	if c.OutOfUseOn != nil {
		out := day(*c.OutOfUseOn)
		c.OutOfUseOn = &out
		if last := c.Places[len(c.Places)-1].StartsOn; out.Before(last) {
			return decimal.Zero, nil, &DateError{Reason: ErrDates, Date: last}
		}
	}
	return price, sale, nil
}

// request is the correction as the audit record keeps the request.
func (c Correction) request(id pgtype.UUID) map[string]any {
	places := make([]any, 0, len(c.Places))
	for _, p := range c.Places {
		places = append(places, map[string]any{"point_id": p.PointID, "starts_on": day(p.StartsOn).Format(time.DateOnly)})
	}
	req := map[string]any{"equipment_id": id, "name": c.Name, "bought_on": day(c.BoughtOn).Format(time.DateOnly),
		"price": c.Price, "useful_life_months": c.UsefulLifeMonths, "places": places}
	if c.OutOfUseOn != nil {
		req["out_of_use_on"] = day(*c.OutOfUseOn).Format(time.DateOnly)
	}
	if c.OutOfUseOn != nil && c.SalePrice != "" {
		req["sale_price"] = c.SalePrice
		if c.SaleVAT.On && c.SaleVAT.Rate != nil {
			req["sale_vat_rate"] = *c.SaleVAT.Rate
		}
	}
	if c.VAT.On && c.VAT.Rate != nil {
		req["vat_rate"] = *c.VAT.Rate
	}
	return req
}

// endOf is the last day of the place at i: the day before the next place starts, nil for the last.
func (c Correction) endOf(i int) *time.Time {
	if i+1 >= len(c.Places) {
		return nil
	}
	e := c.Places[i+1].StartsOn.AddDate(0, 0, -1)
	return &e
}

// concerned refuses whoever lacks costs.edit at a place the item stood at, or is corrected to stand
// at, and answers whether only a platform role allowed one of them.
func concerned(s *access.Subject, old []db.EquipmentPlaceIDsRow, places []PlaceDraft) (bool, error) {
	via := false
	seen := map[pgtype.UUID]bool{}
	check := func(pointID pgtype.UUID) error {
		if seen[pointID] {
			return nil
		}
		seen[pointID] = true
		g, err := canEdit(s, pointID)
		if err != nil {
			return err
		}
		via = via || g.ViaPlatformRole
		return nil
	}
	for _, p := range old {
		if err := check(p.PointID); err != nil {
			return false, err
		}
	}
	for _, p := range places {
		if err := check(p.PointID); err != nil {
			return false, err
		}
	}
	return via, nil
}

func itemFields(l Listed) audit.Fields {
	return audit.Fields{"name": l.Name, "bought_on": l.BoughtOn.Format(time.DateOnly), "price": l.Price.StringFixed(2),
		"vat_rate": economics.RateText(l.VATRate), "useful_life_months": l.UsefulLifeMonths,
		"out_of_use_on": dateValue(l.OutOfUseOn), "sale_price": priceText(l.SalePrice),
		"sale_vat_rate": economics.RateText(l.SaleVATRate)}
}

// rates are the VAT rates an item is corrected to: of its price by the date bought, and of its sale price, nil without
// one, by the date out of use.
func (c Correction) rates(ctx context.Context, q *db.Queries, orgID pgtype.UUID, sale *decimal.Decimal,
	old locked) (vat, saleVAT *decimal.Decimal, err error) {
	vat, err = economics.RateFor(ctx, q, orgID, c.BoughtOn, c.VAT,
		&economics.Entered{Rate: old.VATRate, On: old.BoughtOn})
	if err != nil || sale == nil || c.OutOfUseOn == nil {
		return vat, nil, err
	}
	var was *economics.Entered
	if old.SalePrice != nil && old.OutOfUseOn != nil {
		was = &economics.Entered{Rate: old.SaleVATRate, On: *old.OutOfUseOn}
	}
	saleVAT, err = economics.RateFor(ctx, q, orgID, *c.OutOfUseOn, c.SaleVAT, was)
	return vat, saleVAT, err
}

func placeFields(pointID pgtype.UUID, starts time.Time, ends *time.Time) audit.Fields {
	return audit.Fields{"point_id": pointID, "starts_on": starts.Format(time.DateOnly), "ends_on": dateValue(ends)}
}

// Correct corrects a mistake in an item: its name, date bought, price, useful life, where it stood and
// since when, the date it went out of use and the sale price, in place. An item out of use is put back
// in use without a date. The places are rewritten in order with no gap — the first from the date
// bought, each to the day before the next, the last open — so the item never stood where it was
// recorded: it is not a move. The dates stay in order, the costs that name the item included, and a
// place at a point ends before its closing date — the last place by the day out of use — or is
// refused with that date named. It needs costs.edit where the item stands and at
// every place it stood or stands as corrected, and is recorded. See
// docs/operations/economics/equipment.md#a-mistake-is-corrected.
func Correct(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, c Correction,
	now time.Time) (Listed, error) {
	price, sale, err := c.check()
	if err != nil {
		return Listed{}, err
	}
	var corrected Listed
	err = write(ctx, conn, s, id, ActionCorrectEquipment, c.request(id), now,
		func(ctx context.Context, q *db.Queries, change *audit.Change, old locked) error {
			oldPlaces, err := q.EquipmentPlaceIDs(ctx, id)
			if err != nil {
				return fmt.Errorf("equipment: read the places: %w", err)
			}
			via, err := concerned(s, oldPlaces, c.Places)
			if err != nil {
				return err
			}
			if via {
				change.ViaPlatformRole()
			}
			names := map[pgtype.UUID]string{}
			for i, p := range c.Places {
				if !p.PointID.Valid {
					continue
				}
				// The point is held until the transaction ends, so it is not closed meanwhile.
				pt, err := q.PointForCost(ctx, db.PointForCostParams{OrgID: s.OrgID, ID: p.PointID})
				if errors.Is(err, pgx.ErrNoRows) {
					return access.ErrNotFound
				}
				if err != nil {
					return fmt.Errorf("equipment: find the point: %w", err)
				}
				// Nothing stands at a point after its last day: the place ends before the closing date,
				// and the last place, which stays open, ends where the item went out of use.
				// See docs/operations/economics/costs.md#closing-a-point.
				if pt.ClosesOn.Valid {
					closes := day(pt.ClosesOn.Time)
					ends := c.endOf(i)
					if ends == nil {
						ends = c.OutOfUseOn
					}
					if !p.StartsOn.Before(closes) || ends == nil || !ends.Before(closes) {
						return &ClosingError{ClosesOn: closes}
					}
				}
				names[p.PointID] = pt.Name
			}
			first, err := q.EquipmentFirstCost(ctx, id)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
			case err != nil:
				return fmt.Errorf("equipment: read the costs: %w", err)
			case day(first.Time).Before(c.BoughtOn):
				return &DateError{Reason: ErrDates, Date: day(first.Time)}
			}
			n, err := priceValue(&price)
			if err != nil {
				return err
			}
			sn, err := priceValue(sale)
			if err != nil {
				return err
			}
			vat, saleVAT, err := c.rates(ctx, q, s.OrgID, sale, old)
			if err != nil {
				return err
			}
			vatRate, err := economics.StoredRate(vat)
			if err != nil {
				return err
			}
			saleVATRate, err := economics.StoredRate(saleVAT)
			if err != nil {
				return err
			}
			if err := q.CorrectEquipment(ctx, db.CorrectEquipmentParams{ID: id, Name: c.Name,
				BoughtOn: dateValue(&c.BoughtOn), Price: n, UsefulLifeMonths: int16(c.UsefulLifeMonths), //nolint:gosec // checked to fit
				OutOfUseOn: dateValue(c.OutOfUseOn), SalePrice: sn, VatRate: vatRate, SaleVatRate: saleVATRate,
				Now: ts(now)}); err != nil {
				return fmt.Errorf("equipment: correct: %w", err)
			}
			last := c.Places[len(c.Places)-1]
			corrected = Listed{ID: id, Name: c.Name, PointID: last.PointID, PointName: names[last.PointID],
				BoughtOn: c.BoughtOn, Price: price, UsefulLifeMonths: c.UsefulLifeMonths, OutOfUseOn: c.OutOfUseOn,
				SalePrice: sale, VATRate: vat, SaleVATRate: saleVAT}
			if err := change.Updated("equipment", id, itemFields(old.Listed), itemFields(corrected)); err != nil {
				return err
			}
			for i, p := range c.Places {
				ends := c.endOf(i)
				if i < len(oldPlaces) {
					o := oldPlaces[i]
					if err := q.CorrectEquipmentPoint(ctx, db.CorrectEquipmentPointParams{ID: o.ID, PointID: p.PointID,
						StartsOn: dateValue(&p.StartsOn), EndsOn: dateValue(ends)}); err != nil {
						return fmt.Errorf("equipment: correct the place: %w", err)
					}
					if err := change.Updated("equipment_points", o.ID,
						placeFields(o.PointID, day(o.StartsOn.Time), date(o.EndsOn)),
						placeFields(p.PointID, p.StartsOn, ends)); err != nil {
						return err
					}
					continue
				}
				placeID, err := q.InsertEquipmentPlace(ctx, db.InsertEquipmentPlaceParams{EquipmentID: id,
					PointID: p.PointID, StartsOn: dateValue(&p.StartsOn), EndsOn: dateValue(ends), Now: ts(now)})
				if err != nil {
					return fmt.Errorf("equipment: add the place: %w", err)
				}
				after := placeFields(p.PointID, p.StartsOn, ends)
				after["equipment_id"] = id
				change.Created("equipment_points", placeID, after)
			}
			for _, o := range oldPlaces[min(len(c.Places), len(oldPlaces)):] {
				if err := q.DeleteEquipmentPoint(ctx, o.ID); err != nil {
					return fmt.Errorf("equipment: delete the place: %w", err)
				}
				before := placeFields(o.PointID, day(o.StartsOn.Time), date(o.EndsOn))
				before["equipment_id"] = id
				change.Deleted("equipment_points", o.ID, before)
			}
			figures(&corrected, now)
			return nil
		})
	if err != nil {
		return Listed{}, err
	}
	return corrected, nil
}

// CorrectMonths answers which months correcting an item recalculates, nothing changed: every month
// its write-off reaches now and as corrected — from the month bought to the month the write-off ends
// in — and, when where it stood is corrected, every month the costs that name it reach, joined into
// runs. The correction is checked as Correct checks it, without the points and the costs. It needs
// costs.edit as correcting the item.
func CorrectMonths(ctx context.Context, conn db.DBTX, s *access.Subject, id pgtype.UUID, c Correction,
	now time.Time) ([]costs.Range, error) {
	if err := anyEdit(s); err != nil {
		return nil, err
	}
	q := db.New(conn)
	old, err := lockItem(ctx, q, s, id, now)
	if err != nil {
		return nil, err
	}
	if _, err := canEdit(s, old.PointID); err != nil {
		return nil, err
	}
	price, sale, err := c.check()
	if err != nil {
		return nil, err
	}
	oldPlaces, err := q.EquipmentPlaceIDs(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("equipment: read the places: %w", err)
	}
	if _, err := concerned(s, oldPlaces, c.Places); err != nil {
		return nil, err
	}
	after := Listed{BoughtOn: c.BoughtOn, Price: price, UsefulLifeMonths: c.UsefulLifeMonths,
		OutOfUseOn: c.OutOfUseOn, SalePrice: sale}
	figures(&after, now)
	ranges := []costs.Range{writeOffRange(old.Listed), writeOffRange(after)}
	if placesChanged(oldPlaces, c.Places) {
		named, err := q.EquipmentCosts(ctx, db.EquipmentCostsParams{OrgID: s.OrgID, EquipmentID: id})
		if err != nil {
			return nil, fmt.Errorf("equipment: read the costs: %w", err)
		}
		for _, n := range named {
			ranges = append(ranges, costRange(n.Kind, day(n.StartsOn.Time), date(n.EndsOn)))
		}
	}
	return runs(ranges), nil
}

// writeOffRange is the months an item's write-off reaches: from the month bought to the month it
// ends in.
func writeOffRange(l Listed) costs.Range {
	to := firstOf(l.Until.Year(), l.Until.Month())
	return costs.Range{From: firstOf(l.BoughtOn.Year(), l.BoughtOn.Month()), To: &to}
}

// costRange is the months a cost reaches: the month of a one-off cost's date; from the month a
// recurring cost starts to the month it ends, or on while it continues.
func costRange(kind string, starts time.Time, ends *time.Time) costs.Range {
	from := firstOf(starts.Year(), starts.Month())
	if kind == costs.OneOff {
		return costs.Range{From: from, To: &from}
	}
	if ends == nil {
		return costs.Range{From: from}
	}
	to := firstOf(ends.Year(), ends.Month())
	return costs.Range{From: from, To: &to}
}

// placesChanged reports whether the corrected places differ from the stored ones.
func placesChanged(old []db.EquipmentPlaceIDsRow, places []PlaceDraft) bool {
	if len(old) != len(places) {
		return true
	}
	for i, o := range old {
		if o.PointID != places[i].PointID || !day(o.StartsOn.Time).Equal(day(places[i].StartsOn)) {
			return true
		}
	}
	return false
}

// runs joins ranges that overlap or follow one another, in order of their first month.
func runs(ranges []costs.Range) []costs.Range {
	sort.Slice(ranges, func(i, j int) bool { return ranges[i].From.Before(ranges[j].From) })
	out := []costs.Range{}
	for _, r := range ranges {
		if len(out) == 0 {
			out = append(out, r)
			continue
		}
		cur := &out[len(out)-1]
		if cur.To != nil && cur.To.AddDate(0, 1, 0).Before(r.From) {
			out = append(out, r)
			continue
		}
		switch {
		case cur.To == nil:
		case r.To == nil:
			cur.To = nil
		case r.To.After(*cur.To):
			to := *r.To
			cur.To = &to
		}
	}
	return out
}
