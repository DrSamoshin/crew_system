// Package paytaxes holds an organisation's lists of taxes on pay: each in force from the first day of
// a month until the next list's, kept in the organisation's settings. The taxes on an employee's
// pay are calculated from them when pay is read; nothing else is stored.
//
// See docs/operations/staff/pay-taxes.md and docs/web/organisation.md#settings.
package paytaxes

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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

// The operationIds of changing the lists, recorded as their actions.
const (
	ActionSavePayTaxList   = "savePayTaxList"
	ActionDeletePayTaxList = "deletePayTaxList"
)

// The kinds of a tax: who pays it.
const (
	// Withheld is the employee's part, which the organisation pays for them.
	Withheld = "withheld"
	// OnTop is the organisation's part.
	OnTop = "on_top"
)

const maxName = 100

var (
	// ErrMonth is returned for a month that is not YYYY-MM.
	ErrMonth = errors.New("paytaxes: the month is YYYY-MM")
	// ErrEmpty is returned for a list with no tax: taxes entered by mistake are removed by deleting
	// the list.
	ErrEmpty = errors.New("paytaxes: a list holds at least one tax")
	// ErrName is returned for an empty or too long name of a tax.
	ErrName = errors.New("paytaxes: a tax needs a name of 1 to 100 characters")
	// ErrKind is returned for a kind that is neither withheld nor on_top.
	ErrKind = errors.New("paytaxes: a tax is withheld or on_top")
	// ErrPercent is returned for a percent that is not above 0 and up to 100 with up to two
	// decimals.
	ErrPercent = errors.New("paytaxes: a percent is above 0 and up to 100, with up to two decimals")
	// ErrWithheldTotal is returned when the withheld rates add up to 100 or more: nothing would be
	// left to take home.
	ErrWithheldTotal = errors.New("paytaxes: the withheld rates add up to less than 100")
	// ErrNameTwice is returned for a name standing twice on one side of a list, whatever its case.
	ErrNameTwice = errors.New("paytaxes: a name stands once on each side of a list")
)

