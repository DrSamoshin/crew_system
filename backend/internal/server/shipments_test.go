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

// Shipments over HTTP (#808, #911): the road of a completed order, answered with the shipments feature, 404
// without it; none is made by hand.

func TestShipmentsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const sender, receiver = "00000000-0000-0000-0000-0000000000c7", "00000000-0000-0000-0000-0000000000c8"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_shipment, created_at,
		updated_at) VALUES ($1, $3, 'Workshop', 'UTC', '2026-01-01', true, now(), now()),
		($2, $3, 'Mira', 'UTC', '2026-01-01', false, now(), now())`, sender, receiver, costsOrgID); err != nil {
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
	if _, err := pool.Exec(ctx, `INSERT INTO stock_balances (id, point_id, product_id, quantity, unit_price, last_in_at,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 30, 1.2, now(), now(), now())`, sender, croissant); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithOrdersToStock(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithOrdersToStock().
		WithShipments(), web)
	sales := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithOrdersToStock().
		WithShipments().WithSales(), web)
	leaving := func(h http.Handler) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/sales/points/"+sender+"/shipments", nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	do := func(h http.Handler, method, point, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := do(off, http.MethodGet, sender, "/shipments", ""); rec.Code != http.StatusNotFound {
		t.Errorf("the list while shipments is off: %d", rec.Code)
	}
	if rec := leaving(on); rec.Code != http.StatusNotFound {
		t.Errorf("what leaves while sales is off: %d", rec.Code)
	}
	// None is made by hand any more.
	if rec := do(on, http.MethodPost, sender, "/shipments", `{"point_id":"`+receiver+`","lines":[]}`); rec.Code ==
		http.StatusCreated {
		t.Errorf("a shipment made by hand: %d %s", rec.Code, rec.Body)
	}
	// An order to ship, completed: its shipment is ready with exactly its lines.
	rec := do(on, http.MethodPost, sender, "/orders", `{"type":"shipment","customer_point_id":"`+receiver+`",
		"needed_on":"2027-01-05","lines":[{"product_id":"`+croissant+`","quantity":"10","unit":"pcs"}]}`)
	var o api.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("an order to ship: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, sender, "/orders/"+o.Id.String()+"/complete", `{}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != http.StatusOK || o.ShipmentId == nil {
		t.Fatalf("completed: %d %s", rec.Code, rec.Body)
	}
	id := o.ShipmentId.String()
	var list api.ShipmentList
	rec = leaving(sales)
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list.Shipments) != 1 ||
		list.Timezone != "UTC" || list.Shipments[0].SinceAt.IsZero() || list.Shipments[0].OrderDate == nil ||
		list.Shipments[0].OrderNumber == nil || *list.Shipments[0].OrderNumber != o.Number ||
		list.Shipments[0].CustomerPoint == nil || list.Shipments[0].CustomerPoint.Name != "Mira" ||
		list.Shipments[0].NeededOn == nil || list.Shipments[0].NeededOn.String() != "2027-01-05" ||
		len(list.Shipments[0].Lines) != 1 || list.Shipments[0].Lines[0].Quantity != "10.0000" {
		t.Errorf("the Workshop's shipments out: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, sender, "/shipments/"+id+"/send", ""); rec.Code != http.StatusOK {
		t.Errorf("sent: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodGet, receiver, "/shipments?status=open", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list.Shipments) != 1 ||
		list.Shipments[0].Direction != api.In || list.Shipments[0].Status != api.ShipmentStatusOnTheWay {
		t.Errorf("Mira's shipments in: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodGet, sender, "/shipments?status=lost", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown status: %d", rec.Code)
	}
	// Cancelled on the way: it moves nothing and the order stays completed.
	if rec := do(on, http.MethodPost, sender, "/shipments/"+id+"/cancel", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"cancelled"`) {
		t.Errorf("cancelled: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodGet, sender, "/orders/"+o.Id.String(), ""); !strings.Contains(rec.Body.String(),
		`"status":"completed"`) || !strings.Contains(rec.Body.String(), `"shipment_status":"cancelled"`) {
		t.Errorf("the order after its shipment was cancelled: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, sender, "/shipments/"+id+"/cancel", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "shipment_not_open") {
		t.Errorf("cancelled twice: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodGet, receiver, "/shipments?status=cancelled", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Shipments) != 1 {
		t.Errorf("the cancelled ones: %d %s", rec.Code, rec.Body)
	}
}
