// Package events holds work-related events — a training, a meeting, a tasting — and the employees
// taking part. An event carries no money, belongs to no point and blocks nothing.
//
// See docs/operations/staff/events.md.
package events

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// The operationIds of the events endpoints, recorded as their actions.
const (
	ActionCreateEvent = "createEvent"
	ActionUpdateEvent = "updateEvent"
	ActionDeleteEvent = "deleteEvent"
)

const maxName = 200

var (
	// ErrName is returned for an empty or too long name.
	ErrName = errors.New("events: an event needs a name of 1 to 200 characters")
	// ErrTimes is returned for an end not after the start.
	ErrTimes = errors.New("events: an event ends after it starts")
	// ErrParticipant is returned for a participant who holds no valid role in the organisation on
	// the day the event starts.
	ErrParticipant = errors.New("events: a participant holds no valid role in the organisation on the day the event starts")
)

// Draft is what an event is saved from: its fields and exactly its participants.
type Draft struct {
	Name         string
	StartsAt     time.Time
	EndsAt       time.Time
	Address      string
	Participants []pgtype.UUID
}

// Event is an event with its participants, sorted.
type Event struct {
	ID           pgtype.UUID
	Name         string
	StartsAt     time.Time
	EndsAt       time.Time
	Address      string
	Participants []pgtype.UUID
}

func less(a, b pgtype.UUID) int { return slices.Compare(a.Bytes[:], b.Bytes[:]) }

// check trims and validates a draft; participants come out sorted, without repeats.
func check(d *Draft) error {
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" || utf8.RuneCountInString(d.Name) > maxName {
		return ErrName
	}
	if !d.EndsAt.After(d.StartsAt) {
		return ErrTimes
	}
	d.StartsAt, d.EndsAt = d.StartsAt.UTC(), d.EndsAt.UTC()
	d.Address = strings.TrimSpace(d.Address)
	d.Participants = slices.Clone(d.Participants)
	slices.SortFunc(d.Participants, less)
	d.Participants = slices.Compact(d.Participants)
	return nil
}

// checkParticipants refuses anyone who is not an employee of the organisation holding a role of
// it valid on the day the event starts. An organisation has no timezone, so the day is the UTC
// one. See docs/operations/organisation/organisations.md#no-timezone-here.
func checkParticipants(ctx context.Context, q *db.Queries, orgID pgtype.UUID, startsAt time.Time,
	employees []pgtype.UUID) error {
	if len(employees) == 0 {
		return nil
	}
	valid, err := q.EmployeesWithValidRole(ctx, db.EmployeesWithValidRoleParams{OrgID: orgID,
		EmployeeIds: employees, Day: pgtype.Date{Time: day(startsAt), Valid: true}})
	if err != nil {
		return fmt.Errorf("events: check the participants: %w", err)
	}
	if len(valid) != len(employees) {
		return ErrParticipant
	}
	return nil
}

// day is the UTC day of t.
func day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func request(d Draft) map[string]any {
	return map[string]any{"name": d.Name, "starts_at": d.StartsAt, "ends_at": d.EndsAt,
		"address": text(d.Address), "participants": d.Participants}
}

func event(id pgtype.UUID, d Draft) Event {
	return Event{ID: id, Name: d.Name, StartsAt: d.StartsAt, EndsAt: d.EndsAt, Address: d.Address,
		Participants: d.Participants}
}

// Create creates an event with its participants; none is allowed. It needs org.events.edit and
// is recorded.
func Create(ctx context.Context, conn audit.Beginner, s *access.Subject, d Draft, now time.Time) (Event, error) {
	g, err := s.Can(access.OrgEventsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Event{}, err
	}
	if err := check(&d); err != nil {
		return Event{}, err
	}
	op := audit.Operation{Action: ActionCreateEvent, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: request(d)}
	var created Event
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := checkParticipants(ctx, q, s.OrgID, d.StartsAt, d.Participants); err != nil {
			return err
		}
		id, err := q.InsertEvent(ctx, db.InsertEventParams{OrgID: s.OrgID, Name: d.Name, StartsAt: ts(d.StartsAt),
			EndsAt: ts(d.EndsAt), Address: text(d.Address), CreatedBy: s.UserID, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("events: create: %w", err)
		}
		change.Target("events", id)
		change.Created("events", id, audit.Fields{"org_id": s.OrgID, "name": d.Name, "starts_at": d.StartsAt,
			"ends_at": d.EndsAt, "address": text(d.Address), "created_by": s.UserID})
		if err := addParticipants(ctx, q, change, id, d.Participants, now); err != nil {
			return err
		}
		created = event(id, d)
		return nil
	})
	if err != nil {
		return Event{}, err
	}
	return created, nil
}

