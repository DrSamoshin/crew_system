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

// Deliveries to a guest over HTTP (#810, #911): the shipment of a completed order for a guest, answered with the
// shipments feature, 404 without it.

func TestDeliveriesOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_shipment, created_at,
		updated_at) VALUES ($1, $2, 'Workshop', 'UTC', '2026-01-01', true, now(), now())`, point, costsOrgID); err != nil {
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
	if _, err := pool.Exec(ctx, `INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'external', 2.60, '2026-01-01', now(), now())`,
		croissant, point); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO stock_balances (id, point_id, product_id, quantity, unit_price, last_in_at,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 30, 1.2, now(), now(), now())`, point, croissant); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithOrdersToStock(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithOrdersToStock().
		WithShipments(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	deliver := func() api.Shipment {
		t.Helper()
		rec := do(on, http.MethodPost, "/orders", `{"type":"shipment","needed_on":"2027-01-05","comment":"Ring",
			"guest":{"name":"Anna","phone":"+100","address":"Main st 1","delivery_price":"5"},
			"lines":[{"product_id":"`+croissant+`","quantity":"3","unit":"pcs"}]}`)
		var o api.Order
		if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != http.StatusCreated {
			t.Fatalf("an order for a guest: %d %s", rec.Code, rec.Body)
		}
		rec = do(on, http.MethodPost, "/orders/"+o.Id.String()+"/complete", `{"payment_method":"card"}`)
		if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != http.StatusOK || o.ShipmentId == nil {
			t.Fatalf("completed: %d %s", rec.Code, rec.Body)
		}
		rec = do(on, http.MethodGet, "/shipments/"+o.ShipmentId.String(), "")
		var sh api.Shipment
		if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("the delivery: %d %s", rec.Code, rec.Body)
		}
		return sh
	}
	sh := deliver()
	// What the guest paid is the order's: the lines at the external price and the delivery price.
	if sh.Customer != api.ShipmentCustomerGuest || sh.PaymentMethod == nil || *sh.PaymentMethod != api.ShipmentPaymentMethodCard ||
		sh.Sum == nil || *sh.Sum != "12.80" || sh.Lines[0].UnitPrice == nil || *sh.Lines[0].UnitPrice != "2.60" ||
		sh.Comment == nil || *sh.Comment != "Ring" {
		t.Errorf("a delivery: %+v", sh)
	}
	target := "/shipments/" + sh.Id.String()
	// None is paid by hand any more.
	if rec := do(on, http.MethodPost, target+"/payment", `{"payment_method":"card"}`); rec.Code == http.StatusOK {
		t.Errorf("paid by hand: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodPut, target+"/guest", `{"name":"Anna","phone":"+100","address":"Main st 2"}`); rec.Code !=
		http.StatusNotFound {
		t.Errorf("corrected while off: %d", rec.Code)
	}
	rec := do(on, http.MethodPut, target+"/guest", `{"name":"Anna","phone":"+100","address":"Main st 2","comment":"Gate"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil || rec.Code != http.StatusOK || sh.GuestAddress == nil ||
		*sh.GuestAddress != "Main st 2" || sh.Sum == nil || *sh.Sum != "12.80" {
		t.Errorf("the guest corrected: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, target+"/not-accepted", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "shipment_not_on_the_way") {
		t.Errorf("not accepted while ready: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, target+"/send", ""); rec.Code != http.StatusOK {
		t.Errorf("sent: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPut, target+"/guest", `{"name":"Anna","phone":"+100","address":"Main st 3"}`); rec.Code !=
		http.StatusConflict || !strings.Contains(rec.Body.String(), "shipment_not_ready") {
		t.Errorf("corrected once it left: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodPost, target+"/not-accepted", ""); rec.Code != http.StatusNotFound {
		t.Errorf("not accepted while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodPost, target+"/not-accepted", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"not_accepted"`) {
		t.Errorf("not accepted: %d %s", rec.Code, rec.Body)
	}
	// Another one delivered: received whole, nothing more leaves stock.
	second := deliver()
	var left string
	if err := pool.QueryRow(ctx, `SELECT sum(quantity)::numeric(14,4)::text FROM stock_balances WHERE product_id = $1`,
		croissant).Scan(&left); err != nil || left != "24.0000" {
		t.Errorf("croissants left after two orders = %s %v", left, err)
	}
	rec = do(on, http.MethodPost, "/shipments/"+second.Id.String()+"/deliver", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil || rec.Code != http.StatusOK ||
		sh.Status != api.ShipmentStatusReceived || sh.Lines[0].Accepted == nil || *sh.Lines[0].Accepted != "3.0000" {
		t.Errorf("delivered: %d %s", rec.Code, rec.Body)
	}
	if err := pool.QueryRow(ctx, `SELECT sum(quantity)::numeric(14,4)::text FROM stock_balances WHERE product_id = $1`,
		croissant).Scan(&left); err != nil || left != "24.0000" {
		t.Errorf("croissants left after the delivery = %s %v", left, err)
	}
	if rec := do(on, http.MethodPost, "/shipments/"+second.Id.String()+"/cancel", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "shipment_not_open") {
		t.Errorf("cancelled once delivered: %d %s", rec.Code, rec.Body)
	}
}
