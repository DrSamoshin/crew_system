package stock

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

var now = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

const (
	orgID   = "00000000-0000-0000-0000-00000000fa01"
	mira    = "00000000-0000-0000-0000-00000000fa11" // open
	oldTown = "00000000-0000-0000-0000-00000000fa12" // closed from today
	soho    = "00000000-0000-0000-0000-00000000fa13" // open
	keeper  = "00000000-0000-0000-0000-0000000000f1" // point.stock.edit at Mira, in a point role
	counter = "00000000-0000-0000-0000-0000000000f2" // point.inventory.view at Soho, in a point role
	buyer   = "00000000-0000-0000-0000-0000000000f3" // point.stock.view in an organisation role
	nobody  = "00000000-0000-0000-0000-0000000000f4" // org.staff.view only
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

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
	exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Org', now(), now())`, orgID)
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, closes_on, created_at, updated_at)
		VALUES ($1, $4, 'Mira', 'UTC', '2026-01-01', NULL, now(), now()),
		       ($2, $4, 'Old Town', 'UTC', '2026-01-01', '2026-12-27', now(), now()),
		       ($3, $4, 'Soho', 'UTC', '2026-01-01', NULL, now(), now())`, mira, oldTown, soho, orgID)
	give := func(user, level string, right access.Right, points ...string) {
		t.Helper()
		var roleID, empID, erID string
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, now(), now()) RETURNING id::text`, level, orgID, user).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, string(right))
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`, orgID, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now()) RETURNING id::text`,
			empID, roleID).Scan(&erID); err != nil {
			t.Fatal(err)
		}
		for _, p := range points {
			exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
				VALUES (gen_random_uuid(), $1, $2, now())`, erID, p)
		}
	}
	give(keeper, "point", access.PointStockEdit, mira)
	give(counter, "point", access.PointInventoryView, soho)
	give(buyer, "org", access.PointStockView)
	give(nobody, "org", access.OrgStaffView)
	exec(`WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, is_active, created_at,
			updated_at)
		SELECT gen_random_uuid(), $1, c.id, v.name, v.unit, v.stored, v.sold, v.active, now(), now()
		FROM c, (VALUES ('flour', 'g', true, false, true), ('Croissant', 'pcs', true, true, true),
			('Cappuccino', 'pcs', false, true, true), ('Old cup', 'pcs', true, false, false))
			AS v (name, unit, stored, sold, active)`, orgID)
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

func TestThePointsAUserMayOpenInStock(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	describe := func(list []Point) string {
		var out []string
		for _, p := range list {
			s := p.Name
			if p.Stock {
				s += "+stock"
			}
			if p.Inventory {
				s += "+inventory"
			}
			if p.ClosesOn != nil {
				s += "@" + p.ClosesOn.Format(time.DateOnly)
			}
			out = append(out, s)
		}
		return strings.Join(out, ",")
	}
	for user, want := range map[string]string{
		keeper:  "Mira+stock",
		counter: "Soho+inventory",
		buyer:   "Mira+stock,Old Town+stock@2026-12-27,Soho+stock",
	} {
		list, err := Points(ctx, pool, subject(t, pool, user), false)
		if err != nil {
			t.Fatalf("%s: %v", user, err)
		}
		if got := describe(list); got != want {
			t.Errorf("%s opens %s, want %s", user, got, want)
		}
	}
	if _, err := Points(ctx, pool, subject(t, pool, nobody), false); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without stock or inventory: error %v, want %v", err, access.ErrNotFound)
	}
	// Whether a point works with "to stock" is answered without points.view (#795).
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_to_stock = true WHERE id = $1`, mira); err != nil {
		t.Fatal(err)
	}
	list, err := Points(ctx, pool, subject(t, pool, keeper), false)
	if err != nil || len(list) != 1 || !list[0].ToStock {
		t.Errorf("Mira to stock for its keeper = %+v %v", list, err)
	}
	if list, _ := Points(ctx, pool, subject(t, pool, counter), false); len(list) != 1 || list[0].ToStock {
		t.Errorf("Soho to stock = %+v", list)
	}
}

