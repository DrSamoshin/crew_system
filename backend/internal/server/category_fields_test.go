package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The endpoints of the card of a category (#1332), the category_fields feature.

func TestCategoryFieldsAnswer404WhileOff(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue(), web)
	base := "/v1/orgs/" + costsOrgID
	const id = "/00000000-0000-0000-0000-000000000001"
	for _, c := range [][3]string{
		{http.MethodGet, "/product-categories" + id, ""},
		{http.MethodGet, "/product-categories" + id + "/fields", ""},
		{http.MethodPut, "/product-categories" + id + "/fields", `{"field_ids":[]}`},
		{http.MethodPut, "/product-categories" + id + "/fields" + id, ""},
		{http.MethodDelete, "/product-categories" + id + "/fields" + id, ""},
		{http.MethodGet, "/product-fields", ""},
		{http.MethodPost, "/product-fields", `{"name":"Country","kind":"many"}`},
		{http.MethodGet, "/product-fields" + id, ""},
		{http.MethodPut, "/product-fields" + id, `{"name":"Country"}`},
		{http.MethodDelete, "/product-fields" + id, ""},
		{http.MethodPost, "/product-fields" + id + "/options", `{"name":"Brazil"}`},
		{http.MethodPut, "/product-fields" + id + "/options" + id, `{"name":"Brazil"}`},
		{http.MethodDelete, "/product-fields" + id + "/options" + id, ""},
	} {
		r := httptest.NewRequest(c[0], base+c[1], strings.NewReader(c[2]))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", c[0], c[1], rec.Code)
		}
	}
}

func TestCategoryFieldsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue().WithPackContents().
		WithCategoryFields(), web)
	do := func(method, target, body string, status int, into any) string {
		t.Helper()
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != status {
			t.Errorf("%s %s %s = %d %s, want %d", method, target, body, rec.Code, rec.Body, status)
		}
		if into != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
				t.Fatalf("%s %s: %v in %s", method, target, err, rec.Body)
			}
		}
		return rec.Body.String()
	}
	type row struct {
		ID string `json:"id"`
	}
	var beans, country, height row
	do(http.MethodPost, "/product-categories", `{"name":"Beans"}`, http.StatusCreated, &beans)
	do(http.MethodPost, "/products", `{"name":"Huila","category_id":"`+beans.ID+`","base_unit":"pcs","ingredient":true,
		"product":true,"content_quantity":"250","content_unit":"g"}`, http.StatusCreated, nil)
	do(http.MethodPost, "/product-fields", `{"name":"Country","kind":"many","category_id":"`+beans.ID+`"}`,
		http.StatusCreated, &country)
	do(http.MethodPost, "/product-fields", `{"name":"Grown at","kind":"number","unit":"m","category_id":"`+beans.ID+`"}`,
		http.StatusCreated, &height)

	var refusal struct {
		Code   string         `json:"code"`
		Params map[string]any `json:"params"`
	}
	refused := func(method, target, body string, status int, code string) {
		t.Helper()
		refusal.Params = nil
		do(method, target, body, status, &refusal)
		if refusal.Code != code {
			t.Errorf("%s %s %s: code %s, want %s", method, target, body, refusal.Code, code)
		}
	}
	refused(http.MethodPost, "/product-fields", `{"name":"country","kind":"one","category_id":"`+beans.ID+`"}`,
		http.StatusConflict, "product_field_name_taken")
	refused(http.MethodPost, "/product-fields", `{"name":"Taste","kind":"text","category_id":"`+beans.ID+`"}`,
		http.StatusBadRequest, "product_field_kind")
	refused(http.MethodPost, "/product-fields", `{`, http.StatusBadRequest, "invalid_request")

	options := "/product-fields/" + country.ID + "/options"
	var detail struct {
		Field struct {
			Name       string `json:"name"`
			Categories []row  `json:"categories"`
			Products   int    `json:"products"`
		} `json:"field"`
		Options []row `json:"options"`
	}
	do(http.MethodPost, options, `{"name":"Brazil"}`, http.StatusCreated, nil)
	do(http.MethodPost, options, `{"name":"Colombia"}`, http.StatusCreated, &detail)
	if len(detail.Options) != 2 || len(detail.Field.Categories) != 1 {
		t.Fatalf("the field = %+v", detail)
	}
	colombia := options + "/" + detail.Options[1].ID
	refused(http.MethodPut, colombia, `{"name":"BRAZIL"}`, http.StatusConflict, "product_field_option_exists")
	if refusal.Params["name"] != "Brazil" || refusal.Params["products"] != float64(0) {
		t.Errorf("params = %v", refusal.Params)
	}
	do(http.MethodPut, colombia, `{"name":"BRAZIL","merge":true}`, http.StatusOK, &detail)
	if len(detail.Options) != 1 {
		t.Errorf("after merging = %+v", detail)
	}
	refused(http.MethodPost, "/product-fields/"+height.ID+"/options", `{"name":"high"}`, http.StatusConflict,
		"product_field_number")

	fields := "/product-categories/" + beans.ID + "/fields"
	do(http.MethodPut, fields, `{"field_ids":["`+height.ID+`","`+country.ID+`"]}`, http.StatusNoContent, nil)
	refused(http.MethodPut, fields, `{"field_ids":[]}`, http.StatusConflict, "category_fields_order")
	card := do(http.MethodGet, "/product-categories/"+beans.ID, "", http.StatusOK, nil)
	for _, want := range []string{`"content_quantity":"250.0000"`, `"on_hand":"0"`, `"also_in":[]`, `"options":["Brazil"]`,
		`"fields":[]`} {
		if !strings.Contains(card, want) {
			t.Errorf("the card has no %s: %s", want, card)
		}
	}
	if strings.Index(card, "Grown at") > strings.Index(card, "Country") {
		t.Errorf("the order is not kept: %s", card)
	}
	do(http.MethodPut, "/product-fields/"+country.ID, `{"name":"Origin"}`, http.StatusOK, &detail)
	if detail.Field.Name != "Origin" {
		t.Errorf("renamed = %+v", detail)
	}
	do(http.MethodDelete, fields+"/"+country.ID, "", http.StatusNoContent, nil)
	var list []row
	do(http.MethodGet, "/product-fields", "", http.StatusOK, &list)
	if len(list) != 2 {
		t.Errorf("fields = %+v, want the one taken off among them", list)
	}
	do(http.MethodPut, fields+"/"+country.ID, "", http.StatusNoContent, nil)
	do(http.MethodDelete, "/product-fields/"+country.ID, "", http.StatusNoContent, nil)
	do(http.MethodGet, "/product-fields/"+country.ID, "", http.StatusNotFound, nil)
}

