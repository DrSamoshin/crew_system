package discounts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

// The organisation's list of discounts (#1111). See docs/operations/discounts/directory.md and
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

var now = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

const (
	orgID   = "00000000-0000-0000-0000-00000000da01"
	otherID = "00000000-0000-0000-0000-00000000db01"
	pointID = "00000000-0000-0000-0000-00000000da11"
	editor  = "00000000-0000-0000-0000-0000000000d1" // org.settings.edit
	viewer  = "00000000-0000-0000-0000-0000000000d2" // org.settings.view
	nobody  = "00000000-0000-0000-0000-0000000000d3" // an employee with no settings right
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// fixture: two organisations, a point and three employees of the first.
func fixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, o := range []string{orgID, otherID} {
		exec(t, pool, `INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Coffee', now(), now())`, o)
	}
	exec(t, pool, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, pointID, orgID)
	for user, rights := range map[string][]string{
		editor: {"org.settings.edit"},
		viewer: {"org.settings.view"},
		nobody: {"org.staff.view"},
	} {
		exec(t, pool, `INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		var roleID, empID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, $2, now(), now()) RETURNING id::text`, orgID, user).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(t, pool, `INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, r)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`,
			orgID, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		exec(t, pool, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now())`, empID, roleID)
	}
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

// takeOn writes a guest's order at the point with one line that took the discount.
func takeOn(t *testing.T, pool *pgxpool.Pool, discountID pgtype.UUID) {
	t.Helper()
	ctx := context.Background()
	var categoryID, productID, orderID string
	if err := pool.QueryRow(ctx, `INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Drinks', now(), now()) RETURNING id::text`, orgID).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_sold, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, $2, 'Latte', 'pcs', true, now(), now()) RETURNING id::text`,
		orgID, categoryID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
		created_by, created_at, updated_at) VALUES (gen_random_uuid(), $1, 1, '2026-12-30', 'takeaway', 'guest',
		'open', $2, now(), now()) RETURNING id::text`, pointID, editor).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO order_lines (id, order_id, position, product_id, quantity, unit_price, discount_id,
		created_at) VALUES (gen_random_uuid(), $1, 1, $2, 1, 3.50, $3, now())`, orderID, productID, discountID)
}

