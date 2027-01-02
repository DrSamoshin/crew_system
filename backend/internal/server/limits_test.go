package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// The limits of a product at a point (#1016): 404 while the stock_limits flag is off; set, refused and
// removed over HTTP with it on.
func TestStockLimitsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk, latte string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id),
		p AS (INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, created_at,
			updated_at)
			SELECT gen_random_uuid(), $1, c.id, v.name, v.unit, v.stored, NOT v.stored, now(), now()
			FROM c, (VALUES ('Milk', 'ml', true), ('Latte', 'pcs', false)) AS v (name, unit, stored) RETURNING id, name)
		SELECT (SELECT id::text FROM p WHERE name = 'Milk'), (SELECT id::text FROM p WHERE name = 'Latte')`,
		costsOrgID).Scan(&milk, &latte); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits(), web)
	do := func(h http.Handler, method, product, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+"/products/"+product+"/limits",
			strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	const body = `{"minimum":"10000","up_to":"40000"}`
	if rec := do(off, http.MethodPut, milk, body); rec.Code != http.StatusNotFound {
		t.Errorf("set while off: %d", rec.Code)
	}
	if rec := do(off, http.MethodDelete, milk, ""); rec.Code != http.StatusNotFound {
		t.Errorf("remove while off: %d", rec.Code)
	}
	for _, c := range []struct {
		product, body string
		status        int
		code          string
	}{
		{milk, `{"minimum":"10000"}`, http.StatusBadRequest, "stock_limits_both"},
		{milk, `{"minimum":"0","up_to":"1"}`, http.StatusBadRequest, "stock_limits_minimum"},
		{milk, `{"minimum":"10","up_to":"10"}`, http.StatusBadRequest, "stock_limits_up_to"},
		{latte, body, http.StatusConflict, "stock_limits_not_ingredient"},
	} {
		if rec := do(on, http.MethodPut, c.product, c.body); rec.Code != c.status || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("%s: %d %s, want %d %s", c.body, rec.Code, rec.Body, c.status, c.code)
		}
	}
	if rec := do(on, http.MethodPut, milk, body); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"minimum":"10000.0000"`) || !strings.Contains(rec.Body.String(), `"up_to":"40000.0000"`) {
		t.Errorf("set: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodDelete, milk, ""); rec.Code != http.StatusNoContent {
		t.Errorf("remove: %d %s", rec.Code, rec.Body)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM stock_limits`).Scan(&n); err != nil || n != 0 {
		t.Errorf("rows after removing = %d %v", n, err)
	}
}

// Limits and low in the balances and a product at a point (#1017): absent while the flag is off.
func TestLowInTheBalancesOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := do(on, http.MethodPost, "/supplies", `{"product_id":"`+milk+`","quantity":"8","unit":"l","price":"10"}`); rec.Code != http.StatusCreated {
		t.Fatalf("a supply: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPut, "/products/"+milk+"/limits", `{"minimum":"10000","up_to":"40000"}`); rec.Code != http.StatusOK {
		t.Fatalf("limits: %d %s", rec.Code, rec.Body)
	}
	for _, target := range []string{"/balances", "/products/" + milk} {
		if rec := do(off, http.MethodGet, target, ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"low"`) ||
			strings.Contains(rec.Body.String(), `"limits"`) {
			t.Errorf("GET %s while off: %d %s", target, rec.Code, rec.Body)
		}
		rec := do(on, http.MethodGet, target, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"low":true`) ||
			!strings.Contains(rec.Body.String(), `"limits":{"minimum":"10000.0000","up_to":"40000.0000"}`) {
			t.Errorf("GET %s: %d %s", target, rec.Code, rec.Body)
		}
	}
	if rec := do(on, http.MethodGet, "/balances", ""); !strings.Contains(rec.Body.String(), `"low":1`) {
		t.Errorf("how many are low: %s", rec.Body)
	}
	// What was bought this month (#1308): 8 l at 10.00.
	month := `"bought":{"month":"` + time.Now().UTC().Format("2006-01") + `","sum":"80.00"}`
	if rec := do(on, http.MethodGet, "/balances", ""); !strings.Contains(rec.Body.String(), month) {
		t.Errorf("bought this month, want %s: %s", month, rec.Body)
	}
}

// The limits of a point (#1031): 404 while the restocking flag is off; read with it on.
func TestPointLimitsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	limitsOnly := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits().
		WithRestocking(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := do(on, http.MethodPut, "/stock/points/"+point+"/products/"+milk+"/limits",
		`{"minimum":"10000","up_to":"40000"}`); rec.Code != http.StatusOK {
		t.Fatalf("limits: %d %s", rec.Code, rec.Body)
	}
	const target = "/purchasing/points/" + point + "/limits"
	if rec := do(limitsOnly, http.MethodGet, target, ""); rec.Code != http.StatusNotFound {
		t.Errorf("while off: %d", rec.Code)
	}
	rec := do(on, http.MethodGet, target, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"Milk"`) ||
		!strings.Contains(rec.Body.String(), `"available":"0.0000"`) ||
		!strings.Contains(rec.Body.String(), `"limits":{"minimum":"10000.0000","up_to":"40000.0000"}`) {
		t.Errorf("the limits of the point: %d %s", rec.Code, rec.Body)
	}
}

