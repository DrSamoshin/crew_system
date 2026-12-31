package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

func TestEquipmentAnswers404WhileOff(t *testing.T) {
	// Someone who would read and add equipment, so only the flag answers 404.
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts(), web)
	base := "/v1/orgs/" + costsOrgID + "/equipment"
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, base, nil),
		httptest.NewRequest(http.MethodPost, base, strings.NewReader(
			`{"name":"Grinder","bought_on":"2026-11-01","price":"2400","useful_life_months":24}`)),
		httptest.NewRequest(http.MethodGet, base+"/00000000-0000-0000-0000-000000000001", nil),
		httptest.NewRequest(http.MethodDelete, base+"/00000000-0000-0000-0000-000000000001", nil),
		httptest.NewRequest(http.MethodPost, base+"/00000000-0000-0000-0000-000000000001/move",
			strings.NewReader(`{"from":"2026-11-01"}`)),
		httptest.NewRequest(http.MethodPost, base+"/00000000-0000-0000-0000-000000000001/out-of-use-preview",
			strings.NewReader(`{"on":"2026-11-01"}`)),
		httptest.NewRequest(http.MethodPost, base+"/00000000-0000-0000-0000-000000000001/out-of-use",
			strings.NewReader(`{"on":"2026-11-01"}`)),
		httptest.NewRequest(http.MethodPut, base+"/00000000-0000-0000-0000-000000000001", strings.NewReader(
			`{"name":"Grinder","bought_on":"2026-11-01","price":"2400","useful_life_months":24,"places":[{"starts_on":"2026-11-01"}]}`)),
		httptest.NewRequest(http.MethodPost, base+"/00000000-0000-0000-0000-000000000001/correction-months",
			strings.NewReader(`{"name":"Grinder","bought_on":"2026-11-01","price":"2400","useful_life_months":24,"places":[{"starts_on":"2026-11-01"}]}`)),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM equipment`).Scan(&n); err != nil || n != 0 {
		t.Errorf("an item was written while the feature is off: %d %v", n, err)
	}
}

func TestEquipmentOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts().WithEquipment(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/equipment"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rec := do(http.MethodPost, "", `{"name":"Laptop","bought_on":"2026-11-01","price":"1200","useful_life_months":12}`)
	var created api.EquipmentItem
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil || rec.Code != http.StatusCreated ||
		created.Price != "1200.00" || created.MonthWriteOff != "100.00" || created.PointId != nil ||
		created.PointName != nil || created.UsefulLifeMonths != 12 {
		t.Fatalf("create: %d %+v %v", rec.Code, created, err)
	}
	var e struct{ Code string }
	if rec := do(http.MethodPost, "", `{"name":"X","bought_on":"2026-11-01","price":"1","useful_life_months":0}`); rec.Code != http.StatusBadRequest ||
		json.NewDecoder(rec.Body).Decode(&e) != nil || e.Code != string(api.ErrorCodeEquipmentUsefulLife) {
		t.Errorf("no useful life: %d %s, want 400 %s", rec.Code, e.Code, api.ErrorCodeEquipmentUsefulLife)
	}
	if rec := do(http.MethodPost, "", `{"name":"X","price":"1","useful_life_months":1}`); rec.Code != http.StatusBadRequest {
		t.Errorf("no date bought: %d, want 400", rec.Code)
	}
	rec = do(http.MethodGet, "", "")
	var list []api.EquipmentItem
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil || rec.Code != http.StatusOK || len(list) != 1 ||
		list[0].Name != "Laptop" {
		t.Errorf("list: %d %+v %v", rec.Code, list, err)
	}
	rec = do(http.MethodGet, "/"+created.Id.String(), "")
	var card api.EquipmentCard
	if err := json.NewDecoder(rec.Body).Decode(&card); err != nil || rec.Code != http.StatusOK ||
		card.Item.Name != "Laptop" || len(card.Places) != 1 || card.Places[0].PointId != nil ||
		len(card.Costs) != 0 || card.Until.Format("2006-01-02") != "2027-10-31" {
		t.Errorf("card: %d %+v %v", rec.Code, card, err)
	}
}

func TestEquipmentActionsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts().WithEquipment(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/equipment"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	add := func(name string) api.EquipmentItem {
		t.Helper()
		rec := do(http.MethodPost, "", `{"name":"`+name+`","bought_on":"2026-11-01","price":"1200","useful_life_months":12}`)
		var item api.EquipmentItem
		if err := json.NewDecoder(rec.Body).Decode(&item); err != nil || rec.Code != http.StatusCreated {
			t.Fatalf("add %s: %d %v", name, rec.Code, err)
		}
		return item
	}
	laptop := add("Laptop")
	base := "/" + laptop.Id.String()

	rec := do(http.MethodPost, base+"/out-of-use-preview", `{"on":"2026-11-15","sale_price":"200"}`)
	var preview api.EquipmentOutOfUsePreview
	if err := json.NewDecoder(rec.Body).Decode(&preview); err != nil || rec.Code != http.StatusOK ||
		preview.Month != "2026-11" || preview.WriteOff != "1000.00" {
		t.Errorf("preview: %d %+v %v", rec.Code, preview, err)
	}
	if rec := do(http.MethodPost, base+"/out-of-use", `{"sale_price":"200"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("no date: %d, want 400", rec.Code)
	}
	rec = do(http.MethodPost, base+"/out-of-use", `{"on":"2026-11-15","sale_price":"200","end_costs":[]}`)
	var taken api.EquipmentItem
	if err := json.NewDecoder(rec.Body).Decode(&taken); err != nil || rec.Code != http.StatusOK ||
		taken.Left != "0.00" || taken.OutOfUseOn == nil || taken.OutOfUseOn.Format("2006-01-02") != "2026-11-15" ||
		taken.SalePrice == nil || *taken.SalePrice != "200.00" {
		t.Errorf("out of use: %d %+v %v", rec.Code, taken, err)
	}
	var e struct {
		Code   string
		Params map[string]any
	}
	if rec := do(http.MethodPost, base+"/out-of-use", `{"on":"2026-11-20"}`); rec.Code != http.StatusConflict ||
		json.NewDecoder(rec.Body).Decode(&e) != nil || e.Code != string(api.ErrorCodeEquipmentOutOfUse) {
		t.Errorf("again: %d %s, want 409 %s", rec.Code, e.Code, api.ErrorCodeEquipmentOutOfUse)
	}
	e.Params = nil
	if rec := do(http.MethodPost, base+"/move", `{"point_id":"00000000-0000-0000-0000-000000000001","from":"2026-11-20"}`); rec.Code != http.StatusConflict ||
		json.NewDecoder(rec.Body).Decode(&e) != nil || e.Code != string(api.ErrorCodeEquipmentMoveDate) ||
		e.Params["date"] != "2026-11-15" {
		t.Errorf("a move after out of use: %d %+v", rec.Code, e)
	}
	if rec := do(http.MethodPost, base+"/move", `{"from":"2026-11-10"}`); rec.Code != http.StatusConflict ||
		json.NewDecoder(rec.Body).Decode(&e) != nil || e.Code != string(api.ErrorCodeEquipmentSamePlace) {
		t.Errorf("a move to where it stands: %d %s", rec.Code, e.Code)
	}
	if rec := do(http.MethodPost, base+"/move", `{"point_id":"00000000-0000-0000-0000-000000000001","from":"2026-11-10"}`); rec.Code != http.StatusNotFound {
		t.Errorf("a move to an unknown point: %d, want 404", rec.Code)
	}

	spare := add("Spare")
	for query, want := range map[string]string{"": "Spare", "?out_of_use=false": "Spare", "?out_of_use=true": "Laptop"} {
		var list []api.EquipmentItem
		if rec := do(http.MethodGet, query, ""); json.NewDecoder(rec.Body).Decode(&list) != nil ||
			len(list) != 1 || list[0].Name != want {
			t.Errorf("the list%s: %d %+v, want only %s", query, rec.Code, list, want)
		}
	}
	if rec := do(http.MethodDelete, "/"+spare.Id.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d, want 204", rec.Code)
	}
	if rec := do(http.MethodDelete, "/"+spare.Id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete again: %d, want 404", rec.Code)
	}
}

func TestCorrectingEquipmentOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts().WithEquipment(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/equipment"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rec := do(http.MethodPost, "", `{"name":"Laptop","bought_on":"2026-11-01","price":"1200","useful_life_months":12}`)
	var item api.EquipmentItem
	if err := json.NewDecoder(rec.Body).Decode(&item); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %v", rec.Code, err)
	}
	base := "/" + item.Id.String()

	body := `{"name":"Laptop Pro","bought_on":"2026-10-01","price":"2400","useful_life_months":24,` +
		`"places":[{"starts_on":"2026-10-01"}]}`
	rec = do(http.MethodPost, base+"/correction-months", body)
	var months api.CostMonths
	if err := json.NewDecoder(rec.Body).Decode(&months); err != nil || rec.Code != http.StatusOK ||
		len(months.Months) != 1 || months.Months[0].From != "2026-10" || months.Months[0].To == nil ||
		*months.Months[0].To != "2028-09" {
		t.Errorf("the months: %d %+v %v", rec.Code, months, err)
	}
	rec = do(http.MethodPut, base, body)
	var corrected api.EquipmentItem
	if err := json.NewDecoder(rec.Body).Decode(&corrected); err != nil || rec.Code != http.StatusOK ||
		corrected.Name != "Laptop Pro" || corrected.Price != "2400.00" || corrected.MonthWriteOff != "100.00" ||
		corrected.PointId != nil {
		t.Errorf("correct: %d %+v %v", rec.Code, corrected, err)
	}

	for _, bad := range []string{
		`{"name":"X","bought_on":"2026-10-01","price":"1","useful_life_months":1,"places":[]}`,
		`{"name":"X","price":"1","useful_life_months":1,"places":[{"starts_on":"2026-10-01"}]}`,
		`{"name":"X","bought_on":"2026-10-01","price":"1","useful_life_months":1,"sale_price":"1",` +
			`"places":[{"starts_on":"2026-10-01"}]}`,
	} {
		if rec := do(http.MethodPut, base, bad); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, rec.Code)
		}
	}
	var e struct {
		Code   string
		Params map[string]any
	}
	if rec := do(http.MethodPut, base, `{"name":"X","bought_on":"2026-10-01","price":"1","useful_life_months":1,`+
		`"places":[{"starts_on":"2026-10-02"}]}`); rec.Code != http.StatusConflict ||
		json.NewDecoder(rec.Body).Decode(&e) != nil || e.Code != string(api.ErrorCodeEquipmentDates) ||
		e.Params["date"] != "2026-10-01" {
		t.Errorf("the first place not on the date bought: %d %+v", rec.Code, e)
	}
}

