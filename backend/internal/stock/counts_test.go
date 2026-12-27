package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Counts (#783). See docs/operations/stock/inventory.md.

// withRights is someone holding the rights in an organisation role.
func withRights(t *testing.T, pool *pgxpool.Pool, user, name string, rights ...string) *access.Subject {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, $2, now(), now())`,
		user, name); err != nil {
		t.Fatal(err)
	}
	var roleID, empID string
	if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), 'org', $1, $2, now(), now()) RETURNING id::text`, orgID, name).Scan(&roleID); err != nil {
		t.Fatal(err)
	}
	for _, r := range rights {
		if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`,
			roleID, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, now(), now()) RETURNING id::text`, orgID, user, name).Scan(&empID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now())`, empID, roleID); err != nil {
		t.Fatal(err)
	}
	return subject(t, pool, user)
}

func lineOf(c Count, product pgtype.UUID) CountLine {
	for _, l := range c.Lines {
		if l.ProductID == product {
			return l
		}
	}
	return CountLine{}
}

func TestACountStartsAndIsFilledWithoutSeeingWhatShouldBeThere(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.inventory.edit")
	point := uuid(t, mira)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-27")},
		dec("1000"), dec("0.001"), nil, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	c, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	// Every active ingredient, the never-had croissant included; a hidden card and a non-ingredient not.
	if c.CountedOn.Format(time.DateOnly) != "2026-12-27" || len(c.Lines) != 2 || c.Lines[0].Name != "Croissant" ||
		c.Lines[1].Name != "flour" || c.Lines[0].HasPrice || !c.Lines[1].HasPrice || c.Lines[1].Expected != "" {
		t.Fatalf("count = %+v", c)
	}
	if _, err := StartCount(ctx, pool, s, uuid(t, mira), pgtype.UUID{}, nil, now); !errors.Is(err, ErrCountOpen) {
		t.Errorf("a second open count: %v", err)
	}
	tomorrow := day("2026-12-28")
	if _, err := StartCount(ctx, pool, s, uuid(t, soho), pgtype.UUID{}, &tomorrow, now); !errors.Is(err, ErrCountFuture) {
		t.Errorf("a count for tomorrow: %v", err)
	}

	// 0.8 kg found: what should be there and the difference appear beside it.
	l, err := SaveCountLine(ctx, pool, s, point, c.ID, flour, LineDraft{Counted: "0.8", Unit: "kg"}, now)
	if err != nil || l.Counted != "800.0000" || l.Expected != "1000.0000" || l.Difference != "-200.0000" || l.CountedAt == nil {
		t.Fatalf("flour = %+v %v", l, err)
	}
	// A product with a price takes none; one without takes the one typed, answered back alone.
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, flour, LineDraft{Counted: "800", Unit: "g", UnitPrice: "1.10"},
		now); !errors.Is(err, ErrCountPriceNotAsked) {
		t.Errorf("a price for flour: %v", err)
	}
	l, err = SaveCountLine(ctx, pool, s, point, c.ID, croissant, LineDraft{Counted: "12", Unit: "pcs", UnitPrice: "0.50"},
		now)
	if err != nil || l.UnitPrice != "0.50" || l.Expected != "0.0000" || l.Difference != "12.0000" {
		t.Fatalf("croissant = %+v %v", l, err)
	}
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, productID(t, pool, "Old cup"), LineDraft{Counted: "1",
		Unit: "pcs"}, now); !errors.Is(err, ErrCountOutOfScope) {
		t.Errorf("a hidden card: %v", err)
	}
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, flour, LineDraft{Counted: "-1", Unit: "g"}, now); !errors.Is(err, ErrCountQuantity) {
		t.Errorf("below zero: %v", err)
	}
	// What comes later that day is not a difference: the balance is the one of the moment entered.
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-27")},
		dec("500"), dec("0.001"), nil, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	read, err := ReadCount(ctx, pool, subject(t, pool, buyer), point, c.ID, now.Add(2*time.Minute))
	if err == nil {
		t.Errorf("stock.view reads a count: %+v", read)
	}
	read, err = ReadCount(ctx, pool, s, point, c.ID, now.Add(2*time.Minute))
	if err != nil || lineOf(read, flour).Expected != "1000.0000" {
		t.Errorf("flour after a later supply = %+v %v", lineOf(read, flour), err)
	}
	// Cleared, a product is not counted again.
	if err := ClearCountLine(ctx, pool, s, point, c.ID, croissant, now); err != nil {
		t.Fatal(err)
	}
	if read, _ = ReadCount(ctx, pool, s, point, c.ID, now); lineOf(read, croissant).Counted != "" {
		t.Errorf("croissant cleared = %+v", lineOf(read, croissant))
	}
	// An open count may be deleted, and another started.
	if err := DeleteCount(ctx, pool, s, point, c.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, nil, now); err != nil {
		t.Errorf("a count after the deleted one: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('startCount', 'saveCountLine',
		'clearCountLine', 'deleteCount')`); n != 6 {
		t.Errorf("audit records = %d, want 6", n)
	}
}

