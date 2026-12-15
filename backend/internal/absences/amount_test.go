package absences

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

const payer = "00000000-0000-0000-0000-0000000000b4" // org.payroll.edit

// addPayer adds a user holding org.payroll.edit.
func addPayer(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + payer + `', 'Pay', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000c0e2', 'org', '` + orgID + `', 'Accountant', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right")
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000c0e2', 'org.payroll.edit')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000ef0f', '` + orgID + `', '` + payer + `', 'Pay', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000ef0f', '00000000-0000-0000-0000-00000000c0e2',
			'2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// absenceOf is Anna's absence starting on the day.
func absenceOf(t *testing.T, pool *pgxpool.Pool, starts string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM absences WHERE employee_id = $1 AND starts_on = $2`,
		anna, starts).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOnlyPayrollEditWritesTheAmount(t *testing.T) {
	pool := fixture(t)
	scheduleAnna(t, pool) // adds the editor, holding org.absences.edit
	addPayer(t, pool)
	ctx := context.Background()
	sick := absenceOf(t, pool, "2026-06-10")
	if _, err := SetAmount(ctx, pool, subject(t, pool, editor), uuid(t, anna), sick, "120.00",
		date("2026-07-10")); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with absences.edit alone: %v, want %v", err, access.ErrNotFound)
	}
	a, err := SetAmount(ctx, pool, subject(t, pool, payer), uuid(t, anna), sick, "120.5", date("2026-07-10"))
	if err != nil {
		t.Fatalf("SetAmount: %v", err)
	}
	if a.Amount == nil || a.Amount.StringFixed(2) != "120.50" || a.Calculated != nil || a.Kind != SickLeave {
		t.Errorf("sick leave = %+v", a)
	}
	var stored string
	if err := pool.QueryRow(ctx, `SELECT amount::text FROM absences WHERE id = $1`, sick).Scan(&stored); err != nil ||
		stored != "120.50" {
		t.Errorf("stored %q, %v", stored, err)
	}
}

func TestAPaidVacationKeepsTheSuggestionBesideItsAmount(t *testing.T) {
	pool := fixture(t)
	addPayer(t, pool)
	paid := absenceOf(t, pool, "2026-07-10")
	a, err := SetAmount(context.Background(), pool, subject(t, pool, payer), uuid(t, anna), paid, "300.00",
		date("2026-07-10"))
	if err != nil {
		t.Fatalf("SetAmount: %v", err)
	}
	if a.Amount == nil || a.Amount.StringFixed(2) != "300.00" || a.Calculated == nil || a.Calculated.StringFixed(2) != "0.00" {
		t.Errorf("paid vacation = %+v, want the amount 300.00 beside the suggestion 0.00", a)
	}
}

func TestAnUnpaidVacationIsAlwaysZeroAndAnAmountIsWellFormed(t *testing.T) {
	pool := fixture(t)
	addPayer(t, pool)
	ctx := context.Background()
	s := subject(t, pool, payer)
	if _, err := SetAmount(ctx, pool, s, uuid(t, anna), absenceOf(t, pool, "2026-06-15"), "10.00",
		date("2026-07-10")); !errors.Is(err, ErrUnpaidAmount) {
		t.Errorf("unpaid vacation: %v, want %v", err, ErrUnpaidAmount)
	}
	for _, bad := range []string{"", "-1", "1.234", "abc", "123456789"} {
		if _, err := SetAmount(ctx, pool, s, uuid(t, anna), absenceOf(t, pool, "2026-06-10"), bad,
			date("2026-07-10")); !errors.Is(err, ErrAmount) {
			t.Errorf("amount %q: %v, want %v", bad, err, ErrAmount)
		}
	}
	if _, err := SetAmount(ctx, pool, s, uuid(t, stranger), absenceOf(t, pool, "2026-06-10"), "1.00",
		date("2026-07-10")); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("another employee's absence: %v, want %v", err, access.ErrNotFound)
	}
}
