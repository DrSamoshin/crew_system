package economics

import (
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

var (
	// ErrVATMonth is returned for a change of VAT from a month that has begun, and for deleting one: no month is
	// counted partly with VAT.
	ErrVATMonth = errors.New("economics: VAT changes only from a month to come")
	// ErrVATRateMissing is returned for a sum entered without a rate on a date when the organisation pays VAT.
	ErrVATRateMissing = errors.New("economics: a sum is entered with a rate when the organisation pays VAT")
	// ErrVATNotTaken is returned for a rate given to a sum that has none: dated when the organisation does not pay
	// VAT, or entered before it did.
	ErrVATNotTaken = errors.New("economics: the sum takes no VAT rate")
)

// VAT is whether the organisation pays VAT, in force from the first day of its month until the next change.
type VAT struct {
	ID    pgtype.UUID
	Month time.Time
	Pays  bool
	// Rate is the percentage offered for new sums, 0 when VAT is not paid.
	Rate decimal.Decimal
}

var vats = kind{table: "org_vat", save: ActionSaveVAT, remove: ActionDeleteVAT, toCome: true,
	from: func(ctx context.Context, q *db.Queries, org pgtype.UUID, on pgtype.Date) (row, error) {
		v, err := q.OrgVatFrom(ctx, db.OrgVatFromParams{OrgID: org, StartsOn: on})
		return row{id: v.ID, pays: &v.Pays, rate: v.Rate}, err
	},
	insert: func(ctx context.Context, q *db.Queries, org pgtype.UUID, on pgtype.Date, r row, rate pgtype.Numeric,
		now pgtype.Timestamptz) (pgtype.UUID, error) {
		return q.InsertOrgVat(ctx, db.InsertOrgVatParams{OrgID: org, StartsOn: on, Pays: *r.pays, Rate: rate, Now: now})
	},
	replace: func(ctx context.Context, q *db.Queries, r row, rate pgtype.Numeric, now pgtype.Timestamptz) error {
		return q.ReplaceOrgVat(ctx, db.ReplaceOrgVatParams{ID: r.id, Pays: *r.pays, Rate: rate, Now: now})
	},
	delete: func(ctx context.Context, q *db.Queries, id pgtype.UUID) error { return q.DeleteOrgVat(ctx, id) },
}

// SaveVAT sets whether the organisation pays VAT from a month to come, and the rate offered for new sums, which is
// read only when it pays. A change already from that month is replaced; one from a month that has begun is refused. It
// needs org.settings.edit and is recorded. See docs/operations/economics/point-economics.md#vat.
func SaveVAT(ctx context.Context, conn audit.Beginner, s *access.Subject, month time.Time, pays bool, rate string,
	now time.Time) (VAT, error) {
	if !pays {
		rate = "0"
	}
	id, d, err := save(ctx, conn, s, vats, month, row{pays: &pays, rate: rate}, now)
	if err != nil {
		return VAT{}, err
	}
	return VAT{ID: id, Month: firstDay(month).Time, Pays: pays, Rate: d}, nil
}

// DeleteVAT removes a change of VAT whose month has not begun: the one before it then goes on. A month with none
// answers access.ErrNotFound. It needs org.settings.edit and is recorded.
func DeleteVAT(ctx context.Context, conn audit.Beginner, s *access.Subject, month, now time.Time) error {
	return remove(ctx, conn, s, vats, month, now)
}

// VATSettings reads every change of VAT, the latest first, and the one in force this month, nil when none is. It needs
// org.settings.view.
func VATSettings(ctx context.Context, conn db.DBTX, s *access.Subject, now time.Time) ([]VAT, *VAT, error) {
	if _, err := s.Can(access.OrgSettingsView, access.OrgResource{ID: s.OrgID}); err != nil {
		return nil, nil, err
	}
	all, err := readVAT(ctx, db.New(conn), s.OrgID)
	if err != nil {
		return nil, nil, err
	}
	this := firstDay(now).Time
	for i := range all {
		if !all[i].Month.After(this) {
			return all, &all[i], nil
		}
	}
	return all, nil, nil
}

// VATForEntry reads every change of VAT, the latest first, for whoever sees or enters sums: it needs costs.view, at the
// organisation or at any point, or at any point stock.edit, to enter supplies, or prices.edit, to correct a batch's price
// (#1320), or org.catalog.edit, to say the rate of a product's sales (#1321), and no right to the settings.
func VATForEntry(ctx context.Context, conn db.DBTX, s *access.Subject) ([]VAT, error) {
	if _, err := s.Can(access.OrgCostsView, access.OrgResource{ID: s.OrgID}); errors.Is(err, access.ErrNotFound) {
		_, err := s.Can(access.OrgCatalogEdit, access.OrgResource{ID: s.OrgID})
		if err != nil && !errors.Is(err, access.ErrNotFound) {
			return nil, err
		}
		enters := err == nil
		for _, right := range []access.Right{access.PointCostsView, access.PointStockEdit, access.PointPricesEdit} {
			all, points, _ := s.PointsWith(right)
			enters = enters || all || len(points) > 0
		}
		if !enters {
			return nil, access.ErrNotFound
		}
	} else if err != nil {
		return nil, err
	}
	return readVAT(ctx, db.New(conn), s.OrgID)
}

// VATChanges reads every change of VAT, the latest first, for a figure the system works out: the caller checks the right
// to that figure.
func VATChanges(ctx context.Context, conn db.DBTX, orgID pgtype.UUID) ([]VAT, error) {
	return readVAT(ctx, db.New(conn), orgID)
}

// OfferedOn is the rate offered for a sum dated on a day by the changes, the latest first; nil when VAT is not paid then.
func OfferedOn(changes []VAT, day time.Time) *decimal.Decimal {
	first := firstDay(day).Time
	for _, c := range changes {
		if c.Month.After(first) {
			continue
		}
		if !c.Pays {
			return nil
		}
		rate := c.Rate
		return &rate
	}
	return nil
}

// RateOn is the rate the organisation offers on a day, nil when it does not pay VAT then.
func RateOn(ctx context.Context, q *db.Queries, orgID pgtype.UUID, day time.Time) (*decimal.Decimal, error) {
	changes, err := readVAT(ctx, q, orgID)
	if err != nil {
		return nil, err
	}
	return OfferedOn(changes, day), nil
}

// VATWithin is the VAT within a sum entered with it, not rounded; zero without a rate.
func VATWithin(sum decimal.Decimal, rate *decimal.Decimal) decimal.Decimal {
	if rate == nil {
		return decimal.Zero
	}
	return sum.Mul(*rate).Div(hundred.Add(*rate))
}

func readVAT(ctx context.Context, q *db.Queries, orgID pgtype.UUID) ([]VAT, error) {
	rows, err := q.OrgVats(ctx, orgID)
	if err != nil {
		return nil, fmt.Errorf("economics: read VAT: %w", err)
	}
	out := make([]VAT, 0, len(rows))
	for _, v := range rows {
		rate, err := decimal.NewFromString(v.Rate)
		if err != nil {
			return nil, fmt.Errorf("economics: the rate %q: %w", v.Rate, err)
		}
		out = append(out, VAT{ID: v.ID, Month: v.StartsOn.Time, Pays: v.Pays, Rate: rate})
	}
	return out, nil
}

// Entry is the VAT rate given with a sum. While On is false — the vat feature is off — no rate is read or kept.
type Entry struct {
	On bool
	// Rate is nil when none was given.
	Rate *string
}

// Entered is the rate a sum already has: nil without one, and the date it was entered for.
type Entered struct {
	Rate *decimal.Decimal
	On   time.Time
}

// RateFor is the rate to keep with a sum dated on a day, nil for none: a rate is given when the organisation pays VAT on
// that day and only then. A sum corrected (was is not nil) that stands without a rate on a day with VAT was entered before
// the organisation paid it and gets none; one dated before VAT takes a rate when its date is corrected to a day with it. See
// docs/operations/economics/point-economics.md#vat.
func RateFor(ctx context.Context, q *db.Queries, orgID pgtype.UUID, on time.Time, e Entry,
	was *Entered) (*decimal.Decimal, error) {
	if !e.On {
		return nil, nil
	}
	takes, err := paysOn(ctx, q, orgID, on)
	if err != nil {
		return nil, err
	}
	if takes && was != nil && was.Rate == nil {
		before, err := paysOn(ctx, q, orgID, was.On)
		if err != nil {
			return nil, err
		}
		takes = !before
	}
	return rateGiven(e, takes)
}

// RateOfRecurring is the rate of a recurring cost changed from a day or corrected to it: one with no rate gets none,
// whatever the day, until it is ended and entered anew.
func RateOfRecurring(ctx context.Context, q *db.Queries, orgID pgtype.UUID, from time.Time, e Entry,
	was *decimal.Decimal) (*decimal.Decimal, error) {
	if !e.On {
		return nil, nil
	}
	takes := was != nil
	if takes {
		var err error
		if takes, err = paysOn(ctx, q, orgID, from); err != nil {
			return nil, err
		}
	}
	return rateGiven(e, takes)
}

// RateOfSales is the rate given for the sales of a product, nil when none was: it then follows the organisation's. It may
// be given before the organisation pays VAT, so the rates are filled in before the first sale with it.
func RateOfSales(e Entry) (*decimal.Decimal, error) {
	if !e.On || e.Rate == nil {
		return nil, nil
	}
	return rateGiven(e, true)
}

func rateGiven(e Entry, takes bool) (*decimal.Decimal, error) {
	switch {
	case !takes && e.Rate != nil:
		return nil, ErrVATNotTaken
	case !takes:
		return nil, nil
	case e.Rate == nil:
		return nil, ErrVATRateMissing
	}
	d, err := parseRate(*e.Rate)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func paysOn(ctx context.Context, q *db.Queries, orgID pgtype.UUID, on time.Time) (bool, error) {
	pays, err := q.OrgPaysVat(ctx, db.OrgPaysVatParams{OrgID: orgID, Day: firstDay(on)})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("economics: read VAT in force: %w", err)
	}
	return pays, nil
}

// StoredRate is a rate as a column keeps it, null for none.
func StoredRate(rate *decimal.Decimal) (pgtype.Numeric, error) {
	var n pgtype.Numeric
	if rate == nil {
		return n, nil
	}
	if err := n.Scan(rate.StringFixed(2)); err != nil {
		return n, fmt.Errorf("economics: the rate: %w", err)
	}
	return n, nil
}

// ReadRate is a rate read from its column, nil for none.
func ReadRate(n pgtype.Numeric) (*decimal.Decimal, error) {
	if !n.Valid {
		return nil, nil
	}
	v, err := n.Value()
	if err != nil {
		return nil, fmt.Errorf("economics: read the rate: %w", err)
	}
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("economics: read the rate %v", v)
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return nil, fmt.Errorf("economics: the rate %q: %w", s, err)
	}
	return &d, nil
}

// RateText is a rate as the audit log and the API write it, nil for none.
func RateText(rate *decimal.Decimal) *string {
	if rate == nil {
		return nil
	}
	s := rate.StringFixed(2)
	return &s
}
