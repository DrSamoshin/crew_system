package costs

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
)

// ErrBeforeBought is returned for a cost that names an item and starts before the day it was
// bought; BoughtError carries the day. See docs/operations/economics/costs.md#a-cost-may-name-equipment.
var ErrBeforeBought = errors.New("costs: a cost that names an item starts on or after the day it was bought")

// BoughtError refuses a cost that names an item and starts before the day it was bought, and names
// that day. errors.Is sees ErrBeforeBought.
type BoughtError struct {
	BoughtOn time.Time
}

func (e *BoughtError) Error() string {
	return fmt.Sprintf("%s: %s", ErrBeforeBought, e.BoughtOn.Format(time.DateOnly))
}

func (e *BoughtError) Unwrap() error { return ErrBeforeBought }

// Params are the error's parameters for the answer with a code: the day the item was bought.
func (e *BoughtError) Params() map[string]any {
	return map[string]any{"date": e.BoughtOn.Format(time.DateOnly)}
}

// itemPlace is where an item stood or stands: a point, or shared when PointID is not valid. EndsOn is
// nil for the current place, ClosesOn nil while the point is not closed.
type itemPlace struct {
	PointID   pgtype.UUID
	PointName string
	ClosesOn  *time.Time
	StartsOn  time.Time
	EndsOn    *time.Time
}

// segment is a run of a cost's days at one of its item's places; To is nil while it continues.
type segment struct {
	itemPlace
	From time.Time
	To   *time.Time
}

// segments cuts the days from..to (to nil: on and on) into the item's places, in order. The places of
// an item leave no gap from the day bought and the last stays open, so every day of a cost that starts
// on or after that day has a place.
func segments(places []itemPlace, from time.Time, to *time.Time) []segment {
	out := []segment{}
	for _, p := range places {
		start, end := p.StartsOn, p.EndsOn
		if from.After(start) {
			start = from
		}
		if to != nil && (end == nil || to.Before(*end)) {
			end = to
		}
		if end != nil && end.Before(start) {
			continue
		}
		out = append(out, segment{itemPlace: p, From: start, To: end})
	}
	return out
}

// costDays is the days a cost runs: its date for a one-off cost; from its first day to its last, nil
// while a recurring cost continues.
func costDays(kind string, startsOn time.Time, endsOn *time.Time) (time.Time, *time.Time) {
	if kind == OneOff {
		return startsOn, &startsOn
	}
	return startsOn, endsOn
}

// item is an item as a cost that names it reads it.
type item struct {
	name     string
	boughtOn time.Time
	places   []itemPlace
}

