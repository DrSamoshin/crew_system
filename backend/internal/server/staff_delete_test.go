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

// staffDeleteFixture is an organisation whose employees the platform Administrator may change.
func staffDeleteFixture(t *testing.T) (*Orgs, string) {
	t.Helper()
	pool := dbtest.New(t)
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + staffOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	return &Orgs{Pool: pool, Tokens: signer}, bearer
}

func deleteTestRequest(h http.Handler, bearer, method, target, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/v1/orgs/"+staffOrgID+"/staff"+target, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func deleteTestEmployee(t *testing.T, h http.Handler, bearer, name string) api.Employee {
	t.Helper()
	rec := deleteTestRequest(h, bearer, http.MethodPost, "", `{"name":"`+name+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %s: %d %s", name, rec.Code, rec.Body)
	}
	var e api.Employee
	if err := json.NewDecoder(rec.Body).Decode(&e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestDeletingAnEmployeeAnswers404WhileDeleteEmployeeIsOff(t *testing.T) {
	orgs, bearer := staffDeleteFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithStaff(), web)
	e := deleteTestEmployee(t, h, bearer, "Anna")
	if rec := deleteTestRequest(h, bearer, http.MethodDelete, "/"+e.Id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("DELETE while off = %d, want 404", rec.Code)
	}
	if rec := deleteTestRequest(h, bearer, http.MethodGet, "/"+e.Id.String(), ""); rec.Code != http.StatusOK {
		t.Errorf("the employee after a DELETE while off: %d, want 200: nothing deleted", rec.Code)
	}
}

func TestDeletingAnEmployeeOverHTTP(t *testing.T) {
	orgs, bearer := staffDeleteFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithStaff().WithDeleteEmployee(), web)

	// Never held a role: deleted, and gone.
	anna := deleteTestEmployee(t, h, bearer, "Anna")
	if rec := deleteTestRequest(h, bearer, http.MethodDelete, "/"+anna.Id.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE: %d %s, want 204", rec.Code, rec.Body)
	}
	if rec := deleteTestRequest(h, bearer, http.MethodGet, "/"+anna.Id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("the deleted employee: %d, want 404", rec.Code)
	}
	if rec := deleteTestRequest(h, bearer, http.MethodDelete, "/"+anna.Id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("DELETE again: %d, want 404", rec.Code)
	}

	// Held a role: refused with its code, and kept.
	boris := deleteTestEmployee(t, h, bearer, "Boris")
	const clerk = "00000000-0000-0000-0000-0000000000c7"
	if _, err := orgs.Pool.Exec(context.Background(), `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
		VALUES ('`+clerk+`', 'org', '`+staffOrgID+`', 'Clerk', now(), now())`); err != nil {
		t.Fatal(err)
	}
	if rec := deleteTestRequest(h, bearer, http.MethodPost, "/"+boris.Id.String()+"/roles",
		`{"role_id":"`+clerk+`","starts_on":"2026-03-01"}`); rec.Code != http.StatusCreated {
		t.Fatalf("give a role: %d %s", rec.Code, rec.Body)
	}
	rec := deleteTestRequest(h, bearer, http.MethodDelete, "/"+boris.Id.String(), "")
	var body api.Error
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || rec.Code != http.StatusConflict ||
		body.Code != api.ErrorCodeEmployeeHeldRole {
		t.Errorf("DELETE one who held a role: %d %+v %v, want 409 %s", rec.Code, body, err, api.ErrorCodeEmployeeHeldRole)
	}
	if rec := deleteTestRequest(h, bearer, http.MethodGet, "/"+boris.Id.String(), ""); rec.Code != http.StatusOK {
		t.Errorf("the refused employee: %d, want 200", rec.Code)
	}
}
