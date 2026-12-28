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

// What a point has to make over HTTP (#811): answered with the shipments feature, 404 without it.

func TestToMakeOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const asking, asked = "00000000-0000-0000-0000-0000000000c7", "00000000-0000-0000-0000-0000000000c8"
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $3, 'Mira', 'UTC', '2026-01-01', now(), now()), ($2, $3, 'Workshop', 'UTC', '2026-01-01', now(), now())`,
		asking, asked, costsOrgID); err != nil {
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
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithOrdersToStock(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithOrdersToStock().
		WithShipments(), web)
	do := func(h http.Handler, method, point, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rec := do(on, http.MethodPost, asking, "/requests", `{"point_id":"`+asked+`","needed_on":"2030-01-02",`+
		`"lines":[{"product_id":"`+croissant+`","quantity":"30","unit":"pcs"}]}`)
	var q api.Request
	if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("a request: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/requests/"+q.Id.String()+"/accept", ""); rec.Code != http.StatusOK {
		t.Fatalf("accepted: %d %s", rec.Code, rec.Body)
	}

	if rec := do(off, http.MethodGet, asked, "/to-make?date=2030-01-02", ""); rec.Code != http.StatusNotFound {
		t.Errorf("the plan while shipments is off: %d", rec.Code)
	}
	if rec := do(on, http.MethodGet, asked, "/to-make?date=2030-01-02", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "order_not_to_stock") {
		t.Errorf("the plan of a point that does not work to stock: %d %s", rec.Code, rec.Body)
	}
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_to_stock = true WHERE id = $1`, asked); err != nil {
		t.Fatal(err)
	}
	rec = do(on, http.MethodGet, asked, "/to-make?date=2030-01-02", "")
	var plan api.ToMake
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil || rec.Code != http.StatusOK ||
		plan.Date.String() != "2030-01-02" || len(plan.Products) != 1 {
		t.Fatalf("the plan: %d %s", rec.Code, rec.Body)
	}
	p := plan.Products[0]
	if p.Name != "Croissant" || p.Asked != "30.0000" || p.Available != "0.0000" || p.ToMake != "30.0000" || !p.Missing ||
		len(p.Requests) != 1 || p.Requests[0].RequestId != q.Id || p.Requests[0].CustomerPoint == nil ||
		p.Requests[0].CustomerPoint.Name != "Mira" || p.Requests[0].Customer != api.ToMakeRequestCustomerPoint {
		t.Errorf("croissants: %+v", p)
	}
	if rec := do(on, http.MethodGet, asked, "/to-make?date=2030-01-03", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"products":[]`) {
		t.Errorf("another day: %d %s", rec.Code, rec.Body)
	}

	// The shipments offered once an order is completed: the point's request, then a guest's needed earlier.
	if _, err := pool.Exec(ctx, `UPDATE requests SET needed_on = '2020-01-02' WHERE id = $1`, q.Id); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			SELECT gen_random_uuid(), org_id, category_id, 'flour', 'g', true, now(), now() FROM products
			WHERE name = 'Croissant'`,
		`UPDATE products SET recipe_yield = 10 WHERE name = 'Croissant'`,
		`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
			SELECT gen_random_uuid(), c.id, f.id, 1000, now(), now()
			FROM products c, products f WHERE c.name = 'Croissant' AND f.name = 'flour'`,
		`WITH r AS (INSERT INTO requests (id, point_id, customer, guest_name, guest_phone, guest_address, delivery_price,
				payment_method, needed_on, status, created_by, created_at, updated_at)
			SELECT gen_random_uuid(), '` + asked + `', 'guest', 'Anna', '+100', 'Main st 1', 5.00, 'cash', '2020-01-01',
				'accepted', created_by, now(), now() FROM requests LIMIT 1 RETURNING id)
		INSERT INTO request_lines (id, request_id, product_id, quantity, unit_price, created_at, updated_at)
			SELECT gen_random_uuid(), r.id, p.id, 2, 3.50, now(), now() FROM r, products p WHERE p.name = 'Croissant'`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	order := `{"lines":[{"product_id":"` + croissant + `","quantity":"20","unit":"pcs"}],` +
		`"made":[{"product_id":"` + croissant + `","quantity":"20","unit":"pcs"}]}`
	rec = do(off, http.MethodPost, asked, "/orders", order)
	var o api.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != http.StatusCreated || o.Offered != nil {
		t.Errorf("completed while shipments is off: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, asked, "/orders", `{"lines":[{"product_id":"`+croissant+`","quantity":"20","unit":"pcs"}]}`); rec.Code != http.StatusCreated ||
		strings.Contains(rec.Body.String(), `"offered"`) {
		t.Errorf("only opened: %d %s", rec.Code, rec.Body)
	}
	// Twenty made while off and twenty more now: two to the guest, thirty of thirty to Mira.
	rec = do(on, http.MethodPost, asked, "/orders", order)
	o = api.Order{}
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != http.StatusCreated || o.Offered == nil ||
		len(*o.Offered) != 2 {
		t.Fatalf("completed: %d %s", rec.Code, rec.Body)
	}
	g, m := (*o.Offered)[0], (*o.Offered)[1]
	if g.Customer != api.OfferedShipmentCustomerGuest || g.Guest == nil || g.Guest.Name != "Anna" || g.Guest.Phone != "+100" ||
		g.Guest.Address != "Main st 1" || g.Guest.DeliveryPrice != "5.00" || g.Guest.PaymentMethod != api.OfferedGuestPaymentMethodCash ||
		g.CustomerPoint != nil || len(g.Lines) != 1 || g.Lines[0].Quantity != "2.0000" || g.Lines[0].UnitPrice == nil ||
		*g.Lines[0].UnitPrice != "3.50" {
		t.Errorf("the guest's delivery: %+v", g)
	}
	if m.RequestId != q.Id || m.Customer != api.OfferedShipmentCustomerPoint || m.CustomerPoint == nil ||
		m.CustomerPoint.Name != "Mira" || m.Guest != nil || len(m.Lines) != 1 || m.Lines[0].Asked != "30.0000" ||
		m.Lines[0].Quantity != "30.0000" || m.Lines[0].UnitPrice != nil {
		t.Errorf("Mira's shipment: %+v", m)
	}
}
