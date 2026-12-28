package points

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/inway"
)

// The fixture's Mira opened on 2026-01-01; Harbour opens on 2027-03-01. In Vilnius, now is
// 2026-12-14.

func starts(t *testing.T, pool *pgxpool.Pool, point string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT starts_on::text FROM point_hours WHERE point_id = $1 ORDER BY starts_on`, point)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func TestNameAndAddressChangeFreely(t *testing.T) {
	pool := fixture(t)
	p, err := Update(context.Background(), pool, load(t, pool, editor), uuid(t, mira),
		Change{Name: "Mira corner", Address: "Mira 3", Timezone: "Europe/Vilnius", OpensOn: day("2026-01-01")}, now)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if p.Name != "Mira corner" || p.Address != "Mira 3" || p.Status != StatusWorking {
		t.Errorf("point = %+v", p)
	}
}

func TestTimezoneAndOpeningChangeOnlyBeforeOpening(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	for name, c := range map[string]Change{
		"the timezone":     {Name: "Mira", Timezone: "Europe/Riga", OpensOn: day("2026-01-01")},
		"the opening date": {Name: "Mira", Timezone: "Europe/Vilnius", OpensOn: day("2026-02-01")},
	} {
		if _, err := Update(ctx, pool, s, uuid(t, mira), c, now); !errors.Is(err, ErrOpened) {
			t.Errorf("%s of an opened point: error %v, want %v", name, err, ErrOpened)
		}
	}
	if _, err := Update(ctx, pool, s, uuid(t, mira),
		Change{Name: "HARBOUR", Timezone: "Europe/Vilnius", OpensOn: day("2026-01-01")}, now); !errors.Is(err, ErrNameTaken) {
		t.Errorf("a name taken: error %v, want %v", err, ErrNameTaken)
	}
	if _, err := Update(ctx, pool, s, uuid(t, harbour),
		Change{Name: "Harbour", Timezone: "Europe/Vilnius", OpensOn: day("2026-12-13")}, now); !errors.Is(err, ErrPast) {
		t.Errorf("an opening date in the past: error %v, want %v", err, ErrPast)
	}
	if _, err := Update(ctx, pool, load(t, pool, viewer), uuid(t, harbour),
		Change{Name: "Harbour", Timezone: "Europe/Riga", OpensOn: day("2027-03-01")}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.points.edit: error %v, want %v", err, access.ErrNotFound)
	}

	// Harbour has not opened: both change, and its hours move with the opening date.
	p, err := Update(ctx, pool, s, uuid(t, harbour),
		Change{Name: "Harbour", Timezone: "Europe/Riga", OpensOn: day("2027-01-15")}, now)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if p.Timezone != "Europe/Riga" || !p.OpensOn.Equal(day("2027-01-15")) || p.Hours["sunday"].Open != "10:00" {
		t.Errorf("point = %+v", p)
	}
	if got := starts(t, pool, harbour); len(got) != 1 || got[0] != "2027-01-15" {
		t.Errorf("hours from %v, want [2027-01-15]", got)
	}
}

func TestMovingTheOpeningLaterKeepsTheHoursInForceThen(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	if _, err := ChangeHours(ctx, pool, s, uuid(t, harbour), Hours{"monday": {Open: "07:00", Close: "15:00"}},
		day("2027-05-01"), now); err != nil {
		t.Fatalf("ChangeHours: %v", err)
	}
	p, err := Update(ctx, pool, s, uuid(t, harbour),
		Change{Name: "Harbour", Timezone: "Europe/Vilnius", OpensOn: day("2027-06-01")}, now)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := starts(t, pool, harbour); len(got) != 1 || got[0] != "2027-06-01" {
		t.Errorf("hours from %v, want [2027-06-01]", got)
	}
	if p.Hours["monday"].Open != "07:00" {
		t.Errorf("hours = %v, want those from 2027-05-01", p.Hours)
	}
}

func TestHoursChangeFromTodayOrLater(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	h := Hours{"friday": {Open: "10:00", Close: "22:00"}}
	for name, c := range map[string]struct {
		point string
		from  string
		want  error
	}{
		"yesterday on the point's own day": {mira, "2026-12-13", ErrPast},
		"today, where a row is in force":   {mira, "2026-12-14", ErrHoursExist},
		"before the point opens":           {harbour, "2027-01-01", ErrBeforeOpening},
	} {
		if _, err := ChangeHours(ctx, pool, s, uuid(t, c.point), h, day(c.from), now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
	if _, err := ChangeHours(ctx, pool, s, uuid(t, mira), Hours{"funday": {Open: "10:00", Close: "22:00"}},
		day("2027-02-01"), now); !errors.Is(err, ErrHours) {
		t.Errorf("an unknown weekday: error %v, want %v", err, ErrHours)
	}
	// A row from a later day is not yet in force: it is replaced.
	if _, err := ChangeHours(ctx, pool, s, uuid(t, mira), h, day("2027-01-01"), now); err != nil {
		t.Fatalf("replace the row from 2027-01-01: %v", err)
	}
	if _, err := ChangeHours(ctx, pool, s, uuid(t, mira), h, day("2027-02-01"), now); err != nil {
		t.Fatalf("a new row from 2027-02-01: %v", err)
	}

	history, err := History(ctx, pool, load(t, pool, viewer), uuid(t, mira))
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	var got []string
	for _, r := range history {
		got = append(got, r.StartsOn.Format(time.DateOnly))
	}
	want := []string{"2027-02-01", "2027-01-01", "2026-12-14", "2026-01-01"}
	if len(got) != len(want) {
		t.Fatalf("history = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("history = %v, want %v", got, want)
		}
	}
	if history[1].Hours["friday"].Open != "10:00" || history[2].Hours["monday"].Open != "08:00" {
		t.Errorf("history = %+v: the later row replaced, the row in force kept", history)
	}
	if _, err := History(ctx, pool, load(t, pool, nobody), uuid(t, mira)); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.points.view: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestClosingAPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-13"), now, false, false, false, false, false, false); !errors.Is(err, ErrPast) {
		t.Errorf("from yesterday: error %v, want %v", err, ErrPast)
	}
	if _, err := Close(ctx, pool, s, uuid(t, harbour), day("2027-03-01"), now, false, false, false, false, false, false); !errors.Is(err, ErrNotAfterOpening) {
		t.Errorf("on its opening date: error %v, want %v", err, ErrNotAfterOpening)
	}
	if _, err := Close(ctx, pool, load(t, pool, viewer), uuid(t, mira), day("2026-12-20"), now, false, false, false, false, false, false); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.points.edit: error %v, want %v", err, access.ErrNotFound)
	}
	// A shift on or after the closing date is in the way, and named.
	for _, q := range []string{
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000cc09', 'org', '` + orgID + `', 'Cleaner', now(), now())`,
		`INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000ee09', '` + orgID + `', 'Vera', now(), now())`,
		`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-0000000005b1', '` + mira + `', '2026-12-20', '2026-12-20 08:00Z',
			'2026-12-20 12:00Z', now(), now())`,
		`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, created_by,
			created_at, updated_at) VALUES (gen_random_uuid(), '00000000-0000-0000-0000-0000000005b1',
			'00000000-0000-0000-0000-00000000ee09', '00000000-0000-0000-0000-00000000cc09', '2026-12-20 08:00Z',
			'2026-12-20 12:00Z', '` + editor + `', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, false, false, false)
	if !errors.Is(err, ErrScheduled) || !strings.Contains(err.Error(), "on 2026-12-20") ||
		strings.Contains(err.Error(), "Vera") {
		t.Errorf("a shift on the closing date: error %v, want it named without the employee", err)
	}
	// With point_close_names_employee the employee is named too.
	_, err = Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, true, false, false, false, false, false)
	var named interface{ Params() map[string]any }
	if !errors.Is(err, ErrScheduled) || !strings.Contains(err.Error(), "on 2026-12-20, 10:00–14:00, Vera") ||
		!errors.As(err, &named) {
		t.Fatalf("a shift on the closing date, naming employees: error %v, want the employee named", err)
	}
	if shifts, _ := named.Params()["shifts"].([]inway.Shift); len(shifts) != 1 || shifts[0].Employee != "Vera" {
		t.Errorf("params = %+v, want the shift with its employee", named.Params())
	}
	for _, q := range []string{`DELETE FROM shift_assignments`, `DELETE FROM shifts`} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-14"), now, false, false, false, false, false, false)
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	if p.Status != StatusClosed || p.ClosesOn == nil || !p.ClosesOn.Equal(day("2026-12-14")) {
		t.Errorf("point = %+v, want closed since today", p)
	}
	// A closed point does not reopen.
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2027-01-01"), now, false, false, false, false, false, false); !errors.Is(err, ErrClosed) {
		t.Errorf("closing again: error %v, want %v", err, ErrClosed)
	}
}

func TestRecurringCostsThatRunOnRefuseClosing(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	var category string
	if err := pool.QueryRow(ctx, `INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Rent', now(), now()) RETURNING id::text`, orgID).Scan(&category); err != nil {
		t.Fatal(err)
	}
	cost := func(name, kind string, period, ends any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO costs (id, org_id, point_id, category_id, name, kind, period_months,
			amount, starts_on, ends_on, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, 100,
			'2026-01-01', $7, now(), now()) RETURNING id::text`, orgID, mira, category, name, kind, period, ends).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	lease := cost("Lease", "recurring", 1, nil)
	cleaning := cost("Cleaning", "recurring", 3, "2026-12-20")
	cost("Ended", "recurring", 1, "2026-12-19")
	cost("Repair", "one_off", nil, nil)

	// Without the costs feature closing behaves as before: the costs do not count.
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, false, false, false); err != nil {
		t.Fatalf("closing without the feature: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE points SET closes_on = NULL WHERE id = $1`, mira); err != nil {
		t.Fatal(err)
	}

	_, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, true, false, false, false, false)
	var named interface{ Params() map[string]any }
	if !errors.Is(err, ErrCostsRunOn) || !errors.As(err, &named) {
		t.Fatalf("recurring costs running on: error %v, want %v", err, ErrCostsRunOn)
	}
	got, _ := named.Params()["costs"].([]NamedCost)
	names := map[string]string{}
	for _, c := range got {
		names[c.ID] = c.Name
	}
	if len(got) != 2 || names[lease] != "Lease" || names[cleaning] != "Cleaning" {
		t.Errorf("costs named = %+v, want Lease and Cleaning", got)
	}
	var closesOn *time.Time
	if err := pool.QueryRow(ctx, `SELECT closes_on FROM points WHERE id = $1`, mira).Scan(&closesOn); err != nil ||
		closesOn != nil {
		t.Errorf("the point was closed: %v %v", closesOn, err)
	}
	var unchanged int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM costs WHERE (id = $1 AND ends_on IS NULL)
		OR (id = $2 AND ends_on = '2026-12-20')`, lease, cleaning).Scan(&unchanged); err != nil || unchanged != 2 {
		t.Errorf("the refusal changed a cost: %d %v", unchanged, err)
	}

	// With the costs ended before the closing date the point closes.
	if _, err := pool.Exec(ctx, `UPDATE costs SET ends_on = '2026-12-19' WHERE id IN ($1, $2)`, lease, cleaning); err != nil {
		t.Fatal(err)
	}
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, true, false, false, false, false); err != nil {
		t.Errorf("closing with the costs ended: %v", err)
	}
}

func TestEquipmentThatStandsRefusesClosing(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	item := func(name, out string) string {
		t.Helper()
		var id string
		var o any
		if out != "" {
			o = out
		}
		if err := pool.QueryRow(ctx, `INSERT INTO equipment (id, org_id, name, bought_on, price, useful_life_months,
			out_of_use_on, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, '2026-01-01', 1200, 12, $3, now(),
			now()) RETURNING id::text`, orgID, name, o).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	place := func(item string, point any, starts string, ends any) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO equipment_points (id, equipment_id, point_id, starts_on, ends_on,
			created_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, now())`, item, point, starts, ends); err != nil {
			t.Fatal(err)
		}
	}
	grinder := item("Grinder", "")
	place(grinder, mira, "2026-01-01", nil)
	oven := item("Oven", "")
	place(oven, nil, "2026-01-01", "2026-12-24")
	place(oven, mira, "2026-12-25", nil) // moves in after the closing date
	broken := item("Broken kettle", "2026-12-10")
	place(broken, mira, "2026-01-01", nil)
	gone := item("Laptop", "")
	place(gone, mira, "2026-01-01", "2026-12-19")
	place(gone, nil, "2026-12-20", nil)
	var category, service string
	if err := pool.QueryRow(ctx, `INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Service', now(), now()) RETURNING id::text`, orgID).Scan(&category); err != nil {
		t.Fatal(err)
	}
	// The grinder in use takes its contract with it when it moves: it does not count.
	if _, err := pool.Exec(ctx, `INSERT INTO costs (id, org_id, equipment_id, category_id, name, kind, period_months,
		amount, starts_on, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, 'Grinder contract',
		'recurring', 1, 10, '2026-01-01', now(), now())`, orgID, grinder, category); err != nil {
		t.Fatal(err)
	}
	// The kettle is out of use, its last place is the point, and its contract runs on.
	if err := pool.QueryRow(ctx, `INSERT INTO costs (id, org_id, equipment_id, category_id, name, kind, period_months,
		amount, starts_on, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, 'Kettle contract',
		'recurring', 1, 10, '2026-01-01', now(), now()) RETURNING id::text`, orgID, broken, category).Scan(&service); err != nil {
		t.Fatal(err)
	}
	reopen := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE points SET closes_on = NULL WHERE id = $1`, mira); err != nil {
			t.Fatal(err)
		}
	}

	// Without the equipment feature closing behaves as with costs alone.
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, true, false, false, false, false); err != nil {
		t.Fatalf("closing without the feature: %v", err)
	}
	reopen()

	_, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, true, true, false, false, false)
	var costs *CostsError
	if !errors.As(err, &costs) || len(costs.Costs) != 1 || costs.Costs[0].ID != service {
		t.Fatalf("a cost naming an item whose last place is the point: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE costs SET ends_on = '2026-12-19' WHERE id = $1`, service); err != nil {
		t.Fatal(err)
	}

	_, err = Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, true, true, false, false, false)
	var named *EquipmentError
	if !errors.Is(err, ErrEquipmentStands) || !errors.As(err, &named) {
		t.Fatalf("equipment standing there: error %v, want %v", err, ErrEquipmentStands)
	}
	got := map[string]string{}
	for _, i := range named.Equipment {
		got[i.ID] = i.Name
	}
	if len(got) != 2 || got[grinder] != "Grinder" || got[oven] != "Oven" {
		t.Errorf("equipment named = %+v, want Grinder and Oven", named.Equipment)
	}
	if p, ok := named.Params()["equipment"].([]NamedItem); !ok || len(p) != 2 {
		t.Errorf("params = %v", named.Params())
	}
	var closesOn *time.Time
	if err := pool.QueryRow(ctx, `SELECT closes_on FROM points WHERE id = $1`, mira).Scan(&closesOn); err != nil ||
		closesOn != nil {
		t.Errorf("the point was closed: %v %v", closesOn, err)
	}
	var places int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM equipment_points`).Scan(&places); err != nil || places != 6 {
		t.Errorf("the refusal moved an item: %d places %v", places, err)
	}

	// Once the items are moved away or taken out of use the point closes: the grinder moves to shared
	// from the closing date, and the oven's move in is corrected away.
	if _, err := pool.Exec(ctx, `UPDATE equipment_points SET ends_on = '2026-12-19' WHERE equipment_id = $1`, grinder); err != nil {
		t.Fatal(err)
	}
	place(grinder, nil, "2026-12-20", nil)
	if _, err := pool.Exec(ctx, `DELETE FROM equipment_points WHERE equipment_id = $1 AND point_id = $2`, oven, mira); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE equipment_points SET ends_on = NULL WHERE equipment_id = $1`, oven); err != nil {
		t.Fatal(err)
	}
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, true, true, false, false, false); err != nil {
		t.Errorf("closing with the equipment gone: %v", err)
	}
}

