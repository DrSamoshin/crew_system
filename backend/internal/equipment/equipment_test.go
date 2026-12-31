package equipment

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

var now = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

const (
	orgID    = "00000000-0000-0000-0000-00000000ea01"
	otherID  = "00000000-0000-0000-0000-00000000eb01"
	pointA   = "00000000-0000-0000-0000-00000000ec01" // opens 2026-12-20
	pointB   = "00000000-0000-0000-0000-00000000ec02"
	closedP  = "00000000-0000-0000-0000-00000000ec03" // closed on 2026-12-01
	closingP = "00000000-0000-0000-0000-00000000ec05" // closes on 2027-02-01, still ahead
	foreign  = "00000000-0000-0000-0000-00000000ec04" // a point of the other organisation
	owner    = "00000000-0000-0000-0000-0000000000e1" // holds Owner
	barista  = "00000000-0000-0000-0000-0000000000e2" // point.costs.edit at point A only
	viewer   = "00000000-0000-0000-0000-0000000000e3" // org.costs.view only
	nobody   = "00000000-0000-0000-0000-0000000000e4" // org.staff.view only
)

func on(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

func uuidText(id pgtype.UUID) string {
	v, _ := id.Value()
	return v.(string)
}

func TestFigures(t *testing.T) {
	for _, c := range []struct {
		what                          string
		bought                        string
		price                         string
		life                          int
		out                           string
		monthly, written, left, until string
	}{
		// 2400 over 24 months from 1 January: eleven full months to the end of November.
		{"a grinder bought on the first", "2026-01-01", "2400", 24, "", "100.00", "1100.00", "1300.00", "2027-12-31"},
		// Bought this month: nothing is written off yet, and the last month is the 25th.
		{"bought this month", "2026-12-16", "2400", 24, "", "100.00", "0.00", "2400.00", "2028-12-31"},
		// The write-off is over: it all is written off.
		{"past its useful life", "2024-01-01", "1200", 12, "", "100.00", "1200.00", "0.00", "2024-12-31"},
		// Out of use in October: the rest goes in that month, and nothing is left.
		{"out of use", "2026-01-01", "2400", 24, "2026-10-15", "100.00", "2400.00", "0.00", "2026-10-31"},
		// Sold: the sale lowers the cost of the month out of use, not what is written off.
		{"sold", "2026-01-01", "2400", 24, "2026-10-15", "100.00", "2400.00", "0.00", "2026-10-31"},
		// Out of use this month: the month is not over, so the eleven months before it count.
		{"out of use this month", "2026-01-01", "2400", 24, "2026-12-10", "100.00", "1100.00", "1300.00", "2026-12-31"},
		// From the 16th of a 30-day month: 1000/7 a month, the first 15/30 of it (71.43), five whole
		// months to November (714.30), the rest in the eighth month.
		{"a first month from a later day", "2026-06-16", "1000", 7, "", "142.86", "785.73", "214.27", "2027-01-31"},
		// A tiny price ends the write-off before the useful life does: 0.02 a month uses up 0.06 in
		// three months of four.
		{"a tiny price", "2026-01-01", "0.06", 4, "", "0.02", "0.06", "0.00", "2026-03-31"},
	} {
		l := Listed{BoughtOn: on(c.bought), Price: decimal.RequireFromString(c.price), UsefulLifeMonths: c.life}
		if c.out != "" {
			out := on(c.out)
			l.OutOfUseOn = &out
		}
		if c.what == "sold" {
			sale := decimal.RequireFromString("500")
			l.SalePrice = &sale
		}
		figures(&l, now)
		if l.Monthly.StringFixed(2) != c.monthly || l.WrittenOff.StringFixed(2) != c.written ||
			l.Left.StringFixed(2) != c.left || l.Until.Format(time.DateOnly) != c.until {
			t.Errorf("%s: monthly %s written %s left %s until %s, want %s %s %s %s", c.what, l.Monthly, l.WrittenOff,
				l.Left, l.Until.Format(time.DateOnly), c.monthly, c.written, c.left, c.until)
		}
	}
}

// fixture: an organisation with three points (A opening on 2026-12-20, B open, one closed on
// 2026-12-01) and four employees, and another organisation with a point.
func fixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, o := range []string{orgID, otherID} {
		exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Org', now(), now())`, o)
	}
	for _, p := range []struct{ id, org, name, opens, closes string }{
		{pointA, orgID, "A", "2026-12-20", ""},
		{pointB, orgID, "B", "2026-01-01", ""},
		{closedP, orgID, "C", "2026-01-01", "2026-12-01"},
		{closingP, orgID, "D", "2026-01-01", "2027-02-01"},
		{foreign, otherID, "X", "2026-01-01", ""},
	} {
		var closes any
		if p.closes != "" {
			closes = p.closes
		}
		exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, closes_on, created_at, updated_at)
			VALUES ($1, $2, $3, 'Europe/Vilnius', $4, $5, now(), now())`, p.id, p.org, p.name, p.opens, closes)
	}
	give := func(user, name, level string, isOwner bool, rights []access.Right, point string) {
		t.Helper()
		var roleID, empID, erID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now()) RETURNING id::text`,
			level, orgID, name, isOwner).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, string(r))
		}
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`,
			orgID, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now()) RETURNING id::text`,
			empID, roleID).Scan(&erID); err != nil {
			t.Fatal(err)
		}
		if point != "" {
			exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
				VALUES (gen_random_uuid(), $1, $2, now())`, erID, point)
		}
	}
	give(owner, "Owner", "org", true, access.OwnerRights(), "")
	give(barista, "Barista", "point", false, []access.Right{access.PointCostsEdit, access.PointCostsView}, pointA)
	give(viewer, "Accountant", "org", false, []access.Right{access.OrgCostsView}, "")
	give(nobody, "HR", "org", false, []access.Right{access.OrgStaffView}, "")
	return pool
}

func subject(t *testing.T, pool *pgxpool.Pool, user string) *access.Subject {
	t.Helper()
	s, err := access.Load(context.Background(), pool, uuid(t, user), uuid(t, orgID), now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func TestAddingAnItem(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)

	// Bought before the point opens: the equipment of a coffee shop not yet open is that shop's.
	g, err := Create(ctx, pool, s, Draft{Name: " Grinder ", PointID: uuid(t, pointA), BoughtOn: on("2026-12-01"),
		Price: "2400", UsefulLifeMonths: 24}, now)
	if err != nil {
		t.Fatalf("an item before the point opens: %v", err)
	}
	if g.Name != "Grinder" || g.PointName != "A" || g.Price.StringFixed(2) != "2400.00" || g.Monthly.StringFixed(2) != "100.00" ||
		g.Left.StringFixed(2) != "2400.00" {
		t.Errorf("created = %+v", g)
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment_points WHERE equipment_id = $1 AND point_id = $2
		AND starts_on = '2026-12-01' AND ends_on IS NULL`, g.ID, pointA); n != 1 {
		t.Error("the first place was not written from the date bought")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND target_id = $2
		AND payload->'after'->('equipment/' || $2::text)->>'name' = 'Grinder'`, ActionCreateEquipment, uuidText(g.ID)); n != 1 {
		t.Error("adding the item was not recorded")
	}
	shared, err := Create(ctx, pool, s, Draft{Name: "Laptop", BoughtOn: on("2026-11-03"), Price: "900.5",
		UsefulLifeMonths: 36}, now)
	if err != nil || shared.PointID.Valid || shared.PointName != "" {
		t.Errorf("a shared item: %+v %v", shared, err)
	}
	for _, c := range []struct {
		what string
		d    Draft
		want error
	}{
		{"no name", Draft{Name: " ", BoughtOn: on("2026-11-01"), Price: "1", UsefulLifeMonths: 1}, ErrName},
		{"a negative price", Draft{Name: "X", BoughtOn: on("2026-11-01"), Price: "-1", UsefulLifeMonths: 1}, ErrPrice},
		{"three decimals", Draft{Name: "X", BoughtOn: on("2026-11-01"), Price: "1.005", UsefulLifeMonths: 1}, ErrPrice},
		{"no useful life", Draft{Name: "X", BoughtOn: on("2026-11-01"), Price: "1", UsefulLifeMonths: 0}, ErrUsefulLife},
		{"a point of another organisation", Draft{Name: "X", PointID: uuid(t, foreign), BoughtOn: on("2026-11-01"),
			Price: "1", UsefulLifeMonths: 1}, access.ErrNotFound},
	} {
		if _, err := Create(ctx, pool, s, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	// A point with a closing date, past or still ahead, is refused whatever the date bought, the
	// closing date named. See docs/operations/economics/costs.md#closing-a-point.
	var ce *ClosingError
	for _, c := range []struct {
		what, point, bought, closes string
	}{
		{"a closed point before its closing date", closedP, "2026-11-30", "2026-12-01"},
		{"a closed point on its closing date", closedP, "2026-12-01", "2026-12-01"},
		{"a closed point after its closing date", closedP, "2026-12-02", "2026-12-01"},
		{"a closing ahead, bought before it", closingP, "2026-12-10", "2027-02-01"},
		{"a closing ahead, bought on it", closingP, "2027-02-01", "2027-02-01"},
		{"a closing ahead, bought after it", closingP, "2027-03-01", "2027-02-01"},
	} {
		_, err := Create(ctx, pool, s, Draft{Name: "Kettle", PointID: uuid(t, c.point), BoughtOn: on(c.bought),
			Price: "1", UsefulLifeMonths: 1}, now)
		if !errors.As(err, &ce) || !errors.Is(err, ErrPointClosing) || ce.ClosesOn.Format(time.DateOnly) != c.closes {
			t.Errorf("%s: error %v, want %v naming %s", c.what, err, ErrPointClosing, c.closes)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM equipment WHERE name = 'Kettle'`); n != 0 {
		t.Errorf("%d items added at a point with a closing date, want none", n)
	}
	// The item goes to another point or is shared.
	if _, err := Create(ctx, pool, s, Draft{Name: "Kettle", PointID: uuid(t, pointB), BoughtOn: on("2026-11-30"),
		Price: "1", UsefulLifeMonths: 1}, now); err != nil {
		t.Errorf("another point: %v", err)
	}
	if _, err := Create(ctx, pool, s, Draft{Name: "Kettle", BoughtOn: on("2026-11-30"),
		Price: "1", UsefulLifeMonths: 1}, now); err != nil {
		t.Errorf("shared: %v", err)
	}
}

