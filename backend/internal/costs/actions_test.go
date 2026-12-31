package costs

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
)

func month(s string) time.Time {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		panic(err)
	}
	return t
}

func runs(rs []Range) []string {
	var out []string
	for _, r := range rs {
		to := "on"
		if r.To != nil {
			to = r.To.Format("2006-01")
		}
		out = append(out, r.From.Format("2006-01")+".."+to)
	}
	return out
}

func TestMerge(t *testing.T) {
	m := func(s string) *time.Time { v := month(s); return &v }
	for _, c := range []struct {
		what string
		a, b Range
		want string
	}{
		{"apart", Range{From: month("2026-01"), To: m("2026-02")}, Range{From: month("2026-05"), To: m("2026-05")},
			"[2026-01..2026-02 2026-05..2026-05]"},
		{"following", Range{From: month("2026-03"), To: m("2026-04")}, Range{From: month("2026-01"), To: m("2026-02")},
			"[2026-01..2026-04]"},
		{"overlapping, one continuing", Range{From: month("2026-01"), To: m("2026-06")}, Range{From: month("2026-03")},
			"[2026-01..on]"},
		{"inside", Range{From: month("2026-01"), To: m("2026-12")}, Range{From: month("2026-03"), To: m("2026-04")},
			"[2026-01..2026-12]"},
	} {
		if got := runs(merge(c.a, c.b)); fmtList(got) != c.want {
			t.Errorf("%s: %v, want %s", c.what, got, c.want)
		}
	}
}

func fmtList(s []string) string { return "[" + strings.Join(s, " ") + "]" }

// actionsFixture adds to costsFixture a recurring rent at point B from 1 January and a shared one-off
// cost. It returns the category and the two costs.
func actionsFixture(t *testing.T) (*pgxpool.Pool, pgtype.UUID, pgtype.UUID, pgtype.UUID) {
	t.Helper()
	p, r, _ := costsFixture(t)
	ctx := context.Background()
	s := subject(t, p, owner)
	l, err := CreateCost(ctx, p, s, Draft{PointID: uuid(t, pointB), CategoryID: r, Name: "Lease", Kind: Recurring,
		PeriodMonths: 1, Amount: "1000", StartsOn: d("2026-01-01")}, now)
	if err != nil {
		t.Fatal(err)
	}
	f, err := CreateCost(ctx, p, s, Draft{CategoryID: r, Name: "Fine", Kind: OneOff, Amount: "50",
		StartsOn: d("2026-03-10")}, now)
	if err != nil {
		t.Fatal(err)
	}
	return p, r, l.ID, f.ID
}

