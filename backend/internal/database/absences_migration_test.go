package database

import (
	"slices"
	"testing"
)

// The table of #151: absences.

func TestAbsencesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := []string{
		"amount numeric(10,2) NULL",
		"calculated_amount numeric(10,2) NULL",
		"created_at timestamp with time zone NOT NULL",
		"created_by uuid NOT NULL",
		"employee_id uuid NOT NULL",
		"ends_on date NOT NULL",
		"id uuid NOT NULL",
		"kind character varying(20) NOT NULL",
		"starts_on date NOT NULL",
		"updated_at timestamp with time zone NOT NULL",
	}
	if got := columns(t, pool, "absences"); !slices.Equal(got, want) {
		t.Errorf("absences columns =\n%v\nwant\n%v", got, want)
	}
}

const insertAbsence = `INSERT INTO absences (id, employee_id, kind, starts_on, ends_on, calculated_amount,
	amount, created_by, created_at, updated_at)
	VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, now(), now())`

func TestAbsenceChecks(t *testing.T) {
	pool := peoplePool(t)
	ok := func(want bool, what, kind, from, to string, calculated, amount any) {
		t.Helper()
		assertAccepted(t, pool, want, what, insertAbsence, peopleEmpID, kind, from, to, calculated, amount, peopleUserID)
	}
	ok(true, "a paid vacation with its suggestion", "paid_vacation", "2026-01-01", "2026-01-05", 500, 480)
	ok(true, "an unpaid vacation at zero", "unpaid_vacation", "2026-02-01", "2026-02-01", nil, 0)
	ok(true, "a sick leave waiting for its amount", "sick_leave", "2026-03-01", "2026-03-03", nil, nil)
	ok(true, "a sick leave with its amount", "sick_leave", "2026-03-10", "2026-03-10", nil, 120)

	ok(false, "an unknown kind", "holiday", "2026-04-01", "2026-04-01", nil, 0)
	ok(false, "ending before it starts", "paid_vacation", "2026-04-05", "2026-04-04", nil, 100)
	ok(false, "a negative amount", "paid_vacation", "2026-04-10", "2026-04-10", nil, -1)
	ok(false, "a suggestion on a sick leave", "sick_leave", "2026-04-15", "2026-04-15", 100, 100)
	ok(false, "a suggestion on an unpaid vacation", "unpaid_vacation", "2026-04-20", "2026-04-20", 100, 0)
	ok(false, "an unpaid vacation paid", "unpaid_vacation", "2026-04-25", "2026-04-25", nil, 10)
	ok(false, "a paid vacation with no amount", "paid_vacation", "2026-05-01", "2026-05-01", 100, nil)
	ok(false, "an unpaid vacation with no amount", "unpaid_vacation", "2026-05-05", "2026-05-05", nil, nil)
}

func TestAbsencesOfOneEmployeeDoNotOverlap(t *testing.T) {
	pool := peoplePool(t)
	assertAccepted(t, pool, true, "a vacation", insertAbsence, peopleEmpID, "paid_vacation",
		"2026-06-01", "2026-06-10", nil, 100, peopleUserID)
	assertAccepted(t, pool, false, "a sick leave on its last day", insertAbsence, peopleEmpID, "sick_leave",
		"2026-06-10", "2026-06-12", nil, nil, peopleUserID)
	assertAccepted(t, pool, true, "the day after it", insertAbsence, peopleEmpID, "sick_leave",
		"2026-06-11", "2026-06-12", nil, nil, peopleUserID)

	const otherEmp = "00000000-0000-0000-0000-000000000297"
	assertAccepted(t, pool, true, "another employee", `INSERT INTO employees (id, org_id, display_name,
		created_at, updated_at) VALUES ($1, $2, 'Bo', now(), now())`, otherEmp, peopleOrgID)
	assertAccepted(t, pool, true, "another employee on the same days", insertAbsence, otherEmp, "paid_vacation",
		"2026-06-01", "2026-06-10", nil, 100, peopleUserID)
}

func TestAbsencesReferenceTheEmployeeAndTheCreator(t *testing.T) {
	pool := peoplePool(t)
	const missing = "00000000-0000-0000-0000-000000000298"
	assertAccepted(t, pool, false, "no such employee", insertAbsence, missing, "sick_leave",
		"2026-07-01", "2026-07-01", nil, nil, peopleUserID)
	assertAccepted(t, pool, false, "no such creator", insertAbsence, peopleEmpID, "sick_leave",
		"2026-07-01", "2026-07-01", nil, nil, missing)
}
