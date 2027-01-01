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

// The rate of a supply and of a batch's price over HTTP (#1320): asked for while the organisation pays VAT, and neither
// asked for nor answered while the feature is off.
func TestTheVATOfASupplyOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	const point, flour = "00000000-0000-0000-0000-0000000000c7", "00000000-0000-0000-0000-0000000000c8"
	for _, c := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, []any{point, costsOrgID}},
		{`WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
				VALUES (gen_random_uuid(), $2, 'Bakery', now(), now()) RETURNING id)
			INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			SELECT $1, $2, id, 'Flour', 'g', true, now(), now() FROM c`, []any{flour, costsOrgID}},
		{`INSERT INTO org_vat (id, org_id, starts_on, pays, rate, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, '2026-12-01', true, 21, now(), now())`, []any{costsOrgID}},
	} {
		if _, err := pool.Exec(t.Context(), c.sql, c.args...); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	orgs := &Orgs{Pool: pool, Tokens: signer, Now: func() time.Time { return now }}
	server := func() *Server { return New(pinger{}, "abc").WithOrgs(orgs).WithStock() }
	off, on := Handler(server(), web), Handler(server().WithVAT(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	supply := func(vat string) string {
		return `{"product_id":"` + flour + `","quantity":"1","unit":"kg","total":"12.10"` + vat + `}`
	}
	for _, c := range []struct {
		h          http.Handler
		body, want string
		status     int
	}{
		{on, supply(""), "vat_rate_missing", http.StatusBadRequest},
		{on, supply(`,"vat_rate":"21","date":"2026-11-30"`), "vat_not_taken", http.StatusConflict},
		{on, supply(`,"vat_rate":"21"`), `"vat_rate":"21.00"`, http.StatusCreated},
	} {
		if rec := do(c.h, http.MethodPost, "/supplies", c.body); rec.Code != c.status ||
			!strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s, want %s", c.body, rec.Code, rec.Body, c.want)
		}
	}
	var got api.ProductStock
	if err := json.NewDecoder(do(on, http.MethodGet, "/products/"+flour, "").Body).Decode(&got); err != nil ||
		len(got.Batches) != 1 || got.Batches[0].VatRate == nil || *got.Batches[0].VatRate != "21.00" {
		t.Fatalf("the product = %+v %v", got, err)
	}
	if got.WithVat == nil || !*got.WithVat {
		t.Errorf("the product does not say that VAT is paid: %+v", got)
	}
	if rec := do(on, http.MethodGet, "/balances", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"with_vat":true`) {
		t.Errorf("the balances: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodGet, "/balances", ""); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), "vat") {
		t.Errorf("the balances while off: %d %s", rec.Code, rec.Body)
	}
	price := "/batches/" + got.Batches[0].Id.String() + "/price"
	if rec := do(on, http.MethodPut, price, `{"price":"10"}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "vat_rate_missing") {
		t.Errorf("a price without a rate: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPut, price, `{"price":"10","vat_rate":"9.5"}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"vat_rate":"9.50"`) {
		t.Errorf("a price with a rate: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodGet, "/products/"+flour, ""); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), "vat") {
		t.Errorf("the product while off: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodPost, "/supplies", strings.Replace(supply(`,"vat_rate":"21"`), "12.10", "7", 1)); rec.Code !=
		http.StatusCreated || strings.Contains(rec.Body.String(), "vat") {
		t.Errorf("a supply while off: %d %s", rec.Code, rec.Body)
	}
}

// The rate of a product's sales and the month with VAT over HTTP (#1321): neither read nor answered while the feature is
// off.
func TestTheVATOfSalesOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	const category = "00000000-0000-0000-0000-0000000000c9"
	for _, sql := range []string{
		`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ('` + category + `', '` + costsOrgID + `', 'Drinks', now(), now())`,
		`INSERT INTO org_vat (id, org_id, starts_on, pays, rate, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + costsOrgID + `', '2026-12-01', true, 21, now(), now())`,
	} {
		if _, err := pool.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	orgs := &Orgs{Pool: pool, Tokens: signer, Now: func() time.Time { return now }}
	server := func() *Server {
		return New(pinger{}, "abc").WithOrgs(orgs).WithCatalogue().WithCosts().WithEquipment().WithMonthReport().
			WithMonthEconomics()
	}
	off, on := Handler(server(), web), Handler(server().WithVAT(), web)
	do := func(h http.Handler, method, target, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != status {
			t.Errorf("%s %s %s = %d %s, want %d", method, target, body, rec.Code, rec.Body, status)
		}
		return rec.Body.String()
	}
	card := func(name, more string) string {
		return `{"name":"` + name + `","category_id":"` + category + `","base_unit":"pcs","ingredient":true,"product":true` +
			more + `}`
	}
	if got := do(off, http.MethodPost, "/products", card("Tea", `,"vat_rate":"9"`), http.StatusCreated); strings.Contains(got, "vat") {
		t.Errorf("while off: %s", got)
	}
	var cola api.Product
	if err := json.Unmarshal([]byte(do(on, http.MethodPost, "/products", card("Cola", `,"vat_rate":"9"`),
		http.StatusCreated)), &cola); err != nil || cola.VatRate == nil || *cola.VatRate != "9.00" {
		t.Fatalf("added = %+v %v", cola, err)
	}
	target := "/products/" + cola.Id.String()
	if got := do(on, http.MethodGet, target, "", http.StatusOK); !strings.Contains(got, `"vat_rate":"9.00"`) {
		t.Errorf("the card = %s", got)
	}
	if got := do(on, http.MethodPut, target, card("Cola", `,"hidden":false,"vat_rate":"101"`),
		http.StatusBadRequest); !strings.Contains(got, `"tax_rate"`) {
		t.Errorf("above 100: %s", got)
	}
	if got := do(on, http.MethodPut, target, card("Cola", `,"hidden":false`), http.StatusOK); strings.Contains(got, "vat_rate") {
		t.Errorf("with none given: %s", got)
	}

	for _, c := range []struct {
		h     http.Handler
		month string
		with  bool
	}{{on, "2026-12", true}, {on, "2026-11", false}, {off, "2026-12", false}} {
		if got := do(c.h, http.MethodGet, "/month-profit?month="+c.month, "", http.StatusOK); strings.Contains(got,
			`"with_vat":true`) != c.with {
			t.Errorf("%s: %s, want with VAT %v", c.month, got, c.with)
		}
	}
}
