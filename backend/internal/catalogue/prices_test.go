package catalogue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

func TestAPriceIsANewRowFromTodayAtThePoint(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	ps := subject(t, pool, pricer)
	croissant := cards["Croissant"].ID
	mira := uuid(t, vilnius)

	// Today at Mira is the 28th by its timezone, though it is still the 27th in UTC.
	got, err := SetPrice(ctx, pool, ps, croissant, mira, PriceExternal, "2.5", now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Today.Format(time.DateOnly) != "2026-12-28" || got.External == nil || got.External.Price != "2.50" ||
		got.External.StartsOn.Format(time.DateOnly) != "2026-12-28" || got.Internal != nil || len(got.History) != 1 {
		t.Fatalf("set = %+v", got)
	}
	// A second change on the same day corrects that day's row.
	if got, err = SetPrice(ctx, pool, ps, croissant, mira, PriceExternal, "2.60", now); err != nil ||
		len(got.History) != 1 || got.External.Price != "2.60" {
		t.Errorf("corrected = %+v %v", got, err)
	}
	// A change on a later day adds a row; the earlier one stays as the history.
	later := now.Add(48 * time.Hour)
	if got, err = SetPrice(ctx, pool, ps, croissant, mira, PriceExternal, "2.80", later); err != nil ||
		len(got.History) != 2 || got.External.Price != "2.80" || got.History[1].Price != "2.60" {
		t.Errorf("changed later = %+v %v", got, err)
	}
	// Read on the day before the change, the earlier price is in force.
	if got, err = Prices(ctx, pool, ps, croissant, mira, now); err != nil || got.External.Price != "2.60" {
		t.Errorf("read the day before = %+v %v", got, err)
	}
	// An empty price withdraws it from that day.
	even := later.Add(24 * time.Hour)
	if got, err = SetPrice(ctx, pool, ps, croissant, mira, PriceExternal, "", even); err != nil ||
		got.External == nil || got.External.Price != "" || len(got.History) != 3 {
		t.Errorf("withdrawn = %+v %v", got, err)
	}
	if list, _ := Products(ctx, pool, s, Filter{Kind: KindProducts}, even); len(list) != 2 || list[1].PointsSold != 0 {
		t.Errorf("a withdrawn price still sells: %+v", list)
	}
	if list, _ := Products(ctx, pool, s, Filter{Kind: KindProducts}, now); list[1].Name != "Croissant" || list[1].PointsSold != 1 {
		t.Errorf("the price in force does not sell: %+v", list)
	}
	// A price of zero is a price.
	if got, err = SetPrice(ctx, pool, ps, croissant, uuid(t, london), PriceExternal, "0", now); err != nil ||
		got.External.Price != "0.00" || got.Today.Format(time.DateOnly) != "2026-12-27" {
		t.Errorf("zero at Soho = %+v %v", got, err)
	}
}

func TestAPriceNeedsItsMarkAndAValidAmount(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	mira := uuid(t, vilnius)
	if _, err := SetPrice(ctx, pool, s, cards["Flour"].ID, mira, PriceExternal, "1", now); !errors.Is(err, ErrPriceNeedsProduct) {
		t.Errorf("an external price of an ingredient: error %v, want %v", err, ErrPriceNeedsProduct)
	}
	for _, name := range []string{"Cappuccino", "Flour", "Croissant"} {
		if _, err := SetPrice(ctx, pool, s, cards[name].ID, mira, PriceInternal, "1", now); !errors.Is(err, ErrPriceNeedsRecipe) {
			t.Errorf("an internal price of %s: error %v, want %v", name, err, ErrPriceNeedsRecipe)
		}
	}
	if _, err := SaveRecipe(ctx, pool, s, cards["Croissant"].ID, RecipeDraft{Yield: "40",
		Lines: []LineDraft{lineOf(cards["Flour"], "3", UnitKilogram)}}, now); err != nil {
		t.Fatal(err)
	}
	if got, err := SetPrice(ctx, pool, s, cards["Croissant"].ID, mira, PriceInternal, "1.80", now); err != nil ||
		got.Internal == nil || got.Internal.Price != "1.80" {
		t.Errorf("an internal price of a croissant with a recipe: %+v %v", got, err)
	}
	for _, price := range []string{"-1", "1.005", "1e2", "100000000", "abc"} {
		if _, err := SetPrice(ctx, pool, s, cards["Croissant"].ID, mira, PriceExternal, price, now); !errors.Is(err, ErrPriceAmount) {
			t.Errorf("price %q: error %v, want %v", price, err, ErrPriceAmount)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM product_point_prices WHERE kind = 'external'`); n != 0 {
		t.Errorf("a refused price left %d rows", n)
	}
}

func TestPricesNeedThePricesRightAtThePoint(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	croissant := cards["Croissant"].ID
	mira := uuid(t, vilnius)
	for _, user := range []string{viewer, nobody} {
		us := subject(t, pool, user)
		if _, err := Prices(ctx, pool, us, croissant, mira, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s reads: error %v", user, err)
		}
		if _, err := SetPrice(ctx, pool, us, croissant, mira, PriceExternal, "1", now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s sets: error %v", user, err)
		}
	}
	// Another organisation's point, or a point that does not exist, is not found.
	var theirs pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Theirs', 'UTC', '2026-01-01', now(), now()) RETURNING id`, otherID).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	for _, p := range []pgtype.UUID{theirs, uuid(t, "00000000-0000-0000-0000-00000000ea99")} {
		if _, err := Prices(ctx, pool, s, croissant, p, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("reading at %v: error %v", p, err)
		}
		if _, err := SetPrice(ctx, pool, s, croissant, p, PriceExternal, "1", now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("setting at %v: error %v", p, err)
		}
	}
	if _, err := SetPrice(ctx, pool, s, uuid(t, otherID), mira, PriceExternal, "1", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an unknown card: error %v", err)
	}
	// A reader with point.prices.view at Mira only, in a point role: reads there, sets nowhere, and
	// does not read at Soho.
	const reader = "00000000-0000-0000-0000-0000000000e5"
	exec(t, pool, `INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, reader)
	exec(t, pool, `WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'point', $1, 'Price reader', now(), now()) RETURNING id),
		rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), id, 'point.prices.view' FROM r),
		e AS (INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id),
		er AS (INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), e.id, r.id, '2026-01-01', now(), now() FROM e, r RETURNING id)
		INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
		SELECT gen_random_uuid(), er.id, $3, now() FROM er`, orgID, reader, vilnius)
	rs := subject(t, pool, reader)
	if _, err := Prices(ctx, pool, rs, croissant, mira, now); err != nil {
		t.Errorf("the reader reads at Mira: %v", err)
	}
	if _, err := Prices(ctx, pool, rs, croissant, uuid(t, london), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the reader reads at Soho: error %v", err)
	}
	if _, err := SetPrice(ctx, pool, rs, croissant, mira, PriceExternal, "1", now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the reader sets at Mira: error %v", err)
	}
	// The pricer, with point.prices.edit in an organisation role, reads and sets at every point.
	ps := subject(t, pool, pricer)
	for _, p := range []string{vilnius, london} {
		if _, err := SetPrice(ctx, pool, ps, croissant, uuid(t, p), PriceExternal, "2", now); err != nil {
			t.Errorf("the pricer sets at %s: %v", p, err)
		}
		if _, err := Prices(ctx, pool, ps, croissant, uuid(t, p), now); err != nil {
			t.Errorf("the pricer reads at %s: %v", p, err)
		}
	}
}

func TestEveryPriceChangeIsRecorded(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	croissant := cards["Croissant"].ID
	mira := uuid(t, vilnius)
	if _, err := SetPrice(ctx, pool, s, croissant, mira, PriceExternal, "2.5", now); err != nil {
		t.Fatal(err)
	}
	if _, err := SetPrice(ctx, pool, s, croissant, mira, PriceExternal, "", now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND org_id = $2 AND payload->>'point_id' = $3
		AND EXISTS (SELECT 1 FROM jsonb_each(payload->'after') e WHERE e.value->>'price' = '2.50'
			AND e.value->>'starts_on' = '2026-12-28' AND e.value->>'kind' = 'external')`,
		ActionSetPrice, orgID, vilnius); n != 1 {
		t.Errorf("the new row is recorded %d times, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = $1 AND org_id = $2
		AND EXISTS (SELECT 1 FROM jsonb_each(payload->'before') e WHERE e.value->>'price' = '2.50')
		AND EXISTS (SELECT 1 FROM jsonb_each(payload->'after') e WHERE e.value->'price' = 'null'::jsonb)`,
		ActionSetPrice, orgID); n != 1 {
		t.Errorf("the correction is recorded %d times with its old and new values, want 1", n)
	}
}
