package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// VAT over HTTP (#1319): 404 and absent while the vat feature is off; with it set from a month to come, and a sum dated
// from then is entered with a rate.
func TestVATOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	orgs := &Orgs{Pool: pool, Tokens: signer, Now: func() time.Time { return now }}
	server := func() *Server { return New(pinger{}, "abc").WithOrgs(orgs).WithSettings().WithCosts().WithEquipment() }
	off, on := Handler(server(), web), Handler(server().WithVAT(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	const paid = `{"pays":true,"rate":"21"}`
	for _, c := range [][2]string{{http.MethodGet, "/vat"}, {http.MethodPut, "/vat/2027-01"},
		{http.MethodDelete, "/vat/2027-01"}} {
		if rec := do(off, c[0], c[1], paid); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s while off: %d, want 404", c[0], c[1], rec.Code)
		}
	}
	if rec := do(off, http.MethodGet, "/settings", ""); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), "vat") {
		t.Errorf("settings while off: %d %s", rec.Code, rec.Body)
	}

	for _, c := range []struct {
		method, target, body, code string
		status                     int
	}{
		{http.MethodPut, "/vat/2027-13", paid, "month_format", http.StatusBadRequest},
		{http.MethodPut, "/vat/2027-01", `{"rate":"21"}`, "invalid_request", http.StatusBadRequest},
		{http.MethodPut, "/vat/2027-01", `{"pays":true,"rate":"101"}`, "tax_rate", http.StatusBadRequest},
		{http.MethodPut, "/vat/2027-01", `{"pays":true}`, "tax_rate", http.StatusBadRequest},
		{http.MethodPut, "/vat/2026-12", paid, "vat_month", http.StatusConflict},
	} {
		if rec := do(on, c.method, c.target, c.body); rec.Code != c.status ||
			!strings.Contains(rec.Body.String(), `"`+c.code+`"`) {
			t.Errorf("%s %s: %d %s, want %s", c.target, c.body, rec.Code, rec.Body, c.code)
		}
	}
	for target, body := range map[string]string{"/vat/2027-01": paid, "/vat/2027-06": `{"pays":false}`} {
		if rec := do(on, http.MethodPut, target, body); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", target, rec.Code, rec.Body)
		}
	}
	var settings api.OrganisationSettings
	if err := json.NewDecoder(do(on, http.MethodGet, "/settings", "").Body).Decode(&settings); err != nil ||
		settings.Vat != nil || settings.VatChanges == nil || len(*settings.VatChanges) != 2 ||
		(*settings.VatChanges)[1].Rate != "21.00" || (*settings.VatChanges)[0].Pays {
		t.Errorf("settings = %+v %v", settings, err)
	}
	var list []api.Vat
	if err := json.NewDecoder(do(on, http.MethodGet, "/vat", "").Body).Decode(&list); err != nil || len(list) != 2 {
		t.Errorf("the changes = %+v %v", list, err)
	}

	item := func(vat string) string {
		return `{"name":"Grinder","bought_on":"2027-01-15","price":"1210","useful_life_months":60` + vat + `}`
	}
	if rec := do(on, http.MethodPost, "/equipment", item("")); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "vat_rate_missing") {
		t.Errorf("without a rate: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/equipment", item(`,"vat_rate":"21"`)); rec.Code != http.StatusCreated ||
		!strings.Contains(rec.Body.String(), `"vat_rate":"21.00"`) {
		t.Errorf("with a rate: %d %s", rec.Code, rec.Body)
	}
	// While the feature is off a rate is neither asked for nor kept.
	if rec := do(off, http.MethodPost, "/equipment", item(`,"vat_rate":"21"`)); rec.Code != http.StatusCreated ||
		strings.Contains(rec.Body.String(), "vat_rate") {
		t.Errorf("while off: %d %s", rec.Code, rec.Body)
	}

	now = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	bearer, _ = signer.Issue(adminUserID, now) // the first one has expired by then
	if rec := do(on, http.MethodDelete, "/vat/2027-01", ""); rec.Code != http.StatusConflict {
		t.Errorf("deleting one that has begun: %d, want 409", rec.Code)
	}
	if rec := do(on, http.MethodDelete, "/vat/2027-06", ""); rec.Code != http.StatusNoContent {
		t.Errorf("deleting one to come: %d %s", rec.Code, rec.Body)
	}
}
