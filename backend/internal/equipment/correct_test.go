package equipment

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
)

// grinderAs is the documentation's grinder corrected to the places given as point, first day pairs;
// "" is shared.
func grinderAs(t *testing.T, places ...string) Correction {
	t.Helper()
	c := Correction{Name: "Grinder", BoughtOn: on("2026-01-01"), Price: "2400", UsefulLifeMonths: 24}
	for i := 0; i+1 < len(places); i += 2 {
		p := PlaceDraft{StartsOn: on(places[i+1])}
		if places[i] != "" {
			p.PointID = uuid(t, places[i])
		}
		c.Places = append(c.Places, p)
	}
	return c
}

func TestACorrectionKeepsTheDatesInOrder(t *testing.T) {
	out := func(s string) *time.Time { d := on(s); return &d }
	var de *DateError
	for _, c := range []struct {
		what string
		c    Correction
		want error
		date string
	}{
		{"no places", grinderAs(t), ErrDates, "2026-01-01"},
		{"the first place not on the date bought", grinderAs(t, pointB, "2026-01-02"), ErrDates, "2026-01-01"},
		{"a move on the day the place before starts", grinderAs(t, pointB, "2026-01-01", pointA, "2026-01-01"),
			ErrDates, "2026-01-01"},
		{"a move before it", grinderAs(t, pointB, "2026-01-01", pointA, "2026-03-01", "", "2026-02-01"),
			ErrDates, "2026-03-01"},
		{"the same place twice in a row", grinderAs(t, pointB, "2026-01-01", pointB, "2026-03-01"), ErrSamePlace, ""},
		{"out of use before the last move", func() Correction {
			c := grinderAs(t, pointB, "2026-01-01", pointA, "2026-03-01")
			c.OutOfUseOn = out("2026-02-28")
			return c
		}(), ErrDates, "2026-03-01"},
		{"no name", func() Correction { c := grinderAs(t, pointB, "2026-01-01"); c.Name = " "; return c }(), ErrName, ""},
		{"a bad price", func() Correction { c := grinderAs(t, pointB, "2026-01-01"); c.Price = "1.005"; return c }(),
			ErrPrice, ""},
		{"a bad sale price", func() Correction {
			c := grinderAs(t, pointB, "2026-01-01")
			c.OutOfUseOn, c.SalePrice = out("2026-05-01"), "x"
			return c
		}(), ErrPrice, ""},
		{"no useful life", func() Correction { c := grinderAs(t, pointB, "2026-01-01"); c.UsefulLifeMonths = 0; return c }(),
			ErrUsefulLife, ""},
	} {
		_, _, err := c.c.check()
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
			continue
		}
		if c.date != "" && (!errors.As(err, &de) || de.Date.Format(time.DateOnly) != c.date) {
			t.Errorf("%s: %v names no date %s", c.what, err, c.date)
		}
	}
	ok := grinderAs(t, pointB, "2026-01-01", "", "2026-03-01", pointA, "2026-06-01")
	ok.OutOfUseOn, ok.SalePrice = out("2026-06-01"), "500"
	if _, sale, err := ok.check(); err != nil || sale == nil || sale.StringFixed(2) != "500.00" {
		t.Errorf("in order: %v %v", sale, err)
	}
	inUse := grinderAs(t, pointB, "2026-01-01")
	inUse.SalePrice = "500"
	if _, sale, err := inUse.check(); err != nil || sale != nil {
		t.Errorf("a sale price counts only out of use: %v %v", sale, err)
	}
}

func TestRuns(t *testing.T) {
	m := func(s string) *time.Time { d := on(s + "-01"); return &d }
	got := runs([]costs.Range{
		{From: *m("2026-05"), To: m("2026-06")},
		{From: *m("2026-01"), To: m("2026-03")},
		{From: *m("2026-04"), To: m("2026-04")},
		{From: *m("2026-09"), To: m("2026-09")},
		{From: *m("2026-11")},
		{From: *m("2026-12"), To: m("2027-02")},
	})
	if len(got) != 3 || !got[0].From.Equal(*m("2026-01")) || !got[0].To.Equal(*m("2026-06")) ||
		!got[1].From.Equal(*m("2026-09")) || !got[1].To.Equal(*m("2026-09")) ||
		!got[2].From.Equal(*m("2026-11")) || got[2].To != nil {
		t.Errorf("runs = %+v", got)
	}
}

