package database

import (
	"slices"
	"testing"
)

// The table of #120: invitations.

func TestInvitationsAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := []string{
		"code character varying(32) NOT NULL",
		"created_at timestamp with time zone NOT NULL",
		"created_by uuid NOT NULL",
		"employee_id uuid NOT NULL",
		"expires_at timestamp with time zone NOT NULL",
		"id uuid NOT NULL",
		"revoked_at timestamp with time zone NULL",
		"used_at timestamp with time zone NULL",
	}
	if got := columns(t, pool, "invitations"); !slices.Equal(got, want) {
		t.Errorf("invitations columns =\n%v\nwant\n%v", got, want)
	}
}

func TestInvitationCodeUniqueAndReferences(t *testing.T) {
	pool := peoplePool(t)
	const insert = `INSERT INTO invitations (id, employee_id, code, expires_at, created_by, created_at)
		VALUES (gen_random_uuid(), $1, $2, now() + interval '7 days', $3, now())`
	assertAccepted(t, pool, true, "an invitation", insert, peopleEmpID, "ABC123", peopleUserID)
	assertAccepted(t, pool, false, "the same code twice", insert, peopleEmpID, "ABC123", peopleUserID)
	assertAccepted(t, pool, true, "a second invitation for the employee", insert, peopleEmpID, "DEF456", peopleUserID)
	assertAccepted(t, pool, false, "no such employee", insert, "00000000-0000-0000-0000-000000000298",
		"GHI789", peopleUserID)
	assertAccepted(t, pool, false, "no such creator", insert, peopleEmpID, "JKL012",
		"00000000-0000-0000-0000-000000000298")
	assertAccepted(t, pool, false, "a code longer than 32", insert, peopleEmpID,
		"ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456", peopleUserID)
}