func TestEquipmentAtAPointWithAClosingDateOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	const closing = "00000000-0000-0000-0000-0000000000a1"
	if _, err := pool.Exec(t.Context(), `INSERT INTO points (id, org_id, name, timezone, opens_on, closes_on,
		created_at, updated_at) VALUES ($2, $1, 'Old town', 'Europe/Vilnius', '2026-01-01', '2027-02-01', now(), now())`,
		costsOrgID, closing); err != nil {
		t.Fatal(err)
	}
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts().WithEquipment(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/equipment"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	refused := func(what string, rec *httptest.ResponseRecorder) {
		t.Helper()
		var e struct {
			Code   string
			Params map[string]any
		}
		if rec.Code != http.StatusConflict || json.NewDecoder(rec.Body).Decode(&e) != nil ||
			e.Code != string(api.ErrorCodeEquipmentPointClosing) || e.Params["closes_on"] != "2027-02-01" {
			t.Errorf("%s: %d %+v, want 409 %s naming 2027-02-01", what, rec.Code, e, api.ErrorCodeEquipmentPointClosing)
		}
	}
	refused("adding before the closing date", do(http.MethodPost, "",
		`{"name":"Grinder","point_id":"`+closing+`","bought_on":"2026-11-01","price":"2400","useful_life_months":24}`))

	rec := do(http.MethodPost, "", `{"name":"Grinder","bought_on":"2026-11-01","price":"2400","useful_life_months":24}`)
	var item api.EquipmentItem
	if err := json.NewDecoder(rec.Body).Decode(&item); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("add shared: %d %v", rec.Code, err)
	}
	base := "/" + item.Id.String()
	refused("moving before the closing date", do(http.MethodPost, base+"/move",
		`{"point_id":"`+closing+`","from":"2026-12-01"}`))
	refused("a correction left standing there", do(http.MethodPut, base,
		`{"name":"Grinder","bought_on":"2026-11-01","price":"2400","useful_life_months":24,`+
			`"places":[{"starts_on":"2026-11-01","point_id":"`+closing+`"}]}`))
	if rec := do(http.MethodPut, base, `{"name":"Grinder","bought_on":"2026-11-01","price":"2400",`+
		`"useful_life_months":24,"places":[{"starts_on":"2026-11-01","point_id":"`+closing+`"},`+
		`{"starts_on":"2026-12-01"}]}`); rec.Code != http.StatusOK {
		t.Errorf("a stay that ended before the closing date: %d %s, want 200", rec.Code, rec.Body)
	}
}