func addParticipants(ctx context.Context, q *db.Queries, change *audit.Change, eventID pgtype.UUID,
	employees []pgtype.UUID, now time.Time) error {
	for _, e := range employees {
		rowID, err := q.InsertEventParticipant(ctx, db.InsertEventParticipantParams{EventID: eventID,
			EmployeeID: e, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("events: add a participant: %w", err)
		}
		change.Created("event_participants", rowID, audit.Fields{"event_id": eventID, "employee_id": e})
	}
	return nil
}

// lock finds and locks the event of the subject's organisation; another organisation's is not
// found.
func lock(ctx context.Context, q *db.Queries, s *access.Subject, eventID pgtype.UUID) (db.LockEventRow, error) {
	e, err := q.LockEvent(ctx, db.LockEventParams{OrgID: s.OrgID, ID: eventID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockEventRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockEventRow{}, fmt.Errorf("events: find the event: %w", err)
	}
	return e, nil
}

// Update changes an event to the draft: its fields, and exactly its participants — those not in
// the draft are removed, those new are added. Those added are checked on the day the event starts;
// when the start moves to another day, every participant is. It needs org.events.edit and is recorded.
func Update(ctx context.Context, conn audit.Beginner, s *access.Subject, eventID pgtype.UUID, d Draft,
	now time.Time) (Event, error) {
	g, err := s.Can(access.OrgEventsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Event{}, err
	}
	if err := check(&d); err != nil {
		return Event{}, err
	}
	req := request(d)
	req["event_id"] = eventID
	op := audit.Operation{Action: ActionUpdateEvent, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: req}
	var updated Event
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		before, err := lock(ctx, q, s, eventID)
		if err != nil {
			return err
		}
		if err := q.UpdateEvent(ctx, db.UpdateEventParams{ID: eventID, Name: d.Name, StartsAt: ts(d.StartsAt),
			EndsAt: ts(d.EndsAt), Address: text(d.Address), Now: ts(now)}); err != nil {
			return fmt.Errorf("events: change: %w", err)
		}
		change.Target("events", eventID)
		if err := change.Updated("events", eventID,
			audit.Fields{"name": before.Name, "starts_at": before.StartsAt.Time.UTC(), "ends_at": before.EndsAt.Time.UTC(),
				"address": before.Address},
			audit.Fields{"name": d.Name, "starts_at": d.StartsAt, "ends_at": d.EndsAt,
				"address": text(d.Address)}); err != nil {
			return err
		}
		rows, err := q.EventParticipantRows(ctx, eventID)
		if err != nil {
			return fmt.Errorf("events: read the participants: %w", err)
		}
		var added []pgtype.UUID
		for _, e := range d.Participants {
			if !slices.ContainsFunc(rows, func(r db.EventParticipantRowsRow) bool { return r.EmployeeID == e }) {
				added = append(added, e)
			}
		}
		// Those added are checked; when the start moves to another day, every participant is.
		checked := added
		if !day(d.StartsAt).Equal(day(before.StartsAt.Time)) {
			checked = d.Participants
		}
		if err := checkParticipants(ctx, q, s.OrgID, d.StartsAt, checked); err != nil {
			return err
		}
		for _, r := range rows {
			if _, found := slices.BinarySearchFunc(d.Participants, r.EmployeeID, less); found {
				continue
			}
			if err := q.DeleteEventParticipant(ctx, r.ID); err != nil {
				return fmt.Errorf("events: remove a participant: %w", err)
			}
			change.Deleted("event_participants", r.ID, audit.Fields{"event_id": eventID, "employee_id": r.EmployeeID})
		}
		if err := addParticipants(ctx, q, change, eventID, added, now); err != nil {
			return err
		}
		updated = event(eventID, d)
		return nil
	})
	if err != nil {
		return Event{}, err
	}
	return updated, nil
}

// Delete deletes an event with its participants. It needs org.events.edit and is recorded.
func Delete(ctx context.Context, conn audit.Beginner, s *access.Subject, eventID pgtype.UUID) error {
	g, err := s.Can(access.OrgEventsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDeleteEvent, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"event_id": eventID}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		before, err := lock(ctx, q, s, eventID)
		if err != nil {
			return err
		}
		rows, err := q.EventParticipantRows(ctx, eventID)
		if err != nil {
			return fmt.Errorf("events: read the participants: %w", err)
		}
		change.Target("events", eventID)
		for _, r := range rows {
			change.Deleted("event_participants", r.ID, audit.Fields{"event_id": eventID, "employee_id": r.EmployeeID})
		}
		if err := q.DeleteEvent(ctx, eventID); err != nil {
			return fmt.Errorf("events: delete: %w", err)
		}
		change.Deleted("events", eventID, audit.Fields{"org_id": s.OrgID, "name": before.Name,
			"starts_at": before.StartsAt.Time.UTC(), "ends_at": before.EndsAt.Time.UTC(), "address": before.Address})
		return nil
	})
}
