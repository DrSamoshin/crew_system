package costs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
)

func TestSegments(t *testing.T) {
	a, b := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	places := []itemPlace{
		{PointID: a, StartsOn: d("2026-01-01"), EndsOn: dp("2026-06-15")},
		{PointID: b, StartsOn: d("2026-06-16")},
	}
	got := segments(places, d("2026-03-01"), nil)
	if len(got) != 2 || !got[0].From.Equal(d("2026-03-01")) || !got[0].To.Equal(d("2026-06-15")) ||
		!got[1].From.Equal(d("2026-06-16")) || got[1].To != nil {
		t.Errorf("on and on: %+v", got)
	}
	if got := segments(places, d("2026-07-01"), dp("2026-07-31")); len(got) != 1 || got[0].PointID != b ||
		!got[0].To.Equal(d("2026-07-31")) {
		t.Errorf("after the move: %+v", got)
	}
	if got := segments(places, d("2026-02-01"), dp("2026-02-01")); len(got) != 1 || got[0].PointID != a {
		t.Errorf("one day: %+v", got)
	}
}

func TestItemParts(t *testing.T) {
	a, b := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	// Moved from shared to B and then to A in June; A was created before B.
	places := []itemPlace{
		{StartsOn: d("2026-01-01"), EndsOn: dp("2026-06-10")},
		{PointID: b, PointName: "B", StartsOn: d("2026-06-11"), EndsOn: dp("2026-06-20")},
		{PointID: a, PointName: "A", StartsOn: d("2026-06-21")},
	}
	rank := map[pgtype.UUID]int{a: 0, b: 1}
	c := Cost{Kind: Recurring, PeriodMonths: 1, Amount: dec("100"), StartsOn: d("2026-01-01")}
	parts := itemParts(c, places, rank, 2026, time.June)
	// 10 days each: 33.33 each and the cent left to the point created first.
	if len(parts) != 3 || parts[0].PointID != a || parts[0].InMonth.StringFixed(2) != "33.34" ||
		parts[1].PointID != b || parts[1].InMonth.StringFixed(2) != "33.33" ||
		parts[2].PointID.Valid || parts[2].InMonth.StringFixed(2) != "33.33" {
		t.Errorf("parts = %+v", parts)
	}
	one := Cost{Kind: OneOff, Amount: dec("40"), StartsOn: d("2026-06-15")}
	if parts := itemParts(one, places, rank, 2026, time.June); len(parts) != 1 || parts[0].PointID != b ||
		parts[0].PointName != "B" || parts[0].InMonth.StringFixed(2) != "40.00" {
		t.Errorf("a one-off cost falls on the place of its date: %+v", parts)
	}
	if parts := itemParts(c, places, rank, 2026, time.July); len(parts) != 1 || parts[0].PointID != a ||
		parts[0].InMonth.StringFixed(2) != "100.00" {
		t.Errorf("a month at one place: %+v", parts)
	}
}

