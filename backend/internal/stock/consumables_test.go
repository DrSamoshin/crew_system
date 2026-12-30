package stock

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Consumables in stock, the consumables feature (#1105): WithConsumables is the feature. See
// docs/operations/catalog/consumables.md#a-mark-of-its-own.

// paperCup adds a shown consumable to the fixture's Bakery category.
func paperCup(t *testing.T, pool *pgxpool.Pool) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO products (id, org_id, category_id, name, base_unit,
		is_consumable, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Paper cup', 'pcs', true, now(), now()
		FROM product_categories c WHERE c.org_id = $1 AND c.name = 'Bakery' RETURNING id`, orgID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAConsumableIsSuppliedAsAnIngredientIs(t *testing.T) {
	pool := fixture(t)
	cup := paperCup(t, pool)
	s := subject(t, pool, keeper)
	d := SupplyDraft{ProductID: cup, Quantity: "500", Unit: "pcs", Total: "25"}
	if _, err := EnterSupply(context.Background(), pool, s, uuid(t, mira), d, now); !errors.Is(err, ErrSupplyNotIngredient) {
		t.Errorf("without the feature: error %v, want %v", err, ErrSupplyNotIngredient)
	}
	ctx := WithConsumables(context.Background())
	got, err := EnterSupply(ctx, pool, s, uuid(t, mira), d, now)
	if err != nil || got.Quantity != "500.0000" || got.Amount != "25.0000" {
		t.Fatalf("a supply of cups = %+v, %v", got, err)
	}
	if got := stockOf(t, pool, uuid(t, mira), cup); got != "0.050000×500.0000" {
		t.Errorf("stock = %s", got)
	}
	// The point's balances show it.
	balances, err := PointStock(ctx, pool, s, uuid(t, mira), now)
	if err != nil || len(balances.Products) != 1 || balances.Products[0].Card.ID != cup ||
		balances.Products[0].OnHand != "500.0000" {
		t.Errorf("balances = %+v, %v", balances.Products, err)
	}
}

func TestTheDirectoryAndACountTakeAConsumable(t *testing.T) {
	pool := fixture(t)
	cup := paperCup(t, pool)
	names := func(ctx context.Context) map[string]bool {
		t.Helper()
		dir, err := ReadDirectory(ctx, pool, subject(t, pool, keeper), now)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, c := range dir.Cards {
			out[c.Name] = true
		}
		return out
	}
	if names(context.Background())["Paper cup"] {
		t.Error("without the feature the directory offers a consumable")
	}
	ctx := WithConsumables(context.Background())
	if got := names(ctx); !got["Paper cup"] || !got["flour"] {
		t.Errorf("with the feature the directory = %v, want the cup and the ingredients", got)
	}
	q := db.New(pool)
	scope := func(on bool) map[pgtype.UUID]bool {
		t.Helper()
		rows, err := q.CountScope(context.Background(), db.CountScopeParams{OrgID: uuid(t, orgID), Consumables: on})
		if err != nil {
			t.Fatal(err)
		}
		out := map[pgtype.UUID]bool{}
		for _, r := range rows {
			out[r.ID] = true
		}
		return out
	}
	if scope(false)[cup] || !scope(true)[cup] {
		t.Error("a count's scope takes the consumable only with the feature")
	}
	without, err := q.ScopeSize(context.Background(), db.ScopeSizeParams{OrgID: uuid(t, orgID)})
	if err != nil {
		t.Fatal(err)
	}
	with, err := q.ScopeSize(context.Background(), db.ScopeSizeParams{OrgID: uuid(t, orgID), Consumables: true})
	if err != nil || with != without+1 {
		t.Errorf("the scope's size = %d with the feature, %d without, %v", with, without, err)
	}
}

func TestAConsumableHasLimitsAndIsAskedForButNeverConverted(t *testing.T) {
	pool := fixture(t)
	cup := paperCup(t, pool)
	s := subject(t, pool, keeper)
	q := db.New(pool)
	off, on := context.Background(), WithConsumables(context.Background())

	if err := limitsCard(off, q, s, uuid(t, mira), cup, now); !errors.Is(err, ErrLimitsNotIngredient) {
		t.Errorf("limits without the feature: error %v, want %v", err, ErrLimitsNotIngredient)
	}
	if err := limitsCard(on, q, s, uuid(t, mira), cup, now); err != nil {
		t.Errorf("limits of a consumable: %v", err)
	}

	lines := []RequestLineDraft{{ProductID: cup, Quantity: "100", Unit: "pcs"}}
	if _, err := requestLines(off, q, s, lines); !errors.Is(err, ErrRequestProduct) {
		t.Errorf("a request without the feature: error %v, want %v", err, ErrRequestProduct)
	}
	if _, err := requestLines(on, q, s, lines); err != nil {
		t.Errorf("a request of a consumable: %v", err)
	}

	ship := []ShipLineDraft{{ProductID: cup, Quantity: "100", Unit: "pcs", FromStock: "0"}}
	if _, err := shipLines(off, q, s, uuid(t, mira), ship, false, now, nil); !errors.Is(err, ErrRequestProduct) {
		t.Errorf("an order for a point without the feature: error %v, want %v", err, ErrRequestProduct)
	}
	got, err := shipLines(on, q, s, uuid(t, mira), ship, false, now, nil)
	if err != nil || len(got) != 1 || !got[0].fromStock.IsZero() {
		t.Errorf("an order for a point carrying a consumable, all missing: %+v, %v", got, err)
	}

	for _, c := range []context.Context{off, on} {
		if _, err := conversionCard(c, q, s, cup); !errors.Is(err, ErrConversionNotIngredient) {
			t.Errorf("a conversion of a consumable: error %v, want %v", err, ErrConversionNotIngredient)
		}
	}
}
