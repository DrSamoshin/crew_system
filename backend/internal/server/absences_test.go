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
	absencesOrgID    = "00000000-0000-0000-0000-0000000000d7"
	absencesEmployee = "00000000-0000-0000-0000-0000000000d8"
)

func TestAbsencesAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+absencesOrgID+"/staff/"+absencesEmployee+"/vacation-balance", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusNotFound {
		t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
	}
}

func TestVacationBalanceOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	// The platform Administrator holds org.absences.* through its platform role. A norm of 73 days
	// a year accrues 0.2 a day.
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + absencesOrgID + `', 'Coffee', now(), now())`,
		`INSERT INTO vacation_norms (id, org_id, days_per_year, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + absencesOrgID + `', 73, '2026-01-01', now(), now())`,
		`INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			VALUES ('` + absencesEmployee + `', '` + absencesOrgID + `', 'Anna', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-0000000000d9', 'org', '` + absencesOrgID + `', 'Barista', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + absencesEmployee + `', '00000000-0000-0000-0000-0000000000d9', '2026-12-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return now }}).WithAbsences(), web)
	get := func(query string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+absencesOrgID+"/staff/"+absencesEmployee+"/vacation-balance"+query, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	// Today: 1-10 December, 10 days at 0.2.
	rec := get("")
	var b api.VacationBalance
	if err := json.NewDecoder(rec.Body).Decode(&b); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("today: %d %v", rec.Code, err)
	}
	if b.On.Format(time.DateOnly) != "2026-12-10" || b.Accrued != 2 || b.Used != 0 || b.Balance != 2 || b.LeftAfter != nil {
		t.Errorf("today = %+v", b)
	}
	// On a vacation's first day, with what is left after it.
	rec = get("?on=2026-12-20&days=5")
	b = api.VacationBalance{}
	if err := json.NewDecoder(rec.Body).Decode(&b); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("on 20 December: %d %v", rec.Code, err)
	}
	if b.Accrued != 4 || b.LeftAfter == nil || *b.LeftAfter != -1 {
		t.Errorf("on 20 December = %+v, want 4 accrued and -1 left after 5 days", b)
	}
	if rec := get("?days=0"); rec.Code != http.StatusBadRequest {
		t.Errorf("zero days: %d, want 400", rec.Code)
	}
}
