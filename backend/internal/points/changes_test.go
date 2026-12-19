package points

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/inway"
)

// The fixture's Mira opened on 2026-01-01; Harbour opens on 2027-03-01. In Vilnius, now is
// 2026-12-14.

func starts(t *testing.T, pool *pgxpool.Pool, point string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT starts_on::text FROM point_hours WHERE point_id = $1 ORDER BY starts_on`, point)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func TestNameAndAddressChangeFreely(t *testing.T) {
	pool := fixture(t)
	p, err := Update(context.Background(), pool, load(t, pool, editor), uuid(t, mira),
		Change{Name: "Mira corner", Address: "Mira 3", Timezone: "Europe/Vilnius", OpensOn: day("2026-01-01")}, now)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if p.Name != "Mira corner" || p.Address != "Mira 3" || p.Status != StatusWorking {
		t.Errorf("point = %+v", p)
	}
}

func TestTimezoneAndOpeningChangeOnlyBeforeOpening(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	for name, c := range map[string]Change{
		"the timezone":     {Name: "Mira", Timezone: "Europe/Riga", OpensOn: day("2026-01-01")},
		"the opening date": {Name: "Mira", Timezone: "Europe/Vilnius", OpensOn: day("2026-02-01")},
	} {
		if _, err := Update(ctx, pool, s, uuid(t, mira), c, now); !errors.Is(err, ErrOpened) {
			t.Errorf("%s of an opened point: error %v, want %v", name, err, ErrOpened)
		}
	}
	if _, err := Update(ctx, pool, s, uuid(t, mira),
		Change{Name: "HARBOUR", Timezone: "Europe/Vilnius", OpensOn: day("2026-01-01")}, now); !errors.Is(err, ErrNameTaken) {
		t.Errorf("a name taken: error %v, want %v", err, ErrNameTaken)
	}
	if _, err := Update(ctx, pool, s, uuid(t, harbour),
		Change{Name: "Harbour", Timezone: "Europe/Vilnius", OpensOn: day("2026-12-13")}, now); !errors.Is(err, ErrPast) {
		t.Errorf("an opening date in the past: error %v, want %v", err, ErrPast)
	}
	if _, err := Update(ctx, pool, load(t, pool, viewer), uuid(t, harbour),
		Change{Name: "Harbour", Timezone: "Europe/Riga", OpensOn: day("2027-03-01")}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.points.edit: error %v, want %v", err, access.ErrNotFound)
	}

	// Harbour has not opened: both change, and its hours move with the opening date.
	p, err := Update(ctx, pool, s, uuid(t, harbour),
		Change{Name: "Harbour", Timezone: "Europe/Riga", OpensOn: day("2027-01-15")}, now)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if p.Timezone != "Europe/Riga" || !p.OpensOn.Equal(day("2027-01-15")) || p.Hours["sunday"].Open != "10:00" {
		t.Errorf("point = %+v", p)
	}
	if got := starts(t, pool, harbour); len(got) != 1 || got[0] != "2027-01-15" {
		t.Errorf("hours from %v, want [2027-01-15]", got)
	}
}

func TestMovingTheOpeningLaterKeepsTheHoursInForceThen(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	if _, err := ChangeHours(ctx, pool, s, uuid(t, harbour), Hours{"monday": {Open: "07:00", Close: "15:00"}},
		day("2027-05-01"), now); err != nil {
		t.Fatalf("ChangeHours: %v", err)
	}
	p, err := Update(ctx, pool, s, uuid(t, harbour),
		Change{Name: "Harbour", Timezone: "Europe/Vilnius", OpensOn: day("2027-06-01")}, now)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := starts(t, pool, harbour); len(got) != 1 || got[0] != "2027-06-01" {
		t.Errorf("hours from %v, want [2027-06-01]", got)
	}
	if p.Hours["monday"].Open != "07:00" {
		t.Errorf("hours = %v, want those from 2027-05-01", p.Hours)
	}
}

func TestHoursChangeFromTodayOrLater(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	h := Hours{"friday": {Open: "10:00", Close: "22:00"}}
	for name, c := range map[string]struct {
		point string
		from  string
		want  error
	}{
		"yesterday on the point's own day": {mira, "2026-12-13", ErrPast},
		"today, where a row is in force":   {mira, "2026-12-14", ErrHoursExist},
		"before the point opens":           {harbour, "2027-01-01", ErrBeforeOpening},
	} {
		if _, err := ChangeHours(ctx, pool, s, uuid(t, c.point), h, day(c.from), now); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
	}
	if _, err := ChangeHours(ctx, pool, s, uuid(t, mira), Hours{"funday": {Open: "10:00", Close: "22:00"}},
		day("2027-02-01"), now); !errors.Is(err, ErrHours) {
		t.Errorf("an unknown weekday: error %v, want %v", err, ErrHours)
	}
	// A row from a later day is not yet in force: it is replaced.
	if _, err := ChangeHours(ctx, pool, s, uuid(t, mira), h, day("2027-01-01"), now); err != nil {
		t.Fatalf("replace the row from 2027-01-01: %v", err)
	}
	if _, err := ChangeHours(ctx, pool, s, uuid(t, mira), h, day("2027-02-01"), now); err != nil {
		t.Fatalf("a new row from 2027-02-01: %v", err)
	}

	history, err := History(ctx, pool, load(t, pool, viewer), uuid(t, mira))
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	var got []string
	for _, r := range history {
		got = append(got, r.StartsOn.Format(time.DateOnly))
	}
	want := []string{"2027-02-01", "2027-01-01", "2026-12-14", "2026-01-01"}
	if len(got) != len(want) {
		t.Fatalf("history = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("history = %v, want %v", got, want)
		}
	}
	if history[1].Hours["friday"].Open != "10:00" || history[2].Hours["monday"].Open != "08:00" {
		t.Errorf("history = %+v: the later row replaced, the row in force kept", history)
	}
	if _, err := History(ctx, pool, load(t, pool, nobody), uuid(t, mira)); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.points.view: error %v, want %v", err, access.ErrNotFound)
	}
}

func TestClosingAPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-13"), now, false); !errors.Is(err, ErrPast) {
		t.Errorf("from yesterday: error %v, want %v", err, ErrPast)
	}
	if _, err := Close(ctx, pool, s, uuid(t, harbour), day("2027-03-01"), now, false); !errors.Is(err, ErrNotAfterOpening) {
		t.Errorf("on its opening date: error %v, want %v", err, ErrNotAfterOpening)
	}
	if _, err := Close(ctx, pool, load(t, pool, viewer), uuid(t, mira), day("2026-12-20"), now, false); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without org.points.edit: error %v, want %v", err, access.ErrNotFound)
	}
	// A shift on or after the closing date is in the way, and named.
	for _, q := range []string{
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000cc09', 'org', '` + orgID + `', 'Cleaner', now(), now())`,
		`INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-00000000ee09', '` + orgID + `', 'Vera', now(), now())`,
		`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-0000000005b1', '` + mira + `', '2026-12-20', '2026-12-20 08:00Z',
			'2026-12-20 12:00Z', now(), now())`,
		`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, created_by,
			created_at, updated_at) VALUES (gen_random_uuid(), '00000000-0000-0000-0000-0000000005b1',
			'00000000-0000-0000-0000-00000000ee09', '00000000-0000-0000-0000-00000000cc09', '2026-12-20 08:00Z',
			'2026-12-20 12:00Z', '` + editor + `', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, false)
	if !errors.Is(err, ErrScheduled) || !strings.Contains(err.Error(), "on 2026-12-20") ||
		strings.Contains(err.Error(), "Vera") {
		t.Errorf("a shift on the closing date: error %v, want it named without the employee", err)
	}
	// With point_close_names_employee the employee is named too.
	_, err = Close(ctx, pool, s, uuid(t, mira), day("2026-12-20"), now, true)
	var named interface{ Params() map[string]any }
	if !errors.Is(err, ErrScheduled) || !strings.Contains(err.Error(), "on 2026-12-20, 10:00–14:00, Vera") ||
		!errors.As(err, &named) {
		t.Fatalf("a shift on the closing date, naming employees: error %v, want the employee named", err)
	}
	if shifts, _ := named.Params()["shifts"].([]inway.Shift); len(shifts) != 1 || shifts[0].Employee != "Vera" {
		t.Errorf("params = %+v, want the shift with its employee", named.Params())
	}
	for _, q := range []string{`DELETE FROM shift_assignments`, `DELETE FROM shifts`} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Close(ctx, pool, s, uuid(t, mira), day("2026-12-14"), now, false)
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	if p.Status != StatusClosed || p.ClosesOn == nil || !p.ClosesOn.Equal(day("2026-12-14")) {
		t.Errorf("point = %+v, want closed since today", p)
	}
	// A closed point does not reopen.
	if _, err := Close(ctx, pool, s, uuid(t, mira), day("2027-01-01"), now, false); !errors.Is(err, ErrClosed) {
		t.Errorf("closing again: error %v, want %v", err, ErrClosed)
	}
}