func TestACountOfAnEarlierDayAddsTheMovementsUpToItsEnd(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.inventory.edit")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	for _, m := range []struct{ day, quantity string }{{"2026-12-26", "1000"}, {"2026-12-27", "500"}} {
		if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day(m.day)},
			dec(m.quantity), dec("0.001"), nil, now); err != nil {
			t.Fatal(err)
		}
	}
	yesterday := day("2026-12-26")
	c, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, &yesterday, now)
	if err != nil {
		t.Fatal(err)
	}
	l, err := SaveCountLine(ctx, pool, s, point, c.ID, flour, LineDraft{Counted: "950", Unit: "g"}, now)
	if err != nil || l.Expected != "1000.0000" || l.Difference != "-50.0000" {
		t.Errorf("flour of the 26th = %+v %v", l, err)
	}
}

func TestCountsOfAPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.inventory.edit", "point.prices.view")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	// An applied count of the 25th, with a shortage, and an opening-only one of the 24th.
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES ('00000000-0000-0000-0000-00000000c001', $1, '2026-12-25', $3, $3,
			now(), now(), now()) RETURNING id),
		l AS (INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, expected, created_at,
			updated_at) SELECT gen_random_uuid(), i.id, $2, 900, now(), 1000, now(), now() FROM i)
		INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, inventory_id, occurred_on, created_at)
		SELECT gen_random_uuid(), $1, $2, 'inventory', -100, -0.1, i.id, '2026-12-25', now() FROM i`,
		point, flour, keeper); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES ('00000000-0000-0000-0000-00000000c002', $1, '2026-12-24', $3, $3,
			now(), now(), now()) RETURNING id),
		l AS (INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, expected, unit_price,
			created_at, updated_at) SELECT gen_random_uuid(), i.id, $2, 10, now(), 0, 0.5, now(), now() FROM i)
		INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, inventory_id, occurred_on, created_at)
		SELECT gen_random_uuid(), $1, $2, 'opening', 10, 5, i.id, '2026-12-24', now() FROM i`,
		point, productID(t, pool, "Croissant"), keeper); err != nil {
		t.Fatal(err)
	}
	// An applied count is not edited or deleted.
	applied := pgtypeUUID(t, "00000000-0000-0000-0000-00000000c001")
	if err := DeleteCount(ctx, pool, s, point, applied, now); !errors.Is(err, ErrCountApplied) {
		t.Errorf("deleting an applied count: %v", err)
	}
	if _, err := SaveCountLine(ctx, pool, s, point, applied, flour, LineDraft{Counted: "1", Unit: "g"}, now); !errors.Is(err, ErrCountApplied) {
		t.Errorf("changing an applied count: %v", err)
	}
	if err := ClearCountLine(ctx, pool, s, point, applied, flour, now); !errors.Is(err, ErrCountApplied) {
		t.Errorf("clearing a line of an applied count: %v", err)
	}
	// An applied count keeps what it expected.
	if c, err := ReadCount(ctx, pool, s, point, applied, now); err != nil || lineOf(c, flour).Expected != "1000.0000" ||
		lineOf(c, flour).Difference != "-100.0000" || c.AppliedAt == nil {
		t.Errorf("the applied count = %+v %v", c, err)
	}
	// Nothing is counted before the 25th now.
	before := day("2026-12-24")
	_, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, &before, now)
	var counted *CountedError
	if !errors.As(err, &counted) || counted.CountedOn.Format(time.DateOnly) != "2026-12-25" {
		t.Errorf("a count before the last one: %v", err)
	}
	if _, err := StartCount(ctx, pool, s, point, pgtype.UUID{}, nil, now); err != nil {
		t.Fatal(err)
	}
	list, err := Counts(ctx, pool, s, point, now)
	if err != nil || len(list.Counts) != 3 || list.LastCountedOn == nil ||
		list.LastCountedOn.Format(time.DateOnly) != "2026-12-25" {
		t.Fatalf("list = %+v %v", list, err)
	}
	open, summary := list.Counts[0], list.Counts[1]
	if open.AppliedAt != nil || open.Counted != 0 || open.Of != 2 || open.CreatedByName != "Ona" || open.Difference != "" {
		t.Errorf("the open count = %+v", open)
	}
	if summary.AppliedAt == nil || summary.Counted != 1 || summary.Difference != "-0.10" || summary.Opening != "0.00" ||
		summary.OpeningOnly {
		t.Errorf("the applied count = %+v", summary)
	}
	opening := list.Counts[2]
	if !opening.OpeningOnly || opening.Opening != "5.00" || opening.Difference != "0.00" {
		t.Errorf("the opening count = %+v", opening)
	}
	// Without prices.view no sum.
	if list, err = Counts(ctx, pool, withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia",
		"point.inventory.view"), point, now); err != nil || list.Counts[1].Difference != "" || list.Counts[2].Opening != "" ||
		!list.Counts[2].OpeningOnly {
		t.Errorf("sums without prices.view = %+v %v", list, err)
	}
}

