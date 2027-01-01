package report

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// payOrder writes the payment of a guest's order a test wrote by hand: its total by the method, on the day it was
// written. See docs/operations/selling/order-transactions.md.
func payOrder(t *testing.T, pool *pgxpool.Pool, order, method string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO order_transactions (id, order_id, point_id, type, amount,
			method, occurred_on, created_at)
		SELECT gen_random_uuid(), id, point_id, 'payment', total, $2, occurred_on, now() FROM orders WHERE id = $1`,
		order, method); err != nil {
		t.Fatal(err)
	}
}

// fillTransactions writes the money of the guests' orders a test wrote by hand as the code that takes orders does
// (#1364): a payment in cash on the day it was written of each that payOrder gave none, and a refund for each day
// something was given back, by the method of the payment. Called again, it writes the refunds anew. See
// docs/operations/selling/order-transactions.md.
func fillTransactions(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for _, sql := range []string{
		`DELETE FROM order_transactions WHERE type = 'refund'`,
		`INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_at)
			SELECT gen_random_uuid(), id, point_id, 'payment', total, 'cash', occurred_on, now() FROM orders o
			WHERE customer = 'guest' AND NOT EXISTS (SELECT 1 FROM order_transactions t WHERE t.order_id = o.id)`,
		`INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_at)
			SELECT gen_random_uuid(), p.order_id, p.point_id, 'refund', -sum(b.amount), p.method, b.day, now()
			FROM (SELECT order_id, refunded_on AS day, total AS amount FROM order_lines WHERE is_refund
				UNION ALL SELECT id, delivery_refunded_on, delivery_price FROM orders
				WHERE delivery_refunded_on IS NOT NULL) b
			JOIN order_transactions p ON p.order_id = b.order_id AND p.type = 'payment'
			GROUP BY p.id, b.day`,
	} {
		if _, err := pool.Exec(context.Background(), sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
}

// The month goes by the rows of the money, not by the days of the orders (#1364): the card fee by the payments
// by card, which a refund does not lower, and a refund on its own day, whatever it was given back by. See
// docs/operations/selling/order-transactions.md.
func TestTheMonthGoesByTheTransactions(t *testing.T) {
	w := vatFixture(t)
	// Written and completed in October, paid in November: the days of the order itself count for nothing.
	order := w.sale("33", "2026-10-28")
	w.exec(`INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_at) VALUES
		(gen_random_uuid(), $1, $2, 'payment', 33, 'card', '2026-11-29', now()),
		(gen_random_uuid(), $1, $2, 'refund', -8.20, 'cash', '2026-12-02', now())`, order, pointB)
	w.exec(`INSERT INTO org_card_fees (id, org_id, starts_on, rate, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, '2026-10-01', 10, now(), now())`, orgID)
	for month, want := range map[int]string{10: "0.00 0.00 0.00", 11: "33.00 0.00 3.30", 12: "0.00 8.20 0.00"} {
		p, err := ReadProfit(context.Background(), w.pool, subject(t, w.pool, owner), 2026, time.Month(month), false, false)
		if err != nil || p.Organisation == nil {
			t.Fatalf("month %d: %+v %v", month, p, err)
		}
		o := p.Organisation
		if got := o.FullPrice.StringFixed(2) + " " + o.Refunds.StringFixed(2) + " " + o.CardFee.StringFixed(2); got != want {
			t.Errorf("month %d = %s, want %s", month, got, want)
		}
	}
}
