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

const settingsOrgID = "00000000-0000-0000-0000-0000000000d1"

func TestSettingsAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	base := "/v1/orgs/" + settingsOrgID
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, base+"/settings", nil),
		httptest.NewRequest(http.MethodPut, base+"/name", strings.NewReader(`{"name":"Tea"}`)),
		httptest.NewRequest(http.MethodPost, base+"/vacation-norms",
			strings.NewReader(`{"days_per_year":28,"starts_on":"2030-01-01"}`)),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestSettingsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	// The platform Administrator holds org.settings.* through its platform role.
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + settingsOrgID + `', 'Coffee', now(), now())`,
		`INSERT INTO vacation_norms (id, org_id, days_per_year, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + settingsOrgID + `', 24, '2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return now }}).WithSettings(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+settingsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	if rec := do(http.MethodPut, "/name", `{"name":"  "}`); rec.Code != http.StatusBadRequest {
		t.Errorf("an empty name: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodPut, "/name", `{"name":"Coffee on Mira"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/vacation-norms", `{"days_per_year":28,"starts_on":"2026-12-12"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a norm from yesterday: %d, want 400", rec.Code)
	}
	rec := do(http.MethodPost, "/vacation-norms", `{"days_per_year":28,"starts_on":"2026-12-13"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("a norm from today: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/vacation-norms", `{"days_per_year":30,"starts_on":"2026-12-13"}`); rec.Code != http.StatusConflict {
		t.Errorf("a second norm from today: %d, want 409", rec.Code)
	}
	// A norm from a later day is replaced by a second one from that day.
	if rec := do(http.MethodPost, "/vacation-norms", `{"days_per_year":30,"starts_on":"2027-01-01"}`); rec.Code != http.StatusCreated {
		t.Fatalf("a norm from a later day: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/vacation-norms", `{"days_per_year":31,"starts_on":"2027-01-01"}`); rec.Code != http.StatusCreated {
		t.Errorf("a second norm from a later day: %d, want 201", rec.Code)
	}

	rec = do(http.MethodGet, "/settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	var got api.OrganisationSettings
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Name != "Coffee on Mira" || got.VacationNorm == nil || got.VacationNorm.DaysPerYear != 28 ||
		got.VacationNorm.StartsOn.Format(time.DateOnly) != "2026-12-13" || len(got.VacationNorms) != 3 || got.VacationNorms[0].DaysPerYear != 31 {
		t.Errorf("settings = %+v", got)
	}
}
