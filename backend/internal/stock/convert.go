package stock

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Conversions (#994, the conversion feature): one ingredient at a point becomes another — a pack
// opened, beans poured into the grinder. What is taken leaves by the batches walked, oldest first, and
// what it becomes comes in at that sum, as a converted_out and a converted_in joined by converts_id, of
// the same point and day, with point.stock.edit there. See docs/operations/stock/conversion.md.

// ActionConvertStock is the operationId of a conversion, recorded as its action.
const ActionConvertStock = "convertStock"

var (
	// ErrConversionQuantity is returned for a quantity that is not above zero with up to four decimals.
	ErrConversionQuantity = errors.New("stock: a quantity of a conversion is above zero with up to four decimals")
	// ErrConversionUnit is returned for a unit that is neither the card's nor kg / l for grams / millilitres.
	ErrConversionUnit = errors.New("stock: a quantity of a conversion is in the card's unit, or in kg / l")
	// ErrConversionFuture is returned for a conversion dated after the point's today.
	ErrConversionFuture = errors.New("stock: a conversion is dated today or earlier")
	// ErrConversionSame is returned for converting a card into itself.
	ErrConversionSame = errors.New("stock: a card is converted into another card")
	// ErrConversionNotIngredient is returned when either card is not a shown ingredient of the organisation.
	ErrConversionNotIngredient = errors.New("stock: both cards of a conversion are shown ingredients")
	// ErrConversionAvailable is the reason of an AvailableError.
	ErrConversionAvailable = errors.New("stock: a conversion takes no more than is available")
)

// AvailableError refuses a conversion above what is available of what is taken, naming the figure.
// errors.Is sees ErrConversionAvailable.
type AvailableError struct {
	Products []AvailableProduct
}

// AvailableProduct is a product an AvailableError or a GoneError names: what is available of it.
type AvailableProduct struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Available string `json:"available"`
}

func (e *AvailableError) Error() string {
	if len(e.Products) == 0 {
		return ErrConversionAvailable.Error()
	}
	return fmt.Sprintf("%s: %s, %s available", ErrConversionAvailable, e.Products[0].Name, e.Products[0].Available)
}

func (e *AvailableError) Unwrap() error { return ErrConversionAvailable }

// Params are the error's parameters for the answer with a code: what is taken and what is available of
// it, in its base unit.
func (e *AvailableError) Params() map[string]any { return map[string]any{"products": e.Products} }

// ConversionDraft is a conversion as it is entered: what is taken and how much, what it becomes and how
// much, each in its card's unit or in kg / l, and the day, the point's today when nil.
type ConversionDraft struct {
	FromProductID pgtype.UUID
	FromQuantity  string
	FromUnit      string
	ToProductID   pgtype.UUID
	ToQuantity    string
	ToUnit        string
	Day           *time.Time
}

// ConversionSide is one side of a conversion: the card and its quantity in its base unit, four decimals,
// positive.
type ConversionSide struct {
	ProductID   pgtype.UUID
	ProductName string
	BaseUnit    string
	Quantity    string
}

// Conversion is a conversion as it is answered: its id is the converted_out's; the amount that moved,
// four decimals, only with point.prices.view (empty without it).
type Conversion struct {
	ID         pgtype.UUID
	PointID    pgtype.UUID
	From       ConversionSide
	To         ConversionSide
	Amount     string
	OccurredOn time.Time
	EnteredAt  time.Time
	EnteredBy  pgtype.UUID
	// CancelledAt and CancelledBy are the conversion's cancellation (#997); nil while it is not cancelled.
	CancelledAt *time.Time
	CancelledBy pgtype.UUID
}

// conversionCard finds a card of the organisation for a conversion: unknown is not found, one that is
// not a shown ingredient is refused.
func conversionCard(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (db.StockProductRow, error) {
	p, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return p, access.ErrNotFound
	}
	if err != nil {
		return p, fmt.Errorf("stock: find the card: %w", err)
	}
	if !p.IsStored || !p.IsActive {
		return p, ErrConversionNotIngredient
	}
	return p, nil
}

// conversionQuantity is a quantity entered in a unit, in the card's base unit.
func conversionQuantity(entered decimal.Decimal, unit, base string) (decimal.Decimal, error) {
	f, ok := factor(unit, base)
	if !ok {
		return decimal.Decimal{}, ErrConversionUnit
	}
	q := entered.Mul(f)
	if q.GreaterThanOrEqual(decimal.New(1, 10)) {
		return decimal.Decimal{}, ErrConversionQuantity
	}
	return q, nil
}

