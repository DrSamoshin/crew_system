// Package settings holds an organisation's settings: its name and its vacation norm, changed
// from a date with a history.
//
// See docs/operations/organisation/organisations.md and docs/web/organisation.md#settings.
package settings

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The operationIds of changing the settings, recorded as their actions.
const (
	ActionRenameOrganisation = "renameOrganisation"
	ActionCreateVacationNorm = "createVacationNorm"
)

const maxName = 100

var (
	// ErrName is returned for an empty or too long name.
	ErrName = errors.New("settings: the organisation needs a name of 1 to 100 characters")
	// ErrDays is returned for a number of days below 0 or beyond what the column holds.
	ErrDays = errors.New("settings: the days per year must be 0 to 32767")
	// ErrPast is returned for a norm from a day before today: a change never re-accrues balances
	// already accrued.
	ErrPast = errors.New("settings: a norm starts today or later")
	// ErrNormExists is returned when a norm from today already exists: it is in force and is not
	// replaced. A norm from a later day is replaced instead.
	ErrNormExists = errors.New("settings: a norm from today already exists")
)

// Norm is a vacation norm: the days of paid vacation accrued per year, from a day.
type Norm struct {
	ID          pgtype.UUID
	DaysPerYear int
	StartsOn    time.Time
}

// Settings are an organisation's settings: its name, the norm in force today (nil when none is
// yet) and every norm, the latest first.
type Settings struct {
	Name    string
	Current *Norm
	Norms   []Norm
}

// day is the UTC day of t: an organisation has no timezone, so its day is the UTC one.
// See docs/operations/organisation/organisations.md#no-timezone-here.
func day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Get reads the organisation's settings. It needs org.settings.view.
func Get(ctx context.Context, conn db.DBTX, s *access.Subject, now time.Time) (Settings, error) {
	if _, err := s.Can(access.OrgSettingsView, access.OrgResource{ID: s.OrgID}); err != nil {
		return Settings{}, err
	}
	q := db.New(conn)
	name, err := q.OrganisationName(ctx, s.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, access.ErrNotFound
	}
	if err != nil {
		return Settings{}, fmt.Errorf("settings: read the name: %w", err)
	}
	rows, err := q.VacationNorms(ctx, s.OrgID)
	if err != nil {
		return Settings{}, fmt.Errorf("settings: read the norms: %w", err)
	}
	out := Settings{Name: name, Norms: make([]Norm, 0, len(rows))}
	today := day(now)
	for _, r := range rows {
		out.Norms = append(out.Norms, Norm{ID: r.ID, DaysPerYear: int(r.DaysPerYear), StartsOn: r.StartsOn.Time})
	}
	// The norm in force on a day is the row with the latest starts_on not after it; the rows are
	// the latest first.
	for i := range out.Norms {
		if !out.Norms[i].StartsOn.After(today) {
			out.Current = &out.Norms[i]
			break
		}
	}
	return out, nil
}

// Rename changes the organisation's name. It needs org.settings.edit and is recorded.
func Rename(ctx context.Context, conn audit.Beginner, s *access.Subject, name string, now time.Time) error {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxName {
		return ErrName
	}
	op := audit.Operation{Action: ActionRenameOrganisation, OrgID: s.OrgID, UserID: s.UserID,
		Actor: s.Actor(g), Request: map[string]any{"name": name}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		before, err := q.LockOrganisation(ctx, s.OrgID)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("settings: find the organisation: %w", err)
		}
		if err := q.RenameOrganisation(ctx, db.RenameOrganisationParams{
			ID: s.OrgID, Name: name, Now: pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return fmt.Errorf("settings: rename: %w", err)
		}
		change.Target("organisations", s.OrgID)
		return change.Updated("organisations", s.OrgID, audit.Fields{"name": before},
			audit.Fields{"name": name})
	})
}

// ChangeNorm adds a vacation norm from a day: today (the UTC day) or later, never in the past, so
// a change never re-accrues balances already accrued. A norm already from a later day is not yet
// in force and is replaced; a norm already from today is in force and is refused with
// ErrNormExists. It needs org.settings.edit and is recorded.
// See docs/operations/organisation/organisations.md#vacation_norms and the owner's answer in #109.
func ChangeNorm(ctx context.Context, conn audit.Beginner, s *access.Subject, days int,
	from time.Time, now time.Time) (Norm, error) {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Norm{}, err
	}
	if days < 0 || days > math.MaxInt16 {
		return Norm{}, ErrDays
	}
	from, today := day(from), day(now)
	if from.Before(today) {
		return Norm{}, ErrPast
	}
	starts := pgtype.Date{Time: from, Valid: true}
	op := audit.Operation{Action: ActionCreateVacationNorm, OrgID: s.OrgID, UserID: s.UserID,
		Actor: s.Actor(g), Request: map[string]any{"days_per_year": days, "starts_on": starts}}
	var created Norm
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		// Locked first, so two changes from one day cannot both find none.
		if _, err := q.LockOrganisation(ctx, s.OrgID); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		} else if err != nil {
			return fmt.Errorf("settings: find the organisation: %w", err)
		}
		old, err := q.VacationNormFrom(ctx, db.VacationNormFromParams{OrgID: s.OrgID, StartsOn: starts})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return fmt.Errorf("settings: find the norm: %w", err)
		case from.Equal(today):
			return ErrNormExists
		default:
			// A norm from a later day is not yet in force: it is replaced.
			if err := q.ReplaceVacationNorm(ctx, db.ReplaceVacationNormParams{
				ID:          old.ID,
				DaysPerYear: int16(days), //nolint:gosec // checked to fit above
				Now:         pgtype.Timestamptz{Time: now, Valid: true},
			}); err != nil {
				return fmt.Errorf("settings: replace the norm: %w", err)
			}
			change.Target("vacation_norms", old.ID)
			created = Norm{ID: old.ID, DaysPerYear: days, StartsOn: from}
			return change.Updated("vacation_norms", old.ID,
				audit.Fields{"days_per_year": int(old.DaysPerYear)},
				audit.Fields{"days_per_year": days})
		}
		id, err := q.InsertVacationNorm(ctx, db.InsertVacationNormParams{
			OrgID:       s.OrgID,
			DaysPerYear: int16(days), //nolint:gosec // checked to fit above
			StartsOn:    starts,
			CreatedBy:   s.UserID,
			Now:         pgtype.Timestamptz{Time: now, Valid: true},
		})
		if err != nil {
			return fmt.Errorf("settings: add the norm: %w", err)
		}
		change.Target("vacation_norms", id)
		change.Created("vacation_norms", id, audit.Fields{"org_id": s.OrgID, "days_per_year": days,
			"starts_on": starts, "created_by": s.UserID})
		created = Norm{ID: id, DaysPerYear: days, StartsOn: from}
		return nil
	})
	if err != nil {
		return Norm{}, err
	}
	return created, nil
}
