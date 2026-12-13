package database

import (
	"context"
	"slices"
	"testing"
)

// The tables of #161: events and event_participants.

func TestEventsTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"events": {
			"address text NULL",
			"created_at timestamp with time zone NOT NULL",
			"created_by uuid NOT NULL",
			"ends_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"name character varying(200) NOT NULL",
			"org_id uuid NOT NULL",
			"starts_at timestamp with time zone NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"event_participants": {
			"created_at timestamp with time zone NOT NULL",
			"employee_id uuid NOT NULL",
			"event_id uuid NOT NULL",
			"id uuid NOT NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
}

const (
	eventID     = "00000000-0000-0000-0000-000000000261"
	insertEvent = `INSERT INTO events (id, org_id, name, starts_at, ends_at, created_by, created_at, updated_at)
		VALUES ($1, $2, 'Tasting', $3, $4, $5, now(), now())`
	insertParticipant = `INSERT INTO event_participants (id, event_id, employee_id, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, now(), now())`
)

func TestEventEndsAfterItStarts(t *testing.T) {
	pool := peoplePool(t)
	assertAccepted(t, pool, false, "ending when it starts", insertEvent, "00000000-0000-0000-0000-000000000262",
		peopleOrgID, "2026-12-20 10:00Z", "2026-12-20 10:00Z", peopleUserID)
	assertAccepted(t, pool, false, "ending before it starts", insertEvent, "00000000-0000-0000-0000-000000000263",
		peopleOrgID, "2026-12-20 10:00Z", "2026-12-20 09:00Z", peopleUserID)
	assertAccepted(t, pool, true, "an hour long", insertEvent, eventID,
		peopleOrgID, "2026-12-20 10:00Z", "2026-12-20 11:00Z", peopleUserID)
}

func TestEventParticipantsOnceAndDeletedWithTheEvent(t *testing.T) {
	pool := peoplePool(t)
	ctx := context.Background()
	assertAccepted(t, pool, true, "an event with no participants", insertEvent, eventID,
		peopleOrgID, "2026-12-20 10:00Z", "2026-12-20 11:00Z", peopleUserID)
	assertAccepted(t, pool, true, "a participant", insertParticipant, eventID, peopleEmpID)
	assertAccepted(t, pool, false, "the same participant twice", insertParticipant, eventID, peopleEmpID)
	assertAccepted(t, pool, false, "no such employee", insertParticipant, eventID,
		"00000000-0000-0000-0000-000000000298")

	if _, err := pool.Exec(ctx, `DELETE FROM events WHERE id = $1`, eventID); err != nil {
		t.Fatalf("delete the event: %v", err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM event_participants WHERE event_id = $1`,
		eventID).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("participants left after the event was deleted: %d", left)
	}
}

func TestEventsReferenceTheOrganisationAndTheCreator(t *testing.T) {
	pool := peoplePool(t)
	const missing = "00000000-0000-0000-0000-000000000298"
	assertAccepted(t, pool, false, "no such organisation", insertEvent, "00000000-0000-0000-0000-000000000264",
		missing, "2026-12-20 10:00Z", "2026-12-20 11:00Z", peopleUserID)
	assertAccepted(t, pool, false, "no such creator", insertEvent, "00000000-0000-0000-0000-000000000265",
		peopleOrgID, "2026-12-20 10:00Z", "2026-12-20 11:00Z", missing)
}
