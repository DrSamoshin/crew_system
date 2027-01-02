package stock

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// A request made from restock lines follows them back and forth (#1029, the restocking feature): the asking
// point does not change it, only cancels it while it is new; declined — also after its order was cancelled —
// or cancelled, its lines wait again with the reason and without a request, and so they do when its order is
// refunded whole without having been received (#1409); when its shipment is received, its lines become received
// and keep its id. Only requests made from restock lines are touched, and only
// restocking makes them: other requests behave as before. See
// docs/operations/transfers/requests.md#made-from-a-restock-request and
// docs/operations/supply/restocking.md#deciding.

type restockingKey struct{}

// WithRestocking marks a request made while the restocking feature is on: requests made from restock lines
// follow them (#1029). Without it requests behave as before.
func WithRestocking(ctx context.Context) context.Context {
	return context.WithValue(ctx, restockingKey{}, true)
}

func restockingOn(ctx context.Context) bool {
	on, _ := ctx.Value(restockingKey{}).(bool)
	return on
}

// ErrRequestFromRestock is returned for changing a request made from restock lines.
var ErrRequestFromRestock = errors.New("stock: a request made from restocking is not changed, only cancelled")

// fromRestock refuses a request made from restock lines.
func fromRestock(ctx context.Context, q *db.Queries, requestID pgtype.UUID) error {
	if !restockingOn(ctx) {
		return nil
	}
	made, err := q.RequestHasRestockLines(ctx, requestID)
	if err != nil {
		return fmt.Errorf("stock: look for the request's restock lines: %w", err)
	}
	if made {
		return ErrRequestFromRestock
	}
	return nil
}

// lockRestocksOf takes the lock of the restock requests of each point the lines are at, in one order.
func lockRestocksOf(ctx context.Context, q *db.Queries, lines []db.RequestedRestockLinesRow) error {
	seen := map[pgtype.UUID]bool{}
	var points []pgtype.UUID
	for _, l := range lines {
		if !seen[l.PointID] {
			seen[l.PointID] = true
			points = append(points, l.PointID)
		}
	}
	sort.Slice(points, func(a, b int) bool { return string(points[a].Bytes[:]) < string(points[b].Bytes[:]) })
	for _, p := range points {
		if err := q.LockPointRestocks(ctx, p); err != nil {
			return fmt.Errorf("stock: lock the restock requests: %w", err)
		}
	}
	return nil
}

// giveBackRestockLines makes the lines of a request that was declined or cancelled, or whose order was refunded
// whole without having been received, wait again, without a request, with the reason given — none when there is none.
func giveBackRestockLines(ctx context.Context, q *db.Queries, change *audit.Change, requestID pgtype.UUID,
	reason string, now time.Time) error {
	if !restockingOn(ctx) {
		return nil
	}
	lines, err := q.RequestedRestockLines(ctx, requestID)
	if err != nil {
		return fmt.Errorf("stock: read the request's restock lines: %w", err)
	}
	if len(lines) == 0 {
		return nil
	}
	if err := lockRestocksOf(ctx, q, lines); err != nil {
		return err
	}
	for _, l := range lines {
		if err := q.GiveBackRestockLine(ctx, db.GiveBackRestockLineParams{ID: l.ID, Reason: textOf(reason),
			Now: ts(now)}); err != nil {
			return fmt.Errorf("stock: give the line back: %w", err)
		}
		after := audit.Fields{"status": RestockWaiting}
		if reason != "" {
			after["reason"] = reason
		}
		if err := change.Updated("restock_lines", l.ID, audit.Fields{"status": RestockRequested,
			"request_id": requestID, "decided_quantity": fixed4(l.DecidedQuantity), "decided_by": l.DecidedBy,
			"decided_at": l.DecidedAt, "reason": l.Reason}, after); err != nil {
			return err
		}
	}
	return nil
}

// giveBackRefundedLines makes the lines of the request an order was made by wait again once the order is refunded
// whole and was never received (#1409), with the reason of that refund. An order without a request, or with one not
// made from restocking, has none.
func giveBackRefundedLines(ctx context.Context, q *db.Queries, change *audit.Change, orderID pgtype.UUID,
	reason string, now time.Time) error {
	if !restockingOn(ctx) {
		return nil
	}
	requestID, err := q.OrderRequestID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("stock: read the order's request: %w", err)
	}
	if !requestID.Valid {
		return nil
	}
	return giveBackRestockLines(ctx, q, change, requestID, reason, now)
}

