package stock

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Cancelling a conversion (#997, the conversion feature): a conversion is cancelled, never edited, with
// point.stock.edit. Both movements are written back on the conversion's own day at the figures they had,
// the same types with the opposite sign and cancels_id. See docs/operations/stock/conversion.md#a-mistake.

// ActionCancelConversion is the operationId of cancelling a conversion, recorded as its action.
const ActionCancelConversion = "cancelConversion"

var (
	// ErrConversionCancelled is returned for cancelling a conversion already cancelled: it is cancelled once.
	ErrConversionCancelled = errors.New("stock: the conversion is already cancelled")
	// ErrConversionCounted is the reason of a conversion's OrderProductsError when either product was
	// counted since.
	ErrConversionCounted = errors.New("stock: a product of the conversion was counted since; it is not cancelled")
	// ErrConversionGone is the reason of a GoneError: what came in is not all available any more.
	ErrConversionGone = errors.New("stock: what the conversion brought in is not all available any more")
)

// GoneError refuses cancelling a conversion whose product that came in is not all available any more,
// naming what is available of it. errors.Is sees ErrConversionGone.
type GoneError struct {
	Products []AvailableProduct
}

func (e *GoneError) Error() string {
	if len(e.Products) == 0 {
		return ErrConversionGone.Error()
	}
	return fmt.Sprintf("%s: %s, %s available", ErrConversionGone, e.Products[0].Name, e.Products[0].Available)
}

func (e *GoneError) Unwrap() error { return ErrConversionGone }

// Params are the error's parameters for the answer with a code: what came in and what is available of it.
func (e *GoneError) Params() map[string]any { return map[string]any{"products": e.Products} }

// conversionOf answers a conversion from its locked row; the amount only with prices.
func conversionOf(r db.LockConversionRow, pointID pgtype.UUID, from, to db.StockProductCardRow,
	prices bool) (Conversion, error) {
	fq, err := parseDec(r.FromQuantity)
	if err != nil {
		return Conversion{}, err
	}
	tq, err := parseDec(r.ToQuantity)
	if err != nil {
		return Conversion{}, err
	}
	out := Conversion{ID: r.ID, PointID: pointID,
		From: ConversionSide{ProductID: r.FromProductID, ProductName: from.Name, BaseUnit: from.BaseUnit,
			Quantity: fq.StringFixed(4)},
		To: ConversionSide{ProductID: r.ToProductID, ProductName: to.Name, BaseUnit: to.BaseUnit,
			Quantity: tq.StringFixed(4)},
		OccurredOn: r.OccurredOn.Time, EnteredAt: r.CreatedAt.Time, EnteredBy: r.UserID}
	if prices {
		a, err := parseDec(r.Amount)
		if err != nil {
			return Conversion{}, err
		}
		out.Amount = a.StringFixed(4)
	}
	if r.CancelledAt.Valid {
		at := r.CancelledAt.Time
		out.CancelledAt, out.CancelledBy = &at, r.CancelledBy
	}
	return out, nil
}

// stockCard reads a card of the organisation as the stock of a point shows it.
func stockCard(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (db.StockProductCardRow, error) {
	c, err := q.StockProductCard(ctx, db.StockProductCardParams{OrgID: s.OrgID, ID: id})
	if err != nil {
		return c, fmt.Errorf("stock: find the card: %w", err)
	}
	return c, nil
}

// CancelConversion cancels a conversion made by mistake: what came in leaves at the figures it came in at
// and what was taken comes back at what it was taken at, on the conversion's own day, with a converted_in
// and a converted_out of the opposite sign naming the movements they cancel. What came in is then no
// longer an arrival: the arrival before it holds the last price. It is refused, the reason named, when
// either product is deleted (#1392) or was counted since, or when what came in is not all available any more; a conversion is
// cancelled once and stays in the history. It needs point.stock.edit at the point and is recorded.
// See docs/operations/stock/conversion.md#a-mistake.
func CancelConversion(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, conversionID pgtype.UUID,
	now time.Time) (Conversion, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Conversion{}, err
	}
	prices, err := holds(s, access.PointPricesView, pointID)
	if err != nil {
		return Conversion{}, err
	}
	op := audit.Operation{Action: ActionCancelConversion, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "conversion_id": conversionID}}
	var conv Conversion
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		r, err := q.LockConversion(ctx, db.LockConversionParams{ID: conversionID, PointID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("stock: find the conversion: %w", err)
		}
		// Read again after the lock: a cancellation committed meanwhile is seen.
		cancelled, err := q.SupplyCancelled(ctx, conversionID)
		if err != nil {
			return fmt.Errorf("stock: look for a cancellation: %w", err)
		}
		if r.CancelledAt.Valid || cancelled {
			return ErrConversionCancelled
		}
		from, err := stockCard(ctx, q, s, r.FromProductID)
		if err != nil {
			return err
		}
		to, err := stockCard(ctx, q, s, r.ToProductID)
		if err != nil {
			return err
		}
		if err := notDeleted(ctx, q, []pgtype.UUID{r.FromProductID, r.ToProductID}, ErrConversionCardDeleted); err != nil {
			return err
		}
		// Both products' batches stay locked until the cancellation is written, in the order of their ids.
		locking := []pgtype.UUID{r.FromProductID, r.ToProductID}
		if bytes.Compare(locking[1].Bytes[:], locking[0].Bytes[:]) < 0 {
			locking[0], locking[1] = locking[1], locking[0]
		}
		for _, p := range locking {
			if _, err := q.LockProductBatches(ctx, db.LockProductBatchesParams{PointID: pointID, ProductID: p}); err != nil {
				return fmt.Errorf("stock: lock the batches: %w", err)
			}
		}
		var counted []NamedProduct
		for _, c := range []db.StockProductCardRow{from, to} {
			since, err := q.CountedSince(ctx, db.CountedSinceParams{PointID: pointID, ProductID: c.ID,
				Day: r.OccurredOn, Since: r.CreatedAt})
			if err != nil {
				return fmt.Errorf("stock: look for a count: %w", err)
			}
			if since {
				counted = append(counted, namedProduct(c.ID, c.Name))
			}
		}
		if len(counted) > 0 {
			return &OrderProductsError{Reason: ErrConversionCounted, Products: sortedNamed(counted)}
		}
		taken, err := parseDec(r.FromQuantity)
		if err != nil {
			return err
		}
		came, err := parseDec(r.ToQuantity)
		if err != nil {
			return err
		}
		amount, err := parseDec(r.Amount)
		if err != nil {
			return err
		}
		avail, err := available(ctx, q, pointID, pgtype.UUID{}, []pgtype.UUID{r.ToProductID})
		if err != nil {
			return err
		}
		if a := avail[r.ToProductID]; came.GreaterThan(a) {
			return &GoneError{Products: []AvailableProduct{{ID: namedProduct(r.ToProductID, "").ID, Name: to.Name,
				Available: a.StringFixed(4)}}}
		}
		beforeFrom, err := snapshot(ctx, q, pointID, r.FromProductID)
		if err != nil {
			return err
		}
		beforeTo, err := snapshot(ctx, q, pointID, r.ToProductID)
		if err != nil {
			return err
		}
		day := r.OccurredOn.Time
		// Newest first: what came in leaves, no longer an arrival; then what was taken comes back.
		in, err := readWorth(r.Amount, r.ToVatAmount, r.ToMadeAmount, r.ToMadeVatAmount)
		if err != nil {
			return err
		}
		inBack, err := takeBackOf(ctx, q, Move{PointID: pointID, ProductID: r.ToProductID, Type: MoveConvertedIn,
			Day: day, UserID: s.UserID, CancelsID: r.InID}, came, in, false, now)
		if err != nil {
			return err
		}
		fromPoints, err := parseDec(r.InternalAmount)
		if err != nil {
			return err
		}
		out, err := readWorth(r.Amount, r.VatAmount, r.MadeAmount, r.MadeVatAmount)
		if err != nil {
			return err
		}
		outBack, err := putBack(ctx, q, Move{PointID: pointID, ProductID: r.FromProductID, Type: MoveConvertedOut,
			Day: day, UserID: s.UserID, CancelsID: r.ID}, taken, out, fromPoints, now)
		if err != nil {
			return err
		}
		if err := recordBatches(ctx, q, change, pointID, r.FromProductID, beforeFrom); err != nil {
			return err
		}
		if err := recordBatches(ctx, q, change, pointID, r.ToProductID, beforeTo); err != nil {
			return err
		}
		change.Target("stock_movements", r.ID)
		change.Created("stock_movements", inBack, audit.Fields{"point_id": pointID, "product_id": r.ToProductID,
			"type": MoveConvertedIn, "quantity": came.Neg().StringFixed(4), "amount": amount.Neg().StringFixed(4),
			"cancels_id": r.InID, "occurred_on": day.Format(time.DateOnly), "user_id": s.UserID})
		change.Created("stock_movements", outBack, audit.Fields{"point_id": pointID, "product_id": r.FromProductID,
			"type": MoveConvertedOut, "quantity": taken.StringFixed(4), "amount": amount.StringFixed(4),
			"cancels_id": r.ID, "occurred_on": day.Format(time.DateOnly), "user_id": s.UserID})
		r, err = q.LockConversion(ctx, db.LockConversionParams{ID: conversionID, PointID: pointID})
		if err != nil {
			return fmt.Errorf("stock: read the conversion: %w", err)
		}
		conv, err = conversionOf(r, pointID, from, to, prices)
		return err
	})
	if err != nil {
		return Conversion{}, err
	}
	return conv, nil
}