func TestAddingNeedsCostsEditAtThePlace(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	draft := func(point string) Draft {
		x := Draft{Name: "X", BoughtOn: on("2026-11-01"), Price: "1", UsefulLifeMonths: 1}
		if point != "" {
			x.PointID = uuid(t, point)
		}
		return x
	}
	for _, c := range []struct {
		user, point string
		want        error
	}{
		{barista, pointA, nil},
		{barista, pointB, access.ErrNotFound},
		{barista, "", access.ErrNotFound},
		{viewer, pointA, access.ErrNotFound},
		{nobody, "", access.ErrNotFound},
	} {
		if _, err := Create(ctx, pool, subject(t, pool, c.user), draft(c.point), now); !errors.Is(err, c.want) {
			t.Errorf("%s at %q: error %v, want %v", c.user, c.point, err, c.want)
		}
	}
}

func TestTheListAndTheCard(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, owner)
	add := func(name, point string) pgtype.UUID {
		t.Helper()
		x := Draft{Name: name, BoughtOn: on("2026-01-01"), Price: "2400", UsefulLifeMonths: 24}
		if point != "" {
			x.PointID = uuid(t, point)
		}
		l, err := Create(ctx, pool, s, x, now)
		if err != nil {
			t.Fatal(err)
		}
		return l.ID
	}
	grinder := add("Grinder", pointA)
	oven := add("Oven", pointB)
	laptop := add("Laptop", "")
	if _, err := pool.Exec(ctx, `UPDATE equipment SET out_of_use_on = '2026-10-15' WHERE id = $1`, oven); err != nil {
		t.Fatal(err)
	}
	names := func(list []Listed) []string {
		var out []string
		for _, l := range list {
			out = append(out, l.Name)
		}
		return out
	}
	for _, c := range []struct {
		user     string
		outOfUse bool
		want     string
	}{
		{owner, false, "[Grinder Laptop]"},
		{owner, true, "[Oven]"},
		{viewer, false, "[Grinder Laptop]"},
		// point.costs reaches the items standing at the role's points, and no shared item.
		{barista, false, "[Grinder]"},
		{barista, true, "[]"},
	} {
		list, err := List(ctx, pool, subject(t, pool, c.user), c.outOfUse, now)
		if err != nil || fmtList(names(list)) != c.want {
			t.Errorf("%s (out of use %v): %v %v, want %s", c.user, c.outOfUse, names(list), err, c.want)
		}
	}
	if _, err := List(ctx, pool, subject(t, pool, nobody), false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without costs.view: error %v, want %v", err, access.ErrNotFound)
	}

	// The card: the write-off to the end of November, the costs that name the item, its places.
	var category string
	if err := pool.QueryRow(ctx, `INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Service', now(), now()) RETURNING id::text`, orgID).Scan(&category); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO costs (id, org_id, equipment_id, category_id, name, kind, period_months,
		amount, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'Service contract', 'recurring', 1, 50, '2026-03-01', now(), now())`,
		orgID, grinder, category); err != nil {
		t.Fatal(err)
	}
	card, err := Get(ctx, pool, s, grinder, now)
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	if card.Price.StringFixed(2) != "2400.00" || card.Monthly.StringFixed(2) != "100.00" ||
		card.WrittenOff.StringFixed(2) != "1100.00" || card.Left.StringFixed(2) != "1300.00" ||
		card.Until.Format(time.DateOnly) != "2027-12-31" {
		t.Errorf("write-off = %+v", card.Listed)
	}
	if len(card.Costs) != 1 || card.Costs[0].Name != "Service contract" || card.Costs[0].CategoryName != "Service" {
		t.Errorf("costs = %+v", card.Costs)
	}
	if len(card.Places) != 1 || card.Places[0].PointName != "A" || card.Places[0].EndsOn != nil ||
		!card.Places[0].StartsOn.Equal(on("2026-01-01")) {
		t.Errorf("places = %+v", card.Places)
	}

	// Where an item stands now decides the reach: a kettle moved from B to A on 1 June.
	kettle := add("Kettle", pointB)
	if _, err := pool.Exec(ctx, `UPDATE equipment_points SET ends_on = '2026-05-31' WHERE equipment_id = $1`,
		kettle); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO equipment_points (id, equipment_id, point_id, starts_on, created_at)
		VALUES (gen_random_uuid(), $1, $2, '2026-06-01', now())`, kettle, pointA); err != nil {
		t.Fatal(err)
	}
	moved, err := Get(ctx, pool, subject(t, pool, barista), kettle, now)
	if err != nil || moved.PointName != "A" || len(moved.Places) != 2 || moved.Places[0].PointName != "A" ||
		moved.Places[1].PointName != "B" || moved.Places[1].EndsOn == nil {
		t.Errorf("a moved item for a reader at its new point: %+v %v", moved, err)
	}
	if _, err := Get(ctx, pool, subject(t, pool, barista), grinder, now); err != nil {
		t.Errorf("an item at the reader's point: %v", err)
	}
	for _, c := range []struct {
		what string
		user string
		id   pgtype.UUID
	}{
		{"a shared item for a point reader", barista, laptop},
		{"an item at another point for a point reader", barista, oven},
		{"no such item", owner, uuid(t, foreign)},
	} {
		if _, err := Get(ctx, pool, subject(t, pool, c.user), c.id, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s: error %v, want %v", c.what, err, access.ErrNotFound)
		}
	}
}

func fmtList(s []string) string {
	out := "["
	for i, x := range s {
		if i > 0 {
			out += " "
		}
		out += x
	}
	return out + "]"
}
