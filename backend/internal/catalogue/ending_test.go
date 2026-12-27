package catalogue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// catalogEditor is someone holding org.catalog.edit and no right on prices.
func catalogEditor(t *testing.T, pool *pgxpool.Pool) *access.Subject {
	t.Helper()
	const user = "00000000-0000-0000-0000-0000000000e5"
	exec(t, pool, `INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
	exec(t, pool, `WITH r AS (INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, 'Cook', false, now(), now()) RETURNING id),
		rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), id, $3::text FROM r),
		e AS (INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id)
		INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), e.id, r.id, '2026-01-01', now(), now() FROM e, r`,
		orgID, user, string(access.OrgCatalogEdit))
	return subject(t, pool, user)
}

// The prices a card loses with a mark or its recipe (#845). See
// docs/operations/catalog/product.md#changing-a-card.

func TestAMarkTakenOffEndsThePricesThatNeedIt(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	croissant := cards["Croissant"]
	mira, soho := uuid(t, vilnius), uuid(t, london)
	if _, err := SaveRecipe(ctx, pool, s, croissant.ID, RecipeDraft{Yield: "40",
		Lines: []LineDraft{lineOf(cards["Flour"], "3", UnitKilogram)}}, now); err != nil {
		t.Fatal(err)
	}
	earlier := now.Add(-72 * time.Hour)
	for _, p := range []struct {
		point      string
		kind, cost string
		at         time.Time
	}{
		{vilnius, PriceExternal, "2.60", earlier},
		{london, PriceExternal, "2.50", earlier},
		{vilnius, PriceInternal, "1.80", now},
	} {
		if _, err := SetPrice(ctx, pool, s, croissant.ID, uuid(t, p.point), p.kind, p.cost, p.at); err != nil {
			t.Fatal(err)
		}
	}

	// Asked beforehand: every price in force that would end, by the point's name; the figures only
	// where the reader sees prices.
	got, err := EndingPrices(ctx, pool, s, croissant.ID, false, false, true, now)
	if err != nil || len(got) != 3 {
		t.Fatalf("ending = %+v %v", got, err)
	}
	want := []Ending{{mira, "Mira", PriceExternal, "2.60"}, {mira, "Mira", PriceInternal, "1.80"},
		{soho, "Soho", PriceExternal, "2.50"}}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("ending[%d] = %+v, want %+v", i, got[i], w)
		}
	}
	if got, err := EndingPrices(ctx, pool, subject(t, pool, viewer), croissant.ID, false, false, true, now); err != nil ||
		len(got) != 3 || got[0].Price != "" || got[0].PointName != "Mira" {
		t.Errorf("ending for a viewer = %+v %v", got, err)
	}
	if got, err := EndingPrices(ctx, pool, s, croissant.ID, true, true, true, now); err != nil || len(got) != 0 {
		t.Errorf("nothing taken off = %+v %v", got, err)
	}
	if got, err := EndingPrices(ctx, pool, s, croissant.ID, true, true, false, now); err != nil || len(got) != 1 ||
		got[0].Kind != PriceInternal {
		t.Errorf("without the recipe = %+v %v", got, err)
	}
	if _, err := EndingPrices(ctx, pool, subject(t, pool, nobody), croissant.ID, true, false, true, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without catalog.view: %v", err)
	}

	// The Product mark taken off ends the external price at every point from its today, in one record.
	records := count(t, pool, `SELECT count(*) FROM audit_records`)
	d := Draft{Name: croissant.Name, CategoryID: croissant.CategoryID, BaseUnit: UnitPiece, Ingredient: true}
	// catalog.edit is enough: no right on prices at the points.
	editor := catalogEditor(t, pool)
	if _, err := UpdateProduct(ctx, pool, editor, croissant.ID, d, now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records`); n != records+1 {
		t.Errorf("audit records: %d, want %d", n, records+1)
	}
	m, err := Prices(ctx, pool, s, croissant.ID, mira, now)
	if err != nil || m.External == nil || m.External.Price != "" ||
		m.External.StartsOn.Format(time.DateOnly) != "2026-12-28" || m.Internal == nil || m.Internal.Price != "1.80" ||
		len(m.History) != 3 {
		t.Errorf("Mira = %+v %v", m, err)
	}
	if so, err := Prices(ctx, pool, s, croissant.ID, soho, now); err != nil || so.External.Price != "" ||
		so.External.StartsOn.Format(time.DateOnly) != "2026-12-27" || len(so.History) != 2 ||
		so.History[1].Price != "2.50" {
		t.Errorf("Soho = %+v %v", so, err)
	}
	// Giving the mark back brings no price back; taking it off again leaves the empty price alone.
	d.Sold = true
	if _, err := UpdateProduct(ctx, pool, editor, croissant.ID, d, now); err != nil {
		t.Fatal(err)
	}
	if m, _ := Prices(ctx, pool, s, croissant.ID, mira, now); m.External.Price != "" {
		t.Errorf("the mark given back = %+v", m)
	}
	d.Sold = false
	if _, err := UpdateProduct(ctx, pool, editor, croissant.ID, d, now.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if m, _ := Prices(ctx, pool, s, croissant.ID, mira, now.Add(48*time.Hour)); len(m.History) != 3 {
		t.Errorf("an empty price ended again = %+v", m)
	}
	d.Sold = true
	// The Ingredient mark taken off ends the internal price; today's row is corrected to none.
	d.Ingredient = false
	if _, err := UpdateProduct(ctx, pool, editor, croissant.ID, d, now); err != nil {
		t.Fatal(err)
	}
	if m, _ := Prices(ctx, pool, s, croissant.ID, mira, now); m.Internal == nil || m.Internal.Price != "" ||
		len(m.History) != 3 {
		t.Errorf("without the Ingredient mark = %+v", m)
	}
}

func TestARecipeRemovedEndsTheInternalPrice(t *testing.T) {
	pool, s, cards := recipeCards(t)
	ctx := context.Background()
	dough := cards["Dough"]
	mira := uuid(t, vilnius)
	if _, err := SaveRecipe(ctx, pool, s, dough.ID, RecipeDraft{Yield: "10000",
		Lines: []LineDraft{lineOf(cards["Flour"], "6", UnitKilogram)}}, now.Add(-96*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := SetPrice(ctx, pool, s, dough.ID, mira, PriceInternal, "0.90", now.Add(-72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	// Another recipe keeps the price.
	if _, err := SaveRecipe(ctx, pool, s, dough.ID, RecipeDraft{Yield: "8000",
		Lines: []LineDraft{lineOf(cards["Flour"], "5", UnitKilogram)}}, now); err != nil {
		t.Fatal(err)
	}
	if m, _ := Prices(ctx, pool, s, dough.ID, mira, now); m.Internal == nil || m.Internal.Price != "0.90" {
		t.Errorf("a recipe changed = %+v", m)
	}
	records := count(t, pool, `SELECT count(*) FROM audit_records`)
	if _, err := SaveRecipe(ctx, pool, catalogEditor(t, pool), dough.ID, RecipeDraft{}, now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records`); n != records+1 {
		t.Errorf("audit records: %d, want %d", n, records+1)
	}
	m, err := Prices(ctx, pool, s, dough.ID, mira, now)
	if err != nil || m.Internal == nil || m.Internal.Price != "" ||
		m.Internal.StartsOn.Format(time.DateOnly) != "2026-12-28" || len(m.History) != 2 ||
		m.History[1].Price != "0.90" {
		t.Errorf("the recipe removed = %+v %v", m, err)
	}
}
