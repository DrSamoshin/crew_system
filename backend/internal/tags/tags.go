// Package tags holds the organisation's list of tags an order of a guest carries: Instagram, staff, no
// sugar. The system gives them no meaning. The list is kept in the organisation's settings and runs only
// while the discounts_and_tags flag is on.
//
// See docs/operations/selling/tags.md.
package tags

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The operationIds of the tags endpoints, recorded as their actions.
const (
	ActionCreate = "createTag"
	ActionUpdate = "updateTag"
	ActionDelete = "deleteTag"
)

const maxName = 50

var (
	// ErrName is returned for an empty or too long name of a tag.
	ErrName = errors.New("tags: a tag needs a name of 1 to 50 characters")
	// ErrNameTaken is returned for a name another tag of the organisation has, in any letter case.
	ErrNameTaken = errors.New("tags: another tag of the organisation has the name")
	// ErrUsed is returned for deleting a tag an order carries: nothing changes, and it can be hidden
	// instead.
	ErrUsed = errors.New("tags: an order carries the tag")
)

// Tag is a tag of the organisation: its name as entered, whether it is hidden and whether an order
// carries it.
type Tag struct {
	ID     pgtype.UUID
	Name   string
	Hidden bool
	Used   bool
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// name trims a name and checks its length; otherwise it is kept as entered.
func name(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > maxName {
		return "", ErrName
	}
	return s, nil
}

// List lists the organisation's tags, shown ones first and hidden ones last, each by name in any letter
// case. It needs org.settings.view. See docs/operations/selling/tags.md and docs/web/organisation.md.
func List(ctx context.Context, conn db.DBTX, s *access.Subject) ([]Tag, error) {
	if _, err := s.Can(access.OrgSettingsView, access.OrgResource{ID: s.OrgID}); err != nil {
		return nil, err
	}
	rows, err := db.New(conn).Tags(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("tags: list the tags: %w", err)
	}
	out := make([]Tag, 0, len(rows))
	for _, r := range rows {
		out = append(out, Tag{ID: r.ID, Name: r.Name, Hidden: !r.IsActive, Used: r.Used})
	}
	return out, nil
}

// lockOrganisation serialises changes to the organisation's tags, so two of them cannot take one name
// at once.
func lockOrganisation(ctx context.Context, q *db.Queries, orgID pgtype.UUID) error {
	if _, err := q.LockOrganisationTags(ctx, orgID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		return fmt.Errorf("tags: lock the organisation: %w", err)
	}
	return nil
}

// nameTaken refuses a name another tag of the organisation has, in any letter case.
func nameTaken(ctx context.Context, q *db.Queries, orgID pgtype.UUID, tagName string, except pgtype.UUID) error {
	taken, err := q.TagNameTaken(ctx, db.TagNameTakenParams{OrgID: orgID, Name: tagName, ExceptID: except})
	if err != nil {
		return fmt.Errorf("tags: check the tag's name: %w", err)
	}
	if taken {
		return ErrNameTaken
	}
	return nil
}

// Create adds a shown tag. It needs org.settings.edit and is recorded. See docs/operations/selling/tags.md.
func Create(ctx context.Context, conn audit.Beginner, s *access.Subject, tagName string, now time.Time) (Tag, error) {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Tag{}, err
	}
	tagName, err = name(tagName)
	if err != nil {
		return Tag{}, err
	}
	op := audit.Operation{Action: ActionCreate, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"name": tagName}}
	var created Tag
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		if err := nameTaken(ctx, q, s.OrgID, tagName, pgtype.UUID{}); err != nil {
			return err
		}
		id, err := q.InsertTag(ctx, db.InsertTagParams{OrgID: s.OrgID, Name: tagName, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("tags: add the tag: %w", err)
		}
		change.Target("tags", id)
		change.Created("tags", id, audit.Fields{"org_id": s.OrgID, "name": tagName, "is_active": true})
		created = Tag{ID: id, Name: tagName}
		return nil
	})
	if err != nil {
		return Tag{}, err
	}
	return created, nil
}

// lockTag finds and locks the tag of the subject's organisation; another organisation's is not found.
func lockTag(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (db.LockTagRow, error) {
	t, err := q.LockTag(ctx, db.LockTagParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockTagRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockTagRow{}, fmt.Errorf("tags: find the tag: %w", err)
	}
	return t, nil
}

// Update renames a tag, hides it or shows it again. Orders refer to the tag, so a new name shows on past
// orders too; a hidden tag is no longer offered and stays where it was put. It needs org.settings.edit and
// is recorded. See docs/operations/selling/tags.md.
func Update(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID, tagName string,
	hidden bool, now time.Time) (Tag, error) {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Tag{}, err
	}
	tagName, err = name(tagName)
	if err != nil {
		return Tag{}, err
	}
	op := audit.Operation{Action: ActionUpdate, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"tag_id": id, "name": tagName, "hidden": hidden}}
	var updated Tag
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := lockOrganisation(ctx, q, s.OrgID); err != nil {
			return err
		}
		before, err := lockTag(ctx, q, s, id)
		if err != nil {
			return err
		}
		if err := nameTaken(ctx, q, s.OrgID, tagName, id); err != nil {
			return err
		}
		if err := q.UpdateTag(ctx, db.UpdateTagParams{ID: id, Name: tagName, IsActive: !hidden,
			Now: ts(now)}); err != nil {
			return fmt.Errorf("tags: change the tag: %w", err)
		}
		change.Target("tags", id)
		if err := change.Updated("tags", id, audit.Fields{"name": before.Name, "is_active": before.IsActive},
			audit.Fields{"name": tagName, "is_active": !hidden}); err != nil {
			return err
		}
		updated = Tag{ID: id, Name: tagName, Hidden: hidden, Used: before.Used}
		return nil
	})
	if err != nil {
		return Tag{}, err
	}
	return updated, nil
}

// Delete deletes a tag no order carries; one an order carries is refused, to be hidden instead. It needs
// org.settings.edit and is recorded. See docs/operations/selling/tags.md.
func Delete(ctx context.Context, conn audit.Beginner, s *access.Subject, id pgtype.UUID) error {
	g, err := s.Can(access.OrgSettingsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDelete, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"tag_id": id}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		before, err := lockTag(ctx, q, s, id)
		if err != nil {
			return err
		}
		if before.Used {
			return ErrUsed
		}
		if err := q.DeleteTag(ctx, id); err != nil {
			return fmt.Errorf("tags: delete the tag: %w", err)
		}
		change.Target("tags", id)
		change.Deleted("tags", id, audit.Fields{"org_id": s.OrgID, "name": before.Name, "is_active": before.IsActive})
		return nil
	})
}
