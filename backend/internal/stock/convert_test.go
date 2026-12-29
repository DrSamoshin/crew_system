package stock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// Conversions (#994). See docs/operations/stock/conversion.md.

// roaster holds point.stock.edit and point.prices.view in an organisation role.
func roaster(t *testing.T, pool *pgxpool.Pool) *access.Subject {
	t.Helper()
	const user = "00000000-0000-0000-0000-0000000000f8"
	if _, err := pool.Exec(context.Background(), `WITH u AS (INSERT INTO users (id, display_name, created_at,
			updated_at) VALUES ('`+user+`', 'Rob', now(), now()) RETURNING id),
		r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', '`+orgID+`', 'Roaster', now(), now()) RETURNING id),
		rr AS (INSERT INTO role_rights (id, role_id, "right")
			SELECT gen_random_uuid(), r.id, v.name FROM r, (VALUES ('point.stock.edit'), ('point.prices.view')) AS v (name)),
		e AS (INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			SELECT gen_random_uuid(), '`+orgID+`', u.id, 'Rob', now(), now() FROM u RETURNING id)
		INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), e.id, r.id, '2026-01-01', now(), now() FROM e, r`); err != nil {
		t.Fatal(err)
	}
	return subject(t, pool, user)
}

// coffeeCards adds a pack of beans in pieces and coffee for drinks in grams, both ingredients.
func coffeeCards(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO products (id, org_id, category_id, name, base_unit,
			is_stored, is_sold, is_active, created_at, updated_at)
		SELECT gen_random_uuid(), $1, category_id, v.name, v.unit, true, false, true, now(), now()
		FROM (SELECT category_id FROM products WHERE org_id = $1 LIMIT 1) c,
			(VALUES ('Kenya pack', 'pcs'), ('Coffee main', 'g')) AS v (name, unit)`, orgID); err != nil {
		t.Fatal(err)
	}
}

func TestAConversionMovesTheCostWhole(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := context.Background()
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	s := subject(t, pool, keeper)
	// Two packs at 28.00, then one at 30.00.
	for i, price := range []string{"28", "30"} {
		qty := "2"
		if i == 1 {
			qty = "1"
		}
		if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: pack, Quantity: qty, Unit: "pcs",
			Price: price}, now.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// Three packs, oldest first: 28 + 28 + 30 = 86.00 becomes 3 kg of coffee at 86.00.
	r := roaster(t, pool)
	got, err := Convert(ctx, pool, r, point, ConversionDraft{FromProductID: pack, FromQuantity: "3", FromUnit: "pcs",
		ToProductID: coffee, ToQuantity: "3", ToUnit: "kg"}, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got.From.Quantity != "3.0000" || got.From.ProductName != "Kenya pack" || got.To.Quantity != "3000.0000" ||
		got.To.BaseUnit != "g" || got.Amount != "86.0000" || got.OccurredOn.Format(time.DateOnly) != "2026-12-27" ||
		got.EnteredBy != r.UserID {
		t.Errorf("conversion = %+v", got)
	}
	var pair string
	if err := pool.QueryRow(ctx, `SELECT o.type || ' ' || o.quantity::text || ' ' || o.amount::text || ' ' ||
			o.occurred_on::text || ' / ' || i.type || ' ' || i.quantity::text || ' ' || i.amount::text || ' ' ||
			i.occurred_on::text || ' ' || (o.user_id = i.user_id)::text
		FROM stock_movements o JOIN stock_movements i ON i.converts_id = o.id WHERE o.id = $1`, got.ID).
		Scan(&pair); err != nil {
		t.Fatal(err)
	}
	if pair != "converted_out -3.0000 -86.0000 2026-12-27 / converted_in 3000.0000 86.0000 2026-12-27 true" {
		t.Errorf("the pair = %s", pair)
	}
	// Coffee comes in at the sum: 86.00 over 3000 g, never an internal price.
	if got := stockOf(t, pool, point, coffee); got != "0.028667×3000.0000" {
		t.Errorf("coffee = %s", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_balances WHERE product_id = '`+uuidText(coffee)+`'
		AND internal_price IS NOT NULL`); n != 0 {
		t.Errorf("an internal price was carried over")
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'convertStock'
		AND payload::text LIKE '%converted_out%' AND payload::text LIKE '%converted_in%'`); n != 1 {
		t.Errorf("audit records = %d, want 1", n)
	}
	// Without point.prices.view the amount is not answered.
	if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: pack, Quantity: "1", Unit: "pcs",
		Price: "28"}, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	yesterday := day("2026-12-26")
	plain, err := Convert(ctx, pool, s, point, ConversionDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs",
		ToProductID: coffee, ToQuantity: "1000", ToUnit: "g", Day: &yesterday}, now.Add(3*time.Hour))
	if err != nil || plain.Amount != "" || plain.OccurredOn.Format(time.DateOnly) != "2026-12-26" {
		t.Errorf("without prices = %+v %v", plain, err)
	}
}

func TestAConversionIsRefused(t *testing.T) {
	pool := fixture(t)
	coffeeCards(t, pool)
	ctx := context.Background()
	point := uuid(t, mira)
	pack, coffee := productID(t, pool, "Kenya pack"), productID(t, pool, "Coffee main")
	s := subject(t, pool, keeper)
	if _, err := EnterSupply(ctx, pool, s, point, SupplyDraft{ProductID: pack, Quantity: "2", Unit: "pcs",
		Price: "28"}, now); err != nil {
		t.Fatal(err)
	}
	tomorrow := day("2026-12-28")
	ok := ConversionDraft{FromProductID: pack, FromQuantity: "1", FromUnit: "pcs", ToProductID: coffee,
		ToQuantity: "1000", ToUnit: "g"}
	with := func(change func(*ConversionDraft)) ConversionDraft {
		d := ok
		change(&d)
		return d
	}
	for name, c := range map[string]struct {
		d    ConversionDraft
		want error
	}{
		"no quantity taken":      {with(func(d *ConversionDraft) { d.FromQuantity = "0" }), ErrConversionQuantity},
		"five decimals out":      {with(func(d *ConversionDraft) { d.ToQuantity = "1.00001" }), ErrConversionQuantity},
		"kilograms of a pack":    {with(func(d *ConversionDraft) { d.FromUnit = "kg" }), ErrConversionUnit},
		"litres of coffee":       {with(func(d *ConversionDraft) { d.ToUnit = "l" }), ErrConversionUnit},
		"tomorrow":               {with(func(d *ConversionDraft) { d.Day = &tomorrow }), ErrConversionFuture},
		"into itself":            {with(func(d *ConversionDraft) { d.ToProductID = pack; d.ToUnit = "pcs" }), ErrConversionSame},
		"into a product only":    {with(func(d *ConversionDraft) { d.ToProductID = productID(t, pool, "Cappuccino"); d.ToUnit = "pcs" }), ErrConversionNotIngredient},
		"into a hidden card":     {with(func(d *ConversionDraft) { d.ToProductID = productID(t, pool, "Old cup"); d.ToUnit = "pcs" }), ErrConversionNotIngredient},
		"more than is available": {with(func(d *ConversionDraft) { d.FromQuantity = "3" }), ErrConversionAvailable},
	} {
		if _, err := Convert(ctx, pool, s, point, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	// The refusal names what is available.
	var avail *AvailableError
	_, err := Convert(ctx, pool, s, point, with(func(d *ConversionDraft) { d.FromQuantity = "2.5" }), now)
	if !errors.As(err, &avail) || len(avail.Products) != 1 || avail.Products[0].Available != "2.0000" ||
		avail.Products[0].Name != "Kenya pack" {
		t.Errorf("above what is available: %v", err)
	}
	// Not before the last count of either product, the count's day named.
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-20', $3, $3, now(), now(), now())
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 0, now(), now(), now() FROM i`, point, coffee, keeper); err != nil {
		t.Fatal(err)
	}
	early := day("2026-12-19")
	var counted *CountedError
	if _, err := Convert(ctx, pool, s, point, with(func(d *ConversionDraft) { d.Day = &early }), now); !errors.As(err, &counted) ||
		counted.CountedOn.Format(time.DateOnly) != "2026-12-20" {
		t.Errorf("before the count of what it becomes: %v", err)
	}
	// And before a count of what is taken.
	if _, err := pool.Exec(ctx, `WITH i AS (INSERT INTO inventories (id, point_id, counted_on, created_by, applied_by,
			applied_at, created_at, updated_at) VALUES (gen_random_uuid(), $1, '2026-12-22', $3, $3, now(), now(), now())
			RETURNING id)
		INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, created_at, updated_at)
		SELECT gen_random_uuid(), i.id, $2, 2, now(), now(), now() FROM i`, point, pack, keeper); err != nil {
		t.Fatal(err)
	}
	early = day("2026-12-21")
	if _, err := Convert(ctx, pool, s, point, with(func(d *ConversionDraft) { d.Day = &early }), now); !errors.As(err, &counted) ||
		counted.CountedOn.Format(time.DateOnly) != "2026-12-22" {
		t.Errorf("before the count of what is taken: %v", err)
	}
	// stock.edit at the point is needed.
	if _, err := Convert(ctx, pool, subject(t, pool, counter), uuid(t, soho), ok, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with inventory only: %v", err)
	}
	if _, err := Convert(ctx, pool, s, uuid(t, soho), ok, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("at another point: %v", err)
	}
	// Nothing was written by the refusals.
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type IN ('converted_out', 'converted_in')`); n != 0 {
		t.Errorf("%d conversion movements were written", n)
	}
}
