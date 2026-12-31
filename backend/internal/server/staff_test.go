package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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
		httptest.NewRequest(http.MethodGet, base+"/00000000-0000-0000-0000-000000000001", nil),
		httptest.NewRequest(http.MethodPut, base+"/00000000-0000-0000-0000-000000000001", strings.NewReader(`{"name":"Anna"}`)),
		httptest.NewRequest(http.MethodPost, base+"/00000000-0000-0000-0000-000000000001/roles",
			strings.NewReader(`{"role_id":"00000000-0000-0000-0000-000000000002","starts_on":"2026-01-01"}`)),
		httptest.NewRequest(http.MethodPost, base+"/00000000-0000-0000-0000-000000000001/roles/00000000-0000-0000-0000-000000000003/changes",
			strings.NewReader(`{"from":"2026-01-01","points":[]}`)),
		httptest.NewRequest(http.MethodPost, base+"/00000000-0000-0000-0000-000000000001/roles/00000000-0000-0000-0000-000000000003/end",
			strings.NewReader(`{"ends_on":"2026-01-01"}`)),
		httptest.NewRequest(http.MethodPost, base+"/00000000-0000-0000-0000-000000000001/dismiss",
			strings.NewReader(`{"ends_on":"2026-01-01"}`)),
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
	if e.Name != "Anna" || e.Account != api.EmployeeAccountNone || len(e.Roles) != 0 || e.Former {
		t.Errorf("employee = %+v", e)
	}
	if rec := do(http.MethodPut, "/"+e.Id.String(), `{"name":"Anna K."}`); rec.Code != http.StatusOK {
		t.Errorf("rename: %d %s", rec.Code, rec.Body)
	}

	// Having never held a role she is not former: listed by default.
	var list []api.Employee
	rec = do(http.MethodGet, "", "")
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil || rec.Code != http.StatusOK || len(list) != 1 ||
		list[0].Name != "Anna K." || list[0].Former {
		t.Errorf("list: %d %+v %v, want Anna K.", rec.Code, list, err)
	}

	// Giving a role: an org role with no rights and no pay needs org.staff.edit only.
	const clerk = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
		VALUES ('`+clerk+`', 'org', '`+staffOrgID+`', 'Clerk', now(), now())`); err != nil {
		t.Fatal(err)
	}
	give := `{"role_id":"` + clerk + `","starts_on":"2026-03-01"}`
	rec = do(http.MethodPost, "/"+e.Id.String()+"/roles", give)
	if rec.Code != http.StatusCreated {
		t.Fatalf("give a role: %d %s", rec.Code, rec.Body)
	}
	var role api.EmployeeRole
	if err := json.NewDecoder(rec.Body).Decode(&role); err != nil || role.Name != "Clerk" ||
		role.Level != api.EmployeeRoleLevelOrg || len(role.Points) != 0 {
		t.Errorf("role = %+v, %v", role, err)
	}
	// The card: the row given, and Clerk among the roles that may be given.
	rec = do(http.MethodGet, "/"+e.Id.String(), "")
	var card api.EmployeeCard
	if err := json.NewDecoder(rec.Body).Decode(&card); err != nil || rec.Code != http.StatusOK ||
		card.Name != "Anna K." || len(card.Roles) != 1 || card.Roles[0].Name != "Clerk" ||
		card.Roles[0].Salaried ||
		!slices.ContainsFunc(card.GivableRoles, func(g api.GivableRole) bool { return g.Name == "Clerk" }) {
		t.Errorf("card: %d %+v %v", rec.Code, card, err)
	}
	if rec := do(http.MethodGet, "/00000000-0000-0000-0000-000000000001", ""); rec.Code != http.StatusNotFound {
		t.Errorf("no such employee: %d, want 404", rec.Code)
	}
	if rec := do(http.MethodPost, "/"+e.Id.String()+"/roles", give); rec.Code != http.StatusConflict {
		t.Errorf("the same role again: %d, want 409", rec.Code)
	}
	atPoint := `{"role_id":"` + clerk + `","starts_on":"2027-03-01","points":["00000000-0000-0000-0000-000000000009"]}`
	if rec := do(http.MethodPost, "/"+e.Id.String()+"/roles", atPoint); rec.Code != http.StatusBadRequest {
		t.Errorf("an org role at a point: %d, want 400", rec.Code)
	}

	// Changing, ending and dismissing.
	roleURL := "/" + e.Id.String() + "/roles/" + role.Id.String()
	if rec := do(http.MethodPost, roleURL+"/changes", `{"from":"2026-06-01"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a change of nothing: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodPost, roleURL+"/end", `{"ends_on":"2026-01-01"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("an end before the start: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodPost, "/00000000-0000-0000-0000-0000000000e9/roles/"+role.Id.String()+"/end",
		`{"ends_on":"2026-12-31"}`); rec.Code != http.StatusNotFound {
		t.Errorf("the role through another employee: %d, want 404", rec.Code)
	}
	rec = do(http.MethodPost, roleURL+"/end", `{"ends_on":"2026-12-31"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("end: %d %s", rec.Code, rec.Body)
	}
	var ended api.EmployeeRole
	if err := json.NewDecoder(rec.Body).Decode(&ended); err != nil || ended.EndsOn == nil ||
		ended.EndsOn.String() != "2026-12-31" {
		t.Errorf("ended = %+v, %v", ended, err)
	}
	if rec := do(http.MethodPost, "/"+e.Id.String()+"/dismiss", `{"ends_on":"2026-12-20"}`); rec.Code != http.StatusNoContent {
		t.Errorf("dismiss: %d %s", rec.Code, rec.Body)
	}

	// Once the roles have ended she is listed among former employees alone, with the role she held.
	if _, err := pool.Exec(ctx, `UPDATE employee_roles SET ends_on = '2026-03-31' WHERE employee_id = $1`,
		e.Id.String()); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]int{"": 0, "?former=false": 0, "?former=true": 1,
		"?former=true&role_id=" + clerk: 1, "?former=true&role_id=" + staffOrgID: 0} {
		var list []api.Employee
		rec := do(http.MethodGet, query, "")
		if err := json.NewDecoder(rec.Body).Decode(&list); err != nil || rec.Code != http.StatusOK || len(list) != want {
			t.Errorf("the list%s: %d %+v %v, want %d", query, rec.Code, list, err, want)
			continue
		}
		if want == 1 && (!list[0].Former || len(list[0].Roles) != 1 || list[0].Roles[0].Name != "Clerk" ||
			list[0].Roles[0].EndsOn == nil || list[0].Roles[0].EndsOn.String() != "2026-03-31") {
			t.Errorf("the list%s: %+v, want Anna K. with the role she held", query, list[0])
		}
	}
}
