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

const rolesOrgID = "00000000-0000-0000-0000-0000000000e1"

func TestRolesAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	base := "/v1/orgs/" + rolesOrgID + "/roles"
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, base, nil),
		httptest.NewRequest(http.MethodPost, base, strings.NewReader(`{"name":"A","level":"org","rights":[]}`)),
		httptest.NewRequest(http.MethodPut, base+"/00000000-0000-0000-0000-000000000001",
			strings.NewReader(`{"name":"A","rights":[]}`)),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestRolesOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	// The platform Administrator holds every org.* and point.* right through its platform role.
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + rolesOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+rolesOrgID+"/roles"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	if rec := do(http.MethodPost, "", `{"name":"Till","level":"device","rights":[]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a device role: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodPost, "", `{"name":"Till","level":"point","rights":["org.staff.view"]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("an org right in a point role: %d, want 400", rec.Code)
	}
	rec := do(http.MethodPost, "", `{"name":"Barista","level":"point","rights":["point.shifts.edit"],"default_hourly_rate":"9.5"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var created api.Role
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.DefaultHourlyRate == nil || *created.DefaultHourlyRate != "9.50" || created.DefaultSalary != nil {
		t.Errorf("created = %+v", created)
	}
	if rec := do(http.MethodPost, "", `{"name":"barista","level":"point","rights":[]}`); rec.Code != http.StatusConflict {
		t.Errorf("the name taken: %d, want 409", rec.Code)
	}

	rec = do(http.MethodPut, "/"+created.Id.String(), `{"name":"Barista","rights":["point.shifts.view"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPut, "/00000000-0000-0000-0000-000000000001", `{"name":"X","rights":[]}`); rec.Code != http.StatusNotFound {
		t.Errorf("no such role: %d, want 404", rec.Code)
	}

	rec = do(http.MethodGet, "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var list []api.Role
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 1 || list[0].Name != "Barista" || len(list[0].Rights) != 1 || list[0].Rights[0] != "point.shifts.view" {
		t.Errorf("roles = %+v", list)
	}
}
