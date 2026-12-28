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

// Requests between points over HTTP (#806, #924): answered with the shipments feature, 404 without it.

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
	// A guest's request (#807): written down at the asked point, priced, never paid; accepting it opens its order.
	if rec := do(off, http.MethodGet, asked, "/guest-products", ""); rec.Code != http.StatusNotFound {
		t.Errorf("the guest's products while shipments is off: %d", rec.Code)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'external', 2.60, '2026-01-01', now(), now())`,
		croissant, asked); err != nil {
		t.Fatal(err)
	}
	var offered api.GuestProductList
	rec := do(on, http.MethodGet, asked, "/guest-products", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &offered); err != nil || rec.Code != http.StatusOK ||
		len(offered.Products) != 1 || offered.Products[0].Price != "2.60" {
		t.Errorf("the guest's products: %d %s", rec.Code, rec.Body)
	}
	guestBody := `{"guest_name":"Anna","guest_phone":"+100","guest_address":"Main st 1","delivery_price":"5",` +
		`"needed_on":"2026-12-28","lines":[{"product_id":"` + croissant + `","quantity":"3","unit":"pcs"}]}`
	if rec := do(off, http.MethodPost, asked, "/guest-requests", guestBody); rec.Code != http.StatusNotFound {
		t.Errorf("a guest's request while shipments is off: %d", rec.Code)
	}
	rec = do(on, http.MethodPost, asked, "/guest-requests", guestBody)
	var g api.Request
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil || rec.Code != http.StatusCreated || g.Sum == nil ||
		*g.Sum != "12.80" || len(g.Lines) != 1 || g.Lines[0].Amount == nil {
		t.Fatalf("a guest's request: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/requests/"+g.Id.String()+"/payment", `{"payment_method":"card"}`); rec.Code ==
		http.StatusOK {
		t.Errorf("a request paid: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, asked, "/requests/"+g.Id.String()+"/accept", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil || rec.Code != http.StatusOK || g.Order == nil ||
		g.Order.Status != api.RequestOrderStatusOpen {
		t.Errorf("accepted: %d %s", rec.Code, rec.Body)
	}

	rec = do(on, http.MethodPost, asking, "/requests", body)
	var q api.Request
	if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil || rec.Code != http.StatusCreated ||
		q.Status != api.RequestStatusNew || q.Direction != api.From || q.Point.Name != "Workshop" ||
		q.CustomerPoint == nil || q.CustomerPoint.Name != "Mira" || q.Order != nil || len(q.Lines) != 1 ||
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
	if rec := do(off, http.MethodPost, asked, "/requests/"+id+"/accept", ""); rec.Code != http.StatusNotFound {
		t.Errorf("accepted while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodPost, asking, "/requests/"+id+"/accept", ""); rec.Code != http.StatusNotFound {
		t.Errorf("accepted by the asking point: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, asked, "/requests/"+id+"/accept", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil || rec.Code != http.StatusOK || q.Order == nil {
		t.Fatalf("accepted: %d %s", rec.Code, rec.Body)
	}
	orderID := q.Order.Id.String()
	// While its order is live it is not declined nor given another; once the order is cancelled, it gets one again.
	if rec := do(on, http.MethodPost, asked, "/requests/"+id+"/decline", `{}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "request_not_declinable") {
		t.Errorf("declined with a live order: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/requests/"+id+"/order", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "request_ordered") {
		t.Errorf("a second order: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/orders/"+orderID+"/cancel", ""); rec.Code != http.StatusOK {
		t.Fatalf("its order cancelled: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodPost, asked, "/requests/"+id+"/order", ""); rec.Code != http.StatusNotFound {
		t.Errorf("an order opened while off: %d", rec.Code)
	}
	rec = do(on, http.MethodPost, asked, "/requests/"+id+"/order", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil || rec.Code != http.StatusOK || q.Order == nil ||
		q.Order.Id.String() == orderID || q.Order.Status != api.RequestOrderStatusOpen {
		t.Fatalf("a new order: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/orders/"+q.Order.Id.String()+"/cancel", ""); rec.Code != http.StatusOK {
		t.Fatalf("the new order cancelled: %d %s", rec.Code, rec.Body)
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
	var list api.RequestList
	rec = do(on, http.MethodGet, asked, "/requests", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list.Requests) != 1 ||
		list.Requests[0].Customer != api.RequestCustomerGuest {
		t.Errorf("the open ones: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodGet, asked, "/requests?closed=true", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list.Requests) != 2 ||
		list.Requests[1].Direction != api.To {
		t.Errorf("with the closed ones: %d %s", rec.Code, rec.Body)
	}
}
