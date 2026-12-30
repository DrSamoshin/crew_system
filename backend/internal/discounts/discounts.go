// Package discounts holds the organisation's list of discounts a till chooses from: a name and a
// percentage or a sum, kept in the organisation's settings. It runs only while the discounts_and_tags
// flag is on.
//
// See docs/operations/discounts/directory.md and docs/operations/discounts/discounts.md.
package discounts

import (
	"context"
	"errors"
	"fmt"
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

// The operationIds of the discounts endpoints, recorded as their actions.
const (
	ActionCreate = "createDiscount"
	ActionUpdate = "updateDiscount"
	ActionDelete = "deleteDiscount"
)

// The kinds of a discount: a percentage of the price, or a sum of money taken off.
const (
	KindPercent = "percent"
	KindAmount  = "amount"
)

const maxName = 100

var (
	// ErrName is returned for an empty or too long name of a discount.
	ErrName = errors.New("discounts: a discount needs a name of 1 to 100 characters")
	// ErrNameTaken is returned for a name another discount of the organisation has, in any letter case.
	ErrNameTaken = errors.New("discounts: another discount of the organisation has the name")
	// ErrValue is returned for a kind other than percent or amount, or a value that is not above zero
	// with up to two decimals: a percentage up to 100, a sum up to 99999999.99.
	ErrValue = errors.New("discounts: a discount is a percentage above 0 up to 100 or a sum above 0")
	// ErrUsed is returned for deleting a discount an order line took: nothing changes, and it can be
	// hidden instead.
	ErrUsed = errors.New("discounts: an order took the discount")
)

// Discount is a discount of the organisation: its name as entered, its kind and value with two
// decimals, whether it is hidden and whether an order took it.
type Discount struct {
	ID     pgtype.UUID
	Name   string
	Kind   string
	Value  string
	Hidden bool
	Used   bool
}

// Draft is a discount as it is added or changed. Hidden is read only on a change.
type Draft struct {
	Name   string
	Kind   string
	Value  string
	Hidden bool
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// check trims the name and validates the draft; the value is kept with two decimals.
func check(d *Draft) (pgtype.Numeric, error) {
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" || utf8.RuneCountInString(d.Name) > maxName {
		return pgtype.Numeric{}, ErrName
	}
	v, err := decimal.NewFromString(strings.TrimSpace(d.Value))
	if err != nil || strings.ContainsAny(d.Value, "eE") || !v.IsPositive() || !v.Equal(v.Round(2)) {
		return pgtype.Numeric{}, ErrValue
	}
	switch d.Kind {
	case KindPercent:
		if v.GreaterThan(decimal.NewFromInt(100)) {
			return pgtype.Numeric{}, ErrValue
		}
	case KindAmount:
		if v.GreaterThanOrEqual(decimal.New(1, 8)) {
			return pgtype.Numeric{}, ErrValue
		}
	default:
		return pgtype.Numeric{}, ErrValue
	}
	d.Value = v.StringFixed(2)
	var n pgtype.Numeric
	if err := n.Scan(d.Value); err != nil {
		return n, fmt.Errorf("discounts: the value %s: %w", d.Value, err)
	}
	return n, nil
}

// List lists the organisation's discounts, shown ones first and hidden ones last, each by name in any
// letter case. It needs org.settings.view. See docs/web/organisation.md.
func List(ctx context.Context, conn db.DBTX, s *access.Subject) ([]Discount, error) {
	if _, err := s.Can(access.OrgSettingsView, access.OrgResource{ID: s.OrgID}); err != nil {
		return nil, err
	}
	rows, err := db.New(conn).Discounts(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("discounts: list the discounts: %w", err)
	}
	out := make([]Discount, 0, len(rows))
	for _, r := range rows {
		out = append(out, Discount{ID: r.ID, Name: r.Name, Kind: r.Kind, Value: r.Value, Hidden: !r.IsActive,
			Used: r.Used})
	}
	return out, nil
}

// lockOrganisation serialises changes to the organisation's discounts, so two of them cannot take one
// name at once.
func lockOrganisation(ctx context.Context, q *db.Queries, orgID pgtype.UUID) error {
	if _, err := q.LockOrganisationDiscounts(ctx, orgID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		return fmt.Errorf("discounts: lock the organisation: %w", err)
	}
	return nil
}

// nameTaken refuses a name another discount of the organisation has, in any letter case.
func nameTaken(ctx context.Context, q *db.Queries, orgID pgtype.UUID, name string, except pgtype.UUID) error {
	taken, err := q.DiscountNameTaken(ctx, db.DiscountNameTakenParams{OrgID: orgID, Name: name, ExceptID: except})
	if err != nil {
		return fmt.Errorf("discounts: check the discount's name: %w", err)
	}
	if taken {
		return ErrNameTaken
	}
	return nil
}

func fields(d Draft) audit.Fields {
	return audit.Fields{"name": d.Name, "kind": d.Kind, "value": d.Value, "is_active": !d.Hidden}
}

// Create adds a shown discount. It needs org.settings.edit and is recorded.
// See docs/operations/discounts/directory.md#what-an-entry-carries.
func Create(ctx context.Context, conn audit.Beginner, s *access.Subject, d Draft, now time.Time) (Discount, error) {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Discount{}, err
	}
	d.Hidden = false
	value, err := check(&d)
	if err != nil {
		return Discount{}, err
	}
	op := audit.Operation{Action: ActionCreate, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"name": d.Name, "kind": d.Kind, "value": d.Value}}
	var created Discount
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		if err := nameTaken(ctx, q, s.OrgID, d.Name, pgtype.UUID{}); err != nil {
			return err
		}
		id, err := q.InsertDiscount(ctx, db.InsertDiscountParams{OrgID: s.OrgID, Name: d.Name, Kind: d.Kind,
			Value: value, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("discounts: add the discount: %w", err)
		}
		after := fields(d)
		after["org_id"] = s.OrgID
		change.Target("discounts", id)
		change.Created("discounts", id, after)
		created = Discount{ID: id, Name: d.Name, Kind: d.Kind, Value: d.Value}
		return nil
	})
	if err != nil {
		return Discount{}, err
	}
	return created, nil
}

