package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
