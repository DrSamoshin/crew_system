package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

const (
	absenceWriteOrg      = "00000000-0000-0000-0000-0000000002d7"
	absenceWriteEmployee = "00000000-0000-0000-0000-0000000002d8"
	absenceWriteHR       = "00000000-0000-0000-0000-0000000002c1"
	absenceWriteMax      = "00000000-0000-0000-0000-0000000002c2"
)

func TestAbsenceWritesAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	base := "/v1/orgs/" + absenceWriteOrg + "/staff/" + absenceWriteEmployee + "/absences"
	body := `{"kind":"sick_leave","starts_on":"2026-08-01","ends_on":"2026-08-02"}`
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodPost, base, strings.NewReader(body)),
		httptest.NewRequest(http.MethodPut, base+"/00000000-0000-0000-0000-000000000001", strings.NewReader(body)),
		httptest.NewRequest(http.MethodDelete, base+"/00000000-0000-0000-0000-000000000001", nil),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

// Anna holds a role with a salary of 3000 a month, every day, from 1 July 2025. A paid vacation
// from 6 to 15 July 2026 is averaged over July 2025 – June 2026: 36000 over 365 days, × 10 days =
// 986.30.
func TestAbsencesAreRecordedChangedAndDeleted(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		role   = "00000000-0000-0000-0000-0000000002d9"
		hrRole = "00000000-0000-0000-0000-0000000002da"
		row    = "00000000-0000-0000-0000-0000000002db"
	)
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now()),
			('` + absenceWriteHR + `', 'Hanna', now(), now()), ('` + absenceWriteMax + `', 'Max', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + absenceWriteOrg + `', 'Coffee', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
			('` + role + `', 'org', '` + absenceWriteOrg + `', 'Manager', now(), now()),
			('` + hrRole + `', 'org', '` + absenceWriteOrg + `', 'HR', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), '` + hrRole + `', 'org.absences.edit')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at) VALUES
			('` + absenceWriteEmployee + `', '` + absenceWriteOrg + `', NULL, 'Anna', now(), now()),
			(gen_random_uuid(), '` + absenceWriteOrg + `', '` + absenceWriteHR + `', 'Hanna', now(), now()),
			(gen_random_uuid(), '` + absenceWriteOrg + `', '` + absenceWriteMax + `', 'Max', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, salary, starts_on, created_at, updated_at) VALUES
			('` + row + `', '` + absenceWriteEmployee + `', '` + role + `', 3000, '2025-07-01', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), id, '` + hrRole + `', '2025-01-01', now(), now() FROM employees
			WHERE user_id = '` + absenceWriteHR + `'`,
		// Max holds a role with no right.
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), id, '` + role + `', '2025-01-01', now(), now() FROM employees
			WHERE user_id = '` + absenceWriteMax + `'`,
		`INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at, ends_at, created_at)
			SELECT gen_random_uuid(), '` + row + `', d, '09:00', '17:00', now() FROM generate_series(1, 7) d`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	admin, _ := signer.Issue(adminUserID, time.Now())
	hr, _ := signer.Issue(absenceWriteHR, time.Now())
	noRight, _ := signer.Issue(absenceWriteMax, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }}).WithAbsences(), web)
	base := "/v1/orgs/" + absenceWriteOrg + "/staff/" + absenceWriteEmployee + "/absences"
	do := func(bearer, method, target, body string, into *api.Absence) int {
		r := httptest.NewRequest(method, base+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if into != nil && (rec.Code == http.StatusOK || rec.Code == http.StatusCreated) {
			*into = api.Absence{}
			if err := json.NewDecoder(rec.Body).Decode(into); err != nil {
				t.Fatalf("%s %s: %v", method, target, err)
			}
		}
		return rec.Code
	}
	draft := func(kind, from, to string) string {
		return `{"kind":"` + kind + `","starts_on":"` + from + `","ends_on":"` + to + `"}`
	}
	str := func(p *string) string {
		if p == nil {
			return "<none>"
		}
		return *p
	}

	var vacation api.Absence
	if code := do(admin, http.MethodPost, "", draft("paid_vacation", "2026-07-06", "2026-07-15"), &vacation); code != http.StatusCreated {
		t.Fatalf("a paid vacation: %d", code)
	}
	if str(vacation.Amount) != "986.30" || str(vacation.CalculatedAmount) != "986.30" {
		t.Errorf("a paid vacation's amounts = %s, %s, want the suggestion 986.30 for both",
			str(vacation.Amount), str(vacation.CalculatedAmount))
	}

	if code := do(admin, http.MethodPost, "", draft("unpaid_vacation", "2026-07-15", "2026-07-16"), nil); code != http.StatusConflict {
		t.Errorf("overlapping absences: %d, want 409", code)
	}
	if code := do(admin, http.MethodPost, "", draft("sick_leave", "2025-06-30", "2025-07-01"), nil); code != http.StatusConflict {
		t.Errorf("a day with no valid role: %d, want 409", code)
	}
	if code := do(admin, http.MethodPost, "", draft("sick_leave", "2026-08-02", "2026-08-01"), nil); code != http.StatusBadRequest {
		t.Errorf("the last day before the first: %d, want 400", code)
	}
	if code := do(admin, http.MethodPost, "", draft("holiday", "2026-08-01", "2026-08-01"), nil); code != http.StatusBadRequest {
		t.Errorf("an unknown kind: %d, want 400", code)
	}
	if code := do(admin, http.MethodPost, "", `{"kind":"sick_leave","starts_on":"2026-08-01"}`, nil); code != http.StatusBadRequest {
		t.Errorf("no last day: %d, want 400", code)
	}
	// Without org.absences.edit nothing is written.
	if code := do(noRight, http.MethodPost, "", draft("sick_leave", "2026-08-20", "2026-08-21"), nil); code != http.StatusNotFound {
		t.Errorf("create without the right: %d, want 404", code)
	}
	if code := do(noRight, http.MethodPut, "/"+vacation.Id.String(), draft("sick_leave", "2026-07-06", "2026-07-07"), nil); code != http.StatusNotFound {
		t.Errorf("change without the right: %d, want 404", code)
	}
	if code := do(noRight, http.MethodDelete, "/"+vacation.Id.String(), "", nil); code != http.StatusNotFound {
		t.Errorf("delete without the right: %d, want 404", code)
	}

	var sick api.Absence
	if code := do(admin, http.MethodPost, "", draft("sick_leave", "2026-08-01", "2026-08-02"), &sick); code != http.StatusCreated ||
		sick.Amount != nil || sick.Waiting == nil || !*sick.Waiting {
		t.Errorf("a sick leave: %d %+v, want no amount, waiting", code, sick)
	}
	// The sick leave's amount is entered by hand; it waits no longer.
	var entered api.Absence
	if code := do(admin, http.MethodPut, "/"+sick.Id.String()+"/amount", `{"amount":"80"}`, &entered); code != http.StatusOK ||
		str(entered.Amount) != "80.00" || entered.Waiting != nil || entered.CalculatedAmount != nil {
		t.Errorf("a sick leave's amount: %d %+v, want 80.00, not waiting", code, entered)
	}
	var unpaid api.Absence
	if code := do(admin, http.MethodPost, "", draft("unpaid_vacation", "2026-08-10", "2026-08-10"), &unpaid); code != http.StatusCreated ||
		str(unpaid.Amount) != "0.00" {
		t.Errorf("an unpaid vacation: %d %+v, want zero", code, unpaid)
	}

	// Shorter: 36000 × 5 / 365 = 493.15, and the amount follows.
	var changed api.Absence
	if code := do(admin, http.MethodPut, "/"+vacation.Id.String(), draft("paid_vacation", "2026-07-06", "2026-07-10"), &changed); code != http.StatusOK ||
		str(changed.Amount) != "493.15" || str(changed.CalculatedAmount) != "493.15" {
		t.Errorf("a shorter vacation: %d amount %s calculated %s, want 493.15", code, str(changed.Amount),
			str(changed.CalculatedAmount))
	}
	// Only payroll.edit changes the amount; both it and the suggestion come back.
	amount := func(a string) string { return `{"amount":"` + a + `"}` }
	if code := do(hr, http.MethodPut, "/"+vacation.Id.String()+"/amount", amount("500"), nil); code != http.StatusNotFound {
		t.Errorf("an amount with absences.edit alone: %d, want 404", code)
	}
	if code := do(admin, http.MethodPut, "/"+vacation.Id.String()+"/amount", amount("5.001"), nil); code != http.StatusBadRequest {
		t.Errorf("a malformed amount: %d, want 400", code)
	}
	if code := do(admin, http.MethodPut, "/"+vacation.Id.String()+"/amount", amount("500"), &changed); code != http.StatusOK ||
		str(changed.Amount) != "500.00" || str(changed.CalculatedAmount) != "493.15" {
		t.Errorf("an amount by hand: %d amount %s calculated %s, want 500.00 beside 493.15", code,
			str(changed.Amount), str(changed.CalculatedAmount))
	}
	// An amount changed by hand stays when the dates change again.
	if code := do(admin, http.MethodPut, "/"+vacation.Id.String(), draft("paid_vacation", "2026-07-06", "2026-07-15"), &changed); code != http.StatusOK ||
		str(changed.Amount) != "500.00" || str(changed.CalculatedAmount) != "986.30" {
		t.Errorf("a vacation changed by hand: %d amount %s calculated %s, want 500.00 and 986.30", code,
			str(changed.Amount), str(changed.CalculatedAmount))
	}
	// A sick leave turned into an unpaid vacation is zero.
	if code := do(admin, http.MethodPut, "/"+sick.Id.String(), draft("unpaid_vacation", "2026-08-01", "2026-08-03"), &changed); code != http.StatusOK ||
		str(changed.Amount) != "0.00" {
		t.Errorf("sick leave to unpaid: %d %s", code, str(changed.Amount))
	}

	// An unpaid vacation is always zero.
	if code := do(admin, http.MethodPut, "/"+unpaid.Id.String()+"/amount", amount("10"), nil); code != http.StatusConflict {
		t.Errorf("an unpaid vacation's amount: %d, want 409", code)
	}

	// Without payroll.view no amount comes back.
	var seen api.Absence
	if code := do(hr, http.MethodPost, "", draft("paid_vacation", "2026-09-01", "2026-09-02"), &seen); code != http.StatusCreated ||
		seen.Amount != nil || seen.CalculatedAmount != nil || seen.Waiting != nil {
		t.Errorf("recorded without payroll.view: %d %+v, want no amounts", code, seen)
	}
	if code := do(hr, http.MethodPut, "/"+seen.Id.String(), draft("paid_vacation", "2026-09-01", "2026-09-03"), &seen); code != http.StatusOK ||
		seen.Amount != nil || seen.CalculatedAmount != nil || seen.Waiting != nil {
		t.Errorf("changed without payroll.view: %d %+v, want no amounts", code, seen)
	}

	if code := do(admin, http.MethodDelete, "/"+sick.Id.String(), "", nil); code != http.StatusNoContent {
		t.Errorf("delete: %d", code)
	}
	if code := do(admin, http.MethodDelete, "/"+sick.Id.String(), "", nil); code != http.StatusNotFound {
		t.Errorf("delete twice: %d, want 404", code)
	}
	var actions int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action IN
		('createAbsence', 'changeAbsence', 'deleteAbsence')`).Scan(&actions); err != nil || actions != 9 {
		t.Errorf("audit records = %d, %v; want 9", actions, err)
	}
}
