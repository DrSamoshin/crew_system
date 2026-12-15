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

const eventsOrgID = "00000000-0000-0000-0000-0000000000d3"

func TestEventsAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	base := "/v1/orgs/" + eventsOrgID + "/events"
	body := `{"name":"Tasting","starts_at":"2026-12-20T10:00:00Z","ends_at":"2026-12-20T12:00:00Z","participants":[]}`
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodPost, base, strings.NewReader(body)),
		httptest.NewRequest(http.MethodPut, base+"/00000000-0000-0000-0000-000000000001", strings.NewReader(body)),
		httptest.NewRequest(http.MethodDelete, base+"/00000000-0000-0000-0000-000000000001", nil),
		httptest.NewRequest(http.MethodGet, "/v1/orgs/"+eventsOrgID+"/staff/00000000-0000-0000-0000-000000000001/calendar?month=2026-12", nil),
		httptest.NewRequest(http.MethodGet, "/v1/orgs/"+eventsOrgID+"/me/calendar?month=2026-12", nil),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestEventsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const employee = "00000000-0000-0000-0000-0000000000d4"
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + eventsOrgID + `', 'Coffee', now(), now())`,
		`INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			VALUES ('` + employee + `', '` + eventsOrgID + `', 'Anna', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-0000000000d5', 'org', '` + eventsOrgID + `', 'Barista', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + employee + `', '00000000-0000-0000-0000-0000000000d5', '2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCalendar(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+eventsOrgID+"/events"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	if rec := do(http.MethodPost, "", `{"name":"Tasting","starts_at":"2026-12-20T12:00:00Z","ends_at":"2026-12-20T10:00:00Z","participants":[]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("ending before it starts: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodPost, "", `{"name":"Tasting","starts_at":"2026-12-20T10:00:00Z","ends_at":"2026-12-20T12:00:00Z","participants":["00000000-0000-0000-0000-0000000000ff"]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown participant: %d, want 400", rec.Code)
	}
	rec := do(http.MethodPost, "", `{"name":"Tasting","address":"Roastery","starts_at":"2026-12-20T10:00:00Z","ends_at":"2026-12-20T12:00:00Z","participants":["`+employee+`"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var e api.Event
	if err := json.NewDecoder(rec.Body).Decode(&e); err != nil {
		t.Fatal(err)
	}
	if e.Name != "Tasting" || e.Address == nil || *e.Address != "Roastery" || len(e.Participants) != 1 ||
		e.Participants[0].String() != employee {
		t.Errorf("event = %+v", e)
	}
	// The event shows in the participant's calendar.
	month := func(m string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+eventsOrgID+"/staff/"+employee+"/calendar?month="+m, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := month("2026-13"); rec.Code != http.StatusBadRequest {
		t.Errorf("a month that is not one: %d, want 400", rec.Code)
	}
	rec = month("2026-12")
	var c api.EmployeeCalendar
	if rec.Code != http.StatusOK || json.NewDecoder(rec.Body).Decode(&c) != nil {
		t.Fatalf("calendar: %d %s", rec.Code, rec.Body)
	}
	if c.Name != "Anna" || c.Month != "2026-12" || len(c.Events) != 1 || c.Events[0].Name != "Tasting" ||
		c.Events[0].Address == nil || *c.Events[0].Address != "Roastery" || len(c.Shifts) != 0 {
		t.Errorf("calendar = %+v", c)
	}

	rec = do(http.MethodPut, "/"+e.Id.String(), `{"name":"Cupping","starts_at":"2026-12-20T10:00:00Z","ends_at":"2026-12-20T13:00:00Z","participants":[]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	var updated api.Event
	if err := json.NewDecoder(rec.Body).Decode(&updated); err != nil || updated.Name != "Cupping" ||
		len(updated.Participants) != 0 || updated.Address != nil {
		t.Errorf("updated = %+v, %v", updated, err)
	}
	if rec := do(http.MethodDelete, "/"+e.Id.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
	if rec := do(http.MethodDelete, "/"+e.Id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete again: %d, want 404", rec.Code)
	}
}
