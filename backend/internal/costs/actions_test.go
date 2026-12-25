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
	c, err := ChangeCost(ctx, pool, s, lease, d("2026-06-01"), "1200", now)
	if err != nil {
		t.Fatalf("change: %v", err)
	}
	if c.ID == lease || c.Amount.StringFixed(2) != "1200.00" || !c.StartsOn.Equal(d("2026-06-01")) || c.EndsOn != nil {
		t.Errorf("new row = %+v", c)
	}
	for _, m := range []struct {
		month time.Month
		want  string
	}{{time.May, "1000.00"}, {time.June, "1200.00"}} {
		got, err := MonthCosts(ctx, pool, s, 2026, m.month, Filter{PointID: uuid(t, pointB)})
		if err != nil || got.Total.StringFixed(2) != m.want || len(got.Costs) != 1 {
			t.Errorf("%s: %+v %v, want %s", m.month, got, err, m.want)
		}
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
		if _, err := ChangeCost(ctx, pool, s, x.id, d(x.from), "1", now); !errors.Is(err, x.want) {
			t.Errorf("%s: error %v, want %v", x.what, err, x.want)
		}
	}
	if _, err := ChangeCost(ctx, pool, s, c.ID, d("2026-07-01"), "1.005", now); !errors.Is(err, ErrAmount) {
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
	// A closed point refuses a date on or after its closing date.
	c, err := CreateCost(ctx, pool, s, Draft{PointID: uuid(t, closedP), CategoryID: rent, Name: "Lease C",
		Kind: Recurring, PeriodMonths: 1, Amount: "100", StartsOn: d("2026-01-01")}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EndCost(ctx, pool, s, c.ID, d("2026-12-01"), now); !errors.Is(err, ErrPointClosed) {
		t.Errorf("ending on the closing date: error %v, want %v", err, ErrPointClosed)
	}
	if _, err := ChangeCost(ctx, pool, s, c.ID, d("2026-12-05"), "1", now); !errors.Is(err, ErrPointClosed) {
		t.Errorf("changing after the closing date: error %v, want %v", err, ErrPointClosed)
	}
	if _, err := EndCost(ctx, pool, s, c.ID, d("2026-11-30"), now); err != nil {
		t.Errorf("ending on the last day: %v", err)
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
	if c.Amount.StringFixed(2) != "900.00" || !c.StartsOn.Equal(d("2026-03-01")) || c.EndsOn == nil {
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
		if _, err := ChangeCost(ctx, pool, b, id, d("2026-12-01"), "1", now); !errors.Is(err, access.ErrNotFound) {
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
