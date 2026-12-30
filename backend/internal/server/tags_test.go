package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The organisation's list of tags, the discounts_and_tags feature (#1112). costsFixture seeds the
// platform Administrator, who holds org.settings.* through its platform role, and an organisation.
func TestTagsOverHTTP(t *testing.T) {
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
				{http.MethodGet, "/tags", ""},
				{http.MethodPost, "/tags", `{"name":"Staff"}`},
				{http.MethodPut, "/tags/" + costsOrgID, `{"name":"Staff","hidden":false}`},
				{http.MethodDelete, "/tags/" + costsOrgID, ""},
			} {
				if rec := do(c.method, c.target, c.body); rec.Code != http.StatusNotFound {
					t.Errorf("off: %s %s = %d, want 404", c.method, c.target, rec.Code)
				}
			}
			continue
		}

		rec := do(http.MethodPost, "/tags", `{"name":" Instagram "}`)
		var insta map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &insta); err != nil || rec.Code != http.StatusCreated ||
			insta["name"] != "Instagram" || insta["hidden"] != false || insta["used"] != false {
			t.Fatalf("add: %d %s", rec.Code, rec.Body)
		}
		id := insta["id"].(string)
		if rec := do(http.MethodPost, "/tags", `{"name":""}`); rec.Code != http.StatusBadRequest || code(rec) != "tag_name" {
			t.Errorf("no name: %d %s", rec.Code, rec.Body)
		}
		if rec := do(http.MethodPost, "/tags", `{"name":"instagram"}`); rec.Code != http.StatusConflict ||
			code(rec) != "tag_name_taken" {
			t.Errorf("a name taken: %d %s", rec.Code, rec.Body)
		}
		if rec := do(http.MethodPut, "/tags/"+id, `{"name":"Insta"}`); rec.Code != http.StatusBadRequest ||
			code(rec) != "invalid_request" {
			t.Errorf("a change without hidden: %d %s", rec.Code, rec.Body)
		}
		rec = do(http.MethodPut, "/tags/"+id, `{"name":"Insta","hidden":true}`)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"Insta"`) ||
			!strings.Contains(rec.Body.String(), `"hidden":true`) {
			t.Errorf("a change: %d %s", rec.Code, rec.Body)
		}
		rec = do(http.MethodGet, "/tags", "")
		var list []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list) != 1 {
			t.Errorf("the list: %d %s", rec.Code, rec.Body)
		}
		if rec := do(http.MethodDelete, "/tags/"+id, ""); rec.Code != http.StatusNoContent {
			t.Errorf("deleting an unused one: %d %s", rec.Code, rec.Body)
		}
		if rec := do(http.MethodDelete, "/tags/"+id, ""); rec.Code != http.StatusNotFound {
			t.Errorf("deleting it again: %d %s", rec.Code, rec.Body)
		}
	}
}
