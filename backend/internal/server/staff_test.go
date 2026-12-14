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

const staffOrgID = "00000000-0000-0000-0000-0000000000d6"

func TestStaffAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	base := "/v1/orgs/" + staffOrgID + "/staff"
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, base, nil),
		httptest.NewRequest(http.MethodPost, base, strings.NewReader(`{"name":"Anna"}`)),
		httptest.NewRequest(http.MethodPut, base+"/00000000-0000-0000-0000-000000000001", strings.NewReader(`{"name":"Anna"}`)),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestStaffOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	// The platform Administrator holds org.staff.* through its platform role.
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + staffOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStaff(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+staffOrgID+"/staff"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	if rec := do(http.MethodPost, "", `{"name":""}`); rec.Code != http.StatusBadRequest {
		t.Errorf("no name: %d, want 400", rec.Code)
	}
	rec := do(http.MethodPost, "", `{"name":"Anna"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var e api.Employee
	if err := json.NewDecoder(rec.Body).Decode(&e); err != nil {
		t.Fatal(err)
	}
	if e.Name != "Anna" || e.Account != api.None || len(e.Roles) != 0 || !e.Former {
		t.Errorf("employee = %+v", e)
	}
	if rec := do(http.MethodPut, "/"+e.Id.String(), `{"name":"Anna K."}`); rec.Code != http.StatusOK {
		t.Errorf("rename: %d %s", rec.Code, rec.Body)
	}

	// With no role she is a former employee: hidden by default.
	var list []api.Employee
	rec = do(http.MethodGet, "", "")
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil || rec.Code != http.StatusOK || len(list) != 0 {
		t.Errorf("list: %d %+v %v, want empty", rec.Code, list, err)
	}
	rec = do(http.MethodGet, "?former=true", "")
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil || len(list) != 1 || list[0].Name != "Anna K." {
		t.Errorf("list with former: %+v %v", list, err)
	}
}
