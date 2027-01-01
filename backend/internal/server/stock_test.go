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

// The stock and inventory rights and the stock readers' endpoints (#778). costsFixture seeds the
// platform Administrator, who holds the stock rights (00019_stock_rights.sql), and an organisation.

func TestStockEndpointsFollowTheFlag(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	if _, err := pool.Exec(context.Background(), `INSERT INTO points (id, org_id, name, timezone, opens_on,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 'Mira', 'UTC', '2026-01-01', now(), now())`, costsOrgID); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles().WithStock(), web)
	for _, path := range []string{"/stock/points", "/stock/directory"} {
		for _, c := range []struct {
			h    http.Handler
			want int
		}{{off, http.StatusNotFound}, {on, http.StatusOK}} {
			r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+path, nil)
			r.Header.Set("Authorization", "Bearer "+bearer)
			rec := httptest.NewRecorder()
			c.h.ServeHTTP(rec, r)
			if rec.Code != c.want {
				t.Errorf("GET %s = %d %s, want %d", path, rec.Code, rec.Body, c.want)
			}
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/stock/points", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	on.ServeHTTP(rec, r)
	var points []api.StockPoint
	if err := json.NewDecoder(rec.Body).Decode(&points); err != nil || len(points) != 1 || points[0].Name != "Mira" ||
		!points[0].Stock || !points[0].Inventory {
		t.Errorf("points = %+v %v", points, err)
	}
}

// The points of Stock say where purchasing is held only with the limits_tab_and_card flag (#1231).
func TestStockPointsSayPurchasingWithTheFlag(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	if _, err := pool.Exec(context.Background(), `INSERT INTO points (id, org_id, name, timezone, opens_on,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 'Mira', 'UTC', '2026-01-01', now(), now())`, costsOrgID); err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{false, true} {
		srv := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock()
		if on {
			srv.WithLimitsTabAndCard()
		}
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/stock/points", nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		Handler(srv, web).ServeHTTP(rec, r)
		var points []api.StockPoint
		if err := json.NewDecoder(rec.Body).Decode(&points); err != nil || rec.Code != http.StatusOK || len(points) != 1 {
			t.Fatalf("limits_tab_and_card %v: %d %+v %v", on, rec.Code, points, err)
		}
		if got := points[0].Purchasing; (got != nil) != on || (on && !*got) {
			t.Errorf("limits_tab_and_card %v: purchasing = %v", on, got)
		}
	}
}

func TestStockAndInventoryOfferedWithTheFlag(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles().WithStock(), web)
	r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/rights", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	var features []api.RightsFeature
	if err := json.NewDecoder(rec.Body).Decode(&features); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("catalogue: %d %v", rec.Code, err)
	}
	got := map[string]string{}
	for _, f := range features {
		if f.Feature == "stock" || f.Feature == "inventory" {
			got[f.Feature+"@"+string(f.Level)] = strings.Join(f.Rights, ",")
		}
	}
	if len(got) != 2 || got["stock@point"] != "point.stock.view,point.stock.edit" ||
		got["inventory@point"] != "point.inventory.view,point.inventory.edit" {
		t.Errorf("stock and inventory offered = %v", got)
	}
}

// The purchasing rights are offered only with the stock_limits flag (#1015).
func TestPurchasingOfferedWithTheFlag(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	for _, c := range []struct {
		on   bool
		want string
	}{{false, ""}, {true, "point.purchasing.view,point.purchasing.edit"}} {
		srv := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles().WithStock()
		if c.on {
			srv.WithStockLimits()
		}
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/rights", nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		Handler(srv, web).ServeHTTP(rec, r)
		var features []api.RightsFeature
		if err := json.NewDecoder(rec.Body).Decode(&features); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("catalogue: %d %v", rec.Code, err)
		}
		got := ""
		for _, f := range features {
			if f.Feature == "purchasing" {
				if f.Level != "point" || got != "" {
					t.Errorf("purchasing offered as %+v", f)
				}
				got = strings.Join(f.Rights, ",")
			}
		}
		if got != c.want {
			t.Errorf("stock_limits %v: purchasing offered = %q, want %q", c.on, got, c.want)
		}
	}
}