// addItem writes an item of the organisation and its places straight into the tables: the equipment
// package writes them through its API, and importing it here would be a cycle. Places are given as
// point (empty for shared), first day and last day (empty for the current place).
func addItem(t *testing.T, pool *pgxpool.Pool, bought string, out string, places ...[3]string) pgtype.UUID {
	t.Helper()
	ctx := context.Background()
	var outOn any
	if out != "" {
		outOn = out
	}
	var id pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO equipment (id, org_id, name, bought_on, price, useful_life_months,
		out_of_use_on, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'Grinder', $2, 2400, 24, $3, now(), now())
		RETURNING id`, orgID, bought, outOn).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, p := range places {
		var point, ends any
		if p[0] != "" {
			point = p[0]
		}
		if p[2] != "" {
			ends = p[2]
		}
		if _, err := pool.Exec(ctx, `INSERT INTO equipment_points (id, equipment_id, point_id, starts_on, ends_on,
			created_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, now())`, id, point, p[1], ends); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func TestACostThatNamesAnItem(t *testing.T) {
	pool, rent, _ := costsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	grinder := addItem(t, pool, "2026-01-01", "", [3]string{pointB, "2026-01-01", "2026-06-15"},
		[3]string{pointA, "2026-06-16", ""})

	service := Draft{EquipmentID: grinder, CategoryID: rent, Name: "Service", Kind: Recurring, PeriodMonths: 1,
		Amount: "300", StartsOn: d("2026-03-01")}
	c, err := CreateCost(ctx, pool, s, service, now)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if c.EquipmentID != grinder || c.EquipmentName != "Grinder" || c.PointID != uuid(t, pointB) || c.PointName != "B" {
		t.Errorf("created = %+v", c)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM costs WHERE id = $1 AND equipment_id = $2 AND point_id IS NULL`,
		c.ID, grinder).Scan(&n); err != nil || n != 1 {
		t.Errorf("the row has the item and no point: %d %v", n, err)
	}

	// June is divided by the move; past months stay where they were.
	june, err := MonthCosts(ctx, pool, s, 2026, time.June, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(june.Costs) != 2 || june.Total.StringFixed(2) != "300.00" {
		t.Fatalf("june = %+v", june)
	}
	for _, m := range june.Costs {
		if m.InMonth.StringFixed(2) != "150.00" || m.EquipmentName != "Grinder" {
			t.Errorf("a part of june: %+v", m)
		}
	}
	atA, err := MonthCosts(ctx, pool, s, 2026, time.June, Filter{PointID: uuid(t, pointA)})
	if err != nil || len(atA.Costs) != 1 || atA.Costs[0].PointName != "A" || atA.Total.StringFixed(2) != "150.00" {
		t.Errorf("june at A: %+v %v", atA, err)
	}
	if april, err := MonthCosts(ctx, pool, s, 2026, time.April, Filter{PointID: uuid(t, pointA)}); err != nil ||
		len(april.Costs) != 0 {
		t.Errorf("april at A: %+v %v", april, err)
	}
	shared, err := MonthCosts(ctx, pool, s, 2026, time.June, Filter{Shared: true})
	if err != nil || len(shared.Costs) != 0 {
		t.Errorf("shared in june: %+v %v", shared, err)
	}

	// Not before the item was bought.
	early := service
	early.StartsOn = d("2025-12-31")
	var be *BoughtError
	if _, err := CreateCost(ctx, pool, s, early, now); !errors.As(err, &be) || be.BoughtOn.Format(time.DateOnly) != "2026-01-01" {
		t.Errorf("before bought: %v", err)
	}
	if _, err := CorrectCost(ctx, pool, s, c.ID, early, now); !errors.Is(err, ErrBeforeBought) {
		t.Errorf("corrected before bought: %v", err)
	}
	foreignItem := service
	foreignItem.EquipmentID = pgtype.UUID{Bytes: [16]byte{9}, Valid: true}
	if _, err := CreateCost(ctx, pool, s, foreignItem, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an unknown item: %v", err)
	}

	// Changed from a date: the new row names the item too.
	changed, err := ChangeCost(ctx, pool, s, c.ID, d("2026-07-01"), "400", economics.Entry{}, now)
	if err != nil || changed.EquipmentID != grinder || changed.PointID != uuid(t, pointA) {
		t.Errorf("changed: %+v %v", changed, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM costs WHERE equipment_id = $1 AND point_id IS NULL`,
		grinder).Scan(&n); err != nil || n != 2 {
		t.Errorf("%d rows name the item, want 2: %v", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action = $1
		AND payload->'after'->('costs/' || $2::text)->>'equipment_id' = $3::text`, ActionCreateCost, uuidText(c.ID),
		uuidText(grinder)).Scan(&n); err != nil || n != 1 {
		t.Errorf("adding it was not recorded with the item: %d %v", n, err)
	}
}

func TestACostOfAnItemNeedsCostsEditWhereItStands(t *testing.T) {
	pool, rent, _ := costsFixture(t)
	ctx := context.Background()
	atA := addItem(t, pool, "2026-01-01", "", [3]string{pointA, "2026-01-01", ""})
	moved := addItem(t, pool, "2026-01-01", "", [3]string{pointB, "2026-01-01", "2026-06-15"},
		[3]string{pointA, "2026-06-16", ""})
	b := subject(t, pool, barista)
	draft := func(item pgtype.UUID, starts string) Draft {
		return Draft{EquipmentID: item, CategoryID: rent, Name: "Service", Kind: Recurring, PeriodMonths: 1,
			Amount: "10", StartsOn: d(starts)}
	}
	c, err := CreateCost(ctx, pool, b, draft(atA, "2026-02-01"), now)
	if err != nil {
		t.Fatalf("an item at A: %v", err)
	}
	if _, err := CreateCost(ctx, pool, b, draft(moved, "2026-02-01"), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an item that stood at B: %v", err)
	}
	if _, err := CreateCost(ctx, pool, b, draft(moved, "2026-07-01"), now); err != nil {
		t.Errorf("only the days at A: %v", err)
	}
	o := subject(t, pool, owner)
	other, err := CreateCost(ctx, pool, o, draft(moved, "2026-02-01"), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := DeleteCost(ctx, pool, b, other.ID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting a cost charged at B: %v", err)
	}
	if _, err := CorrectCost(ctx, pool, b, c.ID, draft(moved, "2026-07-01"), now); err != nil {
		t.Errorf("correcting to the days at A: %v", err)
	}
	if _, err := CorrectCost(ctx, pool, b, c.ID, draft(moved, "2026-02-01"), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("correcting to days at B: %v", err)
	}
}

func TestACostOfAnItemAtAClosedPoint(t *testing.T) {
	pool, rent, _ := costsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	// Out of use at the point closed on 2026-12-01: its costs stay there.
	gone := addItem(t, pool, "2026-01-01", "2026-11-15", [3]string{closedP, "2026-01-01", ""})
	draft := Draft{EquipmentID: gone, CategoryID: rent, Name: "Contract", Kind: Recurring, PeriodMonths: 1,
		Amount: "10", StartsOn: d("2026-02-01")}
	if _, err := CreateCost(ctx, pool, s, draft, now); lastDay(err) != "2026-11-30" {
		t.Errorf("no end: %v", err)
	}
	draft.EndsOn = dp("2026-11-30")
	c, err := CreateCost(ctx, pool, s, draft, now)
	if err != nil {
		t.Fatalf("ending by the last day: %v", err)
	}
	if _, err := EndCost(ctx, pool, s, c.ID, d("2026-12-01"), now); lastDay(err) != "2026-11-30" {
		t.Errorf("ended after the last day: %v", err)
	}
	oneOff := Draft{EquipmentID: gone, CategoryID: rent, Name: "Fix", Kind: OneOff, Amount: "10", StartsOn: d("2026-12-01")}
	if _, err := CreateCost(ctx, pool, s, oneOff, now); !errors.Is(err, ErrPointClosed) {
		t.Errorf("a one-off cost on the closing date: %v", err)
	}
}

func TestReachFollowsTheItemDayByDay(t *testing.T) {
	pool, rent, _ := costsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	// Shared, then at A from 16 June.
	item := addItem(t, pool, "2026-01-01", "", [3]string{"", "2026-01-01", "2026-06-15"},
		[3]string{pointA, "2026-06-16", ""})
	c, err := CreateCost(ctx, pool, s, Draft{EquipmentID: item, CategoryID: rent, Name: "Service", Kind: Recurring,
		PeriodMonths: 1, Amount: "300", StartsOn: d("2026-01-01")}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right")
		SELECT gen_random_uuid(), id, 'point.costs.view' FROM roles WHERE name = 'Barista' AND org_id = $1`, orgID); err != nil {
		t.Fatal(err)
	}
	b := subject(t, pool, barista)
	june, err := MonthCosts(ctx, pool, b, 2026, time.June, Filter{})
	if err != nil || len(june.Costs) != 1 || june.Costs[0].PointID != uuid(t, pointA) ||
		june.Total.StringFixed(2) != "150.00" {
		t.Errorf("june at A only: %+v %v", june, err)
	}
	if may, err := MonthCosts(ctx, pool, b, 2026, time.May, Filter{}); err != nil || len(may.Costs) != 0 {
		t.Errorf("may, shared, is hidden: %+v %v", may, err)
	}
	if shared, err := MonthCosts(ctx, pool, s, 2026, time.May, Filter{Shared: true}); err != nil ||
		len(shared.Costs) != 1 || shared.Total.StringFixed(2) != "300.00" {
		t.Errorf("may among the shared costs: %+v %v", shared, err)
	}
	// Editing it needs costs.edit at every place, shared included: turning it into a shared cost too.
	if err := DeleteCost(ctx, pool, b, c.ID); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting a cost charged to shared: %v", err)
	}
	atA, err := CreateCost(ctx, pool, b, Draft{EquipmentID: item, CategoryID: rent, Name: "Repair", Kind: OneOff,
		Amount: "10", StartsOn: d("2026-07-01")}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CorrectCost(ctx, pool, b, atA.ID, Draft{CategoryID: rent, Name: "Repair", Kind: OneOff, Amount: "10",
		StartsOn: d("2026-07-01")}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("correcting it into a shared cost: %v", err)
	}
}

func TestACostOfAnItemOutOfUseStaysOnItsLastPlace(t *testing.T) {
	pool, rent, _ := costsFixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	gone := addItem(t, pool, "2026-01-01", "2026-05-20", [3]string{pointB, "2026-01-01", "2026-03-31"},
		[3]string{pointA, "2026-04-01", ""})
	if _, err := CreateCost(ctx, pool, s, Draft{EquipmentID: gone, CategoryID: rent, Name: "Contract", Kind: Recurring,
		PeriodMonths: 1, Amount: "100", StartsOn: d("2026-01-01")}, now); err != nil {
		t.Fatal(err)
	}
	sept, err := MonthCosts(ctx, pool, s, 2026, time.September, Filter{PointID: uuid(t, pointA)})
	if err != nil || len(sept.Costs) != 1 || sept.Total.StringFixed(2) != "100.00" {
		t.Errorf("september, after out of use, at A: %+v %v", sept, err)
	}
	if feb, err := MonthCosts(ctx, pool, s, 2026, time.February, Filter{PointID: uuid(t, pointB)}); err != nil ||
		feb.Total.StringFixed(2) != "100.00" {
		t.Errorf("february stays at B: %+v %v", feb, err)
	}
}
