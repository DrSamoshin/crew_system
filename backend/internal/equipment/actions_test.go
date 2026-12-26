package equipment

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/costs"
)

// addGrinder adds the grinder of the documentation: 2400 over 24 months, bought on 1 Jan 2026 at the
// point.
func addGrinder(t *testing.T, pool *pgxpool.Pool, point string) Listed {
	t.Helper()
	d := Draft{Name: "Grinder", BoughtOn: on("2026-01-01"), Price: "2400", UsefulLifeMonths: 24}
	if point != "" {
		d.PointID = uuid(t, point)
	}
	g, err := Create(context.Background(), pool, subject(t, pool, owner), d, now)
	if err != nil {
		t.Fatalf("add the grinder: %v", err)
	}
	return g
}

// namedCost writes a cost that names the item straight into the table: no API writes one yet.
func namedCost(t *testing.T, pool *pgxpool.Pool, item pgtype.UUID, kind string, starts, ends string) pgtype.UUID {
	t.Helper()
	ctx := context.Background()
	var category pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM cost_categories WHERE org_id = $1`, orgID).Scan(&category); err != nil {
		if err := pool.QueryRow(ctx, `INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Maintenance', now(), now()) RETURNING id`, orgID).Scan(&category); err != nil {
			t.Fatal(err)
		}
	}
	var period, end any
	if kind == costs.Recurring {
		period = 1
	}
	if ends != "" {
		end = ends
	}
	var id pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO costs (id, org_id, equipment_id, category_id, name, kind, period_months,
		amount, starts_on, ends_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'Service', $4, $5, 10, $6, $7, now(), now()) RETURNING id`,
		orgID, item, category, kind, period, starts, end).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestMovingAnItem(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	g := addGrinder(t, pool, pointB)

	moved, err := Move(ctx, pool, s, g.ID, uuid(t, pointA), on("2026-06-15"), now)
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if moved.PointName != "A" || moved.PointID != uuid(t, pointA) {
		t.Errorf("moved = %+v", moved)
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment_points WHERE equipment_id = $1 AND point_id = $2
		AND starts_on = '2026-01-01' AND ends_on = '2026-06-14'`, g.ID, pointB); n != 1 {
		t.Error("the old place was not closed the day before")
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment_points WHERE equipment_id = $1 AND point_id = $2
		AND starts_on = '2026-06-15' AND ends_on IS NULL`, g.ID, pointA); n != 1 {
		t.Error("the new place was not opened on the date")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2`,
		ActionMoveEquipment, uuidText(g.ID)); n != 1 {
		t.Error("the move was not recorded")
	}
	// To shared.
	if moved, err := Move(ctx, pool, s, g.ID, pgtype.UUID{}, on("2026-09-01"), now); err != nil || moved.PointID.Valid {
		t.Errorf("to shared: %+v %v", moved, err)
	}

	var de *DateError
	for _, c := range []struct {
		what string
		to   pgtype.UUID
		from string
		want error
		date string
	}{
		{"on the current place's first day", uuid(t, pointB), "2026-09-01", ErrMoveDate, "2026-09-01"},
		{"before it", uuid(t, pointB), "2026-08-01", ErrMoveDate, "2026-09-01"},
		{"where it stands", pgtype.UUID{}, "2026-10-01", ErrSamePlace, ""},
		{"a point of another organisation", uuid(t, foreign), "2026-10-01", access.ErrNotFound, ""},
	} {
		_, err := Move(ctx, pool, s, g.ID, c.to, on(c.from), now)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
			continue
		}
		if c.date != "" && (!errors.As(err, &de) || de.Date.Format(time.DateOnly) != c.date) {
			t.Errorf("%s: %v names no date %s", c.what, err, c.date)
		}
	}
	// A point with a closing date, past or still ahead, is refused whatever the date of the move, the
	// closing date named. See docs/operations/economics/costs.md#closing-a-point.
	var ce *ClosingError
	for _, c := range []struct {
		what, point, from, closes string
	}{
		{"a closed point before its closing date", closedP, "2026-11-30", "2026-12-01"},
		{"a closed point on its closing date", closedP, "2026-12-01", "2026-12-01"},
		{"a closed point after its closing date", closedP, "2026-12-02", "2026-12-01"},
		{"a closing ahead, moved before it", closingP, "2026-12-10", "2027-02-01"},
		{"a closing ahead, moved after it", closingP, "2027-03-01", "2027-02-01"},
	} {
		_, err := Move(ctx, pool, s, g.ID, uuid(t, c.point), on(c.from), now)
		if !errors.As(err, &ce) || !errors.Is(err, ErrPointClosing) || ce.ClosesOn.Format(time.DateOnly) != c.closes {
			t.Errorf("%s: error %v, want %v naming %s", c.what, err, ErrPointClosing, c.closes)
		}
	}

	// Out of use: a move after that day is refused with it.
	if _, err := TakeOutOfUse(ctx, pool, s, g.ID, OutOfUse{On: on("2026-12-10")}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Move(ctx, pool, s, g.ID, uuid(t, pointB), on("2026-12-11"), now); !errors.As(err, &de) ||
		!errors.Is(err, ErrMoveDate) || de.Date.Format(time.DateOnly) != "2026-12-10" {
		t.Errorf("after out of use: %v", err)
	}
}

