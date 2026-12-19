package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

const (
	previewOrg      = "00000000-0000-0000-0000-0000000003d7"
	previewEmployee = "00000000-0000-0000-0000-0000000003d8"
	previewHR       = "00000000-0000-0000-0000-0000000003c1"
	previewMax      = "00000000-0000-0000-0000-0000000003c2"
)

func TestAbsencePreviewAnswers404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+previewOrg+"/staff/"+previewEmployee+
		"/absences/preview?kind=sick_leave&starts_on=2026-08-01&ends_on=2026-08-02", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusNotFound {
		t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
	}
}

// Anna holds a role with a salary of 3000 a month, every day, from 1 July 2025, and is scheduled at
// P1 on 8 July 2026, 08:00–12:00 UTC. A paid vacation from 6 to 15 July 2026 would be suggested
// 36000 over 365 days × 10 days = 986.30, as createAbsence saves it.
func TestAbsencePreviewOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		role   = "00000000-0000-0000-0000-0000000003d9"
		hrRole = "00000000-0000-0000-0000-0000000003da"
		row    = "00000000-0000-0000-0000-0000000003db"
		point  = "00000000-0000-0000-0000-0000000003dc"
		shift  = "00000000-0000-0000-0000-0000000003dd"
		assign = "00000000-0000-0000-0000-0000000003de"
	)
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now()),
			('` + previewHR + `', 'Hanna', now(), now()), ('` + previewMax + `', 'Max', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + previewOrg + `', 'Coffee', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
			('` + role + `', 'org', '` + previewOrg + `', 'Manager', now(), now()),
			('` + hrRole + `', 'org', '` + previewOrg + `', 'HR', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), '` + hrRole + `', 'org.absences.edit')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at) VALUES
			('` + previewEmployee + `', '` + previewOrg + `', NULL, 'Anna', now(), now()),
			(gen_random_uuid(), '` + previewOrg + `', '` + previewHR + `', 'Hanna', now(), now()),
			(gen_random_uuid(), '` + previewOrg + `', '` + previewMax + `', 'Max', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, created_at, updated_at) VALUES
			('` + row + `', '` + previewEmployee + `', '` + role + `', 3000, '2025-07-01', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), id, '` + hrRole + `', '2025-01-01', now(), now() FROM employees
			WHERE user_id = '` + previewHR + `'`,
		// Max holds a role with no right.
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), id, '` + role + `', '2025-01-01', now(), now() FROM employees
			WHERE user_id = '` + previewMax + `'`,
		`INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at, ends_at, created_at)
			SELECT gen_random_uuid(), '` + row + `', d, '09:00', '17:00', now() FROM generate_series(1, 7) d`,
		`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ('` + point + `', '` + previewOrg + `', 'P1', 'UTC', '2025-01-01', now(), now())`,
		`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at)
			VALUES ('` + shift + `', '` + point + `', '2026-07-08', '2026-07-08 08:00Z', '2026-07-08 12:00Z', now(), now())`,
		`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, status,
			created_by, created_at, updated_at)
			VALUES ('` + assign + `', '` + shift + `', '` + previewEmployee + `', '` + role + `',
			'2026-07-08 08:00Z', '2026-07-08 12:00Z', 'scheduled', '` + adminUserID + `', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	admin, _ := signer.Issue(adminUserID, time.Now())
	hr, _ := signer.Issue(previewHR, time.Now())
	noRight, _ := signer.Issue(previewMax, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }}).WithAbsences(), web)
	get := func(bearer, query string, into *api.AbsencePreview) int {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+previewOrg+"/staff/"+previewEmployee+
			"/absences/preview?"+query, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if into != nil && rec.Code == http.StatusOK {
			*into = api.AbsencePreview{}
			if err := json.NewDecoder(rec.Body).Decode(into); err != nil {
				t.Fatalf("%s: %v", query, err)
			}
		}
		return rec.Code
	}

	var p api.AbsencePreview
	if code := get(admin, "kind=paid_vacation&starts_on=2026-07-06&ends_on=2026-07-15", &p); code != http.StatusOK {
		t.Fatalf("a paid vacation: %d", code)
	}
	if p.CalculatedAmount == nil || *p.CalculatedAmount != "986.30" {
		t.Errorf("suggestion = %v, want 986.30", p.CalculatedAmount)
	}
	if len(p.Assignments) != 1 || p.Assignments[0].Id.String() != assign || p.Assignments[0].PointName != "P1" ||
		p.Assignments[0].Date.Format(time.DateOnly) != "2026-07-08" || p.Assignments[0].Timezone != "UTC" ||
		!p.Assignments[0].PlannedFrom.Equal(time.Date(2026, 7, 8, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("in the way = %+v, want the assignment on 2026-07-08", p.Assignments)
	}

	// What clearing would do comes with absence_clears_shifts only.
	if p.Assignments[0].Clears != nil || p.Assignments[0].MayClear != nil {
		t.Errorf("while absence_clears_shifts is off: %+v, want no outcome", p.Assignments[0])
	}
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }}).WithAbsences().
		WithAbsenceClearsShifts(), web)
	r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+previewOrg+"/staff/"+previewEmployee+
		"/absences/preview?kind=sick_leave&starts_on=2026-07-06&ends_on=2026-07-15", nil)
	r.Header.Set("Authorization", "Bearer "+hr)
	rec := httptest.NewRecorder()
	on.ServeHTTP(rec, r)
	var cleared api.AbsencePreview
	if err := json.NewDecoder(rec.Body).Decode(&cleared); err != nil || len(cleared.Assignments) != 1 {
		t.Fatalf("with absence_clears_shifts: %d %v %+v", rec.Code, err, cleared)
	}
	// On 1 June the shift of 8 July has not started; Hanna holds no point.shifts.edit at P1.
	if a := cleared.Assignments[0]; a.Clears == nil || *a.Clears != api.AbsenceInTheWayClearsRemoved ||
		a.MayClear == nil || *a.MayClear || a.PointName != "P1" {
		t.Errorf("with absence_clears_shifts: %+v, want removed, may not clear, at P1", a)
	}

	// Without payroll.view the assignments, no amount.
	if code := get(hr, "kind=paid_vacation&starts_on=2026-07-06&ends_on=2026-07-15", &p); code != http.StatusOK ||
		p.CalculatedAmount != nil || len(p.Assignments) != 1 {
		t.Errorf("with absences.edit alone: %d %+v, want the assignment and no amount", code, p)
	}
	// Other kinds have no suggestion; days without assignments are clear.
	if code := get(admin, "kind=sick_leave&starts_on=2026-07-09&ends_on=2026-07-10", &p); code != http.StatusOK ||
		p.CalculatedAmount != nil || p.Assignments == nil || len(p.Assignments) != 0 {
		t.Errorf("a sick leave on free days: %d %+v, want an empty list and no amount", code, p)
	}

	if code := get(noRight, "kind=paid_vacation&starts_on=2026-07-06&ends_on=2026-07-15", nil); code != http.StatusNotFound {
		t.Errorf("without the right: %d, want 404", code)
	}
	if code := get(admin, "kind=holiday&starts_on=2026-07-06&ends_on=2026-07-15", nil); code != http.StatusBadRequest {
		t.Errorf("an unknown kind: %d, want 400", code)
	}
	if code := get(admin, "kind=paid_vacation&starts_on=2026-07-15&ends_on=2026-07-06", nil); code != http.StatusBadRequest {
		t.Errorf("the last day before the first: %d, want 400", code)
	}
	if code := get(admin, "kind=paid_vacation&starts_on=2026-07-06", nil); code != http.StatusBadRequest {
		t.Errorf("no last day: %d, want 400", code)
	}

	var written int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM absences`).Scan(&written); err != nil || written != 0 {
		t.Errorf("absences after previews = %d, %v; want none", written, err)
	}
}