// lockDiscount finds and locks the discount of the subject's organisation; another organisation's is
// not found.
func lockDiscount(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (db.LockDiscountRow, error) {
	d, err := q.LockDiscount(ctx, db.LockDiscountParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockDiscountRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockDiscountRow{}, fmt.Errorf("discounts: find the discount: %w", err)
	}
	return d, nil
}

// Update changes a discount's name, kind and value, and hides it or shows it again. An order already
// written keeps the name and the money taken off it, so a change moves nothing sold. It needs
// org.settings.edit and is recorded. See docs/operations/discounts/directory.md#what-an-entry-carries.
func Update(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, d Draft,
	now time.Time) (Discount, error) {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Discount{}, err
	}
	value, err := check(&d)
	if err != nil {
		return Discount{}, err
	}
	op := audit.Operation{Action: ActionUpdate, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"discount_id": id, "name": d.Name, "kind": d.Kind, "value": d.Value,
			"hidden": d.Hidden}}
	var updated Discount
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		before, err := lockDiscount(ctx, q, s, id)
		if err != nil {
			return err
		}
		if err := nameTaken(ctx, q, s.OrgID, d.Name, id); err != nil {
			return err
		}
		if err := q.UpdateDiscount(ctx, db.UpdateDiscountParams{ID: id, Name: d.Name, Kind: d.Kind, Value: value,
			IsActive: !d.Hidden, Now: ts(now)}); err != nil {
			return fmt.Errorf("discounts: change the discount: %w", err)
		}
		change.Target("discounts", id)
		if err := change.Updated("discounts", id, fields(Draft{Name: before.Name, Kind: before.Kind,
			Value: before.Value, Hidden: !before.IsActive}), fields(d)); err != nil {
			return err
		}
		updated = Discount{ID: id, Name: d.Name, Kind: d.Kind, Value: d.Value, Hidden: d.Hidden, Used: before.Used}
		return nil
	})
	if err != nil {
		return Discount{}, err
	}
	return updated, nil
}

// Delete deletes a discount no order took; one an order took is refused, to be hidden instead. It needs
// org.settings.edit and is recorded. See docs/operations/discounts/directory.md#what-an-entry-carries.
func Delete(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID) error {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDelete, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"discount_id": id}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		before, err := lockDiscount(ctx, q, s, id)
		if err != nil {
			return err
		}
		if before.Used {
			return ErrUsed
		}
		if err := q.DeleteDiscount(ctx, id); err != nil {
			return fmt.Errorf("discounts: delete the discount: %w", err)
		}
		after := fields(Draft{Name: before.Name, Kind: before.Kind, Value: before.Value, Hidden: !before.IsActive})
		after["org_id"] = s.OrgID
		change.Target("discounts", id)
		change.Deleted("discounts", id, after)
		return nil
	})
}