func TestACountOfACategory(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.inventory.edit")
	point := uuid(t, mira)
	var drinks pgtype.UUID
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Drinks', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING category_id`,
		orgID).Scan(&drinks); err != nil {
		t.Fatal(err)
	}
	// An applied count of Bakery on the 25th does not hold back a count of Drinks on the 24th.
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-25', $3, $3, now(), now(), now())
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 1, now(), now(), now() FROM i`, point, productID(t, pool, "flour"),
		keeper); err != nil {
		t.Fatal(err)
	}
	day24 := day("2026-12-24")
	c, err := StartCount(ctx, pool, s, point, drinks, &day24, now)
	if err != nil || len(c.Lines) != 1 || c.Lines[0].Name != "Milk" || c.CategoryName != "Drinks" {
		t.Fatalf("a count of Drinks = %+v %v", c, err)
	}
	if _, err := SaveCountLine(ctx, pool, s, point, c.ID, productID(t, pool, "flour"), LineDraft{Counted: "1",
		Unit: "g"}, now); !errors.Is(err, ErrCountOutOfScope) {
		t.Errorf("flour in a count of Drinks: %v", err)
	}
	if err := DeleteCount(ctx, pool, s, point, c.ID, now); err != nil {
		t.Fatal(err)
	}
	// An unknown category is not found.
	if _, err := StartCount(ctx, pool, s, point, pgtypeUUID(t, "00000000-0000-0000-0000-00000000dead"), nil, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an unknown category: %v", err)
	}
}

func pgtypeUUID(t *testing.T, s string) pgtype.UUID { return uuid(t, s) }
