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

const pointsOrgID = "00000000-0000-0000-0000-0000000000d2"

func TestPointsAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/orgs/"+pointsOrgID+"/points", nil),
		httptest.NewRequest(http.MethodPost, "/v1/orgs/"+pointsOrgID+"/points",
			strings.NewReader(`{"name":"Mira","timezone":"Europe/Vilnius","opens_on":"2027-01-01","hours":{}}`)),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestPointsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	// The platform Administrator holds org.points.* through its platform role.
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + pointsOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return now }}).WithPoints(), web)
	do := func(method, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+pointsOrgID+"/points", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	mira := `{"name":"Mira","address":"Mira 1","timezone":"Europe/Vilnius","opens_on":"2026-01-01",
		"hours":{"monday":{"open":"08:00","close":"20:00"}}}`
	if rec := do(http.MethodPost, strings.Replace(mira, "Europe/Vilnius", "Nowhere", 1)); rec.Code != http.StatusBadRequest {
		t.Errorf("a timezone that is not IANA: %d, want 400", rec.Code)
	}
	for name, body := range map[string]string{
		"no opening date":    strings.Replace(mira, `"opens_on":"2026-01-01",`, "", 1),
		"no hours":           `{"name":"Mira","timezone":"Europe/Vilnius","opens_on":"2026-01-01"}`,
		"an unknown weekday": strings.Replace(mira, `"monday"`, `"funday"`, 1),
	} {
		if rec := do(http.MethodPost, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", name, rec.Code)
		}
	}
	rec := do(http.MethodPost, mira)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, strings.Replace(mira, `"Mira"`, `"MIRA"`, 1)); rec.Code != http.StatusConflict {
		t.Errorf("a name taken: %d, want 409", rec.Code)
	}

	rec = do(http.MethodGet, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var got []api.Point
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 1 || got[0].Name != "Mira" || got[0].Address == nil || *got[0].Address != "Mira 1" ||
		got[0].Status == nil || *got[0].Status != api.Working || got[0].Timezone == nil ||
		*got[0].Timezone != "Europe/Vilnius" || got[0].ClosesOn != nil || got[0].Hours.Monday == nil ||
		got[0].Hours.Monday.Open != "08:00" || got[0].Hours.Tuesday != nil {
		t.Errorf("points = %+v", got)
	}
}
