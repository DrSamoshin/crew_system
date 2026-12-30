package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The organisation's list of discounts, the discounts_and_tags feature (#1111). costsFixture seeds the
// platform Administrator, who holds org.settings.* through its platform role, and an organisation.
func TestDiscountsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	for _, on := range []bool{false, true} {
		srv := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer})
		if on {
			srv.WithDiscountsAndTags()
		}
		h := Handler(srv, web)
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
		if !on {
			for _, c := range []struct{ method, target, body string }{
				{http.MethodGet, "/discounts", ""},
				{http.MethodPost, "/discounts", `{"name":"Staff","kind":"percent","value":"20"}`},
				{http.MethodPut, "/discounts/" + costsOrgID, `{"name":"Staff","kind":"percent","value":"20","hidden":false}`},
				{http.MethodDelete, "/discounts/" + costsOrgID, ""},
			} {
				if rec := do(c.method, c.target, c.body); rec.Code != http.StatusNotFound {
					t.Errorf("off: %s %s = %d, want 404", c.method, c.target, rec.Code)
				}
			}
			continue
		}

		rec := do(http.MethodPost, "/discounts", `{"name":" Staff ","kind":"percent","value":"20"}`)
		var staff map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &staff); err != nil || rec.Code != http.StatusCreated ||
			staff["name"] != "Staff" || staff["kind"] != "percent" || staff["value"] != "20.00" ||
			staff["hidden"] != false || staff["used"] != false {
			t.Fatalf("add: %d %s", rec.Code, rec.Body)
		}
		id := staff["id"].(string)
		for _, c := range []struct{ what, body, code string }{
			{"no name", `{"name":"","kind":"amount","value":"5"}`, "discount_name"},
			{"above 100 per cent", `{"name":"Much","kind":"percent","value":"120"}`, "discount_value"},
			{"zero", `{"name":"None","kind":"amount","value":"0"}`, "discount_value"},
		} {
			if rec := do(http.MethodPost, "/discounts", c.body); rec.Code != http.StatusBadRequest || code(rec) != c.code {
				t.Errorf("%s: %d %s, want 400 %s", c.what, rec.Code, rec.Body, c.code)
			}
		}
		if rec := do(http.MethodPost, "/discounts", `{"name":"staff","kind":"amount","value":"5"}`); rec.Code !=
			http.StatusConflict || code(rec) != "discount_name_taken" {
			t.Errorf("a name taken: %d %s", rec.Code, rec.Body)
		}
		if rec := do(http.MethodPut, "/discounts/"+id, `{"name":"Staff","kind":"amount","value":"2.5"}`); rec.Code !=
			http.StatusBadRequest || code(rec) != "invalid_request" {
			t.Errorf("a change without hidden: %d %s", rec.Code, rec.Body)
		}
		rec = do(http.MethodPut, "/discounts/"+id, `{"name":"Staff","kind":"amount","value":"2.5","hidden":true}`)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"value":"2.50"`) ||
			!strings.Contains(rec.Body.String(), `"hidden":true`) {
			t.Errorf("a change: %d %s", rec.Code, rec.Body)
		}
		rec = do(http.MethodGet, "/discounts", "")
		var list []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list) != 1 ||
			list[0]["kind"] != "amount" {
			t.Errorf("the list: %d %s", rec.Code, rec.Body)
		}
		if rec := do(http.MethodDelete, "/discounts/"+id, ""); rec.Code != http.StatusNoContent {
			t.Errorf("deleting an unused one: %d %s", rec.Code, rec.Body)
		}
		if rec := do(http.MethodDelete, "/discounts/"+id, ""); rec.Code != http.StatusNotFound {
			t.Errorf("deleting it again: %d %s", rec.Code, rec.Body)
		}
	}
}