func TestDiscountsAreAddedWithANameAndAPercentageOrASum(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, editor)
	staff, err := Create(ctx, pool, s, Draft{Name: "  Staff ", Kind: KindPercent, Value: "20"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if staff.Name != "Staff" || staff.Kind != KindPercent || staff.Value != "20.00" || staff.Hidden || staff.Used {
		t.Errorf("created = %+v", staff)
	}
	for _, d := range []Draft{
		{Name: "Everything", Kind: KindPercent, Value: "100"},
		{Name: "A cent", Kind: KindPercent, Value: "0.01"},
		{Name: "Birthday", Kind: KindAmount, Value: "150.5"},
		{Name: "Big order", Kind: KindAmount, Value: "99999999.99"},
	} {
		if _, err := Create(ctx, pool, s, d, now); err != nil {
			t.Errorf("%s: %v", d.Name, err)
		}
	}
	for _, c := range []struct {
		what string
		d    Draft
		want error
	}{
		{"no name", Draft{Name: "  ", Kind: KindPercent, Value: "10"}, ErrName},
		{"a name of 101 characters", Draft{Name: strings.Repeat("a", 101), Kind: KindPercent, Value: "10"}, ErrName},
		{"the same name in other letters", Draft{Name: "STAFF", Kind: KindAmount, Value: "1"}, ErrNameTaken},
		{"above 100 per cent", Draft{Name: "Too much", Kind: KindPercent, Value: "100.01"}, ErrValue},
		{"zero", Draft{Name: "Nothing", Kind: KindPercent, Value: "0"}, ErrValue},
		{"below zero", Draft{Name: "Surcharge", Kind: KindAmount, Value: "-5"}, ErrValue},
		{"three decimals", Draft{Name: "Fine", Kind: KindAmount, Value: "1.005"}, ErrValue},
		{"not a number", Draft{Name: "Some", Kind: KindAmount, Value: "a lot"}, ErrValue},
		{"an exponent", Draft{Name: "Exp", Kind: KindAmount, Value: "1e2"}, ErrValue},
		{"nine digits", Draft{Name: "Huge", Kind: KindAmount, Value: "100000000"}, ErrValue},
		{"an unknown kind", Draft{Name: "Free", Kind: "free", Value: "1"}, ErrValue},
	} {
		if _, err := Create(ctx, pool, s, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.what, err, c.want)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM discounts`); n != 5 {
		t.Errorf("%d discounts, want the 5 accepted", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1`, ActionCreate); n != 5 {
		t.Errorf("%d records of an added discount, want 5", n)
	}
	// Another organisation may use the same name.
	exec(t, pool, `INSERT INTO discounts (id, org_id, name, kind, value, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Staff', 'percent', 10, now(), now())`, otherID)
	list, err := List(ctx, pool, subject(t, pool, viewer))
	if err != nil || len(list) != 5 {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

func TestDiscountsAreChangedHiddenAndDeletedWhileUnused(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := subject(t, pool, editor)
	staff, err := Create(ctx, pool, s, Draft{Name: "Staff", Kind: KindPercent, Value: "20"}, now)
	if err != nil {
		t.Fatal(err)
	}
	spare, err := Create(ctx, pool, s, Draft{Name: "Spare", Kind: KindAmount, Value: "1"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(ctx, pool, s, Draft{Name: "birthday", Kind: KindAmount, Value: "5"}, now); err != nil {
		t.Fatal(err)
	}
	takeOn(t, pool, staff.ID)

	changed, err := Update(ctx, pool, s, staff.ID, Draft{Name: "Staff 25", Kind: KindPercent, Value: "25"}, now)
	if err != nil || changed.Name != "Staff 25" || changed.Value != "25.00" || !changed.Used {
		t.Errorf("changed = %+v, %v", changed, err)
	}
	// The line written before keeps its discount; a change moves nothing sold.
	if n := count(t, pool, `SELECT count(*) FROM order_lines WHERE discount_id = $1 AND unit_price = 3.50`,
		staff.ID); n != 1 {
		t.Error("the order line written before changed")
	}
	if _, err := Update(ctx, pool, s, staff.ID, Draft{Name: "Spare", Kind: KindPercent, Value: "25"}, now); !errors.Is(err, ErrNameTaken) {
		t.Errorf("a name taken: error %v, want %v", err, ErrNameTaken)
	}
	if _, err := Update(ctx, pool, s, staff.ID, Draft{Name: "Staff", Kind: KindPercent, Value: "101"}, now); !errors.Is(err, ErrValue) {
		t.Errorf("above 100 per cent: error %v, want %v", err, ErrValue)
	}
	if _, err := Update(ctx, pool, s, staff.ID, Draft{Name: "Staff 25", Kind: KindPercent, Value: "25", Hidden: true},
		now); err != nil {
		t.Errorf("hiding: %v", err)
	}
	list, err := List(ctx, pool, subject(t, pool, viewer))
	if err != nil || len(list) != 3 || list[0].Name != "birthday" || list[1].Name != "Spare" ||
		list[2].Name != "Staff 25" || !list[2].Hidden || !list[2].Used || list[0].Used {
		t.Errorf("list, hidden last = %+v, %v", list, err)
	}

	if err := Delete(ctx, pool, s, staff.ID); !errors.Is(err, ErrUsed) {
		t.Errorf("deleting a used discount: error %v, want %v", err, ErrUsed)
	}
	if err := Delete(ctx, pool, s, spare.ID); err != nil {
		t.Errorf("deleting an unused discount: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM discounts`); n != 2 {
		t.Errorf("%d discounts left, want 2", n)
	}
	for _, action := range []string{ActionUpdate, ActionDelete} {
		if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1`, action); n == 0 {
			t.Errorf("no record of %s", action)
		}
	}
	// Another organisation's discount is not found.
	var foreign pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO discounts (id, org_id, name, kind, value, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Theirs', 'percent', 10, now(), now()) RETURNING id`, otherID).Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(ctx, pool, s, foreign, Draft{Name: "Mine", Kind: KindPercent, Value: "10"}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("changing another organisation's: error %v, want not found", err)
	}
	if err := Delete(ctx, pool, s, foreign); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting another organisation's: error %v, want not found", err)
	}
}

func TestDiscountsNeedTheSettingsRights(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	if _, err := List(ctx, pool, subject(t, pool, nobody)); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("list without settings.view: error %v, want not found", err)
	}
	if _, err := List(ctx, pool, subject(t, pool, viewer)); err != nil {
		t.Errorf("list with settings.view: %v", err)
	}
	d := Draft{Name: "Staff", Kind: KindPercent, Value: "20"}
	for _, user := range []string{viewer, nobody} {
		if _, err := Create(ctx, pool, subject(t, pool, user), d, now); err == nil {
			t.Errorf("%s added a discount without settings.edit", user)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM discounts`); n != 0 {
		t.Errorf("%d discounts were written without the right", n)
	}
	staff, err := Create(ctx, pool, subject(t, pool, editor), d, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{viewer, nobody} {
		s := subject(t, pool, user)
		if _, err := Update(ctx, pool, s, staff.ID, Draft{Name: "Mine", Kind: KindPercent, Value: "50"}, now); err == nil {
			t.Errorf("%s changed a discount without settings.edit", user)
		}
		if err := Delete(ctx, pool, s, staff.ID); err == nil {
			t.Errorf("%s deleted a discount without settings.edit", user)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM discounts WHERE name = 'Staff' AND value = 20`); n != 1 {
		t.Error("a discount changed without the right")
	}
}
