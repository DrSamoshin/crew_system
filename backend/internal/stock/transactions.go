package stock

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The money of guests' orders (#1364): a row for the payment of an order, written with it, and a row below zero for
// each refund, whatever it gives back, by the method the money was given back by. A row is never changed or deleted.
// Orders for points and to stock have none, nor have the refunds the system writes for a shortage. See
// docs/operations/selling/order-transactions.md.

// The types of a transaction.
const (
	transactionPayment = "payment"
	transactionRefund  = "refund"
)

// writePayment writes the payment of a guest's order: its total by its method on the point's day it was paid, zero
// when a discount took everything.
func writePayment(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID,
	orderID pgtype.UUID, total decimal.Decimal, method string, day, now time.Time) error {
	return writeTransaction(ctx, q, s, change, pointID, orderID, transactionPayment, total, method, day, now)
}

// writeRefund writes what a refund gave back in all, below zero; a refund of nothing writes none.
func writeRefund(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID,
	orderID pgtype.UUID, given decimal.Decimal, method string, day, now time.Time) error {
	if !given.IsPositive() {
		return nil
	}
	return writeTransaction(ctx, q, s, change, pointID, orderID, transactionRefund, given.Neg(), method, day, now)
}

func writeTransaction(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change, pointID,
	orderID pgtype.UUID, kind string, amount decimal.Decimal, method string, day, now time.Time) error {
	n, err := numeric(amount, 2)
	if err != nil {
		return err
	}
	id, err := q.InsertOrderTransaction(ctx, db.InsertOrderTransactionParams{OrderID: orderID, PointID: pointID,
		Type: kind, Amount: n, Method: method, OccurredOn: pgtype.Date{Time: day, Valid: true}, CreatedBy: s.UserID,
		Now: ts(now)})
	if err != nil {
		return fmt.Errorf("stock: write the %s: %w", kind, err)
	}
	change.Created("order_transactions", id, audit.Fields{"order_id": orderID, "point_id": pointID, "type": kind,
		"amount": amount.StringFixed(2), "method": method, "occurred_on": day.Format(time.DateOnly),
		"created_by": s.UserID})
	return nil
}