func TestChangeFromADate(t *testing.T) {
	pool, _, lease, fine := actionsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	c, err := ChangeCost(ctx, pool, s, lease, d("2026-06-01"), "1200", economics.Entry{}, now)
	if err != nil {
		t.Fatalf("change: %v", err)
	}
	if c.ID == lease || c.Amount.StringFixed(2) != "1200.00" || !c.StartsOn.Equal(d("2026-06-01")) || c.EndsOn != nil ||
		c.PointName != "B" {
		t.Errorf("new row = %+v", c)
	}
	for _, m := range []struct {
		month time.Month
		want  string
	}{{time.May, "1000.00"}, {time.June, "1200.00"}} {
		got, err := MonthCosts(ctx, pool, s, 2026, m.month, Filter{PointID: uuid(t, pointB)})
		if err != nil || got.Total.StringFixed(2) != m.want || len(got.Costs) != 1 || got.Costs[0].PointName != "B" {
			t.Errorf("%s: %+v %v, want %s at B", m.month, got, err, m.want)
		}
	}
	shared, err := MonthCosts(ctx, pool, s, 2026, time.March, Filter{Shared: true})
	if err != nil || len(shared.Costs) != 1 || shared.Costs[0].PointName != "" {
		t.Errorf("a shared cost has no point's name: %+v %v", shared, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM costs WHERE id = $1 AND ends_on = '2026-05-31'`, lease); n != 1 {
		t.Error("the old row was not closed the day before")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND payload->'after'->('costs/' || $2::text)->>'ends_on' = '2026-05-31'
		AND payload->'after'->('costs/' || $3::text)->>'amount' = '1200.00'`,
		ActionChangeCost, uuidText(lease), uuidText(c.ID)); n != 1 {
		t.Error("the change was not recorded with both rows")
	}
	for _, x := range []struct {
		what string
		id   pgtype.UUID
		from string
		want error
	}{
		{"a one-off cost", fine, "2026-06-01", ErrNotRecurring},
		{"from its first day", c.ID, "2026-06-01", ErrChangeDate},
		{"from before its first day", c.ID, "2026-05-01", ErrChangeDate},
		{"after its last day", lease, "2026-06-01", ErrChangeDate},
	} {
		if _, err := ChangeCost(ctx, pool, s, x.id, d(x.from), "1", economics.Entry{}, now); !errors.Is(err, x.want) {
			t.Errorf("%s: error %v, want %v", x.what, err, x.want)
		}
	}
	if _, err := ChangeCost(ctx, pool, s, c.ID, d("2026-07-01"), "1.005", economics.Entry{}, now); !errors.Is(err, ErrAmount) {
		t.Errorf("three decimals: error %v, want %v", err, ErrAmount)
	}
}

func TestEndOnADate(t *testing.T) {
	pool, rent, lease, fine := actionsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	e, err := EndCost(ctx, pool, s, lease, d("2026-11-15"), now)
	if err != nil || e.EndsOn == nil || !e.EndsOn.Equal(d("2026-11-15")) {
		t.Fatalf("end: %+v %v", e, err)
	}
	got, err := MonthCosts(ctx, pool, s, 2026, time.November, Filter{PointID: uuid(t, pointB)})
	if err != nil || got.Total.StringFixed(2) != "500.00" {
		t.Errorf("November after the end: %+v %v", got, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND payload->'before'->('costs/' || $2::text)->'ends_on' = 'null'::jsonb
		AND payload->'after'->('costs/' || $2::text)->>'ends_on' = '2026-11-15'`, ActionEndCost, uuidText(lease)); n != 1 {
		t.Error("the end was not recorded with old and new values")
	}
	if _, err := EndCost(ctx, pool, s, lease, d("2025-12-31"), now); !errors.Is(err, ErrEndDate) {
		t.Errorf("before the first day: error %v, want %v", err, ErrEndDate)
	}
	if _, err := EndCost(ctx, pool, s, fine, d("2026-12-31"), now); !errors.Is(err, ErrNotRecurring) {
		t.Errorf("a one-off cost: error %v, want %v", err, ErrNotRecurring)
	}
	// A closed point refuses a date on or after its closing date; its cost ends by its last day.
	c, err := CreateCost(ctx, pool, s, Draft{PointID: uuid(t, closedP), CategoryID: rent, Name: "Lease C",
		Kind: Recurring, PeriodMonths: 1, Amount: "100", StartsOn: d("2026-01-01"), EndsOn: dp("2026-11-30")}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EndCost(ctx, pool, s, c.ID, d("2026-12-01"), now); !errors.Is(err, ErrMustEndBy) {
		t.Errorf("ending on the closing date: error %v, want %v", err, ErrMustEndBy)
	}
	// A change dated after the closing date of a cost entered before the closing, with no end.
	var open pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO costs (id, org_id, point_id, category_id, name, kind, period_months,
		amount, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'Lease D', 'recurring', 1, 100, '2026-01-01', now(), now())
		RETURNING id`, orgID, uuid(t, closedP), rent).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeCost(ctx, pool, s, open, d("2026-12-05"), "1", economics.Entry{}, now); !errors.Is(err, ErrPointClosed) {
		t.Errorf("changing after the closing date: error %v, want %v", err, ErrPointClosed)
	}
	if _, err := EndCost(ctx, pool, s, c.ID, d("2026-11-30"), now); err != nil {
		t.Errorf("ending on the last day: %v", err)
	}
}

// lastDay answers the day an EndByError names, empty for any other error.
func lastDay(err error) string {
	var e *EndByError
	if !errors.As(err, &e) {
		return ""
	}
	return e.Params()["last_day"].(string)
}

func TestARecurringCostOfAClosedPointEndsByItsLastDay(t *testing.T) {
	pool, rent, _ := costsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	c := uuid(t, closedP) // closes on 2026-12-01: its last day is 2026-11-30
	draft := func(ends *time.Time) Draft {
		return Draft{PointID: c, CategoryID: rent, Name: "Lease", Kind: Recurring, PeriodMonths: 1, Amount: "100",
			StartsOn: d("2026-01-01"), EndsOn: ends}
	}

	// Adding: no end, or an end on or after the closing date, names the last day.
	for _, x := range []struct {
		what string
		ends *time.Time
	}{{"no end", nil}, {"on the closing date", dp("2026-12-01")}, {"after it", dp("2027-03-31")}} {
		_, err := CreateCost(ctx, pool, s, draft(x.ends), now)
		if !errors.Is(err, ErrMustEndBy) || lastDay(err) != "2026-11-30" {
			t.Errorf("adding with %s: error %v, want %v naming 2026-11-30", x.what, err, ErrMustEndBy)
		}
	}
	lease, err := CreateCost(ctx, pool, s, draft(dp("2026-11-30")), now)
	if err != nil {
		t.Fatalf("adding with an end on the last day: %v", err)
	}
	early, err := CreateCost(ctx, pool, s, draft(dp("2026-06-30")), now)
	if err != nil {
		t.Fatalf("adding with an end before the last day: %v", err)
	}
	// A one-off cost before the closing date, and a cost of a working point, are unchanged.
	if _, err := CreateCost(ctx, pool, s, Draft{PointID: c, CategoryID: rent, Name: "Repair", Kind: OneOff,
		Amount: "1", StartsOn: d("2026-11-30")}, now); err != nil {
		t.Errorf("a one-off cost of a closed point: %v", err)
	}
	if _, err := CreateCost(ctx, pool, s, Draft{PointID: uuid(t, pointB), CategoryID: rent, Name: "Lease B",
		Kind: Recurring, PeriodMonths: 1, Amount: "1", StartsOn: d("2026-01-01")}, now); err != nil {
		t.Errorf("a recurring cost of a working point with no end: %v", err)
	}

	// Correcting to no end, or to an end after the last day, is refused; nothing is set by itself.
	for _, ends := range []*time.Time{nil, dp("2026-12-01"), dp("2026-12-15")} {
		if _, err := CorrectCost(ctx, pool, s, lease.ID, draft(ends), now); !errors.Is(err, ErrMustEndBy) ||
			lastDay(err) != "2026-11-30" {
			t.Errorf("correcting to end %v: error %v, want %v", ends, err, ErrMustEndBy)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM costs WHERE id = $1 AND ends_on = '2026-11-30'`, lease.ID); n != 1 {
		t.Error("a refused correction changed the cost")
	}
	if _, err := CorrectCost(ctx, pool, s, lease.ID, draft(dp("2026-10-31")), now); err != nil {
		t.Errorf("correcting to an end before the last day: %v", err)
	}

	// Changing from a date: the new row runs to the old row's end, which is by the last day here.
	if _, err := ChangeCost(ctx, pool, s, early.ID, d("2026-04-01"), "120", economics.Entry{}, now); err != nil {
		t.Errorf("changing a cost that ends by the last day: %v", err)
	}

	// Ending after the last day names it; on the last day it ends.
	if _, err := EndCost(ctx, pool, s, early.ID, d("2026-12-01"), now); !errors.Is(err, ErrMustEndBy) ||
		lastDay(err) != "2026-11-30" {
		t.Errorf("ending after the last day: error %v, want %v", err, ErrMustEndBy)
	}

	// A cost entered before the point closed, with no end, is refused a change whose new row would run
	// past the last day, and is ended on it.
	var forgotten pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO costs (id, org_id, point_id, category_id, name, kind, period_months,
		amount, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'Cleaning', 'recurring', 1, 50, '2026-01-01', now(), now())
		RETURNING id`, orgID, c, rent).Scan(&forgotten); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeCost(ctx, pool, s, forgotten, d("2026-05-01"), "60", economics.Entry{}, now); !errors.Is(err, ErrMustEndBy) ||
		lastDay(err) != "2026-11-30" {
		t.Errorf("changing a cost with no end: error %v, want %v", err, ErrMustEndBy)
	}
	if n := count(t, pool, `SELECT count(*) FROM costs WHERE point_id = $1 AND name = 'Cleaning'`, c); n != 1 {
		t.Error("a refused change added or closed a row")
	}
	if _, err := EndCost(ctx, pool, s, forgotten, d("2026-11-30"), now); err != nil {
		t.Errorf("ending on the last day: %v", err)
	}
	// So is one entered with an end after the last day.
	var late pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO costs (id, org_id, point_id, category_id, name, kind, period_months,
		amount, starts_on, ends_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'Security', 'recurring', 1, 70, '2026-01-01', '2027-03-31', now(), now())
		RETURNING id`, orgID, c, rent).Scan(&late); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeCost(ctx, pool, s, late, d("2026-05-01"), "80", economics.Entry{}, now); !errors.Is(err, ErrMustEndBy) ||
		lastDay(err) != "2026-11-30" {
		t.Errorf("changing a cost that ends after the last day: error %v, want %v", err, ErrMustEndBy)
	}
}

func TestCorrectAndDelete(t *testing.T) {
	pool, rent, lease, fine := actionsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	draft := Draft{PointID: uuid(t, pointB), CategoryID: rent, Name: "Lease", Kind: Recurring, PeriodMonths: 1,
		Amount: "900", StartsOn: d("2026-03-01"), EndsOn: dp("2026-04-30")}
	months, err := CorrectMonths(ctx, pool, s, lease, draft)
	if err != nil || fmtList(runs(months)) != "[2026-01..on]" {
		t.Errorf("correction months: %v %v", runs(months), err)
	}
	if months, err := DeleteMonths(ctx, pool, s, fine); err != nil || fmtList(runs(months)) != "[2026-03..2026-03]" {
		t.Errorf("deletion months: %v %v", runs(months), err)
	}
	if months, err := CorrectMonths(ctx, pool, s, fine, Draft{CategoryID: rent, Name: "Fine", Kind: OneOff,
		Amount: "50", StartsOn: d("2026-07-01")}); err != nil || fmtList(runs(months)) != "[2026-03..2026-03 2026-07..2026-07]" {
		t.Errorf("moving a one-off cost: %v %v", runs(months), err)
	}
	c, err := CorrectCost(ctx, pool, s, lease, draft, now)
	if err != nil {
		t.Fatalf("correct: %v", err)
	}
	if c.Amount.StringFixed(2) != "900.00" || !c.StartsOn.Equal(d("2026-03-01")) || c.EndsOn == nil ||
		c.PointName != "B" {
		t.Errorf("corrected = %+v", c)
	}
	if got, _ := MonthCosts(ctx, pool, s, 2026, time.January, Filter{PointID: uuid(t, pointB)}); len(got.Costs) != 0 {
		t.Errorf("January still has %+v", got.Costs)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND payload->'before'->('costs/' || $2::text)->>'amount' = '1000.00'
		AND payload->'after'->('costs/' || $2::text)->>'amount' = '900.00'`, ActionCorrectCost, uuidText(lease)); n != 1 {
		t.Error("the correction was not recorded with old and new values")
	}
	// Moving the cost to a closed point on or after its closing date is refused.
	moved := draft
	moved.PointID, moved.StartsOn, moved.EndsOn = uuid(t, closedP), d("2026-12-01"), nil
	if _, err := CorrectCost(ctx, pool, s, lease, moved, now); !errors.Is(err, ErrPointClosed) {
		t.Errorf("to a closed point: error %v, want %v", err, ErrPointClosed)
	}
	if err := DeleteCost(ctx, pool, s, fine); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM costs WHERE id = $1`, fine); n != 0 {
		t.Error("the cost was not deleted")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND payload->'before'->('costs/' || $2::text)->>'name' = 'Fine'`, ActionDeleteCost, uuidText(fine)); n != 1 {
		t.Error("the deletion was not recorded")
	}
	if err := DeleteCost(ctx, pool, s, fine); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting it again: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestActionsNeedCostsEditInTheReach(t *testing.T) {
	pool, rent, lease, fine := actionsFixture(t)
	ctx := context.Background()
	// The barista holds point.costs.edit at point A only: the lease at B and the shared fine are
	// outside the reach.
	b := subject(t, pool, barista)
	for _, id := range []pgtype.UUID{lease, fine} {
		if _, err := EndCost(ctx, pool, b, id, d("2026-12-31"), now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("end: error %v, want %v", err, access.ErrNotFound)
		}
		if err := DeleteCost(ctx, pool, b, id); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("delete: error %v, want %v", err, access.ErrNotFound)
		}
		if _, err := DeleteMonths(ctx, pool, b, id); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("deletion months: error %v, want %v", err, access.ErrNotFound)
		}
		if _, err := ChangeCost(ctx, pool, b, id, d("2026-12-01"), "1", economics.Entry{}, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("change: error %v, want %v", err, access.ErrNotFound)
		}
		if _, err := CorrectMonths(ctx, pool, b, id, Draft{CategoryID: rent, Name: "X", Kind: OneOff, Amount: "1",
			StartsOn: d("2026-12-01")}); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("correction months: error %v, want %v", err, access.ErrNotFound)
		}
	}
	// The viewer reads everything and changes nothing.
	if err := DeleteCost(ctx, pool, subject(t, pool, viewer), lease); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("org.costs.view deletes: error %v, want %v", err, access.ErrNotFound)
	}
	// The picker holds point.costs.edit at every point: the lease, not the shared fine, and moving the
	// lease to be shared is refused.
	p := subject(t, pool, picker)
	if _, err := EndCost(ctx, pool, p, lease, d("2026-12-31"), now); err != nil {
		t.Errorf("picker ends the lease: %v", err)
	}
	if err := DeleteCost(ctx, pool, p, fine); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("picker deletes the shared fine: error %v, want %v", err, access.ErrNotFound)
	}
	if _, err := CorrectCost(ctx, pool, p, lease, Draft{CategoryID: rent, Name: "Lease", Kind: Recurring,
		PeriodMonths: 1, Amount: "1000", StartsOn: d("2026-01-01")}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("picker makes the lease shared: error %v, want %v", err, access.ErrNotFound)
	}
}
