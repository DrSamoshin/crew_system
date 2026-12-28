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

// Deliveries to a guest over HTTP (#810): answered with the shipments feature, 404 without it.

func TestDeliveriesOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Workshop', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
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
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithShipments(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	body := `{"guest":{"name":"Anna","phone":"+100","address":"Main st 1","delivery_price":"5"},"comment":"Ring",` +
		`"lines":[{"product_id":"` + croissant + `","quantity":"3","unit":"pcs"}]}`
	if rec := do(off, http.MethodPost, "/shipments", body); rec.Code != http.StatusNotFound {
		t.Errorf("a delivery while shipments is off: %d", rec.Code)
	}
	rec := do(on, http.MethodPost, "/shipments", body)
	var sh api.Shipment
	if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil || rec.Code != http.StatusCreated ||
		sh.Customer != api.ShipmentCustomerGuest || sh.Paid == nil || *sh.Paid || sh.Sum == nil || *sh.Sum != "12.80" ||
		sh.Lines[0].UnitPrice == nil || *sh.Lines[0].UnitPrice != "2.60" || sh.Lines[0].Amount == nil || *sh.Lines[0].Amount != "7.80" {
		t.Fatalf("a delivery: %d %s", rec.Code, rec.Body)
	}
	target := "/shipments/" + sh.Id.String()
	if rec := do(on, http.MethodPost, target+"/send", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "delivery_unpaid") {
		t.Errorf("sent unpaid: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodPost, target+"/payment", `{"payment_method":"card"}`); rec.Code != http.StatusNotFound {
		t.Errorf("paid while off: %d", rec.Code)
	}
	rec = do(on, http.MethodPost, target+"/payment", `{"payment_method":"card"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil || rec.Code != http.StatusOK || sh.PaymentMethod == nil ||
		*sh.PaymentMethod != api.ShipmentPaymentMethodCard {
		t.Errorf("paid: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPut, target+"/guest", `{"name":"Anna","phone":"+100","address":"Main st 2","delivery_price":"6"}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "delivery_paid") {
		t.Errorf("delivery price changed once paid: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodPut, target+"/guest", `{"name":"Anna","phone":"+100","address":"Main st 2","delivery_price":"5"}`); rec.Code != http.StatusNotFound {
		t.Errorf("corrected while off: %d", rec.Code)
	}
	rec = do(on, http.MethodPut, target+"/guest", `{"name":"Anna","phone":"+100","address":"Main st 2","delivery_price":"5.00"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil || rec.Code != http.StatusOK || sh.GuestAddress == nil ||
		*sh.GuestAddress != "Main st 2" {
		t.Errorf("the guest corrected: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodPost, target+"/deliver", ""); rec.Code != http.StatusNotFound {
		t.Errorf("delivered while off: %d", rec.Code)
	}
	rec = do(on, http.MethodPost, target+"/deliver", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil || rec.Code != http.StatusOK ||
		sh.Status != api.ShipmentStatusReceived || sh.Lines[0].Accepted == nil || *sh.Lines[0].Accepted != "3.0000" {
		t.Errorf("delivered: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, target+"/cancel", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "shipment_not_open") {
		t.Errorf("cancelled once delivered: %d %s", rec.Code, rec.Body)
	}
}
