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

// Shipments over HTTP (#808): answered with the shipments feature, 404 without it.

func TestShipmentsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const sender, receiver = "00000000-0000-0000-0000-0000000000c7", "00000000-0000-0000-0000-0000000000c8"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $3, 'Workshop', 'UTC', '2026-01-01', now(), now()), ($2, $3, 'Mira', 'UTC', '2026-01-01', now(), now())`,
		sender, receiver, costsOrgID); err != nil {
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
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithShipments(), web)
	do := func(h http.Handler, method, point, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	body := `{"point_id":"` + receiver + `","lines":[{"product_id":"` + croissant + `","quantity":"10","unit":"pcs"}]}`
	if rec := do(off, http.MethodPost, sender, "/shipments", body); rec.Code != http.StatusNotFound {
		t.Errorf("a shipment while shipments is off: %d", rec.Code)
	}
	if rec := do(off, http.MethodGet, sender, "/shipments", ""); rec.Code != http.StatusNotFound {
		t.Errorf("the list while shipments is off: %d", rec.Code)
	}
	// Nothing is there yet, so nothing is available.
	if rec := do(on, http.MethodPost, sender, "/shipments", body); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "shipment_available") {
		t.Errorf("above available: %d %s", rec.Code, rec.Body)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO stock_balances (id, point_id, product_id, quantity, unit_price, last_in_at,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 30, 1.2, now(), now(), now())`, sender, croissant); err != nil {
		t.Fatal(err)
	}
	rec := do(on, http.MethodPost, sender, "/shipments", body)
	var sh api.Shipment
	if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil || rec.Code != http.StatusCreated ||
		sh.Status != api.ShipmentStatusReady || sh.CustomerPoint == nil || sh.CustomerPoint.Name != "Mira" {
		t.Fatalf("a shipment: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, sender, "/shipments/"+sh.Id.String()+"/send", ""); rec.Code != http.StatusOK {
		t.Errorf("sent: %d %s", rec.Code, rec.Body)
	}
	var list api.ShipmentList
	rec = do(on, http.MethodGet, receiver, "/shipments?direction=in&status=open", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list.Shipments) != 1 ||
		list.Shipments[0].Direction != api.ShipmentDirectionIn || list.Shipments[0].Status != api.ShipmentStatusOnTheWay {
		t.Errorf("Mira's shipments in: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodGet, sender, "/shipments?status=lost", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown status: %d", rec.Code)
	}
	// The receiver sees what it would pay (#809), then receives it.
	rec = do(on, http.MethodGet, receiver, "/shipments/"+sh.Id.String()+"?accepted="+croissant+":9", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil || rec.Code != http.StatusOK || sh.Pays == nil ||
		*sh.Pays != "10.80" {
		t.Errorf("what Mira would pay: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodPost, receiver, "/shipments/"+sh.Id.String()+"/receive", `{"lines":[]}`); rec.Code != http.StatusNotFound {
		t.Errorf("received while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodPost, receiver, "/shipments/"+sh.Id.String()+"/receive", `{"lines":[]}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "shipment_accepted") {
		t.Errorf("received with no line: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, receiver, "/shipments/"+sh.Id.String()+"/receive",
		`{"lines":[{"product_id":"`+croissant+`","quantity":"9","unit":"pcs"}]}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil || rec.Code != http.StatusOK ||
		sh.Status != api.ShipmentStatusReceived || sh.Lines[0].Accepted == nil || *sh.Lines[0].Accepted != "9.0000" {
		t.Errorf("received: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, sender, "/shipments/"+sh.Id.String()+"/cancel", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "shipment_not_open") {
		t.Errorf("cancelled once received: %d %s", rec.Code, rec.Body)
	}
}