// readItem finds the item of the organisation a cost names, with its places; another organisation's
// is not found. In a transaction the item is held until it ends.
func readItem(ctx context.Context, q *db.Queries, orgID, id pgtype.UUID) (item, error) {
	e, err := q.ItemForCost(ctx, db.ItemForCostParams{OrgID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return item{}, access.ErrNotFound
	}
	if err != nil {
		return item{}, fmt.Errorf("costs: find the item: %w", err)
	}
	rows, err := q.ItemPlacesForCost(ctx, id)
	if err != nil {
		return item{}, fmt.Errorf("costs: read the item's places: %w", err)
	}
	it := item{name: e.Name, boughtOn: day(e.BoughtOn.Time), places: make([]itemPlace, 0, len(rows))}
	for _, r := range rows {
		it.places = append(it.places, itemPlace{PointID: r.PointID, PointName: r.PointName.String,
			ClosesOn: date(r.ClosesOn), StartsOn: day(r.StartsOn.Time), EndsOn: date(r.EndsOn)})
	}
	return it, nil
}

// placed is where a cost is charged: the point of a point's cost, or for a cost that names an item
// the place where the item stands on the cost's first day; and every place its days fall on, whose
// costs.edit it needs.
type placed struct {
	PointID       pgtype.UUID
	PointName     string
	EquipmentName string
	reach         []pgtype.UUID
}

// fits refuses a cost where costs.md has it refused and answers where it is charged. A point's cost
// is refused on or after the point's closing date, and a recurring one ends by the point's last day.
// A cost that names an item starts on or after the day it was bought, and the same rules apply at
// every place the item stands on its days: nothing is charged to a point after its last day. See
// docs/operations/economics/costs.md#closing-a-point and #a-cost-may-name-equipment.
func fits(ctx context.Context, q *db.Queries, orgID, pointID, equipmentID pgtype.UUID, kind string,
	startsOn time.Time, endsOn *time.Time) (placed, error) {
	if !equipmentID.Valid {
		name, err := fitsPoint(ctx, q, orgID, pointID, kind, startsOn, endsOn)
		return placed{PointID: pointID, PointName: name, reach: []pgtype.UUID{pointID}}, err
	}
	it, err := readItem(ctx, q, orgID, equipmentID)
	if err != nil {
		return placed{}, err
	}
	if day(startsOn).Before(it.boughtOn) {
		return placed{}, &BoughtError{BoughtOn: it.boughtOn}
	}
	from, to := costDays(kind, day(startsOn), endsOn)
	segs := segments(it.places, from, to)
	out := placed{EquipmentName: it.name, reach: make([]pgtype.UUID, 0, len(segs))}
	for i, sg := range segs {
		if i == 0 {
			out.PointID, out.PointName = sg.PointID, sg.PointName
		}
		out.reach = append(out.reach, sg.PointID)
		if sg.ClosesOn == nil {
			continue
		}
		if !sg.From.Before(*sg.ClosesOn) {
			return placed{}, ErrPointClosed
		}
		if sg.To == nil || !sg.To.Before(*sg.ClosesOn) {
			return placed{}, &EndByError{LastDay: sg.ClosesOn.AddDate(0, 0, -1)}
		}
	}
	return out, nil
}

// reachOf is every place a stored cost is charged to: its point, or the places its item stands on
// the cost's days.
func reachOf(ctx context.Context, q *db.Queries, orgID pgtype.UUID, c Cost) ([]pgtype.UUID, error) {
	if !c.EquipmentID.Valid {
		return []pgtype.UUID{c.PointID}, nil
	}
	it, err := readItem(ctx, q, orgID, c.EquipmentID)
	if err != nil {
		return nil, err
	}
	from, to := costDays(c.Kind, c.StartsOn, c.EndsOn)
	out := []pgtype.UUID{}
	for _, sg := range segments(it.places, from, to) {
		out = append(out, sg.PointID)
	}
	return out, nil
}

// canEditAll answers whether the subject holds costs.edit at every place, and whether only a
// platform role allowed one of them.
func canEditAll(s *access.Subject, points []pgtype.UUID) (bool, error) {
	via := false
	seen := map[pgtype.UUID]bool{}
	for _, p := range points {
		if seen[p] {
			continue
		}
		seen[p] = true
		g, err := canEdit(s, p)
		if err != nil {
			return false, err
		}
		via = via || g.ViaPlatformRole
	}
	return via, nil
}

// itemParts divides what falls on a month of a cost that names an item between the places the item
// stands on its days, by calendar days, keeping every cent: a tie of the largest remainder goes to
// the point created first, and a shared place comes after every point
// (docs/operations/staff/pay.md#rounding). A one-off cost falls whole on the place of its date. Places
// with nothing are left out.
func itemParts(c Cost, places []itemPlace, byCreation map[pgtype.UUID]int, year int, month time.Month) []MonthCost {
	total := InMonth(c, year, month)
	first := firstOf(year, month)
	last := first.AddDate(0, 1, -1)
	from, to := costDays(c.Kind, c.StartsOn, c.EndsOn)
	if from.Before(first) {
		from = first
	}
	if to == nil || to.After(last) {
		to = &last
	}
	var ids []pgtype.UUID
	names := map[pgtype.UUID]string{}
	weights := map[pgtype.UUID]int64{}
	for _, sg := range segments(places, from, to) {
		if _, ok := weights[sg.PointID]; !ok {
			ids = append(ids, sg.PointID)
			names[sg.PointID] = sg.PointName
		}
		for d := sg.From; !d.After(*sg.To); d = d.AddDate(0, 0, 1) {
			weights[sg.PointID]++
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.SliceStable(ids, func(a, b int) bool {
		ra, oka := byCreation[ids[a]]
		rb, okb := byCreation[ids[b]]
		if oka && okb {
			return ra < rb
		}
		return oka && !okb
	})
	w := make([]int64, len(ids))
	for i, id := range ids {
		w[i] = weights[id]
	}
	amounts := payroll.Split(total, w)
	out := make([]MonthCost, 0, len(ids))
	for i, id := range ids {
		if amounts[i].IsZero() && len(ids) > 1 {
			continue
		}
		part := c
		part.PointID, part.PointName = id, names[id]
		out = append(out, MonthCost{Cost: part, InMonth: amounts[i]})
	}
	return out
}

// orgItems reads where each item of the organisation stood and stands, and the order of its points'
// creation.
func orgItems(ctx context.Context, q *db.Queries, orgID pgtype.UUID) (map[pgtype.UUID][]itemPlace,
	map[pgtype.UUID]int, error) {
	rows, err := q.OrgItemPlaces(ctx, orgID)
	if err != nil {
		return nil, nil, fmt.Errorf("costs: read the items' places: %w", err)
	}
	places := map[pgtype.UUID][]itemPlace{}
	for _, r := range rows {
		places[r.EquipmentID] = append(places[r.EquipmentID], itemPlace{PointID: r.PointID,
			PointName: r.PointName.String, StartsOn: day(r.StartsOn.Time), EndsOn: date(r.EndsOn)})
	}
	ids, err := q.PointsByCreation(ctx, orgID)
	if err != nil {
		return nil, nil, fmt.Errorf("costs: read the points: %w", err)
	}
	rank := make(map[pgtype.UUID]int, len(ids))
	for i, id := range ids {
		rank[id] = i
	}
	return places, rank, nil
}
