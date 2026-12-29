package stock

import (
	"context"
	"errors"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The limits of a product at a point (#1016). See docs/operations/supply/restocking.md#limits and
// docs/operations/supply/restocks.md#stock_limits.

func strp(s string) *string { return &s }

func TestLimitsAreSetChangedAndRemoved(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.purchasing.edit")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	stored := func() string {
		t.Helper()
		var out string
		err := pool.QueryRow(ctx, `SELECT minimum::text || '/' || up_to::text FROM stock_limits
			WHERE point_id = $1 AND product_id = $2`, point, flour).Scan(&out)
		if err != nil {
			return "none"
		}
		return out
	}

	l, err := SetLimits(ctx, pool, s, point, flour, strp("5000"), strp("15000.5"), now)
	if err != nil || l != (Limits{Minimum: "5000.0000", UpTo: "15000.5000"}) || stored() != "5000.0000/15000.5000" {
		t.Fatalf("set = %+v %v, stored %s", l, err, stored())
	}
	l, err = SetLimits(ctx, pool, s, point, flour, strp("4000"), strp("12000"), now)
	if err != nil || l != (Limits{Minimum: "4000.0000", UpTo: "12000.0000"}) || stored() != "4000.0000/12000.0000" {
		t.Fatalf("changed = %+v %v, stored %s", l, err, stored())
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_limits`); n != 1 {
		t.Errorf("rows = %d, want 1: a change is in place", n)
	}
	// Each point has its own.
	if _, err := SetLimits(ctx, pool, s, uuid(t, soho), flour, strp("1"), strp("2"), now); err != nil {
		t.Errorf("another point: %v", err)
	}
	if err := RemoveLimits(ctx, pool, s, point, flour, now); err != nil || stored() != "none" {
		t.Fatalf("removed: %v, stored %s", err, stored())
	}
	// A product without limits is left as it is.
	if err := RemoveLimits(ctx, pool, s, point, flour, now); err != nil {
		t.Errorf("removing none: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_limits`); n != 1 {
		t.Errorf("rows = %d, want the other point's only", n)
	}

	// Every change is in the audit log, with the figures before and after.
	for action, want := range map[string]int{ActionSetStockLimits: 3, ActionRemoveStockLimits: 2} {
		if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = '`+action+`'`); n != want {
			t.Errorf("%s records = %d, want %d", action, n, want)
		}
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'setStockLimits'
		AND payload::text LIKE '%"minimum": "5000.0000"%' AND payload::text LIKE '%"minimum": "4000.0000"%'`); n != 1 {
		t.Errorf("audit records of the change with the old and the new minimum = %d, want 1", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'removeStockLimits'
		AND target_type = 'stock_limits' AND payload::text LIKE '%"up_to": "12000.0000"%'`); n != 1 {
		t.Errorf("audit records of the removal with what was removed = %d, want 1", n)
	}
}

func TestLimitsAreBothAndInOrder(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.purchasing.edit")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	for _, c := range []struct {
		name        string
		minimum, up *string
		want        error
	}{
		{"the minimum alone", strp("5"), nil, ErrLimitsBoth},
		{"up to alone", nil, strp("5"), ErrLimitsBoth},
		{"neither", nil, nil, ErrLimitsBoth},
		{"an empty minimum", strp(" "), strp("5"), ErrLimitsBoth},
		{"a minimum of zero", strp("0"), strp("5"), ErrLimitsMinimum},
		{"a negative minimum", strp("-1"), strp("5"), ErrLimitsMinimum},
		{"five decimals", strp("1.00001"), strp("5"), ErrLimitsMinimum},
		{"not a number", strp("a lot"), strp("5"), ErrLimitsMinimum},
		{"up to the minimum", strp("5"), strp("5"), ErrLimitsUpTo},
		{"up to below the minimum", strp("5"), strp("4.9999"), ErrLimitsUpTo},
		{"up to with five decimals", strp("5"), strp("6.00001"), ErrLimitsUpTo},
	} {
		if _, err := SetLimits(ctx, pool, s, point, flour, c.minimum, c.up, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_limits`); n != 0 {
		t.Errorf("rows = %d, want none", n)
	}
}

func TestLimitsNeedPurchasingAndAnIngredient(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.purchasing.edit")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	// Without purchasing.edit the API refuses: stock.edit, or purchasing.view, is not enough.
	for _, other := range []*access.Subject{subject(t, pool, keeper),
		withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.purchasing.view", "point.stock.edit")} {
		if _, err := SetLimits(ctx, pool, other, point, flour, strp("1"), strp("2"), now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("set without purchasing.edit: %v", err)
		}
		if err := RemoveLimits(ctx, pool, other, point, flour, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("remove without purchasing.edit: %v", err)
		}
	}
	// A card that is not an ingredient is refused.
	if _, err := SetLimits(ctx, pool, s, point, productID(t, pool, "Cappuccino"), strp("1"), strp("2"), now); !errors.Is(err,
		ErrLimitsNotIngredient) {
		t.Errorf("not an ingredient: %v", err)
	}
	if err := RemoveLimits(ctx, pool, s, point, productID(t, pool, "Cappuccino"), now); !errors.Is(err,
		ErrLimitsNotIngredient) {
		t.Errorf("removing from not an ingredient: %v", err)
	}
	// A card of another organisation, or an unknown point, is not found.
	const otherOrg = "00000000-0000-0000-0000-00000000fb01"
	var foreign string
	if err := pool.QueryRow(ctx, `WITH o AS (INSERT INTO organisations (id, name, created_at, updated_at)
			VALUES ($1, 'Other', now(), now()) RETURNING id),
		c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			SELECT gen_random_uuid(), id, 'Dairy', now(), now() FROM o RETURNING id, org_id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), c.org_id, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		otherOrg).Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	if _, err := SetLimits(ctx, pool, s, point, uuid(t, foreign), strp("1"), strp("2"), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a card of another organisation: %v", err)
	}
	if _, err := SetLimits(ctx, pool, s, uuid(t, otherOrg), flour, strp("1"), strp("2"), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an unknown point: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_limits`); n != 0 {
		t.Errorf("rows = %d, want none", n)
	}
}

// The limits of a point as the Limits screen reads them (#1031). See docs/web/stock.md#limits.
func TestTheLimitsOfAPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	q := db.New(pool)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.purchasing.edit")
	viewer := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.purchasing.view")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	if _, err := Put(ctx, q, Move{PointID: point, ProductID: flour, Type: MoveSupply, Day: day("2026-12-27")},
		dec("8000"), dec("0.01"), nil, now); err != nil {
		t.Fatal(err)
	}
	if _, err := SetLimits(ctx, pool, s, point, flour, strp("10000"), strp("40000"), now); err != nil {
		t.Fatal(err)
	}
	list, err := PointLimits(ctx, pool, viewer, point, now)
	if err != nil {
		t.Fatal(err)
	}
	// The shown ingredients by name: not Cappuccino (sold only), not Old cup (hidden).
	var names []string
	for _, l := range list {
		names = append(names, l.Name)
	}
	if len(list) != 2 || names[0] != "Croissant" || names[1] != "flour" {
		t.Fatalf("ingredients = %v, want Croissant, flour", names)
	}
	if c := list[0]; c.Limits != nil || c.Available != "0.0000" || c.CategoryName != "Bakery" || c.BaseUnit != "pcs" {
		t.Errorf("Croissant = %+v", c)
	}
	if f := list[1]; f.Limits == nil || f.Limits.Minimum != "10000.0000" || f.Limits.UpTo != "40000.0000" ||
		f.Available != "8000.0000" {
		t.Errorf("flour = %+v %+v", f, f.Limits)
	}
	// Without the right the point is not found: stock.edit is not purchasing.
	if _, err := PointLimits(ctx, pool, subject(t, pool, keeper), point, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without purchasing: %v", err)
	}
	if _, err := PointLimits(ctx, pool, viewer, uuid(t, orgID), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an unknown point: %v", err)
	}
}
