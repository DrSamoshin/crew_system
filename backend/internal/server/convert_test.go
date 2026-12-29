package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// Conversions (#994): 404 while the conversion flag is off; converted over HTTP with it on.
func TestConversionsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var pack, coffee string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Coffee', now(), now()) RETURNING id),
		p AS (INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			SELECT gen_random_uuid(), $1, c.id, v.name, v.unit, true, now(), now()
			FROM c, (VALUES ('Kenya pack', 'pcs'), ('Coffee main', 'g')) AS v (name, unit) RETURNING id, name)
		SELECT (SELECT id::text FROM p WHERE name = 'Kenya pack'), (SELECT id::text FROM p WHERE name = 'Coffee main')`,
		costsOrgID).Scan(&pack, &coffee); err != nil {
		t.Fatal(err)
	}
	stockOnly := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithConversion(), web)
	do := func(h http.Handler, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target,
			strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := do(on, "/supplies", `{"product_id":"`+pack+`","quantity":"2","unit":"pcs","price":"28"}`); rec.Code != http.StatusCreated {
		t.Fatalf("a supply: %d %s", rec.Code, rec.Body)
	}
	body := `{"from_product_id":"` + pack + `","from_quantity":"1","from_unit":"pcs","to_product_id":"` + coffee +
		`","to_quantity":"1","to_unit":"kg"}`
	if rec := do(stockOnly, "/conversions", body); rec.Code != http.StatusNotFound {
		t.Errorf("a conversion while off: %d", rec.Code)
	}
	if rec := do(on, "/conversions", strings.Replace(body, `"from_quantity":"1"`, `"from_quantity":"3"`, 1)); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "conversion_available") || !strings.Contains(rec.Body.String(), `"available":"2.0000"`) {
		t.Errorf("more than is available: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, "/conversions", strings.Replace(body, `"to_unit":"kg"`, `"to_unit":"oz"`, 1)); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown unit: %d %s", rec.Code, rec.Body)
	}
	get := func(h http.Handler, query string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+"/conversions/preview?"+query, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	query := "from=" + pack + "&quantity=1&unit=pcs&to=" + coffee
	if rec := get(stockOnly, query); rec.Code != http.StatusNotFound {
		t.Errorf("a preview while off: %d", rec.Code)
	}
	// A pack that says nothing of what is inside, into grams: nothing is suggested.
	if rec := get(on, query); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"available":"2.0000"`) ||
		strings.Contains(rec.Body.String(), `"comes_out"`) {
		t.Errorf("a preview: %d %s", rec.Code, rec.Body)
	}
	if rec := get(on, query+"&to_unit=oz"); rec.Code != http.StatusBadRequest {
		t.Errorf("a preview with an unknown unit: %d %s", rec.Code, rec.Body)
	}
	rec := do(on, "/conversions", body)
	var got api.Conversion
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated ||
		got.From.Quantity != "1.0000" || got.To.Quantity != "1000.0000" || got.Amount == nil || *got.Amount != "28.0000" {
		t.Fatalf("a conversion: %d %s", rec.Code, rec.Body)
	}
	// The movements of what is taken show the conversion with the flag, and not without it.
	read := func(h http.Handler) string {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+"/products/"+pack, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("a product at the point: %d %s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if body := read(on); !strings.Contains(body, `"conversion":{`) || !strings.Contains(body, `"product_name":"Coffee main"`) ||
		!strings.Contains(body, `"cancellable":true`) {
		t.Errorf("the movements with the flag: %s", body)
	}
	if body := read(stockOnly); strings.Contains(body, `"conversion":`) {
		t.Errorf("the movements without the flag: %s", body)
	}
	if rec := do(stockOnly, "/conversions/"+got.Id.String()+"/cancel", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a cancellation while off: %d", rec.Code)
	}
	rec = do(on, "/conversions/"+got.Id.String()+"/cancel", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.CancelledAt == nil {
		t.Fatalf("cancelled: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, "/conversions/"+got.Id.String()+"/cancel", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "conversion_cancelled") {
		t.Errorf("cancelled twice: %d %s", rec.Code, rec.Body)
	}
}