var percentFormat = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,2})?$`)

var hundred = decimal.NewFromInt(100)

// Rate is one tax of a list.
type Rate struct {
	Name string
	// Kind is Withheld or OnTop.
	Kind string
	// Percent has two decimals, "13.00".
	Percent string
}

// List is a list of taxes on pay, in force from the first day of its month until the next list's.
type List struct {
	ID pgtype.UUID
	// Month is the first day of the month the list is in force from.
	Month time.Time
	// Rates are in the order they were entered.
	Rates []Rate
}

// Lists are an organisation's lists of taxes: every list, the latest first, and the one in force
// this month (nil when none is).
type Lists struct {
	Current *List
	All     []List
}

// ParseMonth reads a month written YYYY-MM as its first day.
func ParseMonth(s string) (time.Time, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return time.Time{}, ErrMonth
	}
	return t, nil
}

// firstOfMonth is the first day of the month of t's UTC day: an organisation has no timezone, so its
// day is the UTC one. See docs/operations/organisation/organisations.md#no-timezone-here.
func firstOfMonth(t time.Time) time.Time {
	y, m, _ := t.UTC().Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
}

// Get reads the organisation's lists of taxes. It needs org.settings.view.
func Get(ctx context.Context, conn db.DBTX, s *access.Subject, now time.Time) (Lists, error) {
	if _, err := s.Can(access.OrgSettingsView, access.OrgResource{ID: s.OrgID}); err != nil {
		return Lists{}, err
	}
	q := db.New(conn)
	lists, err := q.PayTaxLists(ctx, s.OrgID)
	if err != nil {
		return Lists{}, fmt.Errorf("paytaxes: read the lists: %w", err)
	}
	rates, err := q.PayTaxRates(ctx, s.OrgID)
	if err != nil {
		return Lists{}, fmt.Errorf("paytaxes: read the taxes: %w", err)
	}
	byList := map[pgtype.UUID][]Rate{}
	for _, r := range rates {
		byList[r.ListID] = append(byList[r.ListID], Rate{Name: r.Name, Kind: r.Kind, Percent: r.Percent})
	}
	out := Lists{All: make([]List, 0, len(lists))}
	for _, l := range lists {
		rs := byList[l.ID]
		if rs == nil {
			rs = []Rate{}
		}
		out.All = append(out.All, List{ID: l.ID, Month: l.StartsOn.Time, Rates: rs})
	}
	// The list in force in a month is the one with the latest month not after it; the lists are
	// the latest first.
	this := firstOfMonth(now)
	for i := range out.All {
		if !out.All[i].Month.After(this) {
			out.Current = &out.All[i]
			break
		}
	}
	return out, nil
}

// check validates the taxes of a list and returns them as they are stored: names trimmed, percents
// with two decimals.
func check(rates []Rate) ([]Rate, []decimal.Decimal, error) {
	if len(rates) == 0 {
		return nil, nil, ErrEmpty
	}
	out := make([]Rate, 0, len(rates))
	percents := make([]decimal.Decimal, 0, len(rates))
	withheld := decimal.Zero
	seen := map[string]bool{}
	for _, r := range rates {
		name := strings.TrimSpace(r.Name)
		if name == "" || utf8.RuneCountInString(name) > maxName {
			return nil, nil, ErrName
		}
		if r.Kind != Withheld && r.Kind != OnTop {
			return nil, nil, ErrKind
		}
		if !percentFormat.MatchString(r.Percent) {
			return nil, nil, ErrPercent
		}
		p, err := decimal.NewFromString(r.Percent)
		if err != nil || !p.IsPositive() || p.GreaterThan(hundred) {
			return nil, nil, ErrPercent
		}
		key := r.Kind + "\x00" + strings.ToLower(name)
		if seen[key] {
			return nil, nil, ErrNameTwice
		}
		seen[key] = true
		if r.Kind == Withheld {
			withheld = withheld.Add(p)
		}
		out = append(out, Rate{Name: name, Kind: r.Kind, Percent: p.StringFixed(2)})
		percents = append(percents, p)
	}
	if withheld.GreaterThanOrEqual(hundred) {
		return nil, nil, ErrWithheldTotal
	}
	return out, percents, nil
}

func rateFields(listID pgtype.UUID, r Rate, position int) audit.Fields {
	return audit.Fields{"list_id": listID, "name": r.Name, "kind": r.Kind, "percent": r.Percent,
		"position": position}
}

// Save puts a list of taxes in force from a month: past, present or future. A list already from
// that month is replaced: it keeps its row and its taxes are written anew. It needs
// org.settings.edit and is recorded with the taxes before and after.
// See docs/operations/staff/pay-taxes.md#in-force-from-a-month.
func Save(ctx context.Context, conn audit.Beginner, s *access.Subject, month time.Time, rates []Rate,
	now time.Time) (List, error) {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return List{}, err
	}
	month = firstOfMonth(month)
	rates, percents, err := check(rates)
	if err != nil {
		return List{}, err
	}
	starts := pgtype.Date{Time: month, Valid: true}
	request := make([]map[string]any, 0, len(rates))
	for _, r := range rates {
		request = append(request, map[string]any{"name": r.Name, "kind": r.Kind, "percent": r.Percent})
	}
	op := audit.Operation{Action: ActionSavePayTaxList, OrgID: s.OrgID, UserID: s.UserID,
		Actor: s.Actor(g), Request: map[string]any{"month": month.Format("2006-01"), "rates": request}}
	stamp := pgtype.Timestamptz{Time: now, Valid: true}
	var saved List
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		// Locked first, so two lists for one month cannot both find none.
		if _, err := q.LockOrganisation(ctx, s.OrgID); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		} else if err != nil {
			return fmt.Errorf("paytaxes: find the organisation: %w", err)
		}
		found, err := q.PayTaxListFrom(ctx, db.PayTaxListFromParams{OrgID: s.OrgID, StartsOn: starts})
		listID := found.ID
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			listID, err = q.InsertPayTaxList(ctx, db.InsertPayTaxListParams{
				OrgID: s.OrgID, StartsOn: starts, CreatedBy: s.UserID, Now: stamp,
			})
			if err != nil {
				return fmt.Errorf("paytaxes: add the list: %w", err)
			}
			change.Created("pay_tax_lists", listID, audit.Fields{"org_id": s.OrgID, "starts_on": starts,
				"created_by": s.UserID})
		case err != nil:
			return fmt.Errorf("paytaxes: find the list: %w", err)
		default:
			// A list from the same month is replaced: its taxes go, the new ones come.
			old, err := q.PayTaxRatesOfList(ctx, listID)
			if err != nil {
				return fmt.Errorf("paytaxes: read the taxes replaced: %w", err)
			}
			for _, r := range old {
				change.Deleted("pay_tax_rates", r.ID, rateFields(listID,
					Rate{Name: r.Name, Kind: r.Kind, Percent: r.Percent}, int(r.Position)))
			}
			if err := q.DeletePayTaxRates(ctx, listID); err != nil {
				return fmt.Errorf("paytaxes: remove the taxes replaced: %w", err)
			}
			if err := q.TouchPayTaxList(ctx, db.TouchPayTaxListParams{ID: listID, Now: stamp}); err != nil {
				return fmt.Errorf("paytaxes: replace the list: %w", err)
			}
		}
		change.Target("pay_tax_lists", listID)
		for i, r := range rates {
			var percent pgtype.Numeric
			if err := percent.Scan(percents[i].StringFixed(2)); err != nil {
				return fmt.Errorf("paytaxes: the percent %s: %w", r.Percent, err)
			}
			position := i + 1
			id, err := q.InsertPayTaxRate(ctx, db.InsertPayTaxRateParams{
				ListID: listID, Name: r.Name, Kind: r.Kind, Percent: percent,
				Position: int16(position), //nolint:gosec // a request of 64 KiB holds far fewer taxes
			})
			if err != nil {
				return fmt.Errorf("paytaxes: add a tax: %w", err)
			}
			change.Created("pay_tax_rates", id, rateFields(listID, r, position))
		}
		saved = List{ID: listID, Month: month, Rates: rates}
		return nil
	})
	if err != nil {
		return List{}, err
	}
	return saved, nil
}

// Delete removes the list of taxes from a month, entered by mistake: the list before it then goes
// on. A month with no list answers access.ErrNotFound. It needs org.settings.edit and is recorded
// with the list and its taxes.
func Delete(ctx context.Context, conn audit.Beginner, s *access.Subject, month time.Time) error {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	month = firstOfMonth(month)
	starts := pgtype.Date{Time: month, Valid: true}
	op := audit.Operation{Action: ActionDeletePayTaxList, OrgID: s.OrgID, UserID: s.UserID,
		Actor: s.Actor(g), Request: map[string]any{"month": month.Format("2006-01")}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := q.LockOrganisation(ctx, s.OrgID); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		} else if err != nil {
			return fmt.Errorf("paytaxes: find the organisation: %w", err)
		}
		found, err := q.PayTaxListFrom(ctx, db.PayTaxListFromParams{OrgID: s.OrgID, StartsOn: starts})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("paytaxes: find the list: %w", err)
		}
		listID := found.ID
		old, err := q.PayTaxRatesOfList(ctx, listID)
		if err != nil {
			return fmt.Errorf("paytaxes: read the taxes: %w", err)
		}
		change.Target("pay_tax_lists", listID)
		for _, r := range old {
			change.Deleted("pay_tax_rates", r.ID, rateFields(listID,
				Rate{Name: r.Name, Kind: r.Kind, Percent: r.Percent}, int(r.Position)))
		}
		change.Deleted("pay_tax_lists", listID, audit.Fields{"org_id": s.OrgID, "starts_on": starts,
			"created_by": found.CreatedBy})
		if err := q.DeletePayTaxRates(ctx, listID); err != nil {
			return fmt.Errorf("paytaxes: remove the taxes: %w", err)
		}
		if err := q.DeletePayTaxList(ctx, listID); err != nil {
			return fmt.Errorf("paytaxes: remove the list: %w", err)
		}
		return nil
	})
}