// The fields of a card go with it (#1333), and without the feature nothing of them is read or answered.
func TestTheFieldsOfACardOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	server := func(on bool) http.Handler {
		s := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue()
		if on {
			s = s.WithCategoryFields()
		}
		return Handler(s, web)
	}
	do := func(h http.Handler, method, target, body string, status int, into any) string {
		t.Helper()
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != status {
			t.Fatalf("%s %s %s = %d %s, want %d", method, target, body, rec.Code, rec.Body, status)
		}
		if into != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Body.String()
	}
	type row struct {
		ID string `json:"id"`
	}
	on, off := server(true), server(false)
	var beans, country, height, product row
	do(on, http.MethodPost, "/product-categories", `{"name":"Beans"}`, http.StatusCreated, &beans)
	do(on, http.MethodPost, "/product-fields", `{"name":"Country","kind":"many","category_id":"`+beans.ID+`"}`,
		http.StatusCreated, &country)
	do(on, http.MethodPost, "/product-fields", `{"name":"Grown at","kind":"number","unit":"m","category_id":"`+beans.ID+`"}`,
		http.StatusCreated, &height)
	draft := func(name, fields string) string {
		return `{"name":"` + name + `","category_id":"` + beans.ID +
			`","base_unit":"pcs","ingredient":true,"product":false,"hidden":false,"fields":[` + fields + `]}`
	}
	do(on, http.MethodPost, "/products", draft("Huila", `{"field_id":"`+country.ID+`","new_values":["Colombia"]},
		{"field_id":"`+height.ID+`","number":"1900"}`), http.StatusCreated, &product)
	card := do(on, http.MethodGet, "/products/"+product.ID, "", http.StatusOK, nil)
	for _, want := range []string{`"name":"Colombia"`, `"number":"1900.0000"`, `"unit":"m"`, `"in_category":true`} {
		if !strings.Contains(card, want) {
			t.Errorf("the card has no %s: %s", want, card)
		}
	}
	form := do(on, http.MethodGet, "/product-categories/"+beans.ID+"/fields", "", http.StatusOK, nil)
	if !strings.Contains(form, `"name":"Colombia"`) || !strings.Contains(form, `"options":[]`) {
		t.Errorf("the form asks %s", form)
	}
	refused := func(entry string, status int, code string) {
		t.Helper()
		if got := do(on, http.MethodPut, "/products/"+product.ID, draft("Huila", entry), status, nil); !strings.Contains(got, `"`+code+`"`) {
			t.Errorf("%s: %s, want %s", entry, got, code)
		}
	}
	refused(`{"field_id":"`+height.ID+`","number":"-1"}`, http.StatusBadRequest, "product_field_value")
	refused(`{"field_id":"`+beans.ID+`","number":"1"}`, http.StatusConflict, "product_fields_changed")

	if got := do(off, http.MethodGet, "/products/"+product.ID, "", http.StatusOK, nil); strings.Contains(got, `"fields"`) {
		t.Errorf("without the feature the card has fields: %s", got)
	}
	do(off, http.MethodPut, "/products/"+product.ID, draft("Huila", `{"field_id":"`+country.ID+`"}`), http.StatusOK, nil)
	if got := do(on, http.MethodGet, "/products/"+product.ID, "", http.StatusOK, nil); !strings.Contains(got, "Colombia") {
		t.Errorf("without the feature a change emptied a field: %s", got)
	}
}