func TestMovingNeedsCostsEditAtBoth(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	atA := addGrinder(t, pool, pointA)
	atB := addGrinder(t, pool, pointB)
	barista := subject(t, pool, barista)
	for _, c := range []struct {
		what string
		item pgtype.UUID
		to   pgtype.UUID
	}{
		{"from A to B", atA.ID, uuid(t, pointB)},
		{"from A to shared", atA.ID, pgtype.UUID{}},
		{"from B to A", atB.ID, uuid(t, pointA)},
	} {
		if _, err := Move(ctx, pool, barista, c.item, c.to, on("2026-06-01"), now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s: error %v, want not found", c.what, err)
		}
	}
	if _, err := Move(ctx, pool, subject(t, pool, viewer), atA.ID, uuid(t, pointB), on("2026-06-01"), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a viewer: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment_points`); n != 2 {
		t.Errorf("%d places after refused moves, want 2", n)
	}
}

func TestTakingOutOfUse(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	g := addGrinder(t, pool, pointB)

	// Broken after ten months: 1000 written off, 1400 at once in the month it broke.
	p, err := PreviewOutOfUse(ctx, pool, s, g.ID, OutOfUse{On: on("2026-11-20")}, now)
	if err != nil || p.Month.Format("2006-01") != "2026-11" || p.WriteOff.StringFixed(2) != "1400.00" {
		t.Errorf("preview broken: %+v %v", p, err)
	}
	// Sold for 500: 900; sold for more than the rest, the month's costs go down.
	if p, err := PreviewOutOfUse(ctx, pool, s, g.ID, OutOfUse{On: on("2026-11-20"), SalePrice: "500"}, now); err != nil ||
		p.WriteOff.StringFixed(2) != "900.00" {
		t.Errorf("preview sold: %+v %v", p, err)
	}
	if p, err := PreviewOutOfUse(ctx, pool, s, g.ID, OutOfUse{On: on("2026-11-20"), SalePrice: "1500"}, now); err != nil ||
		p.WriteOff.StringFixed(2) != "-100.00" {
		t.Errorf("preview sold above the rest: %+v %v", p, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment WHERE out_of_use_on IS NOT NULL`); n != 0 {
		t.Error("the preview changed the item")
	}

	service := namedCost(t, pool, g.ID, costs.Recurring, "2026-02-01", "")
	contract := namedCost(t, pool, g.ID, costs.Recurring, "2026-02-01", "")
	ended := namedCost(t, pool, g.ID, costs.Recurring, "2026-02-01", "2026-05-31")

	taken, err := TakeOutOfUse(ctx, pool, s, g.ID, OutOfUse{On: on("2026-11-20"), SalePrice: "500",
		EndCosts: []pgtype.UUID{service, ended, service}}, now)
	if err != nil {
		t.Fatalf("take out of use: %v", err)
	}
	if taken.OutOfUseOn == nil || taken.OutOfUseOn.Format(time.DateOnly) != "2026-11-20" || taken.SalePrice == nil ||
		taken.SalePrice.StringFixed(2) != "500.00" || !taken.Left.IsZero() {
		t.Errorf("taken = %+v", taken)
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment WHERE id = $1 AND out_of_use_on = '2026-11-20'
		AND sale_price = 500`, g.ID); n != 1 {
		t.Error("the item was not taken out of use")
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment_points WHERE equipment_id = $1 AND ends_on IS NULL`, g.ID); n != 1 {
		t.Error("the last place did not stay open")
	}
	for _, c := range []struct {
		what string
		id   pgtype.UUID
		ends string
	}{
		{"the named cost", service, "2026-11-20"},
		{"the cost left running", contract, ""},
		{"the cost that already ended", ended, "2026-05-31"},
	} {
		var got pgtype.Date
		if err := pool.QueryRow(ctx, `SELECT ends_on FROM costs WHERE id = $1`, c.id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if (c.ends == "" && got.Valid) || (c.ends != "" && (!got.Valid || got.Time.Format(time.DateOnly) != c.ends)) {
			t.Errorf("%s ends %v, want %q", c.what, got, c.ends)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND payload->'after'->('costs/' || $3::text)->>'ends_on' = '2026-11-20'
		AND payload->'after'->('equipment/' || $2::text)->>'out_of_use_on' = '2026-11-20'`,
		ActionTakeEquipmentOutOfUse, uuidText(g.ID), uuidText(service)); n != 1 {
		t.Error("taking out of use was not recorded with the cost it ended")
	}
	if _, err := TakeOutOfUse(ctx, pool, s, g.ID, OutOfUse{On: on("2026-12-01")}, now); !errors.Is(err, ErrOutOfUse) {
		t.Errorf("again: %v, want %v", err, ErrOutOfUse)
	}
}

func TestTakingOutOfUseIsRefused(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	g := addGrinder(t, pool, pointB)
	other := addGrinder(t, pool, pointB)
	if _, err := Move(ctx, pool, s, g.ID, uuid(t, pointA), on("2026-06-01"), now); err != nil {
		t.Fatal(err)
	}
	oneOff := namedCost(t, pool, g.ID, costs.OneOff, "2026-03-01", "")
	later := namedCost(t, pool, g.ID, costs.Recurring, "2026-12-01", "")
	othersCost := namedCost(t, pool, other.ID, costs.Recurring, "2026-03-01", "")
	var de *DateError
	for _, c := range []struct {
		what string
		o    OutOfUse
		want error
	}{
		{"before the current place's first day", OutOfUse{On: on("2026-05-31")}, ErrOutOfUseDate},
		{"a malformed sale price", OutOfUse{On: on("2026-07-01"), SalePrice: "1.005"}, ErrPrice},
		{"a one-off cost", OutOfUse{On: on("2026-07-01"), EndCosts: []pgtype.UUID{oneOff}}, costs.ErrNotRecurring},
		{"a cost starting after the date", OutOfUse{On: on("2026-07-01"), EndCosts: []pgtype.UUID{later}}, costs.ErrEndDate},
		{"another item's cost", OutOfUse{On: on("2026-07-01"), EndCosts: []pgtype.UUID{othersCost}}, access.ErrNotFound},
	} {
		if _, err := TakeOutOfUse(ctx, pool, s, g.ID, c.o, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	if _, err := PreviewOutOfUse(ctx, pool, s, g.ID, OutOfUse{On: on("2026-05-31")}, now); !errors.As(err, &de) ||
		de.Date.Format(time.DateOnly) != "2026-06-01" {
		t.Errorf("preview before the current place: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment WHERE out_of_use_on IS NOT NULL`); n != 0 {
		t.Error("a refused request took the item out of use")
	}
	// Costs.edit where it stands now: the barista holds it at A, not at B.
	barista := subject(t, pool, barista)
	if _, err := PreviewOutOfUse(ctx, pool, barista, other.ID, OutOfUse{On: on("2026-07-01")}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("preview at B by the barista: %v", err)
	}
	if _, err := TakeOutOfUse(ctx, pool, barista, other.ID, OutOfUse{On: on("2026-07-01")}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("at B by the barista: %v", err)
	}
	if _, err := TakeOutOfUse(ctx, pool, barista, g.ID, OutOfUse{On: on("2026-07-01")}, now); err != nil {
		t.Errorf("at A by the barista: %v", err)
	}
}

func TestDeletingAnItem(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	mistake := addGrinder(t, pool, pointB)
	if _, err := Move(ctx, pool, s, mistake.ID, uuid(t, pointA), on("2026-06-01"), now); err != nil {
		t.Fatal(err)
	}
	withCosts := addGrinder(t, pool, pointB)
	namedCost(t, pool, withCosts.ID, costs.OneOff, "2026-03-01", "")

	if err := Delete(ctx, pool, subject(t, pool, viewer), mistake.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a viewer: %v", err)
	}
	if err := Delete(ctx, pool, s, withCosts.ID, now); !errors.Is(err, ErrHasCosts) {
		t.Errorf("an item with costs: %v, want %v", err, ErrHasCosts)
	}
	if err := Delete(ctx, pool, s, mistake.ID, now); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment WHERE id = $1`, mistake.ID) +
		count(t, pool, `SELECT count(*) FROM equipment_points WHERE equipment_id = $1`, mistake.ID); n != 0 {
		t.Error("the item or its places are left")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND payload->'before'->('equipment/' || $2::text)->>'name' = 'Grinder'`, ActionDeleteEquipment,
		uuidText(mistake.ID)); n != 1 {
		t.Error("deleting was not recorded")
	}
	if err := Delete(ctx, pool, s, mistake.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
}
