package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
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
		httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/costs?month=2026-11", nil),
		httptest.NewRequest(http.MethodPost, "/v1/orgs/"+costsOrgID+"/costs", strings.NewReader(`{"name":"Rent",
			"category_id":"00000000-0000-0000-0000-000000000001","kind":"one_off","amount":"1","starts_on":"2026-11-01"}`)),
		httptest.NewRequest(http.MethodDelete, "/v1/orgs/"+costsOrgID+"/costs/00000000-0000-0000-0000-000000000001", nil),
		httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/costs/00000000-0000-0000-0000-000000000001/months", nil),
		httptest.NewRequest(http.MethodPost, "/v1/orgs/"+costsOrgID+"/costs/00000000-0000-0000-0000-000000000001/end",
			strings.NewReader(`{"on":"2026-11-30"}`)),
		httptest.NewRequest(http.MethodPost, "/v1/orgs/"+costsOrgID+"/costs/00000000-0000-0000-0000-000000000001/change",
			strings.NewReader(`{"from":"2026-11-30","amount":"1"}`)),
		httptest.NewRequest(http.MethodPut, "/v1/orgs/"+costsOrgID+"/costs/00000000-0000-0000-0000-000000000001",
			strings.NewReader(`{"name":"Rent","category_id":"00000000-0000-0000-0000-000000000001","kind":"one_off",
			"amount":"1","starts_on":"2026-11-01"}`)),
		httptest.NewRequest(http.MethodPost, "/v1/orgs/"+costsOrgID+"/costs/00000000-0000-0000-0000-000000000001/correction-months",
			strings.NewReader(`{"name":"Rent","category_id":"00000000-0000-0000-0000-000000000001","kind":"one_off",
			"amount":"1","starts_on":"2026-11-01"}`)),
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

func TestCostsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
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
	rec := do(http.MethodPost, "/cost-categories", `{"name":"Insurance"}`)
	var category api.CostCategory
	if err := json.NewDecoder(rec.Body).Decode(&category); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("category: %d %v", rec.Code, err)
	}
	rec = do(http.MethodPost, "/costs", `{"name":"Insurance","category_id":"`+category.Id.String()+
		`","kind":"recurring","period_months":12,"amount":"1200","starts_on":"2026-01-01"}`)
	var created api.Cost
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil || rec.Code != http.StatusCreated ||
		created.Amount != "1200.00" || created.PointId != nil || created.PointName != nil || created.PeriodMonths == nil ||
		*created.PeriodMonths != 12 || created.CategoryName != "Insurance" || created.EndsOn != nil {
		t.Fatalf("create: %d %+v %v", rec.Code, created, err)
	}
	if rec := do(http.MethodPost, "/costs", `{"name":"X","category_id":"`+category.Id.String()+
		`","kind":"recurring","period_months":2,"amount":"1","starts_on":"2026-01-01"}`); rec.Code != http.StatusBadRequest ||
		code(rec) != string(api.ErrorCodeCostPeriod) {
		t.Errorf("a period of two months: %d, want 400 %s", rec.Code, api.ErrorCodeCostPeriod)
	}
	if rec := do(http.MethodPost, "/costs", `{"name":"X","category_id":"00000000-0000-0000-0000-000000000001",
		"kind":"one_off","amount":"1","starts_on":"2026-01-01"}`); rec.Code != http.StatusConflict ||
		code(rec) != string(api.ErrorCodeCostCategoryUnknown) {
		t.Errorf("an unknown category: %d, want 409 %s", rec.Code, api.ErrorCodeCostCategoryUnknown)
	}
	rec = do(http.MethodGet, "/costs?month=2026-11&point=shared&category="+category.Id.String(), "")
	var month api.MonthCosts
	if err := json.NewDecoder(rec.Body).Decode(&month); err != nil || rec.Code != http.StatusOK ||
		month.Month != "2026-11" || month.Total != "100.00" || len(month.Costs) != 1 ||
		month.Costs[0].InMonth != "100.00" || month.Costs[0].Cost.Id != created.Id {
		t.Errorf("month: %d %+v %v", rec.Code, month, err)
	}
	base := "/costs/" + created.Id.String()
	rec = do(http.MethodPost, base+"/change", `{"from":"2026-07-01","amount":"2400"}`)
	var changed api.Cost
	if err := json.NewDecoder(rec.Body).Decode(&changed); err != nil || rec.Code != http.StatusCreated ||
		changed.Amount != "2400.00" || changed.StartsOn.Format(time.DateOnly) != "2026-07-01" {
		t.Errorf("change: %d %+v %v", rec.Code, changed, err)
	}
	if rec := do(http.MethodPost, base+"/end", `{"on":"2025-01-01"}`); rec.Code != http.StatusConflict ||
		code(rec) != string(api.ErrorCodeCostEndDate) {
		t.Errorf("end before the first day: %d, want 409 %s", rec.Code, api.ErrorCodeCostEndDate)
	}
	if rec := do(http.MethodPost, base+"/end", `{}`); rec.Code != http.StatusBadRequest {
		t.Errorf("end with no date: %d, want 400", rec.Code)
	}
	rec = do(http.MethodGet, "/costs/"+changed.Id.String()+"/months", "")
	var months api.CostMonths
	if err := json.NewDecoder(rec.Body).Decode(&months); err != nil || rec.Code != http.StatusOK ||
		len(months.Months) != 1 || months.Months[0].From != "2026-07" || months.Months[0].To != nil {
		t.Errorf("deletion months: %d %+v %v", rec.Code, months, err)
	}
	rec = do(http.MethodPost, base+"/correction-months", `{"name":"Insurance","category_id":"`+category.Id.String()+
		`","kind":"one_off","amount":"1200","starts_on":"2026-09-15"}`)
	if err := json.NewDecoder(rec.Body).Decode(&months); err != nil || rec.Code != http.StatusOK ||
		len(months.Months) != 2 || months.Months[0].From != "2026-01" || *months.Months[0].To != "2026-06" ||
		months.Months[1].From != "2026-09" {
		t.Errorf("correction months: %d %+v %v", rec.Code, months, err)
	}
	if rec := do(http.MethodDelete, "/costs/"+changed.Id.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d, want 204", rec.Code)
	}
	if rec := do(http.MethodGet, "/costs?month=2026-13", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("a malformed month: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodGet, "/costs?month=2026-11&point=nowhere", ""); rec.Code != http.StatusBadRequest ||
		code(rec) != string(api.ErrorCodeInvalidRequest) {
		t.Errorf("a point that is neither an id nor shared: %d, want 400 %s", rec.Code, api.ErrorCodeInvalidRequest)
	}
}

func TestACostNamingAnItemWhileEquipmentIsOff(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts(), web)
	var category string
	if err := pool.QueryRow(t.Context(), `INSERT INTO cost_categories (id, org_id, name, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Service', now(), now()) RETURNING id::text`, costsOrgID).Scan(&category); err != nil {
		t.Fatal(err)
	}
	post := func(body string) int {
		r := httptest.NewRequest(http.MethodPost, "/v1/orgs/"+costsOrgID+"/costs", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	item := `"equipment_id":"00000000-0000-0000-0000-000000000009",`
	if code := post(`{"name":"Service",` + item + `"category_id":"` + category +
		`","kind":"one_off","amount":"1","starts_on":"2026-11-01"}`); code != http.StatusNotFound {
		t.Errorf("an item while equipment is off: %d, want 404", code)
	}
	if code := post(`{"name":"Service",` + item + `"point_id":"00000000-0000-0000-0000-000000000008","category_id":"` +
		category + `","kind":"one_off","amount":"1","starts_on":"2026-11-01"}`); code != http.StatusBadRequest {
		t.Errorf("both a point and an item: %d, want 400", code)
	}
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM costs`).Scan(&n); err != nil || n != 0 {
		t.Errorf("a cost was written: %d %v", n, err)
	}
	// Without an item nothing changes.
	if code := post(`{"name":"Fine","category_id":"` + category +
		`","kind":"one_off","amount":"1","starts_on":"2026-11-01"}`); code != http.StatusCreated {
		t.Errorf("a shared cost: %d, want 201", code)
	}
}

func TestCostPointsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO points (id, org_id, name, timezone, opens_on, closes_on,
		created_at, updated_at) VALUES ('00000000-0000-0000-0000-0000000000a1', $1, 'Old town', 'Europe/Vilnius',
		'2026-01-01', '2026-12-01', now(), now())`, costsOrgID); err != nil {
		t.Fatal(err)
	}
	get := func(h http.Handler) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/cost-points", nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts(), web)
	if rec := get(off); rec.Code != http.StatusNotFound {
		t.Errorf("while cost_points_offered is off: %d, want 404", rec.Code)
	}
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts().WithCostPointsOffered(), web)
	rec := get(on)
	var points []map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&points); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("on: %d %v", rec.Code, err)
	}
	var found bool
	for _, p := range points {
		if p["name"] == "Old town" {
			found = true
			if p["closes_on"] != "2026-12-01" || len(p) != 3 {
				t.Errorf("a closed point carries its id, name and closing date only: %v", p)
			}
		}
	}
	if !found {
		t.Errorf("the closed point is missing: %v", points)
	}
}

func TestMonthReportOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	get := func(h http.Handler, month string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/month-report?month="+month, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts(), web)
	if rec := get(off, "2026-11"); rec.Code != http.StatusNotFound {
		t.Errorf("while month_report is off: %d, want 404", rec.Code)
	}
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts().WithMonthReport(), web)
	rec := get(on, "2026-11")
	var m api.MonthReport
	if err := json.NewDecoder(rec.Body).Decode(&m); err != nil || rec.Code != http.StatusOK || m.Month != "2026-11" ||
		m.Totals.Total != "0.00" {
		t.Errorf("on: %d %+v %v", rec.Code, m, err)
	}
	if rec := get(on, "2026-13"); rec.Code != http.StatusBadRequest {
		t.Errorf("a bad month: %d, want 400", rec.Code)
	}
	// Without ingredients_report no ingredients or earnings; with it, what Claude's get_month_report answers
	// too (#823): the same readMonthReport, its description naming them.
	if rec := get(on, "2026-11"); strings.Contains(rec.Body.String(), `"ingredients"`) ||
		strings.Contains(rec.Body.String(), `"shipment_profit"`) {
		t.Errorf("ingredients while the feature is off: %s", rec.Body)
	}
	withIngredients := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts().WithMonthReport().
		WithIngredientsReport()
	rec = get(Handler(withIngredients, web), "2026-11")
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, `"ingredients":"0.00"`) ||
		!strings.Contains(body, `"shipment_profit":"0.00"`) {
		t.Errorf("with ingredients: %d %s", rec.Code, body)
	}
	if !withIngredients.claudeMoney().Ingredients ||
		New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts().WithMonthReport().claudeMoney().Ingredients {
		t.Error("Claude's month report does not follow ingredients_report")
	}
}

// The profit of a month (#1313): 404 without month_economics, and with it what Claude's get_month_report answers.
func TestMonthProfitOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	get := func(s *Server, month string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/month-profit?month="+month, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		Handler(s, web).ServeHTTP(rec, r)
		return rec
	}
	server := func() *Server {
		return New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts().WithMonthReport()
	}
	if rec := get(server(), "2026-11"); rec.Code != http.StatusNotFound {
		t.Errorf("while month_economics is off: %d, want 404", rec.Code)
	}
	on := server().WithMonthEconomics()
	rec := get(on, "2026-11")
	var p api.MonthProfit
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil || rec.Code != http.StatusOK || p.Month != "2026-11" ||
		!p.WithLabour || p.Organisation == nil || p.Organisation.Revenue != "0.00" || p.Organisation.Net == nil ||
		p.Organisation.InternalIncome != nil || len(p.Points) != 0 {
		t.Errorf("on: %d %+v %v", rec.Code, p, err)
	}
	// With a tax in force the profit names it (#1315).
	if p.Tax != nil || p.Organisation == nil || p.Organisation.Tax == nil || *p.Organisation.Tax != "0.00" {
		t.Errorf("without a tax: %+v", p)
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO org_taxes (id, org_id, starts_on, base, rate, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, '2026-01-01', 'revenue', 5, now(), now())`, costsOrgID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO org_card_fees (id, org_id, starts_on, rate, created_at,
		updated_at) VALUES (gen_random_uuid(), $1, '2026-01-01', 1.5, now(), now())`, costsOrgID); err != nil {
		t.Fatal(err)
	}
	p = api.MonthProfit{}
	if err := json.NewDecoder(get(on, "2026-11").Body).Decode(&p); err != nil || p.Tax == nil ||
		p.Tax.Base != "revenue" || p.Tax.Rate != "5.00" {
		t.Errorf("with a tax: %+v %v", p, err)
	}
	// The card fee is a line, and a row by category without a category, before the equipment.
	if n := len(p.Categories); p.Organisation == nil || p.Organisation.CardFee != "0.00" || n != 2 ||
		p.Categories[0].CardFee == nil || !*p.Categories[0].CardFee || p.Categories[0].CategoryId != nil ||
		p.Categories[1].CardFee != nil || !p.Categories[1].Equipment {
		t.Errorf("with a card fee: %+v", p)
	}
	// Claude answers the same figures.
	var user, org pgtype.UUID
	if err := errors.Join(user.Scan(adminUserID), org.Scan(costsOrgID)); err != nil {
		t.Fatal(err)
	}
	sub, err := access.Load(context.Background(), pool, user, org, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if said, _, err := on.claudeMoney().MonthReport(context.Background(), sub, "2026-11"); err != nil ||
		!reflect.DeepEqual(said, p) {
		t.Errorf("Claude's month report = %+v %v, want %+v", said, err, p)
	}
	if rec := get(on, "2026-13"); rec.Code != http.StatusBadRequest {
		t.Errorf("a bad month: %d, want 400", rec.Code)
	}
	if !on.claudeMoney().Profit || server().claudeMoney().Profit {
		t.Error("Claude's month report does not follow month_economics")
	}
}

// The discounts of a month (#1314): 404 without month_economics, and of a point that is not the organisation's.
func TestMonthDiscountsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	get := func(s *Server, query string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/month-discounts?month="+query, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		Handler(s, web).ServeHTTP(rec, r)
		return rec
	}
	server := func() *Server {
		return New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCosts().WithMonthReport()
	}
	if rec := get(server(), "2026-11"); rec.Code != http.StatusNotFound {
		t.Errorf("while month_economics is off: %d, want 404", rec.Code)
	}
	on := server().WithMonthEconomics()
	rec := get(on, "2026-11")
	var d api.MonthDiscounts
	if err := json.NewDecoder(rec.Body).Decode(&d); err != nil || rec.Code != http.StatusOK || d.Month != "2026-11" ||
		d.FullPrice != "0.00" || d.Discounts == nil || len(d.Discounts) != 0 || d.Total.Orders != 0 ||
		d.Total.Pieces != "0" || d.Total.Amount != "0.00" || d.Points == nil || len(*d.Points) != 0 {
		t.Errorf("on: %d %+v %v", rec.Code, d, err)
	}
	if rec := get(on, "2026-13"); rec.Code != http.StatusBadRequest {
		t.Errorf("a bad month: %d, want 400", rec.Code)
	}
	if rec := get(on, "2026-11&point=00000000-0000-0000-0000-00000000dead"); rec.Code != http.StatusNotFound {
		t.Errorf("no such point: %d, want 404", rec.Code)
	}
}