func TestCorrectingAnItem(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	g := addGrinder(t, pool, pointB)
	if _, err := Move(ctx, pool, s, g.ID, pgtype.UUID{}, on("2026-06-15"), now); err != nil {
		t.Fatal(err)
	}
	if _, err := TakeOutOfUse(ctx, pool, s, g.ID, OutOfUse{On: on("2026-10-31"), SalePrice: "500"}, now); err != nil {
		t.Fatal(err)
	}

	// It stood at A, never at B, from a later purchase, then at B; it was put back in use.
	c := grinderAs(t, pointA, "2026-02-01", pointB, "2026-04-01", "", "2026-07-01")
	c.BoughtOn, c.Name, c.Price, c.UsefulLifeMonths = on("2026-02-01"), "Mill", "1200", 12
	months, err := CorrectMonths(ctx, pool, s, g.ID, c, now)
	if err != nil {
		t.Fatalf("the months: %v", err)
	}
	// The write-off reached Jan to Oct 2026 and reaches Feb 2026 to Jan 2027.
	if len(months) != 1 || months[0].From.Format("2006-01") != "2026-01" || months[0].To == nil ||
		months[0].To.Format("2006-01") != "2027-01" {
		t.Errorf("months = %+v", months)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionCorrectEquipment); n != 0 {
		t.Error("the months changed something")
	}

	corrected, err := Correct(ctx, pool, s, g.ID, c, now)
	if err != nil {
		t.Fatalf("correct: %v", err)
	}
	if corrected.Name != "Mill" || corrected.PointID.Valid || corrected.OutOfUseOn != nil || corrected.SalePrice != nil ||
		corrected.Monthly.StringFixed(2) != "100.00" {
		t.Errorf("corrected = %+v", corrected)
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment WHERE id = $1 AND name = 'Mill' AND bought_on = '2026-02-01'
		AND price = 1200 AND useful_life_months = 12 AND out_of_use_on IS NULL AND sale_price IS NULL`, g.ID); n != 1 {
		t.Error("the item was not corrected")
	}
	for _, p := range []struct {
		point        any
		starts, ends any
	}{
		{pointA, "2026-02-01", "2026-03-31"},
		{pointB, "2026-04-01", "2026-06-30"},
		{nil, "2026-07-01", nil},
	} {
		if n := count(t, pool, `SELECT count(*) FROM equipment_points WHERE equipment_id = $1
			AND point_id IS NOT DISTINCT FROM $2::uuid AND starts_on = $3::date AND ends_on IS NOT DISTINCT FROM $4::date`,
			g.ID, p.point, p.starts, p.ends); n != 1 {
			t.Errorf("no place %v from %v to %v", p.point, p.starts, p.ends)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment_points WHERE equipment_id = $1`, g.ID); n != 3 {
		t.Errorf("%d places, want 3", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND payload->'before'->('equipment/' || $2::text)->>'name' = 'Grinder'
		AND payload->'after'->('equipment/' || $2::text)->>'name' = 'Mill'`,
		ActionCorrectEquipment, uuidText(g.ID)); n != 1 {
		t.Error("the correction was not recorded with old and new values")
	}

	var placeAudit int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records, jsonb_each(payload->'after') a
		WHERE action = $1 AND target_id = $2 AND a.key LIKE 'equipment_points/%'`, ActionCorrectEquipment,
		uuidText(g.ID)).Scan(&placeAudit); err != nil || placeAudit != 3 {
		t.Errorf("%d places recorded after, want 3 (two corrected, one added): %v", placeAudit, err)
	}

	// Still out of use, on another date and sold for another price.
	out := grinderAs(t, pointA, "2026-02-01", pointB, "2026-04-01", "", "2026-07-01")
	out.BoughtOn, out.Name, out.Price, out.UsefulLifeMonths, out.SalePrice = on("2026-02-01"), "Mill", "1200", 12, "300"
	outOn := on("2026-09-30")
	out.OutOfUseOn = &outOn
	if got, err := Correct(ctx, pool, s, g.ID, out, now); err != nil || got.OutOfUseOn == nil || got.SalePrice == nil ||
		got.SalePrice.StringFixed(2) != "300.00" {
		t.Errorf("out of use: %+v %v", got, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment WHERE id = $1 AND out_of_use_on = '2026-09-30'
		AND sale_price = 300`, g.ID); n != 1 {
		t.Error("the date out of use and the sale price were not corrected")
	}

	// Back to one place: the others are deleted, and recorded so.
	one := grinderAs(t, pointB, "2026-02-01")
	one.BoughtOn = on("2026-02-01")
	if _, err := Correct(ctx, pool, s, g.ID, one, now); err != nil {
		t.Fatalf("to one place: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment_points WHERE equipment_id = $1 AND point_id = $2
		AND starts_on = '2026-02-01' AND ends_on IS NULL`, g.ID, pointB); n != 1 ||
		count(t, pool, `SELECT count(*) FROM equipment_points WHERE equipment_id = $1`, g.ID) != 1 {
		t.Error("the places were not corrected to one")
	}
	var deleted int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records r, jsonb_each(r.payload->'before') b
		WHERE r.action = $1 AND r.target_id = $2 AND b.key LIKE 'equipment_points/%'
		AND NOT (r.payload->'after' ? b.key)`, ActionCorrectEquipment, uuidText(g.ID)).Scan(&deleted); err != nil ||
		deleted != 2 {
		t.Errorf("%d deleted places recorded, want 2: %v", deleted, err)
	}
}

func TestACorrectionIsRefused(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	g := addGrinder(t, pool, pointB)
	namedCost(t, pool, g.ID, costs.OneOff, "2026-03-10", "")

	later := grinderAs(t, pointB, "2026-04-01")
	later.BoughtOn = on("2026-04-01")
	var de *DateError
	if _, err := Correct(ctx, pool, s, g.ID, later, now); !errors.As(err, &de) || !errors.Is(err, ErrDates) ||
		de.Date.Format(time.DateOnly) != "2026-03-10" {
		t.Errorf("bought after a cost that names it: %v", err)
	}
	for _, c := range []struct {
		what string
		c    Correction
		want error
	}{
		{"a point of another organisation", grinderAs(t, foreign, "2026-01-01"), access.ErrNotFound},
	} {
		if _, err := Correct(ctx, pool, s, g.ID, c.c, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	// A place at a point with a closing date ends before it, or is refused with the date named.
	// See docs/operations/economics/costs.md#closing-a-point.
	var ce *ClosingError
	for _, c := range []struct {
		what   string
		c      Correction
		closes string
	}{
		{"a closed point on its closing date", grinderAs(t, pointB, "2026-01-01", closedP, "2026-12-01"), "2026-12-01"},
		{"still standing there", grinderAs(t, pointB, "2026-01-01", closedP, "2026-11-01"), "2026-12-01"},
		{"still standing at a closing ahead", grinderAs(t, pointB, "2026-01-01", closingP, "2026-11-01"), "2027-02-01"},
		{"moved away from a closing ahead after its last day", grinderAs(t, closingP, "2026-01-01", pointB,
			"2027-02-02"), "2027-02-01"},
		{"moved away the day after the closing date", grinderAs(t, closedP, "2026-01-01", pointB, "2026-12-02"),
			"2026-12-01"},
		{"out of use on the closing date", func() Correction {
			c := grinderAs(t, closedP, "2026-01-01")
			d := on("2026-12-01")
			c.OutOfUseOn = &d
			return c
		}(), "2026-12-01"},
	} {
		_, err := Correct(ctx, pool, s, g.ID, c.c, now)
		if !errors.As(err, &ce) || !errors.Is(err, ErrPointClosing) || ce.ClosesOn.Format(time.DateOnly) != c.closes {
			t.Errorf("%s: error %v, want %v naming %s", c.what, err, ErrPointClosing, c.closes)
		}
	}
	// A stay that ended by the point's last day is corrected, the closing past or still ahead.
	if _, err := Correct(ctx, pool, s, g.ID, grinderAs(t, closingP, "2026-01-01", pointB, "2026-06-01"), now); err != nil {
		t.Errorf("a stay at a closing ahead that ended before it: %v", err)
	}
	if _, err := Correct(ctx, pool, s, g.ID, grinderAs(t, pointB, "2026-01-01", closedP, "2026-11-01", pointB,
		"2026-12-01"), now); err != nil {
		t.Errorf("at a closed point before its closing date: %v", err)
	}
	gone := grinderAs(t, closedP, "2026-01-01")
	d := on("2026-11-30")
	gone.OutOfUseOn = &d
	if _, err := Correct(ctx, pool, s, g.ID, gone, now); err != nil {
		t.Errorf("out of use at a closed point by its last day: %v", err)
	}

	// The places concerned: the barista edits costs at A only.
	atA := addGrinder(t, pool, pointA)
	b := subject(t, pool, barista)
	if _, err := Correct(ctx, pool, b, atA.ID, grinderAs(t, pointA, "2026-01-01"), now); err != nil {
		t.Errorf("at A: %v", err)
	}
	for _, c := range []struct {
		what string
		id   pgtype.UUID
		c    Correction
	}{
		{"to B", atA.ID, grinderAs(t, pointA, "2026-01-01", pointB, "2026-05-01")},
		{"to shared", atA.ID, grinderAs(t, "", "2026-01-01", pointA, "2026-05-01")},
		{"an item at B", g.ID, grinderAs(t, pointA, "2026-01-01")},
	} {
		if _, err := Correct(ctx, pool, b, c.id, c.c, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s: error %v, want not found", c.what, err)
		}
		if _, err := CorrectMonths(ctx, pool, b, c.id, c.c, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("the months %s: error %v, want not found", c.what, err)
		}
	}
	// Once it stood at B, B is concerned even when the correction leaves it at A.
	if _, err := Correct(ctx, pool, s, atA.ID, grinderAs(t, pointA, "2026-01-01", pointB, "2026-05-01", pointA,
		"2026-07-01"), now); err != nil {
		t.Fatal(err)
	}
	if _, err := Correct(ctx, pool, b, atA.ID, grinderAs(t, pointA, "2026-01-01"), now); !errors.Is(err,
		access.ErrNotFound) {
		t.Errorf("where it stood: error %v, want not found", err)
	}
}

func TestTheMonthsOfACorrectedPlace(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	g := addGrinder(t, pool, pointB)
	namedCost(t, pool, g.ID, costs.Recurring, "2026-01-01", "")

	// Only the name: the write-off's months, not the costs'.
	name := grinderAs(t, pointB, "2026-01-01")
	name.Name = "Mill"
	months, err := CorrectMonths(ctx, pool, s, g.ID, name, now)
	if err != nil || len(months) != 1 || months[0].To == nil || months[0].To.Format("2006-01") != "2027-12" {
		t.Errorf("a name: %+v %v", months, err)
	}
	// The place: the costs that name it are charged elsewhere, on and on.
	months, err = CorrectMonths(ctx, pool, s, g.ID, grinderAs(t, pointA, "2026-01-01"), now)
	if err != nil || len(months) != 1 || months[0].From.Format("2006-01") != "2026-01" || months[0].To != nil {
		t.Errorf("a place: %+v %v", months, err)
	}
}