// Convert converts one ingredient into another at a point: a quantity of what is taken, never above
// what is available of it, leaves by the batches walked, oldest first, with a converted_out; what it
// becomes comes in at that sum, never an internal price, with a converted_in joined to it by
// converts_id, so the two amounts are equal with opposite signs, and it keeps what goods from own points
// really cost (#1336), and the VAT of what was taken (#1320). Both cards are shown ingredients of the
// organisation and differ; the day is the point's today by default, not later, and not before the last
// count of either product. It needs point.stock.edit at the point and is recorded.
// See docs/operations/stock/conversion.md#how-it-works.
func Convert(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID, d ConversionDraft,
	now time.Time) (Conversion, error) {
	g, err := s.Can(access.PointStockEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Conversion{}, err
	}
	fromEntered, ok1 := number(d.FromQuantity, 4, 10, true)
	toEntered, ok2 := number(d.ToQuantity, 4, 10, true)
	if !ok1 || !ok2 {
		return Conversion{}, ErrConversionQuantity
	}
	if d.FromProductID == d.ToProductID {
		return Conversion{}, ErrConversionSame
	}
	prices, err := holds(s, access.PointPricesView, pointID)
	if err != nil {
		return Conversion{}, err
	}
	op := audit.Operation{Action: ActionConvertStock, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "from_product_id": d.FromProductID,
			"from_quantity": d.FromQuantity, "from_unit": d.FromUnit, "to_product_id": d.ToProductID,
			"to_quantity": d.ToQuantity, "to_unit": d.ToUnit, "day": d.Day}}
	var conv Conversion
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		from, err := conversionCard(ctx, q, s, d.FromProductID)
		if err != nil {
			return err
		}
		to, err := conversionCard(ctx, q, s, d.ToProductID)
		if err != nil {
			return err
		}
		taken, err := conversionQuantity(fromEntered, d.FromUnit, from.BaseUnit)
		if err != nil {
			return err
		}
		comes, err := conversionQuantity(toEntered, d.ToUnit, to.BaseUnit)
		if err != nil {
			return err
		}
		day := today
		if d.Day != nil {
			day = dateOf(*d.Day)
		}
		if day.After(today) {
			return ErrConversionFuture
		}
		// Both products' batches stay locked until the conversion is written, so nothing takes what is
		// available meanwhile; in the order of the products' ids, as every other walk locks them.
		locking := []pgtype.UUID{d.FromProductID, d.ToProductID}
		if bytes.Compare(locking[1].Bytes[:], locking[0].Bytes[:]) < 0 {
			locking[0], locking[1] = locking[1], locking[0]
		}
		for _, p := range locking {
			if _, err := q.LockProductBatches(ctx, db.LockProductBatchesParams{PointID: pointID, ProductID: p}); err != nil {
				return fmt.Errorf("stock: lock the batches: %w", err)
			}
		}
		avail, err := available(ctx, q, pointID, pgtype.UUID{}, []pgtype.UUID{d.FromProductID})
		if err != nil {
			return err
		}
		if a := avail[d.FromProductID]; taken.GreaterThan(a) {
			return &AvailableError{Products: []AvailableProduct{{ID: namedProduct(d.FromProductID, "").ID, Name: from.Name,
				Available: a.StringFixed(4)}}}
		}
		beforeFrom, err := snapshot(ctx, q, pointID, d.FromProductID)
		if err != nil {
			return err
		}
		beforeTo, err := snapshot(ctx, q, pointID, d.ToProductID)
		if err != nil {
			return err
		}
		m := Move{PointID: pointID, ProductID: d.FromProductID, Type: MoveConvertedOut, Day: day, UserID: s.UserID}
		walked, outID, err := Take(ctx, q, m, taken, now)
		if err != nil {
			return err
		}
		amount := decimal.Zero
		for _, t := range walked {
			amount = amount.Add(t.Quantity.Mul(t.UnitPrice))
		}
		amount = amount.Round(4)
		in := Move{PointID: pointID, ProductID: d.ToProductID, Type: MoveConvertedIn, Day: day, UserID: s.UserID,
			ConvertsID: outID, Made: madeInto(walked, comes.Round(4), amount)}
		inID, err := PutPaid(ctx, q, in.withVATOf(walked, comes.Round(4)), comes, unitPrice(comes.Round(4), amount), amount, now)
		if err != nil {
			return err
		}
		if err := recordBatches(ctx, q, change, pointID, d.FromProductID, beforeFrom); err != nil {
			return err
		}
		if err := recordBatches(ctx, q, change, pointID, d.ToProductID, beforeTo); err != nil {
			return err
		}
		change.Target("stock_movements", outID)
		change.Created("stock_movements", outID, audit.Fields{"point_id": pointID, "product_id": d.FromProductID,
			"type": MoveConvertedOut, "quantity": taken.Round(4).Neg().StringFixed(4),
			"amount": amount.Neg().StringFixed(4), "occurred_on": day.Format(time.DateOnly), "user_id": s.UserID})
		change.Created("stock_movements", inID, audit.Fields{"point_id": pointID, "product_id": d.ToProductID,
			"type": MoveConvertedIn, "quantity": comes.Round(4).StringFixed(4), "amount": amount.StringFixed(4),
			"converts_id": outID, "occurred_on": day.Format(time.DateOnly), "user_id": s.UserID})
		conv = Conversion{ID: outID, PointID: pointID,
			From: ConversionSide{ProductID: d.FromProductID, ProductName: from.Name, BaseUnit: from.BaseUnit,
				Quantity: taken.Round(4).StringFixed(4)},
			To: ConversionSide{ProductID: d.ToProductID, ProductName: to.Name, BaseUnit: to.BaseUnit,
				Quantity: comes.Round(4).StringFixed(4)},
			OccurredOn: day, EnteredAt: now, EnteredBy: s.UserID}
		if prices {
			conv.Amount = amount.StringFixed(4)
		}
		return nil
	})
	if err != nil {
		return Conversion{}, err
	}
	return conv, nil
}
