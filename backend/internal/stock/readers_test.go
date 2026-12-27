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
		list, err := Points(ctx, pool, subject(t, pool, user))
		if err != nil {
			t.Fatalf("%s: %v", user, err)
		}
		if got := describe(list); got != want {
			t.Errorf("%s opens %s, want %s", user, got, want)
		}
	}
	if _, err := Points(ctx, pool, subject(t, pool, nobody)); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without stock or inventory: error %v, want %v", err, access.ErrNotFound)
	}
	// Whether a point works with "to stock" is answered without points.view (#795).
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_to_stock = true WHERE id = $1`, mira); err != nil {
		t.Fatal(err)
	}
	list, err := Points(ctx, pool, subject(t, pool, keeper))
	if err != nil || len(list) != 1 || !list[0].ToStock {
		t.Errorf("Mira to stock for its keeper = %+v %v", list, err)
	}
	if list, _ := Points(ctx, pool, subject(t, pool, counter)); len(list) != 1 || list[0].ToStock {
		t.Errorf("Soho to stock = %+v", list)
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
	}
	if _, err := ReadDirectory(ctx, pool, subject(t, pool, nobody), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without stock or inventory: error %v, want %v", err, access.ErrNotFound)
	}
}