// Supplies (#780): 404 while the flag is off; entered and cancelled over HTTP with it on.
func TestSuppliesOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	var flour string
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Groceries', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Flour', 'g', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&flour); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock(), web)
	do := func(h http.Handler, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target,
			strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	body := `{"product_id":"` + flour + `","quantity":"10","unit":"kg","total":"85"}`
	if rec := do(off, "/supplies", body); rec.Code != http.StatusNotFound {
		t.Errorf("a supply while off: %d", rec.Code)
	}
	if rec := do(off, "/supplies/00000000-0000-0000-0000-0000000000ff/cancel", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a cancellation while off: %d", rec.Code)
	}
	if rec := do(on, "/supplies", `{"product_id":"`+flour+`","quantity":"10","unit":"kg","total":"85","price":"8.5"}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "supply_price_one") {
		t.Errorf("a price and a total: %d %s", rec.Code, rec.Body)
	}
	rec := do(on, "/supplies", body)
	var got api.Supply
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated ||
		got.Quantity != "10000.0000" || got.Amount != "85.0000" || got.Price == nil || *got.Price != "8.5000" ||
		got.CancelledAt != nil {
		t.Fatalf("a supply: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, "/supplies/"+got.Id.String()+"/cancel", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.CancelledAt == nil {
		t.Fatalf("cancelled: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, "/supplies/"+got.Id.String()+"/cancel", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "supply_cancelled") {
		t.Errorf("cancelled twice: %d %s", rec.Code, rec.Body)
	}
}

func TestACountIsAppliedOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	var flour string
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Groceries', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Flour', 'g', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&flour); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rec := do(on, http.MethodPost, "/counts", `{}`)
	var c api.Count
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("a count: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodPost, "/counts/"+c.Id.String()+"/apply", ""); rec.Code != http.StatusNotFound {
		t.Errorf("applied while off: %d", rec.Code)
	}
	line := "/counts/" + c.Id.String() + "/lines/" + flour
	if rec := do(on, http.MethodPut, line, `{"counted":"2","unit":"kg"}`); rec.Code != http.StatusOK {
		t.Fatalf("a line: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, "/counts/"+c.Id.String()+"/apply", "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "count_price_missing") ||
		!strings.Contains(rec.Body.String(), "Flour") {
		t.Errorf("no price: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPut, line, `{"counted":"2","unit":"kg","unit_price":"1.20"}`); rec.Code != http.StatusOK {
		t.Fatalf("a line with a price: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, "/counts/"+c.Id.String()+"/apply", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != http.StatusOK || c.AppliedAt == nil ||
		c.Opening == nil || *c.Opening != "2.40" || c.NotCounted != 0 || len(c.Lines) != 1 || !c.Lines[0].Opening {
		t.Fatalf("applied: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/counts/"+c.Id.String()+"/apply", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "count_applied") {
		t.Errorf("applied twice: %d %s", rec.Code, rec.Body)
	}
}

func TestOrdersToStockOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	var croissant string
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_to_stock, created_at,
		updated_at) VALUES ($1, $2, 'Kitchen', 'UTC', '2026-01-01', true, now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id),
		f AS (INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
			SELECT gen_random_uuid(), $1, c.id, 'Flour', 'g', true, now(), now() FROM c RETURNING id, category_id),
		p AS (INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, recipe_yield, created_at,
			updated_at) SELECT gen_random_uuid(), $1, f.category_id, 'Croissant', 'pcs', true, 10, now(), now() FROM f
			RETURNING id)
		INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, f.id, 1000, now(), now() FROM p, f RETURNING product_id::text`,
		costsOrgID).Scan(&croissant); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithStock().WithOrdersToStock(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/stock/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	body := `{"lines":[{"product_id":"` + croissant + `","quantity":"45","unit":"pcs"}]}`
	if rec := do(off, http.MethodPost, "/orders", body); rec.Code != http.StatusNotFound {
		t.Errorf("an order while orders_to_stock is off: %d", rec.Code)
	}
	rec := do(on, http.MethodPost, "/orders", body)
	var o api.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != http.StatusCreated || o.Number != 1 ||
		len(o.Ingredients) != 1 || o.Ingredients[0].Leaves != "4500.0000" {
		t.Fatalf("an order: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodGet, "/orders/"+o.Id.String()+"?made="+croissant+":4", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != http.StatusOK ||
		o.Ingredients[0].Leaves != "400.0000" || o.Lines[0].Made == nil {
		t.Fatalf("with a made quantity: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/orders", `{"lines":[]}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "order_no_lines") {
		t.Errorf("no line: %d %s", rec.Code, rec.Body)
	}
	// Opened and completed in one call: the flour was never there, so it went short.
	rec = do(on, http.MethodPost, "/orders", `{"lines":[{"product_id":"`+croissant+`","quantity":"60","unit":"pcs"}],`+
		`"made":[{"product_id":"`+croissant+`","quantity":"57","unit":"pcs"}]}`)
	var done api.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &done); err != nil || rec.Code != http.StatusCreated ||
		done.Status != api.OrderStatusCompleted || done.Short == nil || len(*done.Short) != 1 {
		t.Fatalf("opened and completed: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodPost, "/orders/"+o.Id.String()+"/complete", `{"made":[]}`); rec.Code != http.StatusNotFound {
		t.Errorf("completed while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodPost, "/orders/"+o.Id.String()+"/complete", `{"made":[]}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "order_quantity") {
		t.Errorf("completed without made: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/orders/"+o.Id.String()+"/cancel", ""); rec.Code != http.StatusOK {
		t.Errorf("cancelled: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/orders/"+o.Id.String()+"/cancel", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "order_not_open") {
		t.Errorf("cancelled twice: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodGet, "/orders?status=cancelled", "")
	var list api.OrderList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list.Orders) != 1 {
		t.Errorf("the cancelled ones: %d %s", rec.Code, rec.Body)
	}
}

// Orders to ship (#938): refused while the shipments feature is off; opened, read and listed by type with it.
func TestOrdersToShipOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point, other = "00000000-0000-0000-0000-0000000000c7", "00000000-0000-0000-0000-0000000000c8"
	var flour string
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_to_stock,
		orders_shipment, created_at, updated_at) VALUES ($1, $3, 'Kitchen', 'UTC', '2026-01-01', true, true, now(), now()),
		($2, $3, 'Corner', 'UTC', '2026-01-01', false, false, now(), now())`, point, other, costsOrgID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Bakery', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Flour', 'g', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&flour); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO stock_balances (id, point_id, product_id, unit_price, quantity, last_in_at,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 0.002, 1000, now(), now(), now())`, point,
		flour); err != nil {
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
	body := `{"type":"shipment","customer_point_id":"` + other + `","needed_on":"2027-01-05","comment":"Gate",
		"lines":[{"product_id":"` + flour + `","quantity":"0.4","unit":"kg"}]}`
	if rec := do(off, http.MethodPost, "/orders", body); rec.Code != http.StatusBadRequest {
		t.Errorf("an order to ship while shipments is off: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/orders", strings.Replace(body, `"needed_on":"2027-01-05",`, "", 1)); rec.Code !=
		http.StatusBadRequest {
		t.Errorf("without the day needed: %d %s", rec.Code, rec.Body)
	}
	rec := do(on, http.MethodPost, "/orders", body)
	var o api.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil || rec.Code != http.StatusCreated || o.Type == nil ||
		*o.Type != api.OrderTypeShipment || o.CustomerPointName == nil || *o.CustomerPointName != "Corner" ||
		o.NeededOn == nil || len(o.Lines) != 1 || o.Lines[0].Missing == nil || *o.Lines[0].Missing != "0.0000" ||
		strings.Contains(rec.Body.String(), "from_stock") || strings.Contains(rec.Body.String(), "to_make") {
		t.Fatalf("an order to ship: %d %s", rec.Code, rec.Body)
	}
	// Opened and completed in one act (#1367): not for an order to stock, and refused whole while something is missing.
	if rec := do(on, http.MethodPost, "/orders", `{"complete":true,"lines":[{"product_id":"`+flour+
		`","quantity":"1","unit":"kg"}]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("complete of an order to stock: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/orders", strings.Replace(strings.Replace(body, `"0.4"`, `"9"`, 1),
		`"type":`, `"complete":true,"type":`, 1)); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), `"code":"order_missing"`) || !strings.Contains(rec.Body.String(), `"Flour"`) {
		t.Errorf("opened and completed while missing: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/orders", strings.Replace(body, other, point, 1)); rec.Code !=
		http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"order_customer"`) {
		t.Errorf("for the point itself: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodGet, "/orders/"+o.Id.String(), ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"type":"shipment"`) {
		t.Errorf("read: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodGet, "/orders/"+o.Id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("read while shipments is off: %d %s", rec.Code, rec.Body)
	}
	var list api.OrderList
	rec = do(on, http.MethodGet, "/orders?type=shipment", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list.Orders) != 1 {
		t.Errorf("orders to ship: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodGet, "/orders?type=to_stock", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Orders) != 0 {
		t.Errorf("orders to stock: %d %s", rec.Code, rec.Body)
	}
	rec = do(off, http.MethodGet, "/orders", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Orders) != 0 ||
		strings.Contains(rec.Body.String(), "type") {
		t.Errorf("listed while shipments is off: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodGet, "/orders?type=lunch", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown type: %d", rec.Code)
	}

	// The reserve (#923): with the feature the order takes 400 g of the flour, and says so; without it nothing.
	rec = do(on, http.MethodGet, "/products/"+flour, "")
	var page api.ProductStock
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK ||
		page.Balance.Reserved != "400.0000" || page.Balance.Available != "600.0000" || page.Reserving == nil ||
		len(*page.Reserving) != 1 || (*page.Reserving)[0].Use != api.Takes ||
		(*page.Reserving)[0].Number != o.Number {
		t.Errorf("the flour with the feature: %d %s", rec.Code, rec.Body)
	}
	rec = do(off, http.MethodGet, "/products/"+flour, "")
	page = api.ProductStock{}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK ||
		page.Balance.Reserved != "0.0000" || page.Reserving != nil {
		t.Errorf("the flour without the feature: %d %s", rec.Code, rec.Body)
	}

	// Changed (#925) only with the feature, then cancelled.
	change := `{"type":"shipment","customer_point_id":"` + other + `","needed_on":"2027-01-06",
		"lines":[{"product_id":"` + flour + `","quantity":"0.3","unit":"kg"}]}`
	if rec := do(off, http.MethodPut, "/orders/"+o.Id.String(), change); rec.Code != http.StatusNotFound {
		t.Errorf("changed while shipments is off: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPut, "/orders/"+o.Id.String(), strings.Replace(change, `"needed_on":"2027-01-06",`, "",
		1)); rec.Code != http.StatusBadRequest {
		t.Errorf("changed without the day needed: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPut, "/orders/"+o.Id.String(), strings.Replace(change, `"shipment"`, `"to_stock"`,
		1)); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"order_type_fixed"`) {
		t.Errorf("made one to stock: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPut, "/orders/"+o.Id.String(), change)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"planned":"300.0000"`) ||
		!strings.Contains(rec.Body.String(), `"needed_on":"2027-01-06"`) {
		t.Errorf("changed: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/orders/"+o.Id.String()+"/cancel", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"cancelled"`) {
		t.Errorf("cancelled: %d %s", rec.Code, rec.Body)
	}

	// Completed (#926): no payment between points, none taken while the feature is off; then its shipment.
	rec = do(on, http.MethodPost, "/orders", body)
	var next api.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &next); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("another order to ship: %d %s", rec.Code, rec.Body)
	}
	complete := "/orders/" + next.Id.String() + "/complete"
	if rec := do(off, http.MethodPost, complete, `{"payment_method":"cash"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a payment while shipments is off: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, complete, `{"payment_method":"cash"}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), `"code":"request_payment_method"`) {
		t.Errorf("a payment between points: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, complete, `{}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"shipment_status":"ready"`) ||
		!strings.Contains(rec.Body.String(), `"status":"completed"`) {
		t.Errorf("completed: %d %s", rec.Code, rec.Body)
	}
	// Flour has no recipe: asked above what is left, the rest is missing (#954), and it is not completed.
	rec = do(on, http.MethodPost, "/orders", strings.Replace(body, `"0.4"`, `"0.7"`, 1))
	var short api.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &short); err != nil || rec.Code != http.StatusCreated ||
		!strings.Contains(rec.Body.String(), `"missing":"100.0000"`) {
		t.Fatalf("an order with flour missing: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/orders/"+short.Id.String()+"/complete", `{}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), `"code":"order_missing"`) ||
		!strings.Contains(rec.Body.String(), `"missing":"100.0000"`) {
		t.Errorf("completed while missing: %d %s", rec.Code, rec.Body)
	}
}