// Asking to restock (#1023): 404 while the restocking flag is off; asked over HTTP with it on.
func TestAskToRestockOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	limitsOnly := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits().
		WithRestocking(), web)
	do := func(h http.Handler, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+"/restocks",
			strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	body := `{"lines":[{"product_id":"` + milk + `","quantity":"32","unit":"l"}],"comment":"For the weekend"}`
	if rec := do(limitsOnly, body); rec.Code != http.StatusNotFound {
		t.Errorf("while off: %d", rec.Code)
	}
	if rec := do(on, `{"lines":[]}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "request_no_lines") {
		t.Errorf("no line: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, body); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"quantity":"32000.0000"`) ||
		!strings.Contains(rec.Body.String(), `"status":"waiting"`) {
		t.Errorf("asked: %d %s", rec.Code, rec.Body)
	}
}

// The lines a point asked for and withdrawing one (#1024), over HTTP.
func TestRestockLinesOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	limitsOnly := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits().
		WithRestocking(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rec := do(on, http.MethodPost, "/restocks", `{"lines":[{"product_id":"`+milk+`","quantity":"32","unit":"l"}]}`)
	var lines []api.RestockLine
	if err := json.NewDecoder(rec.Body).Decode(&lines); err != nil || len(lines) != 1 {
		t.Fatalf("asked: %d %v", rec.Code, err)
	}
	if rec := do(limitsOnly, http.MethodGet, "/restock-lines", ""); rec.Code != http.StatusNotFound {
		t.Errorf("while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodGet, "/restock-lines", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"product_name":"Milk"`) || !strings.Contains(rec.Body.String(), `"status":"waiting"`) {
		t.Errorf("open lines: %d %s", rec.Code, rec.Body)
	}
	withdraw := "/restock-lines/" + lines[0].Id.String() + "/withdraw"
	if rec := do(limitsOnly, http.MethodPost, withdraw, ""); rec.Code != http.StatusNotFound {
		t.Errorf("withdraw while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodPost, withdraw, ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"withdrawn"`) {
		t.Errorf("withdraw: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, withdraw, ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "restock_not_waiting") {
		t.Errorf("withdraw again: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodGet, "/restock-lines?closed=true", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"withdrawn"`) {
		t.Errorf("closed lines: %d %s", rec.Code, rec.Body)
	}
}

// What is coming in the balances and what a restock request is offered (#1025), over HTTP.
func TestComingAndOfferedOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	limitsOnly := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits().
		WithRestocking(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	for _, c := range []struct{ method, target, body string }{
		{http.MethodPost, "/supplies", `{"product_id":"` + milk + `","quantity":"8","unit":"l","price":"10"}`},
		{http.MethodPut, "/products/" + milk + "/limits", `{"minimum":"10000","up_to":"40000"}`},
	} {
		if rec := do(on, c.method, c.target, c.body); rec.Code >= 300 {
			t.Fatalf("%s %s: %d %s", c.method, c.target, rec.Code, rec.Body)
		}
	}
	if rec := do(limitsOnly, http.MethodGet, "/restock-offer", ""); rec.Code != http.StatusNotFound {
		t.Errorf("offer while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodGet, "/restock-offer", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"quantity":"32000.0000"`) {
		t.Errorf("offer: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/restocks", `{"lines":[{"product_id":"`+milk+`","quantity":"5","unit":"l"}]}`); rec.Code != http.StatusOK {
		t.Fatalf("ask: %d %s", rec.Code, rec.Body)
	}
	if rec := do(limitsOnly, http.MethodGet, "/balances", ""); strings.Contains(rec.Body.String(), `"coming"`) {
		t.Errorf("balances while off: %s", rec.Body)
	}
	if rec := do(on, http.MethodGet, "/balances", ""); !strings.Contains(rec.Body.String(),
		`"coming":[{"kind":"asked","quantity":"5000.0000"}]`) {
		t.Errorf("balances: %s", rec.Body)
	}
}

// What Purchasing reads (#1026), over HTTP: 404 while the restocking flag is off.
func TestPurchasingOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	limitsOnly := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits().
		WithRestocking(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := do(on, http.MethodPost, "/stock/points/"+point+"/restocks",
		`{"lines":[{"product_id":"`+milk+`","quantity":"32","unit":"l"}]}`); rec.Code != http.StatusOK {
		t.Fatalf("ask: %d %s", rec.Code, rec.Body)
	}
	for _, target := range []string{"/purchasing/to-decide", "/purchasing/coming", "/purchasing/done"} {
		if rec := do(limitsOnly, http.MethodGet, target, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s while off: %d", target, rec.Code)
		}
		if rec := do(on, http.MethodGet, target, ""); rec.Code != http.StatusOK {
			t.Errorf("%s: %d %s", target, rec.Code, rec.Body)
		}
	}
	if rec := do(on, http.MethodGet, "/purchasing/to-decide?point_id="+point, ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"sum":"32000.0000"`) || !strings.Contains(rec.Body.String(), `"point_name":"Mira"`) {
		t.Errorf("to decide: %d %s", rec.Code, rec.Body)
	}
}

// Ordered, Decline and Take back (#1027), over HTTP.
func TestDecidingOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	limitsOnly := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits().
		WithRestocking(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rec := do(on, http.MethodPost, "/stock/points/"+point+"/restocks",
		`{"lines":[{"product_id":"`+milk+`","quantity":"32","unit":"l"}]}`)
	var lines []api.RestockLine
	if err := json.NewDecoder(rec.Body).Decode(&lines); err != nil || len(lines) != 1 {
		t.Fatalf("ask: %d %v", rec.Code, err)
	}
	id := lines[0].Id.String()
	if rec := do(limitsOnly, http.MethodPost, "/purchasing/ordered", `{"lines":[{"line_id":"`+id+`"}]}`); rec.Code != http.StatusNotFound {
		t.Errorf("ordered while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodPost, "/purchasing/ordered", `{"lines":[]}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "restock_no_lines") {
		t.Errorf("no line: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/purchasing/ordered", `{"lines":[{"line_id":"`+id+`","quantity":"30000"}]}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"ordered"`) {
		t.Errorf("ordered: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/purchasing/declined", `{"line_ids":["`+id+`"]}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "restock_not_waiting") {
		t.Errorf("declining an ordered line: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/purchasing/lines/"+id+"/take-back", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"waiting"`) {
		t.Errorf("take back: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/purchasing/declined", `{"line_ids":["`+id+`"],"reason":"Not now"}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"declined"`) {
		t.Errorf("declined: %d %s", rec.Code, rec.Body)
	}
}

// From a point (#1028), over HTTP.
func TestFromAPointOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point, kitchen = "00000000-0000-0000-0000-0000000000c7", "00000000-0000-0000-0000-0000000000c8"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_shipment, created_at,
		updated_at) VALUES ($1, $3, 'Mira', 'UTC', '2026-01-01', false, now(), now()),
		($2, $3, 'Kitchen', 'UTC', '2026-01-01', true, now(), now())`, point, kitchen, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits().
		WithRestocking(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		on.ServeHTTP(rec, r)
		return rec
	}
	rec := do(http.MethodPost, "/stock/points/"+point+"/restocks",
		`{"lines":[{"product_id":"`+milk+`","quantity":"32","unit":"l"}]}`)
	var lines []api.RestockLine
	if err := json.NewDecoder(rec.Body).Decode(&lines); err != nil || len(lines) != 1 {
		t.Fatalf("ask: %d %v", rec.Code, err)
	}
	if rec := do(http.MethodPost, "/purchasing/from-point", `{"point_id":"`+kitchen+`","lines":[{"line_id":"`+
		lines[0].Id.String()+`"}]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("without the day: %d %s", rec.Code, rec.Body)
	}
	body := `{"point_id":"` + kitchen + `","needed_on":"2027-01-05","lines":[{"line_id":"` + lines[0].Id.String() + `"}]}`
	if rec := do(http.MethodPost, "/purchasing/from-point", body); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"requests":1`) || !strings.Contains(rec.Body.String(), `"status":"requested"`) {
		t.Errorf("from a point: %d %s", rec.Code, rec.Body)
	}
}

// An order made for a restocking and refunded whole, over HTTP: its line waits for another decision (#1409).
func TestARefundedRestockingOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point, kitchen = "00000000-0000-0000-0000-0000000000c7", "00000000-0000-0000-0000-0000000000c8"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_shipment, created_at,
		updated_at) VALUES ($1, $3, 'Mira', 'UTC', '2026-01-01', false, now(), now()),
		($2, $3, 'Kitchen', 'UTC', '2026-01-01', true, now(), now())`, point, kitchen, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO stock_balances (id, point_id, product_id, quantity, unit_price, last_in_at,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 40000, 0.001, now(), now(), now())`, kitchen, milk); err != nil {
		t.Fatal(err)
	}
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits().
		WithRestocking().WithOrdersToStock().WithShipments().WithSales(), web)
	post := func(target, body string, code int, into any) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		on.ServeHTTP(rec, r)
		if rec.Code != code {
			t.Fatalf("%s: %d %s", target, rec.Code, rec.Body)
		}
		if into != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
				t.Fatalf("%s: %v", target, err)
			}
		}
	}
	var lines []api.RestockLine
	post("/stock/points/"+point+"/restocks", `{"lines":[{"product_id":"`+milk+`","quantity":"32","unit":"l"}]}`,
		http.StatusOK, &lines)
	if len(lines) != 1 {
		t.Fatalf("asked = %+v", lines)
	}
	id := lines[0].Id.String()
	post("/purchasing/from-point", `{"point_id":"`+kitchen+`","needed_on":"2027-01-05","lines":[{"line_id":"`+id+`"}]}`,
		http.StatusOK, nil)
	var request string
	var seen time.Time
	if err := pool.QueryRow(ctx, `SELECT q.id::text, q.updated_at FROM restock_lines l JOIN requests q ON q.id = l.request_id
		WHERE l.id = $1`, id).Scan(&request, &seen); err != nil {
		t.Fatal(err)
	}
	from := "/stock/points/" + kitchen
	milkLine := `"lines":[{"product_id":"` + milk + `","quantity":"32","unit":"l"}]`
	var o api.Order
	post(from+"/requests/"+request+"/accept", `{"request_updated_at":"`+seen.Format(time.RFC3339Nano)+
		`","needed_on":"2027-01-05",`+milkLine+`}`, http.StatusCreated, &o)
	post(from+"/orders/"+o.Id.String()+"/complete", `{}`, http.StatusOK, &o)
	if o.ShipmentId == nil {
		t.Fatalf("completed = %+v", o)
	}
	post(from+"/shipments/"+o.ShipmentId.String()+"/cancel", "", http.StatusOK, nil)
	post(from+"/orders/"+o.Id.String()+"/refund", `{"reason":"Never came",`+milkLine+`}`, http.StatusOK, nil)
	var status, reason string
	if err := pool.QueryRow(ctx, `SELECT status, coalesce(reason, '') FROM restock_lines WHERE id = $1 AND request_id IS NULL`,
		id).Scan(&status, &reason); err != nil || status != "waiting" || reason != "Never came" {
		t.Errorf("the line = %q %q %v", status, reason, err)
	}
}

// Receiving what was ordered (#1030), over HTTP: the line is read only with the restocking feature.
func TestReceivingWhatWasOrderedOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithStockLimits().
		WithRestocking(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		on.ServeHTTP(rec, r)
		return rec
	}
	rec := do(http.MethodPost, "/stock/points/"+point+"/restocks",
		`{"lines":[{"product_id":"`+milk+`","quantity":"32","unit":"l"}]}`)
	var lines []api.RestockLine
	if err := json.NewDecoder(rec.Body).Decode(&lines); err != nil || len(lines) != 1 {
		t.Fatalf("ask: %d %v", rec.Code, err)
	}
	id := lines[0].Id.String()
	supply := `{"product_id":"` + milk + `","quantity":"32","unit":"l","price":"1","restock_line_id":"` + id + `"}`
	if rec := do(http.MethodPost, "/stock/points/"+point+"/supplies", supply); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "supply_restock_line") {
		t.Errorf("a waiting line: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/purchasing/ordered", `{"lines":[{"line_id":"`+id+`"}]}`); rec.Code != http.StatusOK {
		t.Fatalf("ordered: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/stock/points/"+point+"/supplies", supply); rec.Code != http.StatusCreated {
		t.Fatalf("received: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/purchasing/done", ""); !strings.Contains(rec.Body.String(), `"status":"received"`) {
		t.Errorf("done: %s", rec.Body)
	}
}

// The limits of a product at every point (#1232): 404 while the limits_tab_and_card flag is off; read with it
// on.
func TestProductLimitsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now()),
		       (gen_random_uuid(), $2, 'Soho', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var milk string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Dairy', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Milk', 'ml', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&milk); err != nil {
		t.Fatal(err)
	}
	server := func() *Server {
		return New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue().WithStock().
			WithStockLimits().WithRestocking()
	}
	off, on := Handler(server(), web), Handler(server().WithLimitsTabAndCard(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	for _, c := range []struct{ method, target, body string }{
		{http.MethodPut, "/products/" + milk + "/limits", `{"minimum":"10000","up_to":"40000"}`},
		{http.MethodPost, "/restocks", `{"lines":[{"product_id":"` + milk + `","quantity":"5","unit":"l"}]}`},
	} {
		if rec := do(on, c.method, "/stock/points/"+point+c.target, c.body); rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", c.method, c.target, rec.Code, rec.Body)
		}
	}
	target := "/products/" + milk + "/limits"
	if rec := do(off, http.MethodGet, target, ""); rec.Code != http.StatusNotFound {
		t.Errorf("while off: %d", rec.Code)
	}
	rec := do(on, http.MethodGet, target, "")
	var got []api.ProductLimit
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil || rec.Code != http.StatusOK || len(got) != 2 {
		t.Fatalf("the limits of the product: %d %+v %v", rec.Code, got, err)
	}
	if m := got[0]; m.PointId.String() != point || m.PointName != "Mira" || m.Available != "0.0000" || m.Limits == nil ||
		m.Limits.Minimum != "10000.0000" || m.Limits.UpTo != "40000.0000" || len(m.Coming) != 1 ||
		m.Coming[0].Kind != "asked" || m.Coming[0].Quantity != "5000.0000" {
		t.Errorf("Mira = %+v", m)
	}
	if o := got[1]; o.PointName != "Soho" || o.Limits != nil || o.Coming == nil || len(o.Coming) != 0 {
		t.Errorf("Soho = %+v", o)
	}
}