// The lists carry what they are searched and filtered by (#1334): the balances for whoever reads the point's
// stock, without catalog.view, and nothing without the feature.
func TestTheListsCarryTheFields(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	const barista, point = "00000000-0000-0000-0000-0000000000b7", "00000000-0000-0000-0000-0000000000c7"
	exec := func(q string) {
		t.Helper()
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ('` + point + `', '` + costsOrgID + `', 'Mira', 'UTC', '2026-01-01', now(), now())`)
	exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + barista + `', 'Mia', now(), now())`)
	exec(`WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', '` + costsOrgID + `', 'Barista', now(), now()) RETURNING id),
		rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), r.id, 'point.stock.view' FROM r),
		e AS (INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + costsOrgID + `', '` + barista + `', 'Mia', now(), now()) RETURNING id)
		INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), e.id, r.id, '2026-01-01', now(), now() FROM e, r`)
	mia, _ := signer.Issue(barista, time.Now())
	server := func(on bool) http.Handler {
		s := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue().WithStock()
		if on {
			s = s.WithCategoryFields()
		}
		return Handler(s, web)
	}
	on, off := server(true), server(false)
	do := func(h http.Handler, as, method, target, body string, status int, into any) string {
		t.Helper()
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+as)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != status {
			t.Fatalf("%s %s = %d %s, want %d", method, target, rec.Code, rec.Body, status)
		}
		if into != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Body.String()
	}
	type row struct {
		ID string `json:"id"`
	}
	var beans, country, product row
	do(on, bearer, http.MethodPost, "/product-categories", `{"name":"Beans"}`, http.StatusCreated, &beans)
	do(on, bearer, http.MethodPost, "/product-categories", `{"name":"Milk"}`, http.StatusCreated, nil)
	do(on, bearer, http.MethodPost, "/product-fields", `{"name":"Country","kind":"many","category_id":"`+beans.ID+`"}`,
		http.StatusCreated, &country)
	do(on, bearer, http.MethodPost, "/products", `{"name":"Huila","category_id":"`+beans.ID+`","base_unit":"pcs",
		"ingredient":true,"product":false,"fields":[{"field_id":"`+country.ID+`","new_values":["Colombia"]}]}`,
		http.StatusCreated, &product)
	balances := "/stock/points/" + point + "/balances"
	do(on, bearer, http.MethodPost, "/stock/points/"+point+"/supplies",
		`{"product_id":"`+product.ID+`","quantity":"10","unit":"pcs","total":"85"}`, http.StatusCreated, nil)

	type field struct {
		ID      string `json:"id"`
		FieldID string `json:"field_id"`
		Values  []row  `json:"values"`
		Options []row  `json:"options"`
	}
	type listed struct {
		Name       string   `json:"name"`
		CategoryID string   `json:"category_id"`
		Fields     *[]field `json:"fields"`
	}
	var products, categories []listed
	do(on, bearer, http.MethodGet, "/products", "", http.StatusOK, &products)
	do(on, bearer, http.MethodGet, "/product-categories", "", http.StatusOK, &categories)
	var stock struct {
		Products   []listed `json:"products"`
		Categories []listed `json:"categories"`
	}
	do(on, mia, http.MethodGet, "/product-categories", "", http.StatusNotFound, nil)
	do(on, mia, http.MethodGet, balances, "", http.StatusOK, &stock)
	if len(categories) != 2 || categories[1].Fields == nil || len(*categories[1].Fields) != 0 {
		t.Errorf("the categories = %+v, want Milk with no fields", categories)
	}
	if len(stock.Categories) != 1 {
		t.Fatalf("the categories of the balances = %+v, want those of the point", stock.Categories)
	}
	for what, c := range map[string]struct{ products, categories []listed }{
		"the catalogue": {products, categories}, "the balances": {stock.Products, stock.Categories}} {
		if len(c.products) != 1 || c.products[0].Fields == nil || len(*c.products[0].Fields) != 1 ||
			len((*c.products[0].Fields)[0].Values) != 1 || c.products[0].CategoryID != beans.ID {
			t.Fatalf("%s: the products = %+v", what, c.products)
		}
		has := (*c.products[0].Fields)[0]
		if c.categories[0].Fields == nil || len(*c.categories[0].Fields) != 1 {
			t.Fatalf("%s: the categories = %+v", what, c.categories)
		}
		asked := (*c.categories[0].Fields)[0]
		if has.FieldID != country.ID || asked.ID != country.ID || len(asked.Options) != 1 || asked.Options[0] != has.Values[0] {
			t.Errorf("%s: the product has %+v of %+v", what, has, asked)
		}
	}

	for _, target := range []string{"/products", "/product-categories", balances} {
		if got := do(off, bearer, http.MethodGet, target, "", http.StatusOK, nil); strings.Contains(got, `"fields"`) ||
			(target == balances && (strings.Contains(got, `"categories"`) || strings.Contains(got, `"category_id"`))) {
			t.Errorf("without the feature %s = %s", target, got)
		}
	}
}
