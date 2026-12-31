// Package economics holds what the economics of a month is set by in the organisation's settings: its tax, its
// card fee and whether it pays VAT. Each is in force from the first day of a month until the next change; what they come
// to in a month is calculated when the month is read (package report), and nothing else is stored.
//
// See docs/operations/economics/point-economics.md#taxes, #vat and #the-card-fee, and docs/web/economics.md#settings.
package economics

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The operationIds of changing the tax, the card fee and VAT, recorded as their actions.
const (
	ActionSaveTax       = "saveTax"
	ActionDeleteTax     = "deleteTax"
	ActionSaveCardFee   = "saveCardFee"
	ActionDeleteCardFee = "deleteCardFee"
	ActionSaveVAT       = "saveVat"
	ActionDeleteVAT     = "deleteVat"
)

// What a tax is taken of.
const (
	// OfRevenue is a tax on the revenue less refunds, each point's own.
	OfRevenue = "revenue"
	// OfProfit is a tax on the organisation's profit in the month, when it is above zero.
	OfProfit = "profit"
)

var (
	// ErrMonth is returned for a month that is not YYYY-MM.
	ErrMonth = errors.New("economics: the month is YYYY-MM")
	// ErrBase is returned for a tax that is taken neither of the revenue nor of the profit.
	ErrBase = errors.New("economics: a tax is taken of the revenue or of the profit")
	// ErrRate is returned for a rate that is not from 0 to 100 with up to two decimals.
	ErrRate = errors.New("economics: a rate is from 0 to 100, with up to two decimals")
)

