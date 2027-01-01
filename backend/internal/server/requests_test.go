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

// Requests between points over HTTP (#806, #924): answered with the shipments feature, 404 without it; what others ask
// of a point, and accepting it together with its order, in Sales (#1369).

func TestRequestsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const asking, asked = "00000000-0000-0000-0000-0000000000c7", "00000000-0000-0000-0000-0000000000c8"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_shipment, created_at,
		updated_at) VALUES ($1, $3, 'Mira', 'UTC', '2026-01-01', false, now(), now()),
		($2, $3, 'Workshop', 'UTC', '2026-01-01', true, now(), now())`, asking, asked, costsOrgID); err != nil {
		t.Fatal(err)
	}
	var croissant string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Croissant', 'pcs', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&croissant); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithOrdersToStock().
		WithShipments().WithSales(), web)
	noSales := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithOrdersToStock().
		WithShipments(), web)
	if _, err := pool.Exec(ctx, `INSERT INTO stock_balances (id, point_id, product_id, quantity, unit_price, last_in_at,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 40, 1.2, now(), now(), now())`, asked, croissant); err != nil {
		t.Fatal(err)
	}
	do := func(h http.Handler, method, point, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	body := `{"point_id":"` + asked + `","needed_on":"2026-12-28","comment":"Morning",` +
		`"lines":[{"product_id":"` + croissant + `","quantity":"30","unit":"pcs"}]}`
	if rec := do(off, http.MethodPost, asking, "/requests", body); rec.Code != http.StatusNotFound {
		t.Errorf("a request while shipments is off: %d", rec.Code)
	}
	if rec := do(off, http.MethodGet, asking, "/requests", ""); rec.Code != http.StatusNotFound {
		t.Errorf("the list while shipments is off: %d", rec.Code)
	}
	sales := func(h http.Handler, point, query string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/sales/points/"+point+"/requests"+query, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := sales(off, asked, ""); rec.Code != http.StatusNotFound {
		t.Errorf("what is asked of a point while shipments is off: %d", rec.Code)
	}
	if rec := sales(noSales, asked, ""); rec.Code != http.StatusNotFound {
		t.Errorf("what is asked of a point while sales is off: %d", rec.Code)
	}
	// Nobody writes a request for a guest any more (#1369).
	if rec := do(on, http.MethodPost, asked, "/guest-requests", `{}`); rec.Code == http.StatusCreated ||
		rec.Code == http.StatusBadRequest {
		t.Errorf("a guest's request: %d %s", rec.Code, rec.Body)
	}

	rec := do(on, http.MethodPost, asking, "/requests", body)
	var q api.Request
	if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil || rec.Code != http.StatusCreated ||
		q.Status != api.RequestStatusNew || q.Point.Name != "Workshop" ||
		q.CustomerPoint.Name != "Mira" || q.Order != nil || len(q.Lines) != 1 ||
		q.Lines[0].Quantity != "30.0000" {
		t.Fatalf("a request: %d %s", rec.Code, rec.Body)
	}
	id := q.Id.String()
	if rec := do(on, http.MethodPost, asking, "/requests", `{"point_id":"`+asked+`","needed_on":"2026-12-28","lines":[]}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "request_no_lines") {
		t.Errorf("no line: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asking, "/requests", strings.Replace(body, asked, asking, 1)); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "request_point") {
		t.Errorf("of itself: %d %s", rec.Code, rec.Body)
	}
	var list api.RequestList
	read := func(rec *httptest.ResponseRecorder) []api.Request {
		t.Helper()
		list = api.RequestList{}
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("a list: %d %s", rec.Code, rec.Body)
		}
		return list.Requests
	}
	waiting := read(sales(on, asked, ""))
	if len(waiting) != 1 || waiting[0].Id != q.Id || waiting[0].UpdatedAt.IsZero() {
		t.Fatalf("what is asked of the Workshop = %+v", waiting)
	}
	if got := read(do(on, http.MethodGet, asked, "/requests", "")); len(got) != 0 {
		t.Errorf("what others ask stands in Stock: %+v", got)
	}
	if rec := sales(on, asked, "/"+id); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), id) {
		t.Errorf("one request: %d %s", rec.Code, rec.Body)
	}
	if rec := sales(noSales, asked, "/"+id); rec.Code != http.StatusNotFound {
		t.Errorf("one request while sales is off: %d", rec.Code)
	}
	accept := func(seen time.Time, quantity string) string {
		return `{"request_updated_at":"` + seen.Format(time.RFC3339Nano) + `","needed_on":"2026-12-29","comment":"Two boxes",` +
			`"lines":[{"product_id":"` + croissant + `","quantity":"` + quantity + `","unit":"pcs"}]}`
	}
	seen := waiting[0].UpdatedAt
	if rec := do(off, http.MethodPost, asked, "/requests/"+id+"/accept", accept(seen, "25")); rec.Code != http.StatusNotFound {
		t.Errorf("accepted while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodPost, asking, "/requests/"+id+"/accept", accept(seen, "25")); rec.Code != http.StatusNotFound {
		t.Errorf("accepted by the asking point: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/requests/"+id+"/accept", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("accepted without its order: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/requests/"+id+"/accept", accept(seen.Add(-time.Second), "25")); rec.Code !=
		http.StatusConflict || !strings.Contains(rec.Body.String(), "request_changed") {
		t.Errorf("accepted as it was before: %d %s", rec.Code, rec.Body)
	}
	var o api.Order
	rec = do(on, http.MethodPost, asked, "/requests/"+id+"/accept", accept(seen, "25"))
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != http.StatusCreated ||
		o.Status != api.OrderStatusOpen || len(o.Lines) != 1 || o.Lines[0].Planned != "25.0000" ||
		o.Lines[0].Asked == nil || *o.Lines[0].Asked != "30.0000" {
		t.Fatalf("accepted: %d %s", rec.Code, rec.Body)
	}
	got := read(sales(on, asked, "?answered=true"))
	if len(got) != 1 || got[0].Order == nil || got[0].Order.Id != o.Id || got[0].Order.Lines == nil ||
		len(*got[0].Order.Lines) != 1 || (*got[0].Order.Lines)[0].Quantity != "25.0000" ||
		got[0].Lines[0].Quantity != "30.0000" {
		t.Errorf("the accepted one = %+v", got)
	}
	// While its order is live it is not declined nor given another; once the order is cancelled, it is new again.
	if rec := do(on, http.MethodPost, asked, "/requests/"+id+"/decline", `{}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "request_not_declinable") {
		t.Errorf("declined with a live order: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/requests/"+id+"/accept", accept(got[0].UpdatedAt, "25")); rec.Code !=
		http.StatusConflict || !strings.Contains(rec.Body.String(), "request_not_new") {
		t.Errorf("a second order: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/orders/"+o.Id.String()+"/cancel", ""); rec.Code != http.StatusOK {
		t.Fatalf("its order cancelled: %d %s", rec.Code, rec.Body)
	}
	if waiting = read(sales(on, asked, "")); len(waiting) != 1 || waiting[0].Status != api.RequestStatusAccepted {
		t.Errorf("once its order is cancelled = %+v", waiting)
	}
	if rec := do(on, http.MethodPut, asking, "/requests/"+id, `{"needed_on":"2026-12-29","lines":[{"product_id":"`+
		croissant+`","quantity":"1","unit":"pcs"}]}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "request_not_new") {
		t.Errorf("changed once accepted: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, asked, "/requests/"+id+"/decline", `{"reason":"No flour"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil || rec.Code != http.StatusOK ||
		q.Status != api.RequestStatusDeclined || q.DeclineReason == nil || *q.DeclineReason != "No flour" {
		t.Fatalf("declined: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/requests/"+id+"/decline", `{}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "request_not_declinable") {
		t.Errorf("declined twice: %d %s", rec.Code, rec.Body)
	}
	if got := read(do(on, http.MethodGet, asking, "/requests", "")); len(got) != 0 {
		t.Errorf("the open ones = %+v", got)
	}
	if got := read(do(on, http.MethodGet, asking, "/requests?closed=true", "")); len(got) != 1 {
		t.Errorf("with the closed ones = %+v", got)
	}
}
