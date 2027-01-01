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

// The sales rights are offered only with the sales flag, and without the stock flag: selling is apart
// from stock (#1116). See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
func TestSalesOfferedWithTheFlag(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	for _, c := range []struct {
		on   bool
		want string
	}{{false, ""}, {true, "point.sales.view,point.sales.edit"}} {
		srv := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles()
		if c.on {
			srv.WithSales()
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
			if f.Feature == "sales" {
				if f.Level != "point" || got != "" {
					t.Errorf("sales offered as %+v", f)
				}
				got = strings.Join(f.Rights, ",")
			}
			if c.on && (f.Feature == "stock" || f.Feature == "prices") {
				t.Errorf("%s offered with sales on and stock off", f.Feature)
			}
		}
		if got != c.want {
			t.Errorf("sales %v: sales offered = %q, want %q", c.on, got, c.want)
		}
	}
}

// A guest's order (#1117): 404 while the flag is off; with it on the tiles are read and an order is written
// paid and in progress, with no stock feature.
func TestASaleOrderOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	var tea string
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_on_site, created_at,
		updated_at) VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', true, now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Drinks', now(), now()) RETURNING id),
		p AS (INSERT INTO products (id, org_id, category_id, name, base_unit, is_sold, created_at, updated_at)
			SELECT gen_random_uuid(), $1, c.id, 'Tea', 'pcs', true, now(), now() FROM c RETURNING id)
		INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $2, 'external', 2.50, '2026-01-01', now(), now() FROM p
		RETURNING product_id::text`, costsOrgID, point).Scan(&tea); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithSales(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/sales/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	body := `{"type":"on_site","payment_method":"card","lines":[{"product_id":"` + tea + `","quantity":"2","unit":"pcs"}]}`
	if rec := do(off, http.MethodGet, "/products", ""); rec.Code != http.StatusNotFound {
		t.Errorf("the tiles while off: %d", rec.Code)
	}
	if rec := do(off, http.MethodPost, "/orders", body); rec.Code != http.StatusNotFound {
		t.Errorf("an order while off: %d", rec.Code)
	}
	rec := do(on, http.MethodGet, "/products", "")
	var tiles api.SaleProductList
	if err := json.Unmarshal(rec.Body.Bytes(), &tiles); err != nil || rec.Code != http.StatusOK ||
		len(tiles.Products) != 1 || tiles.Products[0].Name != "Tea" || tiles.Products[0].CategoryName != "Drinks" ||
		tiles.Products[0].Price != "2.50" {
		t.Fatalf("the tiles: %d %s", rec.Code, rec.Body)
	}
	// The discounts the till chooses from (#1118): shown ones only.
	if _, err := pool.Exec(ctx, `INSERT INTO discounts (id, org_id, name, kind, value, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Staff', 'percent', 10, true, now(), now()),
		       (gen_random_uuid(), $1, 'Old', 'percent', 50, false, now(), now())`, costsOrgID); err != nil {
		t.Fatal(err)
	}
	if rec := do(off, http.MethodGet, "/discounts", ""); rec.Code != http.StatusNotFound {
		t.Errorf("the discounts while off: %d", rec.Code)
	}
	rec = do(on, http.MethodGet, "/discounts", "")
	var discounts api.SaleDiscountList
	if err := json.Unmarshal(rec.Body.Bytes(), &discounts); err != nil || rec.Code != http.StatusOK ||
		len(discounts.Discounts) != 1 || discounts.Discounts[0].Name != "Staff" || discounts.Discounts[0].Value != "10.00" {
		t.Fatalf("the discounts: %d %s", rec.Code, rec.Body)
	}
	staff := discounts.Discounts[0].Id.String()
	rec = do(on, http.MethodPost, "/orders", `{"type":"on_site","payment_method":"cash","discount_id":"`+staff+
		`","lines":[{"product_id":"`+tea+`","quantity":"2","unit":"pcs"}]}`)
	var discounted api.SaleOrder
	if err := json.Unmarshal(rec.Body.Bytes(), &discounted); err != nil || rec.Code != http.StatusCreated ||
		discounted.Total != "4.50" || discounted.Lines[0].DiscountName == nil || *discounted.Lines[0].DiscountName != "Staff" ||
		discounted.Lines[0].DiscountAmount == nil || *discounted.Lines[0].DiscountAmount != "0.50" {
		t.Fatalf("a discounted order: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, "/orders", body)
	var got api.SaleOrder
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated ||
		got.Number != 2 || got.Status != api.SaleOrderStatusOpen || got.PaymentMethod != api.SaleOrderPaymentMethodCard ||
		got.Total != "5.00" || got.PaidAt.IsZero() || len(got.Lines) != 1 || got.Lines[0].Name != "Tea" || got.Lines[0].Total != "5.00" {
		t.Fatalf("an order: %d %s", rec.Code, rec.Body)
	}
	for _, c := range []struct {
		body string
		code int
		want string
	}{
		{`{"type":"takeaway","payment_method":"card","lines":[{"product_id":"` + tea + `","quantity":"1","unit":"pcs"}]}`,
			http.StatusConflict, "sale_order_type"},
		{`{"type":"on_site","payment_method":"","lines":[{"product_id":"` + tea + `","quantity":"1","unit":"pcs"}]}`,
			http.StatusBadRequest, "sale_payment"},
		{`{"type":"to_stock","payment_method":"card","lines":[]}`, http.StatusBadRequest, "invalid_request"},
	} {
		if rec := do(on, http.MethodPost, "/orders", c.body); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", c.body, rec.Code, rec.Body)
		}
	}
	// A delivery (#1124): at a point with Shipment, with its guest and price, and no Paid and completed.
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_shipment = true WHERE id = $1`, point); err != nil {
		t.Fatal(err)
	}
	delivery := `{"type":"shipment","payment_method":"cash","delivery":{"guest_name":"Mantas","guest_phone":"+370",` +
		`"guest_address":"Gedimino 1","needed_on":"2099-01-01","delivery_price":"3.00"},"lines":[{"product_id":"` + tea +
		`","quantity":"1","unit":"pcs"}]}`
	rec = do(on, http.MethodPost, "/orders", delivery)
	var shipped api.SaleOrder
	if err := json.Unmarshal(rec.Body.Bytes(), &shipped); err != nil || rec.Code != http.StatusCreated ||
		shipped.Type != api.SaleOrderTypeShipment || shipped.Total != "5.50" || shipped.GuestName == nil ||
		*shipped.GuestName != "Mantas" || shipped.DeliveryPrice == nil || *shipped.DeliveryPrice != "3.00" {
		t.Fatalf("a delivery: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPost, "/orders", strings.Replace(delivery, `"type":"shipment",`, `"type":"shipment","complete":true,`, 1)); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "sale_delivery_complete") {
		t.Errorf("a delivery paid and completed: %d %s", rec.Code, rec.Body)
	}
}

// Tags and a comment on a guest's order (#1119) over HTTP: 404 while the flag is off; the shown tags, an order
// written with them and changed after.
func TestSaleOrderTagsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	var tea, staff string
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_on_site, created_at,
		updated_at) VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', true, now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Drinks', now(), now()) RETURNING id),
		p AS (INSERT INTO products (id, org_id, category_id, name, base_unit, is_sold, created_at, updated_at)
			SELECT gen_random_uuid(), $1, c.id, 'Tea', 'pcs', true, now(), now() FROM c RETURNING id)
		INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $2, 'external', 2.50, '2026-01-01', now(), now() FROM p
		RETURNING product_id::text`, costsOrgID, point).Scan(&tea); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO tags (id, org_id, name, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Staff', true, now(), now()) RETURNING id::text`, costsOrgID).Scan(&staff); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tags (id, org_id, name, is_active, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Old', false, now(), now())`, costsOrgID); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithSales(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/sales/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := do(off, http.MethodGet, "/tags", ""); rec.Code != http.StatusNotFound {
		t.Errorf("the tags while off: %d", rec.Code)
	}
	if rec := do(off, http.MethodPut, "/orders/00000000-0000-0000-0000-0000000000ff/tags", `{"tag_ids":[],"comment":""}`); rec.Code != http.StatusNotFound {
		t.Errorf("a change while off: %d", rec.Code)
	}
	rec := do(on, http.MethodGet, "/tags", "")
	var tags api.SaleTagList
	if err := json.Unmarshal(rec.Body.Bytes(), &tags); err != nil || rec.Code != http.StatusOK || len(tags.Tags) != 1 ||
		tags.Tags[0].Name != "Staff" {
		t.Fatalf("the tags: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, "/orders", `{"type":"on_site","payment_method":"cash","tag_ids":["`+staff+
		`"],"comment":"No sugar","lines":[{"product_id":"`+tea+`","quantity":"1","unit":"pcs"}]}`)
	var got api.SaleOrder
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated || len(got.Tags) != 1 ||
		got.Tags[0].Name != "Staff" || got.Comment != "No sugar" {
		t.Fatalf("an order with tags: %d %s", rec.Code, rec.Body)
	}
	target := "/orders/" + got.Id.String() + "/tags"
	rec = do(on, http.MethodPut, target, `{"tag_ids":[],"comment":"Ring twice"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || len(got.Tags) != 0 ||
		got.Comment != "Ring twice" || got.Total != "2.50" {
		t.Fatalf("changed: %d %s", rec.Code, rec.Body)
	}
	var old string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM tags WHERE name = 'Old'`).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if rec := do(on, http.MethodPut, target, `{"tag_ids":["`+old+`"],"comment":""}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "sale_tag") {
		t.Errorf("a hidden tag: %d %s", rec.Code, rec.Body)
	}
	if rec := do(on, http.MethodPut, target, `{"tag_ids":[],"comment":"`+strings.Repeat("a", 501)+`"}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "sale_comment") {
		t.Errorf("a long comment: %d %s", rec.Code, rec.Body)
	}
}

// Completing a guest's order and changing its type (#1120) over HTTP: 404 while the flag is off; with it on the
// type changes while in progress, the order is completed, and then neither happens again.
func TestCompletingASaleOrderOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const point = "00000000-0000-0000-0000-0000000000c7"
	var tea string
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, orders_on_site, orders_takeaway,
		created_at, updated_at) VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', true, true, now(), now())`, point, costsOrgID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Drinks', now(), now()) RETURNING id),
		p AS (INSERT INTO products (id, org_id, category_id, name, base_unit, is_sold, created_at, updated_at)
			SELECT gen_random_uuid(), $1, c.id, 'Tea', 'pcs', true, now(), now() FROM c RETURNING id)
		INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at, updated_at)
		SELECT gen_random_uuid(), p.id, $2, 'external', 2.50, '2026-01-01', now(), now() FROM p
		RETURNING product_id::text`, costsOrgID, point).Scan(&tea); err != nil {
		t.Fatal(err)
	}
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithSales(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+"/sales/points/"+point+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rec := do(on, http.MethodPost, "/orders", `{"type":"on_site","payment_method":"cash","lines":[{"product_id":"`+tea+
		`","quantity":"1","unit":"pcs"}]}`)
	var got api.SaleOrder
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("an order: %d %s", rec.Code, rec.Body)
	}
	base := "/orders/" + got.Id.String()
	if rec := do(off, http.MethodPost, base+"/complete", ""); rec.Code != http.StatusNotFound {
		t.Errorf("completing while off: %d", rec.Code)
	}
	if rec := do(off, http.MethodPut, base+"/type", `{"type":"takeaway"}`); rec.Code != http.StatusNotFound {
		t.Errorf("a type while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodPut, base+"/type", `{"type":"shipment"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown type: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPut, base+"/type", `{"type":"takeaway"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Type != api.SaleOrderTypeTakeaway {
		t.Fatalf("the type: %d %s", rec.Code, rec.Body)
	}
	// What a line takes of the product itself, which alone may come back (#1135): only of one kept in stock.
	for _, c := range []struct {
		kept bool
	}{{true}, {false}} {
		if _, err := pool.Exec(ctx, `UPDATE products SET is_stored = $2 WHERE id = $1`, tea, c.kept); err != nil {
			t.Fatal(err)
		}
		var open api.SaleOrder
		if rec := do(on, http.MethodGet, base, ""); rec.Code != http.StatusOK ||
			json.Unmarshal(rec.Body.Bytes(), &open) != nil || (open.Lines[0].FromStock != nil) != c.kept ||
			c.kept && *open.Lines[0].FromStock != open.Lines[0].Quantity {
			t.Errorf("the tea, kept in stock %v: %d %s", c.kept, rec.Code, rec.Body)
		}
	}
	rec = do(on, http.MethodPost, base+"/complete", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK ||
		got.Status != api.SaleOrderStatusCompleted || got.CompletedOn == nil || got.CompletedAt == nil {
		t.Fatalf("completed: %d %s", rec.Code, rec.Body)
	}
	for _, c := range []struct{ method, target, body string }{
		{http.MethodPost, base + "/complete", ""}, {http.MethodPut, base + "/type", `{"type":"on_site"}`},
	} {
		if rec := do(on, c.method, c.target, c.body); rec.Code != http.StatusConflict ||
			!strings.Contains(rec.Body.String(), "sale_order_not_open") {
			t.Errorf("%s %s after completion: %d %s", c.method, c.target, rec.Code, rec.Body)
		}
	}
	// Ship again (#1154): 404 while off; with it on only a delivery is shipped again, so an order on site is not found.
	if rec := do(off, http.MethodPost, base+"/ship-again", ""); rec.Code != http.StatusNotFound {
		t.Errorf("shipping again while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodPost, base+"/ship-again", ""); rec.Code != http.StatusNotFound {
		t.Errorf("shipping again an order on site: %d %s", rec.Code, rec.Body)
	}
	// Paid and completed in one act.
	rec = do(on, http.MethodPost, "/orders", `{"type":"on_site","payment_method":"card","complete":true,"lines":[{"product_id":"`+
		tea+`","quantity":"1","unit":"pcs"}]}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated ||
		got.Status != api.SaleOrderStatusCompleted {
		t.Fatalf("paid and completed: %d %s", rec.Code, rec.Body)
	}
	// A refund (#1123): 404 while off; with it on a line given back with a reason.
	var first api.SaleOrder
	if rec := do(on, http.MethodGet, base, ""); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &first) != nil {
		t.Fatalf("the first order: %d %s", rec.Code, rec.Body)
	}
	refund := `{"reason":"Cold","method":"card","lines":[{"line_id":"` + first.Lines[0].Id.String() + `","quantity":"1","unit":"pcs"}]}`
	if rec := do(off, http.MethodPost, base+"/refund", refund); rec.Code != http.StatusNotFound {
		t.Errorf("a refund while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodPost, base+"/refund", `{"reason":"`+strings.Repeat("a", 301)+`","lines":[]}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "refund_reason") {
		t.Errorf("a long reason: %d %s", rec.Code, rec.Body)
	}
	// How the money was given back is asked (#1364).
	if rec := do(on, http.MethodPost, base+"/refund", strings.Replace(refund, `"method":"card",`, "", 1)); rec.Code !=
		http.StatusBadRequest || !strings.Contains(rec.Body.String(), "refund_method") {
		t.Errorf("no method: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, base+"/refund", refund)
	var refunded api.SaleOrder
	if err := json.Unmarshal(rec.Body.Bytes(), &refunded); err != nil || rec.Code != http.StatusOK || refunded.Refunded == nil ||
		len(refunded.Refunds) != 1 || refunded.Refunds[0].Reason == nil || *refunded.Refunds[0].Reason != "Cold" ||
		refunded.Refunds[0].Method == nil || *refunded.Refunds[0].Method != api.SaleRefundMethodCard {
		t.Fatalf("refunded: %d %s", rec.Code, rec.Body)
	}
	// The day (#1122): 404 while off; the completed orders and what the day brought, by card.
	if rec := do(off, http.MethodGet, "/completed", ""); rec.Code != http.StatusNotFound {
		t.Errorf("the day while off: %d", rec.Code)
	}
	if rec := do(on, http.MethodGet, "/completed?type=to_stock", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown type: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodGet, "/completed?payment=card", "")
	var day api.SaleDay
	if err := json.Unmarshal(rec.Body.Bytes(), &day); err != nil || rec.Code != http.StatusOK || len(day.Orders) != 1 ||
		day.Count != 1 || day.Card != "2.50" || day.Cash != "0.00" {
		t.Fatalf("the day by card: %d %s", rec.Code, rec.Body)
	}
	// What the screens read (#1121): 404 while off; the orders in progress and an order.
	if rec := do(off, http.MethodGet, "/orders", ""); rec.Code != http.StatusNotFound {
		t.Errorf("in progress while off: %d", rec.Code)
	}
	if rec := do(off, http.MethodGet, base, ""); rec.Code != http.StatusNotFound {
		t.Errorf("an order while off: %d", rec.Code)
	}
	rec = do(on, http.MethodPost, "/orders", `{"type":"on_site","payment_method":"cash","lines":[{"product_id":"`+tea+
		`","quantity":"1","unit":"pcs"}]}`)
	var open api.SaleOrder
	if err := json.Unmarshal(rec.Body.Bytes(), &open); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("an open order: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodGet, "/orders", "")
	var list api.SaleOrderList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || list.Count != 1 ||
		len(list.Orders) != 1 || list.Orders[0].Id != open.Id {
		t.Fatalf("in progress: %d %s", rec.Code, rec.Body)
	}
	// What an order for a point is written from (#1367).
	if rec := do(off, http.MethodGet, "/for-a-point", ""); rec.Code != http.StatusNotFound {
		t.Errorf("for a point while off: %d", rec.Code)
	}
	rec = do(on, http.MethodGet, "/for-a-point", "")
	var from api.ForPoint
	if err := json.Unmarshal(rec.Body.Bytes(), &from); err != nil || rec.Code != http.StatusOK || from.Points == nil ||
		from.Products == nil || list.PointOrders == nil {
		t.Errorf("for a point: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodGet, base, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK ||
		got.Status != api.SaleOrderStatusCompleted || got.Refundable || got.BringsNow != "0.00" || got.Refunded == nil ||
		len(got.Refunds) != 1 {
		t.Fatalf("an order: %d %s", rec.Code, rec.Body)
	}
}