var rateFormat = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,2})?$`)

var hundred = decimal.NewFromInt(100)

// Tax is a tax in force from the first day of its month until the next one's.
type Tax struct {
	ID    pgtype.UUID
	Month time.Time
	// Base is OfRevenue or OfProfit.
	Base string
	// Rate is a percentage; 0 stops the tax.
	Rate decimal.Decimal
}

// CardFee is a percentage of what guests pay by card, in force from the first day of its month until the next one's.
type CardFee struct {
	ID    pgtype.UUID
	Month time.Time
	// Rate is a percentage; 0 stops the fee.
	Rate decimal.Decimal
}

// Settings are an organisation's taxes and card fees: every one, the latest first, and the one in force this month,
// nil when none is.
type Settings struct {
	Tax      *Tax
	Taxes    []Tax
	CardFee  *CardFee
	CardFees []CardFee
}

// Of is the rate's part of an amount, not rounded.
func Of(rate, amount decimal.Decimal) decimal.Decimal { return amount.Mul(rate).Div(hundred) }

// ParseMonth reads a month written YYYY-MM as its first day.
func ParseMonth(s string) (time.Time, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return time.Time{}, ErrMonth
	}
	return t, nil
}

func parseRate(s string) (decimal.Decimal, error) {
	if !rateFormat.MatchString(s) {
		return decimal.Zero, ErrRate
	}
	d, err := decimal.NewFromString(s)
	if err != nil || d.GreaterThan(hundred) {
		return decimal.Zero, ErrRate
	}
	return d, nil
}

// firstDay is the first day of the month of t's UTC day: an organisation has no timezone, so its day is the UTC one.
// See docs/operations/organisation/organisations.md#no-timezone-here.
func firstDay(t time.Time) pgtype.Date {
	y, m, _ := t.UTC().Date()
	return pgtype.Date{Time: time.Date(y, m, 1, 0, 0, 0, 0, time.UTC), Valid: true}
}

// Get reads the organisation's taxes and card fees. It needs org.settings.view.
func Get(ctx context.Context, conn db.DBTX, s *access.Subject, now time.Time) (Settings, error) {
	if _, err := s.Can(access.OrgSettingsView, access.OrgResource{ID: s.OrgID}); err != nil {
		return Settings{}, err
	}
	q := db.New(conn)
	taxes, err := q.OrgTaxes(ctx, s.OrgID)
	if err != nil {
		return Settings{}, fmt.Errorf("economics: read the taxes: %w", err)
	}
	fees, err := q.OrgCardFees(ctx, s.OrgID)
	if err != nil {
		return Settings{}, fmt.Errorf("economics: read the card fees: %w", err)
	}
	out := Settings{Taxes: make([]Tax, 0, len(taxes)), CardFees: make([]CardFee, 0, len(fees))}
	for _, t := range taxes {
		rate, err := decimal.NewFromString(t.Rate)
		if err != nil {
			return Settings{}, fmt.Errorf("economics: the rate %q: %w", t.Rate, err)
		}
		out.Taxes = append(out.Taxes, Tax{ID: t.ID, Month: t.StartsOn.Time, Base: t.Base, Rate: rate})
	}
	for _, f := range fees {
		rate, err := decimal.NewFromString(f.Rate)
		if err != nil {
			return Settings{}, fmt.Errorf("economics: the rate %q: %w", f.Rate, err)
		}
		out.CardFees = append(out.CardFees, CardFee{ID: f.ID, Month: f.StartsOn.Time, Rate: rate})
	}
	// In force is the one with the latest month not after this one; they are the latest first.
	this := firstDay(now).Time
	for i := range out.Taxes {
		if !out.Taxes[i].Month.After(this) {
			out.Tax = &out.Taxes[i]
			break
		}
	}
	for i := range out.CardFees {
		if !out.CardFees[i].Month.After(this) {
			out.CardFee = &out.CardFees[i]
			break
		}
	}
	return out, nil
}

// TaxIn is the tax in force in a month, nil with none or with a rate of 0, which stops it. It is read for the
// economics of the month, whose reader needs no right to the settings.
func TaxIn(ctx context.Context, conn db.DBTX, orgID pgtype.UUID, month time.Time) (*Tax, error) {
	t, err := db.New(conn).OrgTaxInForce(ctx, db.OrgTaxInForceParams{OrgID: orgID, Day: firstDay(month)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("economics: read the tax in force: %w", err)
	}
	rate, err := decimal.NewFromString(t.Rate)
	if err != nil {
		return nil, fmt.Errorf("economics: the rate %q: %w", t.Rate, err)
	}
	if rate.IsZero() {
		return nil, nil
	}
	return &Tax{Base: t.Base, Rate: rate}, nil
}

// CardFeeIn is the percentage of the card fee in force in a month, 0 with none. It is read as TaxIn is.
func CardFeeIn(ctx context.Context, conn db.DBTX, orgID pgtype.UUID, month time.Time) (decimal.Decimal, error) {
	text, err := db.New(conn).OrgCardFeeInForce(ctx, db.OrgCardFeeInForceParams{OrgID: orgID, Day: firstDay(month)})
	if errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, nil
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("economics: read the card fee in force: %w", err)
	}
	rate, err := decimal.NewFromString(text)
	if err != nil {
		return decimal.Zero, fmt.Errorf("economics: the rate %q: %w", text, err)
	}
	return rate, nil
}

// row is a tax, a card fee or a change of VAT as it is stored; base is set for a tax only.
type row struct {
	id         pgtype.UUID
	base, rate string
	// pays is nil for a tax and a card fee.
	pays *bool
}

// kind is where a change is kept: the tax, the card fee or VAT.
type kind struct {
	table, save, remove string
	// toCome keeps the changes to the months that have not begun.
	toCome bool
	from   func(ctx context.Context, q *db.Queries, org pgtype.UUID, on pgtype.Date) (row, error)
	insert func(ctx context.Context, q *db.Queries, org pgtype.UUID, on pgtype.Date, r row,
		rate pgtype.Numeric, now pgtype.Timestamptz) (pgtype.UUID, error)
	replace func(ctx context.Context, q *db.Queries, r row, rate pgtype.Numeric, now pgtype.Timestamptz) error
	delete  func(ctx context.Context, q *db.Queries, id pgtype.UUID) error
}

var taxes = kind{table: "org_taxes", save: ActionSaveTax, remove: ActionDeleteTax,
	from: func(ctx context.Context, q *db.Queries, org pgtype.UUID, on pgtype.Date) (row, error) {
		t, err := q.OrgTaxFrom(ctx, db.OrgTaxFromParams{OrgID: org, StartsOn: on})
		return row{id: t.ID, base: t.Base, rate: t.Rate}, err
	},
	insert: func(ctx context.Context, q *db.Queries, org pgtype.UUID, on pgtype.Date, r row, rate pgtype.Numeric,
		now pgtype.Timestamptz) (pgtype.UUID, error) {
		return q.InsertOrgTax(ctx, db.InsertOrgTaxParams{OrgID: org, StartsOn: on, Base: r.base, Rate: rate, Now: now})
	},
	replace: func(ctx context.Context, q *db.Queries, r row, rate pgtype.Numeric, now pgtype.Timestamptz) error {
		return q.ReplaceOrgTax(ctx, db.ReplaceOrgTaxParams{ID: r.id, Base: r.base, Rate: rate, Now: now})
	},
	delete: func(ctx context.Context, q *db.Queries, id pgtype.UUID) error { return q.DeleteOrgTax(ctx, id) },
}

var cardFees = kind{table: "org_card_fees", save: ActionSaveCardFee, remove: ActionDeleteCardFee,
	from: func(ctx context.Context, q *db.Queries, org pgtype.UUID, on pgtype.Date) (row, error) {
		f, err := q.OrgCardFeeFrom(ctx, db.OrgCardFeeFromParams{OrgID: org, StartsOn: on})
		return row{id: f.ID, rate: f.Rate}, err
	},
	insert: func(ctx context.Context, q *db.Queries, org pgtype.UUID, on pgtype.Date, _ row, rate pgtype.Numeric,
		now pgtype.Timestamptz) (pgtype.UUID, error) {
		return q.InsertOrgCardFee(ctx, db.InsertOrgCardFeeParams{OrgID: org, StartsOn: on, Rate: rate, Now: now})
	},
	replace: func(ctx context.Context, q *db.Queries, r row, rate pgtype.Numeric, now pgtype.Timestamptz) error {
		return q.ReplaceOrgCardFee(ctx, db.ReplaceOrgCardFeeParams{ID: r.id, Rate: rate, Now: now})
	},
	delete: func(ctx context.Context, q *db.Queries, id pgtype.UUID) error { return q.DeleteOrgCardFee(ctx, id) },
}

func (r row) fields() audit.Fields {
	f := audit.Fields{"rate": r.rate}
	if r.base != "" {
		f["base"] = r.base
	}
	if r.pays != nil {
		f["pays"] = *r.pays
	}
	return f
}

// whole are the fields of a row created or deleted.
func (r row) whole(org pgtype.UUID, on pgtype.Date) audit.Fields {
	f := r.fields()
	f["org_id"], f["starts_on"] = org, on
	return f
}

// SaveTax puts a tax in force from a month: past, present or to come. A tax already from that month is replaced and
// keeps its row; no month before it moves. It needs org.settings.edit and is recorded.
func SaveTax(ctx context.Context, conn audit.Beginner, s *access.Subject, month time.Time, base, rate string,
	now time.Time) (Tax, error) {
	id, d, err := save(ctx, conn, s, taxes, month, row{base: base, rate: rate}, now)
	if err != nil {
		return Tax{}, err
	}
	return Tax{ID: id, Month: firstDay(month).Time, Base: base, Rate: d}, nil
}

// SaveCardFee puts a card fee in force from a month, as SaveTax does a tax.
func SaveCardFee(ctx context.Context, conn audit.Beginner, s *access.Subject, month time.Time, rate string,
	now time.Time) (CardFee, error) {
	id, d, err := save(ctx, conn, s, cardFees, month, row{rate: rate}, now)
	if err != nil {
		return CardFee{}, err
	}
	return CardFee{ID: id, Month: firstDay(month).Time, Rate: d}, nil
}

func save(ctx context.Context, conn audit.Beginner, s *access.Subject, k kind, month time.Time, entered row,
	now time.Time) (pgtype.UUID, decimal.Decimal, error) {
	var id pgtype.UUID
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return id, decimal.Zero, err
	}
	if k.table == taxes.table && entered.base != OfRevenue && entered.base != OfProfit {
		return id, decimal.Zero, ErrBase
	}
	d, err := parseRate(entered.rate)
	if err != nil {
		return id, decimal.Zero, err
	}
	on := firstDay(month)
	if k.toCome && !on.Time.After(firstDay(now).Time) {
		return id, decimal.Zero, ErrVATMonth
	}
	var stored pgtype.Numeric
	if err := stored.Scan(d.StringFixed(2)); err != nil {
		return id, decimal.Zero, fmt.Errorf("economics: the rate %s: %w", entered.rate, err)
	}
	entered.rate = d.StringFixed(2)
	request := map[string]any{"month": on.Time.Format("2006-01")}
	for field, value := range entered.fields() {
		request[field] = value
	}
	op := audit.Operation{Action: k.save, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g), Request: request}
	stamp := pgtype.Timestamptz{Time: now, Valid: true}
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		// Locked first, so two changes for one month cannot both find none.
		if err := lock(ctx, q, s.OrgID); err != nil {
			return err
		}
		old, err := k.from(ctx, q, s.OrgID, on)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if id, err = k.insert(ctx, q, s.OrgID, on, entered, stored, stamp); err != nil {
				return fmt.Errorf("economics: add to %s: %w", k.table, err)
			}
			change.Created(k.table, id, entered.whole(s.OrgID, on))
		case err != nil:
			return fmt.Errorf("economics: find in %s: %w", k.table, err)
		default:
			id, entered.id = old.id, old.id
			if err := k.replace(ctx, q, entered, stored, stamp); err != nil {
				return fmt.Errorf("economics: replace in %s: %w", k.table, err)
			}
			if err := change.Updated(k.table, id, old.fields(), entered.fields()); err != nil {
				return err
			}
		}
		change.Target(k.table, id)
		return nil
	})
	return id, d, err
}

// DeleteTax removes the tax from a month, entered by mistake: the one before it then goes on. A month with none
// answers access.ErrNotFound. It needs org.settings.edit and is recorded.
func DeleteTax(ctx context.Context, conn audit.Beginner, s *access.Subject, month time.Time) error {
	return remove(ctx, conn, s, taxes, month, time.Time{})
}

// DeleteCardFee removes the card fee from a month, as DeleteTax does a tax.
func DeleteCardFee(ctx context.Context, conn audit.Beginner, s *access.Subject, month time.Time) error {
	return remove(ctx, conn, s, cardFees, month, time.Time{})
}

// remove deletes the row from a month; now is read only for a kind whose months must not have begun.
func remove(ctx context.Context, conn audit.Beginner, s *access.Subject, k kind, month, now time.Time) error {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	on := firstDay(month)
	op := audit.Operation{Action: k.remove, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"month": on.Time.Format("2006-01")}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lock(ctx, q, s.OrgID); err != nil {
			return err
		}
		old, err := k.from(ctx, q, s.OrgID, on)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("economics: find in %s: %w", k.table, err)
		}
		if k.toCome && !on.Time.After(firstDay(now).Time) {
			return ErrVATMonth
		}
		change.Target(k.table, old.id)
		change.Deleted(k.table, old.id, old.whole(s.OrgID, on))
		if err := k.delete(ctx, q, old.id); err != nil {
			return fmt.Errorf("economics: delete from %s: %w", k.table, err)
		}
		return nil
	})
}

func lock(ctx context.Context, q *db.Queries, org pgtype.UUID) error {
	if _, err := q.LockOrganisation(ctx, org); errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotFound
	} else if err != nil {
		return fmt.Errorf("economics: find the organisation: %w", err)
	}
	return nil
}