func TestGoodsAtAPointRefuseClosing(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	var flour, milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Groceries', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Flour', 'g', true, now(), now() FROM c RETURNING id::text`,
		orgID).Scan(&flour); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at,
		updated_at) SELECT gen_random_uuid(), org_id, category_id, 'Milk', 'ml', true, now(), now() FROM products
		WHERE id = $1 RETURNING id::text`, flour).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	batch := func(product string, price, quantity float64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity,
			last_in_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now(), now())`,
			mira, product, price, quantity); err != nil {
			t.Fatal(err)
		}
	}
	// Flour is held, milk is below zero; an empty batch is no balance.
	batch(flour, 0.001, 500)
	batch(milk, 0.002, -5)
	batch(milk, 0.003, 0)
	_, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, true, false, false)
	var named *StockError
	if !errors.Is(err, ErrStockHeld) || !errors.As(err, &named) || len(named.Products) != 2 ||
		named.Products[0].Name != "Flour" || named.Products[1].ID != milk {
		t.Fatalf("closing with goods: %v", err)
	}
	// Batches of milk adding up to zero are no balance.
	if _, err := pool.Exec(ctx, `UPDATE stock_balances SET quantity = CASE WHEN unit_price = 0.002 THEN -250 ELSE 250 END
		WHERE product_id = $1`, milk); err != nil {
		t.Fatal(err)
	}
	_, err = Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, true, false, false)
	if !errors.As(err, &named) || len(named.Products) != 1 || named.Products[0].Name != "Flour" {
		t.Fatalf("milk adds up to zero: %v", err)
	}
	// Without the stock feature the goods do not count.
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, false, false, false); err != nil {
		t.Errorf("closing without the feature: %v", err)
	}
}

func TestOpenOrdersRefuseClosing(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 3, '2026-12-01', 'to_stock', 'point', 'open', now(), now())
		RETURNING id::text`, mira).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 4, '2026-12-01', 'to_stock', 'point', 'completed', now(), now())`,
		mira); err != nil {
		t.Fatal(err)
	}
	_, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, false, true, false)
	var named *OrdersError
	if !errors.Is(err, ErrOrdersOpen) || !errors.As(err, &named) || len(named.Orders) != 1 || named.Orders[0].ID != id ||
		named.Orders[0].Number != 3 || named.Orders[0].Date != "2026-12-01" || named.Orders[0].Type != "to_stock" {
		t.Fatalf("closing with an open order: %v", err)
	}
	// Without the orders_to_stock feature the order does not count.
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, false, false, false); err != nil {
		t.Fatalf("closing without the feature: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE points SET closes_on = NULL WHERE id = $1`, mira); err != nil {
		t.Fatal(err)
	}
	// Cancelled, the order no longer refuses it.
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'cancelled' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, false, true, false); err != nil {
		t.Errorf("closing with the order cancelled: %v", err)
	}
}

