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
		httptest.NewRequest(http.MethodDelete, base+"/00000000-0000-0000-0000-000000000001", nil),
		httptest.NewRequest(http.MethodGet, "/v1/orgs/"+rolesOrgID+"/rights", nil),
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

func TestRightsCatalogueAndRemovingOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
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
		r := httptest.NewRequest(method, "/v1/orgs/"+rolesOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	rec := do(http.MethodGet, "/rights", "")
	var features []api.RightsFeature
	if err := json.NewDecoder(rec.Body).Decode(&features); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("catalogue: %d %v", rec.Code, err)
	}
	levels := map[api.RightsFeatureLevel]int{}
	for _, f := range features {
		levels[f.Level]++
		if strings.HasPrefix(f.Rights[0], "platform.") {
			t.Errorf("a platform feature is offered: %+v", f)
		}
	}
	if levels[api.RightsFeatureLevelOrg] != 7 || levels[api.RightsFeatureLevelPoint] != 3 ||
		features[0].Level != api.RightsFeatureLevelOrg {
		t.Errorf("features = %+v, want 7 organisation features, then 3 point features", features)
	}
	for _, f := range features {
		if f.Feature == "costs" || f.Feature == "claude" || f.Feature == "catalog" || f.Feature == "prices" ||
			f.Feature == "stock" || f.Feature == "inventory" || f.Feature == "purchasing" || f.Feature == "sales" {
			t.Errorf("%s is offered while its flag is off: %+v", f.Feature, f)
		}
	}

	rec = do(http.MethodPost, "/roles", `{"name":"Barista","level":"point","rights":["point.shifts.view"]}`)
	var created api.Role
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %v", rec.Code, err)
	}
	rec = do(http.MethodDelete, "/roles/"+created.Id.String(), "")
	var removal api.RoleRemoval
	if err := json.NewDecoder(rec.Body).Decode(&removal); err != nil || rec.Code != http.StatusOK ||
		removal.Outcome != api.Deleted {
		t.Errorf("remove a role never held: %d %+v %v, want deleted", rec.Code, removal, err)
	}
	if rec := do(http.MethodDelete, "/roles/"+created.Id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("remove it again: %d, want 404", rec.Code)
	}
}

