package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

const costsOrgID = "00000000-0000-0000-0000-0000000000f1"

// costsFixture seeds the platform Administrator, who holds every org.* and point.* right through
// its platform role, and the organisation; it returns the Administrator's bearer token.
func costsFixture(t *testing.T) (*pgxpool.Pool, *token.Signer, string) {
	t.Helper()
	pool := dbtest.New(t)
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + costsOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	return pool, signer, bearer
}

func TestCostCategoriesAnswer404WhileOff(t *testing.T) {
	// Someone who would read and write the categories, so only the flag answers 404.
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles(), web)
	base := "/v1/orgs/" + costsOrgID + "/cost-categories"
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, base, nil),
		httptest.NewRequest(http.MethodPost, base, strings.NewReader(`{"name":"Rent"}`)),
		httptest.NewRequest(http.MethodPut, base+"/00000000-0000-0000-0000-000000000001",
			strings.NewReader(`{"name":"Rent","hidden":false}`)),
		httptest.NewRequest(http.MethodDelete, base+"/00000000-0000-0000-0000-000000000001", nil),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
	if n, err := pool.Exec(context.Background(), `SELECT 1 FROM cost_categories`); err != nil || n.RowsAffected() != 0 {
		t.Errorf("a category was written while the feature is off: %v", err)
	}
}

func TestCostCategoriesOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/cost-categories"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	code := func(rec *httptest.ResponseRecorder) string {
		var e struct{ Code string }
		_ = json.NewDecoder(rec.Body).Decode(&e)
		return e.Code
	}

	rec := do(http.MethodGet, "", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("list of a new organisation: %d %s, want 200 []", rec.Code, rec.Body)
	}
	rec = do(http.MethodPost, "", `{"name":"Rent"}`)
	var rent api.CostCategory
	if err := json.NewDecoder(rec.Body).Decode(&rent); err != nil || rec.Code != http.StatusCreated ||
		rent.Name != "Rent" || rent.Hidden || rent.Costs != 0 {
		t.Fatalf("create: %d %+v %v", rec.Code, rent, err)
	}
	if rec := do(http.MethodPost, "", `{"name":"rent"}`); rec.Code != http.StatusConflict ||
		code(rec) != string(api.ErrorCodeCostCategoryNameTaken) {
		t.Errorf("a name taken: %d, want 409 %s", rec.Code, api.ErrorCodeCostCategoryNameTaken)
	}
	if rec := do(http.MethodPost, "", `{"name":" "}`); rec.Code != http.StatusBadRequest ||
		code(rec) != string(api.ErrorCodeCostCategoryName) {
		t.Errorf("no name: %d, want 400 %s", rec.Code, api.ErrorCodeCostCategoryName)
	}
	if rec := do(http.MethodPut, "/"+rent.Id.String(), `{"name":"Lease"}`); rec.Code != http.StatusBadRequest ||
		code(rec) != string(api.ErrorCodeInvalidRequest) {
		t.Errorf("a change without hidden: %d, want 400 %s", rec.Code, api.ErrorCodeInvalidRequest)
	}
	rec = do(http.MethodPut, "/"+rent.Id.String(), `{"name":"Lease","hidden":true}`)
	var changed api.CostCategory
	if err := json.NewDecoder(rec.Body).Decode(&changed); err != nil || rec.Code != http.StatusOK ||
		changed.Name != "Lease" || !changed.Hidden {
		t.Errorf("change: %d %+v %v", rec.Code, changed, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO costs (id, org_id, category_id, name, kind, amount, starts_on,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'Rent', 'one_off', 100, '2026-12-01', now(), now())`,
		costsOrgID, rent.Id.String()); err != nil {
		t.Fatal(err)
	}
	if rec := do(http.MethodDelete, "/"+rent.Id.String(), ""); rec.Code != http.StatusConflict ||
		code(rec) != string(api.ErrorCodeCostCategoryHasCosts) {
		t.Errorf("delete with a cost: %d, want 409 %s", rec.Code, api.ErrorCodeCostCategoryHasCosts)
	}
	rec = do(http.MethodPost, "", `{"name":"Spare"}`)
	var spare api.CostCategory
	if err := json.NewDecoder(rec.Body).Decode(&spare); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %v", rec.Code, err)
	}
	if rec := do(http.MethodDelete, "/"+spare.Id.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete with no costs: %d, want 204", rec.Code)
	}
	if rec := do(http.MethodPut, "/"+spare.Id.String(), `{"name":"Spare","hidden":false}`); rec.Code != http.StatusNotFound {
		t.Errorf("change a deleted one: %d, want 404", rec.Code)
	}
	rec = do(http.MethodGet, "", "")
	var list []api.CostCategory
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil || rec.Code != http.StatusOK ||
		len(list) != 1 || list[0].Name != "Lease" || !list[0].Hidden || list[0].Costs != 1 {
		t.Errorf("list: %d %+v %v", rec.Code, list, err)
	}
}
