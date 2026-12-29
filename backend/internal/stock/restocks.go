package stock

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Asking to restock (#1023, the restocking feature): a point says what it needs and not from whom, with
// point.stock.edit. Its lines wait to be decided and move and reserve nothing. One request is open at a
// point; a product already waiting at the point has its quantity changed instead of being added again.
// See docs/operations/supply/restocking.md#a-restock-request and docs/operations/supply/restocks.md.

// ActionAskToRestock is the operationId of asking to restock, recorded as its action.
const ActionAskToRestock = "askToRestock"

// The statuses of a restock line. See docs/operations/supply/restocks.md#restock_lines.
const (
	RestockWaiting   = "waiting"
	RestockRequested = "requested"
	RestockOrdered   = "ordered"
	RestockReceived  = "received"
	RestockDeclined  = "declined"
	RestockWithdrawn = "withdrawn"
)

// RestockDraft is what a point asks for: its lines, each a product and a quantity in a unit, and a comment
// for all of them.
type RestockDraft struct {
	Lines   []RequestLineDraft
	Comment string
}

// RestockLine is a line of a restock request: the request it is in, the product, what was asked in the base
// unit with four decimals, and its status.
type RestockLine struct {
	ID        pgtype.UUID
	RestockID pgtype.UUID
	ProductID pgtype.UUID
	Quantity  string
	Status    string
}

// AskToRestock writes what a point needs. Each line is a shown ingredient with a quantity above zero, on
// one line. A product with a waiting line at the point, in whichever request, has that quantity changed;
// the others join the open request, or a new one when none is open. The comment belongs to the open
// request: a new one begins with it, and on one already open a comment given replaces its own; with no
// open request and no line joining one there is nothing to hold it. Under the lock of the point's restock requests, so one waiting line of a product at a point
// holds. It answers every line written or changed, in the order asked.
func AskToRestock(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID, d RestockDraft,
	now time.Time) ([]RestockLine, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return nil, err
	}
	// A request names the user who asked: a device holds no user.
	if !s.UserID.Valid {
		return nil, access.ErrNotFound
	}
	comment := strings.TrimSpace(d.Comment)
	if err := checkComment(comment); err != nil {
		return nil, err
	}
	op := audit.Operation{Action: ActionAskToRestock, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: restockRequest(pointID, d)}
	var out []RestockLine
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		quantities, err := requestLines(ctx, q, s, d.Lines)
		if err != nil {
			return err
		}
		if err := q.LockPointRestocks(ctx, pointID); err != nil {
			return fmt.Errorf("stock: lock the restock requests: %w", err)
		}
		rows, err := q.WaitingRestockLines(ctx, pointID)
		if err != nil {
			return fmt.Errorf("stock: read the waiting lines: %w", err)
		}
		waiting := make(map[pgtype.UUID]db.WaitingRestockLinesRow, len(rows))
		for _, r := range rows {
			waiting[r.ProductID] = r
		}
		var open pgtype.UUID
		var openComment string
		found, err := q.OpenRestock(ctx, pointID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return fmt.Errorf("stock: find the open request: %w", err)
		default:
			open, openComment = found.ID, found.Comment
		}
		// The open request takes the comment; a new one is begun only for a line that joins it.
		target := func() (pgtype.UUID, error) {
			if open.Valid {
				return open, nil
			}
			id, err := q.InsertRestock(ctx, db.InsertRestockParams{PointID: pointID, Comment: textOf(comment),
				CreatedBy: s.UserID, Now: ts(now)})
			if err != nil {
				return pgtype.UUID{}, fmt.Errorf("stock: begin a request: %w", err)
			}
			change.Created("restocks", id, audit.Fields{"point_id": pointID, "comment": comment,
				"created_by": s.UserID})
			open, openComment = id, comment
			return id, nil
		}
		for i, l := range d.Lines {
			qty := quantities[i].StringFixed(4)
			qn, err := numeric(quantities[i], 4)
			if err != nil {
				return err
			}
			if w, ok := waiting[l.ProductID]; ok {
				if err := q.SetRestockLineQuantity(ctx, db.SetRestockLineQuantityParams{ID: w.ID, Quantity: qn,
					Now: ts(now)}); err != nil {
					return fmt.Errorf("stock: change the line: %w", err)
				}
				if err := change.Updated("restock_lines", w.ID, audit.Fields{"quantity": fixed4(w.Quantity)},
					audit.Fields{"quantity": qty}); err != nil {
					return err
				}
				out = append(out, RestockLine{ID: w.ID, RestockID: w.RestockID, ProductID: l.ProductID, Quantity: qty,
					Status: RestockWaiting})
				continue
			}
			restockID, err := target()
			if err != nil {
				return err
			}
			id, err := q.InsertRestockLine(ctx, db.InsertRestockLineParams{RestockID: restockID, ProductID: l.ProductID,
				Quantity: qn, Now: ts(now)})
			if err != nil {
				return fmt.Errorf("stock: write the line: %w", err)
			}
			change.Created("restock_lines", id, audit.Fields{"restock_id": restockID, "product_id": l.ProductID,
				"quantity": qty, "status": RestockWaiting})
			out = append(out, RestockLine{ID: id, RestockID: restockID, ProductID: l.ProductID, Quantity: qty,
				Status: RestockWaiting})
		}
		if open.Valid && comment != "" && comment != openComment {
			if err := q.SetRestockComment(ctx, db.SetRestockCommentParams{ID: open, Comment: textOf(comment),
				Now: ts(now)}); err != nil {
				return fmt.Errorf("stock: change the comment: %w", err)
			}
			if err := change.Updated("restocks", open, audit.Fields{"comment": openComment},
				audit.Fields{"comment": comment}); err != nil {
				return err
			}
		}
		if open.Valid {
			change.Target("restocks", open)
		} else if len(out) > 0 {
			change.Target("restock_lines", out[0].ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// restockRequest is what was asked, as the audit log records it.
func restockRequest(pointID pgtype.UUID, d RestockDraft) map[string]any {
	lines := make([]map[string]any, 0, len(d.Lines))
	for _, l := range d.Lines {
		lines = append(lines, map[string]any{"product_id": l.ProductID, "quantity": strings.TrimSpace(l.Quantity),
			"unit": l.Unit})
	}
	return map[string]any{"point_id": pointID, "comment": strings.TrimSpace(d.Comment), "lines": lines}
}