// receiveRestockLines makes the lines of the request an order was opened for received, keeping its id.
func receiveRestockLines(ctx context.Context, q *db.Queries, change *audit.Change, orderID pgtype.UUID,
	now time.Time) error {
	if !restockingOn(ctx) {
		return nil
	}
	requestID, err := q.OrderRequestID(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !requestID.Valid) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stock: read the order's request: %w", err)
	}
	lines, err := q.RequestedRestockLines(ctx, requestID)
	if err != nil {
		return fmt.Errorf("stock: read the request's restock lines: %w", err)
	}
	if len(lines) == 0 {
		return nil
	}
	if err := lockRestocksOf(ctx, q, lines); err != nil {
		return err
	}
	for _, l := range lines {
		if err := q.SetRestockLineReceived(ctx, db.SetRestockLineReceivedParams{ID: l.ID, Now: ts(now)}); err != nil {
			return fmt.Errorf("stock: receive the line: %w", err)
		}
		if err := change.Updated("restock_lines", l.ID, audit.Fields{"status": RestockRequested,
			"request_id": requestID}, audit.Fields{"status": RestockReceived, "request_id": requestID}); err != nil {
			return err
		}
	}
	return nil
}

// ErrSupplyRestockLine is returned for a supply that names a line that is not an ordered one of its point and
// product.
var ErrSupplyRestockLine = errors.New("stock: a supply receives an ordered line of its point and product")

// orderedLineFor finds, under the lock of the point's restock requests, the ordered line a supply receives:
// of the point and of the product; any other is refused.
func orderedLineFor(ctx context.Context, q *db.Queries, s *access.Subject, pointID, productID,
	lineID pgtype.UUID) (*db.RestockLineInOrgRow, error) {
	if err := q.LockPointRestocks(ctx, pointID); err != nil {
		return nil, fmt.Errorf("stock: lock the restock requests: %w", err)
	}
	if err := q.LockRestockLineRow(ctx, lineID); err != nil {
		return nil, fmt.Errorf("stock: lock the line: %w", err)
	}
	l, err := q.RestockLineInOrg(ctx, db.RestockLineInOrgParams{ID: lineID, OrgID: s.OrgID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSupplyRestockLine
	}
	if err != nil {
		return nil, fmt.Errorf("stock: find the line: %w", err)
	}
	if l.PointID != pointID || l.ProductID != productID || l.Status != RestockOrdered {
		return nil, ErrSupplyRestockLine
	}
	return &l, nil
}

// receiveOrderedLine closes an ordered line by a supply: received once what came covers what was ordered, or
// when less came and the rest is not coming; otherwise it stays ordered for the rest.
func receiveOrderedLine(ctx context.Context, q *db.Queries, change *audit.Change, l db.RestockLineInOrgRow,
	quantity decimal.Decimal, restComing bool, now time.Time) error {
	came, err := parseDec(l.Came)
	if err != nil {
		return err
	}
	decided, err := parseDec(l.DecidedQuantity)
	if err != nil {
		return err
	}
	if came.Add(quantity).LessThan(decided) && restComing {
		return nil
	}
	if err := q.SetRestockLineStatusOnly(ctx, db.SetRestockLineStatusOnlyParams{ID: l.ID, Status: RestockReceived,
		Now: ts(now)}); err != nil {
		return fmt.Errorf("stock: receive the line: %w", err)
	}
	return change.Updated("restock_lines", l.ID, audit.Fields{"status": RestockOrdered},
		audit.Fields{"status": RestockReceived})
}

// reorderLine makes a received line ordered again once a supply that received it is cancelled; an ordered one
// stays as it is.
func reorderLine(ctx context.Context, q *db.Queries, change *audit.Change, pointID, lineID pgtype.UUID,
	now time.Time) error {
	if err := q.LockPointRestocks(ctx, pointID); err != nil {
		return fmt.Errorf("stock: lock the restock requests: %w", err)
	}
	if err := q.LockRestockLineRow(ctx, lineID); err != nil {
		return fmt.Errorf("stock: lock the line: %w", err)
	}
	status, err := q.RestockLineStatus(ctx, lineID)
	if err != nil {
		return fmt.Errorf("stock: read the line: %w", err)
	}
	if status != RestockReceived {
		return nil
	}
	if err := q.SetRestockLineStatusOnly(ctx, db.SetRestockLineStatusOnlyParams{ID: lineID, Status: RestockOrdered,
		Now: ts(now)}); err != nil {
		return fmt.Errorf("stock: order the line again: %w", err)
	}
	return change.Updated("restock_lines", lineID, audit.Fields{"status": RestockReceived},
		audit.Fields{"status": RestockOrdered})
}