func TestBothPaysAnswer422WithPayOneWay(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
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
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles().WithStaff().
		WithPayOneWay(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rolesURL := "/v1/orgs/" + rolesOrgID + "/roles"
	if rec := do(http.MethodPost, rolesURL, `{"name":"Both","level":"org","rights":[],"default_salary":"1000",`+
		`"default_hourly_rate":"10"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("creating with both: %d %s, want 422", rec.Code, rec.Body)
	}
	rec := do(http.MethodPost, rolesURL, `{"name":"Salaried","level":"org","rights":[],"default_salary":"1000"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("creating with a salary alone: %d %s", rec.Code, rec.Body)
	}
	var created api.Role
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	roleID := created.Id.String()

	// Changing a role, giving and changing an employee's role answer 422 for both pays as well.
	const someone = "00000000-0000-0000-0000-000000000001"
	staffBase := "/v1/orgs/" + rolesOrgID + "/staff/" + someone + "/roles"
	for _, c := range []struct{ method, target, body string }{
		{http.MethodPut, "/v1/orgs/" + rolesOrgID + "/roles/" + roleID,
			`{"name":"Both","rights":[],"default_salary":"900","default_hourly_rate":"9"}`},
		{http.MethodPost, staffBase, `{"role_id":"` + roleID + `","starts_on":"2026-03-01",` +
			`"pay":{"salary":"1000","hourly_rate":"10"}}`},
		{http.MethodPost, staffBase + "/" + someone + "/changes",
			`{"from":"2026-12-01","pay":{"salary":"1000","hourly_rate":"10"}}`},
	} {
		if rec := do(c.method, c.target, c.body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s %s: %d %s, want 422", c.method, c.target, rec.Code, rec.Body)
		}
	}
}

func TestARatePerShift(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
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
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles().WithStaff().
		WithPayOneWay(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rolesURL := "/v1/orgs/" + rolesOrgID + "/roles"
	if rec := do(http.MethodPost, rolesURL, `{"name":"Both","level":"point","rights":[],"default_hourly_rate":"10",`+
		`"default_shift_rate":"60"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("an hourly rate and a rate per shift: %d %s, want 422", rec.Code, rec.Body)
	}
	rec := do(http.MethodPost, rolesURL, `{"name":"Runner","level":"point","rights":[],"default_shift_rate":"60"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("a rate per shift alone: %d %s", rec.Code, rec.Body)
	}
	var created api.Role
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.DefaultShiftRate == nil || *created.DefaultShiftRate != "60.00" {
		t.Errorf("default rate per shift %v, want 60.00", created.DefaultShiftRate)
	}

	const someone = "00000000-0000-0000-0000-000000000001"
	staffBase := "/v1/orgs/" + rolesOrgID + "/staff/" + someone + "/roles"
	for _, c := range []struct{ method, target, body string }{
		{http.MethodPost, staffBase, `{"role_id":"` + created.Id.String() + `","starts_on":"2026-03-01",` +
			`"pay":{"salary":"1000","shift_rate":"60"}}`},
		{http.MethodPost, staffBase + "/" + someone + "/changes",
			`{"from":"2026-12-01","pay":{"hourly_rate":"10","shift_rate":"60"}}`},
	} {
		if rec := do(c.method, c.target, c.body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s %s: %d %s, want 422", c.method, c.target, rec.Code, rec.Body)
		}
	}
}

func TestCostsOfferedWithTheFlag(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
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
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles().WithCosts(), web)
	r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+rolesOrgID+"/rights", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	var features []api.RightsFeature
	if err := json.NewDecoder(rec.Body).Decode(&features); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("catalogue: %d %v", rec.Code, err)
	}
	got := map[api.RightsFeatureLevel][]string{}
	for _, f := range features {
		if f.Feature == "costs" {
			got[f.Level] = f.Rights
		}
	}
	if strings.Join(got[api.RightsFeatureLevelOrg], ",") != "org.costs.view,org.costs.edit" ||
		strings.Join(got[api.RightsFeatureLevelPoint], ",") != "point.costs.view,point.costs.edit" {
		t.Errorf("costs offered = %v, want view and edit at the organisation and at a point", got)
	}
}

func TestClaudeOfferedWithTheFlag(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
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
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles().WithClaude(), web)
	r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+rolesOrgID+"/rights", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	var features []api.RightsFeature
	if err := json.NewDecoder(rec.Body).Decode(&features); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("catalogue: %d %v", rec.Code, err)
	}
	got := map[api.RightsFeatureLevel][]string{}
	for _, f := range features {
		if f.Feature == "claude" {
			got[f.Level] = f.Rights
		}
	}
	if strings.Join(got[api.RightsFeatureLevelOrg], ",") != "org.claude.view" ||
		strings.Join(got[api.RightsFeatureLevelPoint], ",") != "point.claude.view" {
		t.Errorf("claude offered = %v, want view only at the organisation and at a point", got)
	}
}

func TestCatalogAndPricesOfferedWithTheFlag(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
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
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles().WithCatalogue(), web)
	r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+rolesOrgID+"/rights", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	var features []api.RightsFeature
	if err := json.NewDecoder(rec.Body).Decode(&features); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("catalogue: %d %v", rec.Code, err)
	}
	got := map[string]string{}
	for _, f := range features {
		if f.Feature == "catalog" || f.Feature == "prices" {
			got[f.Feature+"@"+string(f.Level)] = strings.Join(f.Rights, ",")
		}
	}
	want := map[string]string{"catalog@org": "org.catalog.view,org.catalog.edit",
		"prices@point": "point.prices.view,point.prices.edit"}
	if len(got) != len(want) || got["catalog@org"] != want["catalog@org"] || got["prices@point"] != want["prices@point"] {
		t.Errorf("catalog and prices offered = %v, want %v", got, want)
	}
}
