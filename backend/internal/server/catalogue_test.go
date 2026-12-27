package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The product categories and products endpoints (#767). costsFixture seeds the platform
// Administrator, who holds the catalog rights (00018_catalog_rights.sql), and an organisation.

func TestCatalogueAnswers404WhileOff(t *testing.T) {
	// Someone who would read and write the catalogue, so only the flag answers 404.
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles(), web)
	base := "/v1/orgs/" + costsOrgID
	const id = "/00000000-0000-0000-0000-000000000001"
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, base+"/product-categories", nil),
		httptest.NewRequest(http.MethodPost, base+"/product-categories", strings.NewReader(`{"name":"Dairy"}`)),
		httptest.NewRequest(http.MethodPut, base+"/product-categories"+id, strings.NewReader(`{"name":"Dairy","hidden":false}`)),
		httptest.NewRequest(http.MethodDelete, base+"/product-categories"+id, nil),
		httptest.NewRequest(http.MethodGet, base+"/products", nil),
		httptest.NewRequest(http.MethodPost, base+"/products", strings.NewReader(`{"name":"Milk",
			"category_id":"00000000-0000-0000-0000-000000000001","base_unit":"ml","ingredient":true,"product":false}`)),
		httptest.NewRequest(http.MethodPut, base+"/products"+id, strings.NewReader(`{"name":"Milk",
			"category_id":"00000000-0000-0000-0000-000000000001","base_unit":"ml","ingredient":true,"product":false,
			"hidden":false}`)),
		httptest.NewRequest(http.MethodDelete, base+"/products"+id, nil),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM product_categories) +
		(SELECT count(*) FROM products)`).Scan(&n); err != nil || n != 0 {
		t.Errorf("the catalogue was written while the feature is off: %d %v", n, err)
	}
}

func TestCatalogueOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	code := func(rec *httptest.ResponseRecorder) string {
		var body struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return body.Code
	}

	rec := do(http.MethodPost, "/product-categories", `{"name":" Dairy "}`)
	var dairy struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Hidden   bool   `json:"hidden"`
		Products int    `json:"products"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &dairy); err != nil || rec.Code != http.StatusCreated ||
		dairy.Name != "Dairy" || dairy.Hidden {
		t.Fatalf("create a category: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/product-categories", `{"name":"DAIRY"}`); rec.Code != http.StatusConflict ||
		code(rec) != "product_category_name_taken" {
		t.Errorf("a name taken: %d %s", rec.Code, rec.Body)
	}

	rec = do(http.MethodPost, "/products", `{"name":"Milk","category_id":"`+dairy.ID+`","base_unit":"ml",
		"ingredient":true,"product":false}`)
	var milk map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &milk); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create a card: %d %s", rec.Code, rec.Body)
	}
	if milk["category_name"] != "Dairy" || milk["base_unit"] != "ml" || milk["ingredient"] != true ||
		milk["product"] != false || milk["hidden"] != false || milk["points_sold"] != float64(0) {
		t.Errorf("created = %v", milk)
	}
	if _, ok := milk["recipe_yield"]; ok {
		t.Errorf("a card with no recipe answers recipe_yield: %v", milk)
	}
	for _, c := range []struct{ body, code string }{
		{`{"name":"Cup","category_id":"` + dairy.ID + `","base_unit":"pcs","ingredient":false,"product":false}`, "product_marks"},
		{`{"name":"Cup","category_id":"` + dairy.ID + `","base_unit":"kg","ingredient":true,"product":false}`, "product_unit"},
		{`{"name":" ","category_id":"` + dairy.ID + `","base_unit":"pcs","ingredient":true,"product":false}`, "product_name"},
		{`{"name":"Cup","category_id":"` + dairy.ID + `","base_unit":"pcs","product":false}`, "invalid_request"},
	} {
		if rec := do(http.MethodPost, "/products", c.body); rec.Code != http.StatusBadRequest || code(rec) != c.code {
			t.Errorf("%s: %d %s, want 400 %s", c.body, rec.Code, rec.Body, c.code)
		}
	}
	if rec := do(http.MethodPost, "/products", `{"name":"milk","category_id":"`+dairy.ID+`","base_unit":"ml",
		"ingredient":true,"product":true}`); rec.Code != http.StatusConflict || code(rec) != "product_name_taken" {
		t.Errorf("a card's name taken: %d %s", rec.Code, rec.Body)
	}

	if rec := do(http.MethodGet, "/products?kind=products", ""); rec.Code != http.StatusOK ||
		strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("products only: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products?kind=everything", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown kind: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products?search="+strings.Repeat("a", 101), ""); rec.Code != http.StatusBadRequest {
		t.Errorf("a search of 101 characters: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPut, "/product-categories/"+dairy.ID, `{"name":"Dairy"}`); rec.Code != http.StatusBadRequest ||
		code(rec) != "invalid_request" {
		t.Errorf("a category's change without hidden: %d %s", rec.Code, rec.Body)
	}
	rec = do(http.MethodGet, "/products?search=MIL&kind=ingredients&category="+dairy.ID, "")
	var list []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list) != 1 ||
		list[0]["name"] != "Milk" {
		t.Errorf("search: %d %s", rec.Code, rec.Body)
	}

	id := milk["id"].(string)
	if rec := do(http.MethodPut, "/products/"+id, `{"name":"Milk","category_id":"`+dairy.ID+`",
		"base_unit":"ml","ingredient":true,"product":false}`); rec.Code != http.StatusBadRequest ||
		code(rec) != "invalid_request" {
		t.Errorf("a card's change without hidden: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPut, "/products/"+id, `{"name":"Whole milk","category_id":"`+dairy.ID+`",
		"base_unit":"ml","ingredient":true,"product":false,"hidden":true}`); rec.Code != http.StatusOK {
		t.Errorf("hide the card: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products", ""); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("a hidden card is listed by default: %s", rec.Body)
	}
	if rec := do(http.MethodGet, "/products?hidden=true", ""); !strings.Contains(rec.Body.String(), "Whole milk") {
		t.Errorf("a hidden card is not listed on request: %s", rec.Body)
	}
	if rec := do(http.MethodDelete, "/product-categories/"+dairy.ID, ""); rec.Code != http.StatusConflict ||
		code(rec) != "product_category_has_products" {
		t.Errorf("delete a category with a card: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodDelete, "/products/"+id, ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete a card used nowhere: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodDelete, "/product-categories/"+dairy.ID, ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete an empty category: %d %s", rec.Code, rec.Body)
	}
}