// With limits_tab_and_card each point says whether purchasing is held there, and one where only it is held
// is answered too; without it the answer is as before, and the directory's readers never change (#1231).
func TestThePointsWherePurchasingIsHeld(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	// The keeper of Mira also reads purchasing at Soho; the counter of Soho also decides it there; nobody
	// decides it at Mira and holds nothing else.
	for _, g := range []struct {
		user, point string
		right       access.Right
	}{
		{keeper, soho, access.PointPurchasingView},
		{counter, soho, access.PointPurchasingEdit},
		{nobody, mira, access.PointPurchasingEdit},
	} {
		if _, err := pool.Exec(ctx, `WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
				VALUES (gen_random_uuid(), 'point', $1, 'Buyer ' || $2::text, now(), now()) RETURNING id),
			rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), id, $4 FROM r),
			er AS (INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
				SELECT gen_random_uuid(), e.id, r.id, '2026-01-01', now(), now() FROM r, employees e
				WHERE e.org_id = $1 AND e.user_id = $2::text::uuid RETURNING id)
			INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
			SELECT gen_random_uuid(), id, $3, now() FROM er`, orgID, g.user, g.point, string(g.right)); err != nil {
			t.Fatal(err)
		}
	}
	describe := func(list []Point) string {
		var out []string
		for _, p := range list {
			s := p.Name
			if p.Stock {
				s += "+stock"
			}
			if p.Inventory {
				s += "+inventory"
			}
			if p.Purchasing {
				s += "+purchasing"
			}
			out = append(out, s)
		}
		return strings.Join(out, ",")
	}
	for _, c := range []struct{ user, on, off string }{
		{keeper, "Mira+stock,Soho+purchasing", "Mira+stock"},
		{counter, "Soho+inventory+purchasing", "Soho+inventory"},
		{buyer, "Mira+stock,Old Town+stock,Soho+stock", "Mira+stock,Old Town+stock,Soho+stock"},
		{nobody, "Mira+purchasing", ""},
	} {
		list, err := Points(ctx, pool, subject(t, pool, c.user), true)
		if got := describe(list); err != nil || got != c.on {
			t.Errorf("%s with the feature opens %s %v, want %s", c.user, got, err, c.on)
		}
		list, err = Points(ctx, pool, subject(t, pool, c.user), false)
		if c.off == "" {
			if !errors.Is(err, access.ErrNotFound) {
				t.Errorf("%s without the feature: error %v, want %v", c.user, err, access.ErrNotFound)
			}
		} else if got := describe(list); err != nil || got != c.off {
			t.Errorf("%s without the feature opens %s %v, want %s", c.user, got, err, c.off)
		}
	}
	if _, err := ReadDirectory(ctx, pool, subject(t, pool, nobody), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the directory with purchasing alone: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestAStockWorkerReadsNamesAndUnits(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	for _, user := range []string{keeper, counter, buyer} {
		d, err := ReadDirectory(ctx, pool, subject(t, pool, user), now)
		if err != nil {
			t.Fatalf("%s: %v", user, err)
		}
		var cards, points []string
		for _, c := range d.Cards {
			cards = append(cards, c.Name+"/"+c.CategoryName+"/"+c.BaseUnit)
		}
		for _, p := range d.Points {
			points = append(points, p.Name)
		}
		// Shown ingredients only, by name in any letter case; points not closed today.
		if got := strings.Join(cards, ","); got != "Croissant/Bakery/pcs,flour/Bakery/g" {
			t.Errorf("%s reads cards %s", user, got)
		}
		if got := strings.Join(points, ","); got != "Mira,Soho" {
			t.Errorf("%s reads points %s", user, got)
		}
		// The shown categories that hold a shown ingredient, and each card's (#880).
		if len(d.Categories) != 1 || d.Categories[0].Name != "Bakery" || d.Cards[0].CategoryID != d.Categories[0].ID {
			t.Errorf("%s reads categories %+v", user, d.Categories)
		}
	}
	// A hidden category, even with a shown ingredient, one with no card, one with a card that is not
	// an ingredient and one with a hidden ingredient only are not answered.
	if _, err := pool.Exec(ctx, `INSERT INTO product_categories (id, org_id, name, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Old', false, now(), now()), (gen_random_uuid(), $1, 'Empty', true, now(), now()),
		       (gen_random_uuid(), $1, 'Drinks', true, now(), now()), (gen_random_uuid(), $1, 'Gone', true, now(), now())`,
		orgID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold,
		is_active, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, v.name, 'pcs', v.stored, true, v.active, now(), now()
		FROM product_categories c JOIN (VALUES ('Drinks', 'Latte', false, true), ('Gone', 'Old mug', true, false))
			AS v (category, name, stored, active) ON v.category = c.name`, orgID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at,
		updated_at) SELECT gen_random_uuid(), $1, id, 'Milk', 'ml', true, now(), now() FROM product_categories
		WHERE name = 'Old'`, orgID); err != nil {
		t.Fatal(err)
	}
	d, err := ReadDirectory(ctx, pool, subject(t, pool, counter), now)
	if err != nil || len(d.Categories) != 1 || d.Categories[0].Name != "Bakery" {
		t.Errorf("categories with a hidden and an empty one = %+v %v", d.Categories, err)
	}
	if _, err := ReadDirectory(ctx, pool, subject(t, pool, nobody), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without stock or inventory: error %v, want %v", err, access.ErrNotFound)
	}
}
