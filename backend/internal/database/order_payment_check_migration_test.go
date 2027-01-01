package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// A guest's order is asked for no method of its own, #1367. See docs/operations/selling/orders.md#orders.

// Up then Down then Up succeeds on an empty database and on one with orders. Up changes no order and lets a guest's be
// completed without a method, as this version does, and with one, as the version before does; an order to
// stock still has none. Down gives the method and the day back from the payment, to the open orders too, and asks for it again.
func TestOrderPaymentCheckUpAndDown(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "seeded"
		}
		t.Run(name, func(t *testing.T) { orderPaymentCheckUpAndDown(t, seeded) })
	}
}

func orderPaymentCheckUpAndDown(t *testing.T, seeded bool) {
	pool := newPool(t)
	ctx := context.Background()
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}
	to := func(version int64) {
		t.Helper()
		v, err := provider.GetDBVersion(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if v < version {
			_, err = provider.UpTo(ctx, version)
		} else {
			_, err = provider.DownTo(ctx, version)
		}
		if err != nil {
			t.Fatalf("to %d: %v", version, err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// The orders with the method and the day of payment each holds, a dash for none.
	methods := func() string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(string_agg(number || ' ' || status || ' ' ||
			COALESCE(payment_method, '-') || COALESCE(' ' || to_char(paid_on, 'DD'), ''), ', ' ORDER BY number), '') FROM orders`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	check := func(step, want string) {
		t.Helper()
		if got := methods(); got != want {
			t.Errorf("%s: the orders = %s, want %s", step, got, want)
		}
	}
	id := func(n string) string { return "00000000-0000-0000-0000-000000002f" + n }
	const insert = `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, payment_method, total,
		created_at, updated_at) VALUES ($1, $2, $3, '2026-12-20', $4, $5, $6, $7, $8::numeric, now(), now())`
	const complete = `UPDATE orders SET status = 'completed', completed_at = now(), completed_on = '2026-12-20' WHERE id = $1`

	to(47)
	if !seeded {
		to(48)
		to(47)
		to(48)
		return
	}
	exec(accessInsertOrg, peopleOrgID)
	exec(accessInsertUser, peopleUserID)
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'Europe/Vilnius', '2026-01-01', now(), now())`, peoplePointID, peopleOrgID)
	guest := func(n string, number int, kept any, method string) {
		t.Helper()
		exec(insert, id(n), peoplePointID, number, "on_site", "guest", "open", kept, "10")
		exec(`INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_at)
			VALUES (gen_random_uuid(), $1, $2, 'payment', 10, $3, '2026-12-20', now())`, id(n), peoplePointID, method)
	}
	guest("01", 1, "card", "card")
	exec(complete, id("01"))
	exec(insert, id("02"), peoplePointID, 2, "to_stock", "point", "open", nil, nil)

	to(48)
	check("Up", "1 completed card, 2 open -")
	// This version writes no method; the version before writes one.
	guest("03", 3, nil, "transfer")
	exec(complete, id("03"))
	guest("04", 4, nil, "cash")
	guest("05", 5, "cash", "cash")
	exec(complete, id("05"))
	// Given back in cash: the method of the order is that of its payment.
	exec(`INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_at)
		VALUES (gen_random_uuid(), $1, $2, 'refund', -10, 'cash', '2026-12-21', now())`, id("03"), peoplePointID)
	const setMethod = `UPDATE orders SET payment_method = 'card' WHERE id = $1`
	assertAccepted(t, pool, false, "a method of an order to stock", setMethod, id("02"))

	to(47)
	const filled = "1 completed card, 2 open -, 3 completed transfer 20, 4 open cash 20, 5 completed cash"
	check("Down", filled)
	assertAccepted(t, pool, false, "a completed guest's order without a method after Down",
		`UPDATE orders SET payment_method = NULL WHERE id = $1`, id("03"))
	assertAccepted(t, pool, false, "a method of an order to stock after Down", setMethod, id("02"))
	exec(complete, id("04"))

	to(48)
	check("Up again", "1 completed card, 2 open -, 3 completed transfer 20, 4 completed cash 20, 5 completed cash")
}
