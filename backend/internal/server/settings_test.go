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

const settingsOrgID = "00000000-0000-0000-0000-0000000000d1"

func TestSettingsAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	base := "/v1/orgs/" + settingsOrgID
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, base+"/settings", nil),
		httptest.NewRequest(http.MethodPut, base+"/name", strings.NewReader(`{"name":"Tea"}`)),
		httptest.NewRequest(http.MethodPost, base+"/vacation-norms",
			strings.NewReader(`{"days_per_year":28,"starts_on":"2030-01-01"}`)),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestSettingsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	// The platform Administrator holds org.settings.* through its platform role.
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + settingsOrgID + `', 'Coffee', now(), now())`,
		`INSERT INTO vacation_norms (id, org_id, days_per_year, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + settingsOrgID + `', 24, '2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return now }}).WithSettings(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+settingsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	if rec := do(http.MethodPut, "/name", `{"name":"  "}`); rec.Code != http.StatusBadRequest {
		t.Errorf("an empty name: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodPut, "/name", `{"name":"Coffee on Mira"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/vacation-norms", `{"days_per_year":28,"starts_on":"2026-12-12"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a norm from yesterday: %d, want 400", rec.Code)
	}
	rec := do(http.MethodPost, "/vacation-norms", `{"days_per_year":28,"starts_on":"2026-12-13"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("a norm from today: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/vacation-norms", `{"days_per_year":30,"starts_on":"2026-12-13"}`); rec.Code != http.StatusConflict {
		t.Errorf("a second norm from today: %d, want 409", rec.Code)
	}
	// A norm from a later day is replaced by a second one from that day.
	if rec := do(http.MethodPost, "/vacation-norms", `{"days_per_year":30,"starts_on":"2027-01-01"}`); rec.Code != http.StatusCreated {
		t.Fatalf("a norm from a later day: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/vacation-norms", `{"days_per_year":31,"starts_on":"2027-01-01"}`); rec.Code != http.StatusCreated {
		t.Errorf("a second norm from a later day: %d, want 201", rec.Code)
	}

	rec = do(http.MethodGet, "/settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	var got api.OrganisationSettings
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Name != "Coffee on Mira" || got.VacationNorm == nil || got.VacationNorm.DaysPerYear != 28 ||
		got.VacationNorm.StartsOn.Format(time.DateOnly) != "2026-12-13" || len(got.VacationNorms) != 3 || got.VacationNorms[0].DaysPerYear != 31 {
		t.Errorf("settings = %+v", got)
	}
}

func TestPayTaxListsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + settingsOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	orgs := &Orgs{Pool: pool, Tokens: signer, Now: func() time.Time { return now }}
	off := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithSettings(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithSettings().WithPayTaxes(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+settingsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	const list = `{"rates":[{"name":"Income tax","kind":"withheld","percent":"13"},
		{"name":"Social fund","kind":"withheld","percent":"1"},
		{"name":"Social fund","kind":"on_top","percent":"34"},
		{"name":"Accident insurance","kind":"on_top","percent":"0.6"}]}`

	// While pay_taxes is off the settings answer as before and the lists are not served.
	if rec := do(off, http.MethodPut, "/pay-tax-lists/2026-12", list); rec.Code != http.StatusNotFound {
		t.Errorf("save while off: %d, want 404", rec.Code)
	}
	if rec := do(off, http.MethodDelete, "/pay-tax-lists/2026-12", ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete while off: %d, want 404", rec.Code)
	}
	rec := do(off, http.MethodGet, "/settings", "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "pay_tax") {
		t.Errorf("settings while off: %d %s, want no lists", rec.Code, rec.Body)
	}

	if rec := do(on, http.MethodPut, "/pay-tax-lists/2026-13", list); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), `"month_format"`) {
		t.Errorf("a malformed month: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPut, "/pay-tax-lists/2026-12", `{"rates":[]}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), `"pay_tax_list_empty"`) {
		t.Errorf("an empty list: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPut, "/pay-tax-lists/2026-12", list)
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	var saved api.PayTaxList
	if err := json.NewDecoder(rec.Body).Decode(&saved); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if saved.Month != "2026-12" || len(saved.Rates) != 4 || saved.Rates[3].Percent != "0.60" ||
		saved.Rates[2].Kind != api.OnTop {
		t.Errorf("saved = %+v", saved)
	}
	if rec := do(on, http.MethodPut, "/pay-tax-lists/2027-01",
		`{"rates":[{"name":"Flat tax","kind":"on_top","percent":"20"}]}`); rec.Code != http.StatusOK {
		t.Fatalf("save a future month: %d %s", rec.Code, rec.Body)
	}

	rec = do(on, http.MethodGet, "/settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	var got api.OrganisationSettings
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.PayTaxLists == nil || len(*got.PayTaxLists) != 2 || (*got.PayTaxLists)[0].Month != "2027-01" ||
		got.PayTaxList == nil || got.PayTaxList.Month != "2026-12" || len(got.PayTaxList.Rates) != 4 {
		t.Errorf("settings = %+v", got)
	}

	if rec := do(on, http.MethodDelete, "/pay-tax-lists/2026-12", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodDelete, "/pay-tax-lists/2026-12", ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete again: %d, want 404", rec.Code)
	}
	rec = do(on, http.MethodGet, "/settings", "")
	got = api.OrganisationSettings{}
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.PayTaxLists == nil || len(*got.PayTaxLists) != 1 || got.PayTaxList != nil {
		t.Errorf("after delete = %+v, want one future list and none in force", got)
	}
}

// The tax and the card fee in the settings (#1315): 404 and absent while month_economics is off.
func TestTheTaxAndTheCardFeeOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + settingsOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	orgs := &Orgs{Pool: pool, Tokens: signer, Now: func() time.Time { return now }}
	off := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithSettings(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithSettings().WithMonthEconomics(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+settingsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	for _, target := range []string{"/taxes/2026-12", "/card-fees/2026-12"} {
		for _, method := range []string{http.MethodPut, http.MethodDelete} {
			if rec := do(off, method, target, `{"base":"revenue","rate":"5"}`); rec.Code != http.StatusNotFound {
				t.Errorf("%s %s while off: %d, want 404", method, target, rec.Code)
			}
		}
	}
	if rec := do(off, http.MethodGet, "/settings", ""); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), "taxes") || strings.Contains(rec.Body.String(), "card_fee") {
		t.Errorf("settings while off: %d %s", rec.Code, rec.Body)
	}

	for _, c := range []struct{ target, body, code string }{
		{"/taxes/2026-13", `{"base":"revenue","rate":"5"}`, "month_format"},
		{"/taxes/2026-12", `{"base":"turnover","rate":"5"}`, "tax_base"},
		{"/taxes/2026-12", `{"base":"profit","rate":"100.5"}`, "tax_rate"},
		{"/card-fees/2026-12", `{"rate":"1.555"}`, "tax_rate"},
	} {
		if rec := do(on, http.MethodPut, c.target, c.body); rec.Code != http.StatusBadRequest ||
			!strings.Contains(rec.Body.String(), `"`+c.code+`"`) {
			t.Errorf("%s %s: %d %s, want %s", c.target, c.body, rec.Code, rec.Body, c.code)
		}
	}
	for _, c := range []struct{ target, body string }{
		{"/taxes/2026-01", `{"base":"revenue","rate":"5"}`},
		{"/taxes/2027-01", `{"base":"profit","rate":"20"}`},
		{"/card-fees/2026-11", `{"rate":"1.5"}`},
	} {
		if rec := do(on, http.MethodPut, c.target, c.body); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", c.target, rec.Code, rec.Body)
		}
	}
	read := func() api.OrganisationSettings {
		t.Helper()
		var got api.OrganisationSettings
		rec := do(on, http.MethodGet, "/settings", "")
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("settings: %d %v", rec.Code, err)
		}
		return got
	}
	got := read()
	if got.Taxes == nil || len(*got.Taxes) != 2 || (*got.Taxes)[0].Month != "2027-01" || got.Tax == nil ||
		got.Tax.Month != "2026-01" || got.Tax.Base != "revenue" || got.Tax.Rate != "5.00" || got.CardFees == nil ||
		len(*got.CardFees) != 1 || got.CardFee == nil || got.CardFee.Rate != "1.50" {
		t.Errorf("settings = %+v", got)
	}
	for _, target := range []string{"/taxes/2026-01", "/card-fees/2026-11"} {
		if rec := do(on, http.MethodDelete, target, ""); rec.Code != http.StatusNoContent {
			t.Errorf("delete %s: %d %s", target, rec.Code, rec.Body)
		}
		if rec := do(on, http.MethodDelete, target, ""); rec.Code != http.StatusNotFound {
			t.Errorf("delete %s again: %d, want 404", target, rec.Code)
		}
	}
	if got := read(); got.Tax != nil || len(*got.Taxes) != 1 || got.CardFee != nil || len(*got.CardFees) != 0 {
		t.Errorf("after delete = %+v", got)
	}
}