// Open requests and shipments refuse closing a point (#812): a new request, an accepted one whose live
// order has not got as far as an ended shipment, and a shipment ready or on the way, made by hand or the
// road of an order (#940). See docs/operations/points/points.md#rules.
func TestOpenRequestsAndShipmentsRefuseClosing(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var request, guest, shipment, road string
	order := func(number int, status, requestID string) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
			customer_point_id, needed_on, request_id, created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2,
			'2026-12-19', 'shipment', 'point', $3, $4, '2026-12-21', NULLIF($5, '')::uuid, $6, now(), now())
			RETURNING id::text`, harbour, number, status, mira, requestID, editor).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	if err := pool.QueryRow(ctx, `INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, status,
		created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'point', $2, '2026-12-21', 'accepted', $3, now(),
		now()) RETURNING id::text`, harbour, mira, editor).Scan(&request); err != nil {
		t.Fatal(err)
	}
	live := order(1, "open", request)
	// Accepted, its order cancelled: it waits for a new order or a decline, and does not refuse it.
	var waiting string
	if err := pool.QueryRow(ctx, `INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, status,
		created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'point', $2, '2026-12-23', 'accepted', $3, now(),
		now()) RETURNING id::text`, harbour, mira, editor).Scan(&waiting); err != nil {
		t.Fatal(err)
	}
	order(2, "cancelled", waiting)
	if err := pool.QueryRow(ctx, `INSERT INTO requests (id, point_id, customer, guest_name, guest_phone, guest_address,
		delivery_price, needed_on, status, created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'guest', 'Anna',
		'+100', 'Main st 1', 0, '2026-12-22', 'new', $2, now(), now()) RETURNING id::text`, mira, editor).Scan(&guest); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, status,
		created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'point', $2, '2026-12-20', 'declined', $3, now(), now())`,
		harbour, mira, editor)
	// A van from Harbour on the way to Mira, and a cancelled shipment: the roads of completed orders (#945).
	if err := pool.QueryRow(ctx, `INSERT INTO shipments (id, point_id, order_id, status, dispatched_at, created_by,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'on_the_way', now(), $3, now(), now())
		RETURNING id::text`, harbour, order(4, "completed", ""), editor).Scan(&shipment); err != nil {
		t.Fatal(err)
	}
	// Mira's own shipment to Harbour, cancelled: it does not refuse it.
	exec(`WITH o AS (INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, customer_point_id,
			needed_on, created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 1, '2026-12-19', 'shipment',
			'point', 'completed', $2, '2026-12-21', $3, now(), now()) RETURNING id)
		INSERT INTO shipments (id, point_id, order_id, status, created_by, created_at, updated_at)
		SELECT gen_random_uuid(), $1, o.id, 'cancelled', $3, now(), now() FROM o`, mira, harbour, editor)

	// An open order to ship to the point refuses it with the shipments feature alone, named (#940).
	_, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, false, false, true)
	var orders *OrdersError
	if !errors.Is(err, ErrOrdersOpen) || !errors.As(err, &orders) || len(orders.Orders) != 1 || orders.Orders[0].ID != live ||
		orders.Orders[0].Type != "shipment" {
		t.Fatalf("closing with an order to it open: %v", err)
	}

	// Completed, its shipment ready: the request and the shipment refuse it; whom the shipment goes to is the
	// order's.
	exec(`UPDATE orders SET status = 'completed' WHERE id = $1`, live)
	if err := pool.QueryRow(ctx, `INSERT INTO shipments (id, point_id, order_id, status, created_by, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 'ready', $3, now() + interval '1 second', now())
		RETURNING id::text`, harbour, live, editor).Scan(&road); err != nil {
		t.Fatal(err)
	}
	_, err = Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, false, false, true)
	var named *TransfersError
	if !errors.Is(err, ErrTransfersOpen) || !errors.As(err, &named) || len(named.Requests) != 2 ||
		named.Requests[0].ID != request || named.Requests[0].Other != "Harbour" || named.Requests[0].Status != "accepted" ||
		named.Requests[0].NeededOn != "2026-12-21" || named.Requests[1].ID != guest || named.Requests[1].Other != "Anna" ||
		len(named.Shipments) != 2 || named.Shipments[0].ID != shipment || named.Shipments[0].Other != "Harbour" ||
		named.Shipments[0].Status != "on_the_way" || named.Shipments[1].ID != road || named.Shipments[1].Other != "Harbour" ||
		named.Shipments[1].Status != "ready" {
		t.Fatalf("closing with open requests and shipments: %v %+v", err, named)
	}

	// Received, the request has got as far as it goes: only the guest's and the van are left.
	exec(`UPDATE shipments SET status = 'received', received_on = '2026-12-19' WHERE id = $1`, road)
	_, err = Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, false, false, true)
	if !errors.As(err, &named) || len(named.Requests) != 1 || named.Requests[0].ID != guest || len(named.Shipments) != 1 ||
		named.Shipments[0].ID != shipment {
		t.Fatalf("closing once received: %v %+v", err, named)
	}
	// Without the shipments feature they do not count.
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false, false, false, false, false, false); err != nil {
		t.Fatalf("closing without the feature: %v", err)
	}
}
