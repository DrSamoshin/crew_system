package stock

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Deciding restock lines as ordered or declined, and taking ordered back (#1027, the restocking feature),
// with point.purchasing.edit at the asking point. One line, one decision: only a waiting line is decided,
// never split; what was asked stays. Who decided and when are kept. See
// docs/operations/supply/restocking.md#deciding.

// The operationIds of the decisions, recorded as their actions.
const (
	ActionOrderRestockLines   = "orderRestockLines"
	ActionDeclineRestockLines = "declineRestockLines"
	ActionTakeBackRestockLine = "takeBackRestockLine"
)

var (
	// ErrRestockNoLines is returned for a decision about no line.
	ErrRestockNoLines = errors.New("stock: a decision is about at least one line")
	// ErrRestockReason is returned for a reason over 300 characters.
	ErrRestockReason = errors.New("stock: a reason has up to 300 characters")
	// ErrRestockNotOrdered is returned for taking back a line that is not ordered.
	ErrRestockNotOrdered = errors.New("stock: only an ordered line is taken back")
	// ErrRestockCame is returned for taking back an ordered line by which something came.
	ErrRestockCame = errors.New("stock: something came by the ordered line")
)

// OrderedDraft is one line to be ordered, with the quantity decided in the base unit; empty keeps what was
// asked.
type OrderedDraft struct {
	LineID   pgtype.UUID
	Quantity string
}

// lockedLine is a line read under the locks of a decision.
type lockedLine struct {
	db.RestockLineInOrgRow
	grant access.Grant
}

// lockLines reads the lines of a decision in the organisation, checks point.purchasing.edit at each asking
// point, then takes the lock of each point's restock requests, in one order, and each line's row, and reads
// them again. An unknown line, or one at a point without the right, is not found.
func lockLines(ctx context.Context, q *db.Queries, s *access.Subject, ids []pgtype.UUID) ([]lockedLine, error) {
	points := map[pgtype.UUID]access.Grant{}
	for _, id := range ids {
		l, err := q.RestockLineInOrg(ctx, db.RestockLineInOrgParams{ID: id, OrgID: s.OrgID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, access.ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("stock: find the line: %w", err)
		}
		if _, ok := points[l.PointID]; ok {
			continue
		}
		g, err := s.Can(access.PointPurchasingEdit, access.PointResource{ID: l.PointID, OrgID: s.OrgID})
		if err != nil {
			return nil, err
		}
		points[l.PointID] = g
	}
	order := make([]pgtype.UUID, 0, len(points))
	for p := range points {
		order = append(order, p)
	}
	sort.Slice(order, func(a, b int) bool { return string(order[a].Bytes[:]) < string(order[b].Bytes[:]) })
	for _, p := range order {
		if err := q.LockPointRestocks(ctx, p); err != nil {
			return nil, fmt.Errorf("stock: lock the restock requests: %w", err)
		}
	}
	out := make([]lockedLine, 0, len(ids))
	for _, id := range ids {
		if err := q.LockRestockLineRow(ctx, id); err != nil {
			return nil, fmt.Errorf("stock: lock the line: %w", err)
		}
		l, err := q.RestockLineInOrg(ctx, db.RestockLineInOrgParams{ID: id, OrgID: s.OrgID})
		if err != nil {
			return nil, fmt.Errorf("stock: read the line: %w", err)
		}
		out = append(out, lockedLine{RestockLineInOrgRow: l, grant: points[l.PointID]})
	}
	return out, nil
}

// uniqueIDs keeps each id once, in the order given.
func uniqueIDs(ids []pgtype.UUID) []pgtype.UUID {
	seen := map[pgtype.UUID]bool{}
	out := make([]pgtype.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// OrderRestockLines marks waiting lines as ordered, each with the quantity decided — what was asked unless
// corrected. Bought outside and on its way; how and from whom is not recorded. It answers the lines in the
// order given.
func OrderRestockLines(ctx context.Context, conn audit.Beginner, s *access.Subject, drafts []OrderedDraft,
	now time.Time) ([]RestockLine, error) {
	if len(drafts) == 0 {
		return nil, ErrRestockNoLines
	}
	ids := make([]pgtype.UUID, 0, len(drafts))
	quantities := map[pgtype.UUID]*decimal.Decimal{}
	request := make([]map[string]any, 0, len(drafts))
	for _, d := range drafts {
		ids = append(ids, d.LineID)
		request = append(request, map[string]any{"line_id": d.LineID, "quantity": strings.TrimSpace(d.Quantity)})
		if strings.TrimSpace(d.Quantity) == "" {
			continue
		}
		n, ok := number(d.Quantity, 4, 10, true)
		if !ok {
			return nil, ErrRequestQuantity
		}
		quantities[d.LineID] = &n
	}
	return decide(ctx, conn, s, ActionOrderRestockLines, uniqueIDs(ids), map[string]any{"lines": request}, now,
		func(l lockedLine) (string, decimal.Decimal, string, error) {
			if q := quantities[l.ID]; q != nil {
				return RestockOrdered, *q, "", nil
			}
			asked, err := parseDec(l.Quantity)
			return RestockOrdered, asked, "", err
		})
}

// DeclineRestockLines closes waiting lines as declined, with a reason when there is one. What is still low is
// offered again. It answers the lines in the order given.
func DeclineRestockLines(ctx context.Context, conn audit.Beginner, s *access.Subject, ids []pgtype.UUID,
	reason string, now time.Time) ([]RestockLine, error) {
	if len(ids) == 0 {
		return nil, ErrRestockNoLines
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 300 {
		return nil, ErrRestockReason
	}
	return decide(ctx, conn, s, ActionDeclineRestockLines, uniqueIDs(ids),
		map[string]any{"line_ids": ids, "reason": reason}, now,
		func(lockedLine) (string, decimal.Decimal, string, error) {
			return RestockDeclined, decimal.Zero, reason, nil
		})
}

// decide writes one decision about waiting lines: each gets the status, the quantity decided (none when
// zero) and the reason given by how, with who decided and when.
func decide(ctx context.Context, conn audit.Beginner, s *access.Subject, action string, ids []pgtype.UUID,
	request map[string]any, now time.Time,
	how func(lockedLine) (string, decimal.Decimal, string, error)) ([]RestockLine, error) {
	var out []RestockLine
	op := audit.Operation{Action: action, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(access.Grant{}),
		Request: request}
	err := audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		lines, err := lockLines(ctx, q, s, ids)
		if err != nil {
			return err
		}
		for _, l := range lines {
			if l.grant.ViaPlatformRole {
				change.ViaPlatformRole()
			}
		}
		for _, l := range lines {
			if l.Status != RestockWaiting {
				return ErrRestockNotWaiting
			}
			status, quantity, reason, err := how(l)
			if err != nil {
				return err
			}
			params := db.DecideRestockLineParams{ID: l.ID, Status: status, Reason: textOf(reason),
				DecidedBy: s.UserID, DecidedAt: ts(now), Now: ts(now)}
			after := audit.Fields{"status": status, "decided_by": s.UserID, "decided_at": now}
			decided := ""
			if quantity.IsPositive() {
				if params.DecidedQuantity, err = numeric(quantity, 4); err != nil {
					return err
				}
				decided = quantity.StringFixed(4)
				after["decided_quantity"] = decided
			}
			if reason != "" {
				after["reason"] = reason
			}
			if err := q.DecideRestockLine(ctx, params); err != nil {
				return fmt.Errorf("stock: decide the line: %w", err)
			}
			if err := change.Updated("restock_lines", l.ID, audit.Fields{"status": RestockWaiting}, after); err != nil {
				return err
			}
			out = append(out, RestockLine{ID: l.ID, RestockID: l.RestockID, ProductID: l.ProductID,
				Quantity: fixed4(l.Quantity), Status: status})
		}
		change.Target("restock_lines", lines[0].ID)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// TakeBackRestockLine makes an ordered line by which nothing came wait again: what was decided, who and when
// are cleared. Any other line is refused.
func TakeBackRestockLine(ctx context.Context, conn audit.Beginner, s *access.Subject, lineID pgtype.UUID,
	now time.Time) (RestockLine, error) {
	var out RestockLine
	op := audit.Operation{Action: ActionTakeBackRestockLine, OrgID: s.OrgID, UserID: s.UserID,
		Actor: s.Actor(access.Grant{}), Request: map[string]any{"line_id": lineID}}
	err := audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		lines, err := lockLines(ctx, q, s, []pgtype.UUID{lineID})
		if err != nil {
			return err
		}
		l := lines[0]
		if l.grant.ViaPlatformRole {
			change.ViaPlatformRole()
		}
		if l.Status != RestockOrdered {
			return ErrRestockNotOrdered
		}
		came, err := parseDec(l.Came)
		if err != nil {
			return err
		}
		if !came.IsZero() {
			return ErrRestockCame
		}
		if err := q.DecideRestockLine(ctx, db.DecideRestockLineParams{ID: l.ID, Status: RestockWaiting,
			Now: ts(now)}); err != nil {
			return fmt.Errorf("stock: take the line back: %w", err)
		}
		change.Target("restock_lines", l.ID)
		if err := change.Updated("restock_lines", l.ID, audit.Fields{"status": RestockOrdered,
			"decided_quantity": fixed4(l.DecidedQuantity), "decided_by": l.DecidedBy, "decided_at": l.DecidedAt},
			audit.Fields{"status": RestockWaiting}); err != nil {
			return err
		}
		out = RestockLine{ID: l.ID, RestockID: l.RestockID, ProductID: l.ProductID, Quantity: fixed4(l.Quantity),
			Status: RestockWaiting}
		return nil
	})
	if err != nil {
		return RestockLine{}, err
	}
	return out, nil
}

// ActionRequestRestockLines is the operationId of deciding lines as from a point, recorded as its action.
const ActionRequestRestockLines = "requestRestockLines"

// FromAPoint is what deciding lines as from a point made: how many requests, and the lines, requested.
type FromAPoint struct {
	Requests int
	Lines    []RestockLine
}

// RequestRestockLines decides waiting lines as from a point: the lines of one asking point become one new
// ordinary request to the chosen point for the day given, asked by the asking point, with the decided
// quantities — what was asked unless corrected; each line becomes requested with its request's id. The
// chosen point is an open point of the organisation with Shipment among its order types, and not an asking
// point. It needs point.purchasing.edit at each asking point; all or nothing. See
// docs/operations/supply/restocking.md#deciding and docs/operations/transfers/requests.md#made-from-a-restock-request.
func RequestRestockLines(ctx context.Context, conn audit.Beginner, s *access.Subject, fromID pgtype.UUID,
	neededOn time.Time, drafts []OrderedDraft, now time.Time) (FromAPoint, error) {
	if len(drafts) == 0 {
		return FromAPoint{}, ErrRestockNoLines
	}
	// A request names the user who asked: a device holds no user.
	if !s.UserID.Valid {
		return FromAPoint{}, access.ErrNotFound
	}
	ids := make([]pgtype.UUID, 0, len(drafts))
	quantities := map[pgtype.UUID]*decimal.Decimal{}
	request := make([]map[string]any, 0, len(drafts))
	for _, d := range drafts {
		ids = append(ids, d.LineID)
		request = append(request, map[string]any{"line_id": d.LineID, "quantity": strings.TrimSpace(d.Quantity)})
		if strings.TrimSpace(d.Quantity) == "" {
			continue
		}
		n, ok := number(d.Quantity, 4, 10, true)
		if !ok {
			return FromAPoint{}, ErrRequestQuantity
		}
		quantities[d.LineID] = &n
	}
	ids = uniqueIDs(ids)
	var out FromAPoint
	op := audit.Operation{Action: ActionRequestRestockLines, OrgID: s.OrgID, UserID: s.UserID,
		Actor: s.Actor(access.Grant{}), Request: map[string]any{"point_id": fromID,
			"needed_on": neededOn.Format(time.DateOnly), "lines": request}}
	err := audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		lines, err := lockLines(ctx, q, s, ids)
		if err != nil {
			return err
		}
		for _, l := range lines {
			if l.grant.ViaPlatformRole {
				change.ViaPlatformRole()
			}
			if l.Status != RestockWaiting {
				return ErrRestockNotWaiting
			}
			// An ordinary request asks for a shown product kept in stock, as requestLines checks.
			card, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: l.ProductID})
			if err != nil {
				return fmt.Errorf("stock: read the card: %w", err)
			}
			if !stocked(ctx, card.IsStored, card.IsConsumable) || !card.IsActive {
				return ErrRequestProduct
			}
		}
		// The chosen point: of the organisation, not closed in its own today, with Shipment.
		from, err := q.GetPoint(ctx, db.GetPointParams{OrgID: s.OrgID, ID: fromID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRequestPoint
		}
		if err != nil {
			return fmt.Errorf("stock: find the chosen point: %w", err)
		}
		fromToday, err := today(from.Timezone, now)
		if err != nil {
			return err
		}
		if from.ClosesOn.Valid && !from.ClosesOn.Time.After(fromToday) {
			return ErrRequestPoint
		}
		if err := pointShips(ctx, q, fromID); err != nil {
			return err
		}
		// One request for each asking point, in the order its first line was given.
		var asking []pgtype.UUID
		byPoint := map[pgtype.UUID][]lockedLine{}
		for _, l := range lines {
			if l.PointID == fromID {
				return ErrRequestPoint
			}
			if _, ok := byPoint[l.PointID]; !ok {
				asking = append(asking, l.PointID)
			}
			byPoint[l.PointID] = append(byPoint[l.PointID], l)
		}
		day := dateOf(neededOn)
		for _, p := range asking {
			requestID, err := q.InsertRequest(ctx, db.InsertRequestParams{PointID: fromID, CustomerPointID: p,
				NeededOn: pgtype.Date{Time: day, Valid: true}, CreatedBy: s.UserID, Now: ts(now)})
			if err != nil {
				return fmt.Errorf("stock: write the request: %w", err)
			}
			change.Created("requests", requestID, audit.Fields{"point_id": fromID, "customer": "point",
				"customer_point_id": p, "needed_on": day.Format(time.DateOnly), "status": RequestNew,
				"created_by": s.UserID})
			// A request has one line of a product. Two waiting lines of one product at a point (one given back
			// next to one asked again) decided together make one request line with both quantities; each
			// restock line keeps its own decided quantity and links to the request, so nothing asked is lost.
			drafts := make([]RequestLineDraft, 0, len(byPoint[p]))
			summed := make([]decimal.Decimal, 0, len(byPoint[p]))
			at := map[pgtype.UUID]int{}
			decided := make([]decimal.Decimal, 0, len(byPoint[p]))
			for _, l := range byPoint[p] {
				n := quantities[l.ID]
				if n == nil {
					asked, err := parseDec(l.Quantity)
					if err != nil {
						return err
					}
					n = &asked
				}
				decided = append(decided, *n)
				if i, ok := at[l.ProductID]; ok {
					summed[i] = summed[i].Add(*n)
					continue
				}
				at[l.ProductID] = len(drafts)
				drafts = append(drafts, RequestLineDraft{ProductID: l.ProductID})
				summed = append(summed, *n)
			}
			if err := writeRequestLines(ctx, q, change, requestID, drafts, summed, nil, now); err != nil {
				return err
			}
			for i, l := range byPoint[p] {
				qn, err := numeric(decided[i], 4)
				if err != nil {
					return err
				}
				if err := q.DecideRestockLine(ctx, db.DecideRestockLineParams{ID: l.ID, Status: RestockRequested,
					DecidedQuantity: qn, DecidedBy: s.UserID, DecidedAt: ts(now), Now: ts(now)}); err != nil {
					return fmt.Errorf("stock: decide the line: %w", err)
				}
				if err := q.SetRestockLineRequest(ctx, db.SetRestockLineRequestParams{ID: l.ID, RequestID: requestID,
					Now: ts(now)}); err != nil {
					return fmt.Errorf("stock: link the line to its request: %w", err)
				}
				if err := change.Updated("restock_lines", l.ID, audit.Fields{"status": RestockWaiting},
					audit.Fields{"status": RestockRequested, "decided_quantity": decided[i].StringFixed(4),
						"request_id": requestID, "decided_by": s.UserID, "decided_at": now}); err != nil {
					return err
				}
			}
			out.Requests++
		}
		for _, l := range lines {
			out.Lines = append(out.Lines, RestockLine{ID: l.ID, RestockID: l.RestockID, ProductID: l.ProductID,
				Quantity: fixed4(l.Quantity), Status: RestockRequested})
		}
		change.Target("restock_lines", lines[0].ID)
		return nil
	})
	if err != nil {
		return FromAPoint{}, err
	}
	return out, nil
}
