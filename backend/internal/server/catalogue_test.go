package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The product categories and products endpoints (#767). costsFixture seeds the platform
// Administrator, who holds the catalog rights (00018_catalog_rights.sql), and an organisation.

func TestCatalogueAnswers404WhileOff(t *testing.T) {
	// Someone who would read and write the catalogue, so only the flag answers 404.
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithRoles(), web)
	base := "/v1/orgs/" + costsOrgID
	const id = "/00000000-0000-0000-0000-000000000001"
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, base+"/product-categories", nil),
		httptest.NewRequest(http.MethodPost, base+"/product-categories", strings.NewReader(`{"name":"Dairy"}`)),
		httptest.NewRequest(http.MethodPut, base+"/product-categories"+id, strings.NewReader(`{"name":"Dairy","hidden":false}`)),
		httptest.NewRequest(http.MethodDelete, base+"/product-categories"+id, nil),
		httptest.NewRequest(http.MethodGet, base+"/products", nil),
		httptest.NewRequest(http.MethodPost, base+"/products", strings.NewReader(`{"name":"Milk",
			"category_id":"00000000-0000-0000-0000-000000000001","base_unit":"ml","ingredient":true,"product":false}`)),
		httptest.NewRequest(http.MethodPut, base+"/products"+id, strings.NewReader(`{"name":"Milk",
			"category_id":"00000000-0000-0000-0000-000000000001","base_unit":"ml","ingredient":true,"product":false,
			"hidden":false}`)),
		httptest.NewRequest(http.MethodDelete, base+"/products"+id, nil),
		httptest.NewRequest(http.MethodGet, base+"/products"+id, nil),
		httptest.NewRequest(http.MethodGet, base+"/products"+id+"/ending-prices?ingredient=true&product=false&recipe=true", nil),
		httptest.NewRequest(http.MethodGet, base+"/products"+id+"/recipe", nil),
		httptest.NewRequest(http.MethodPut, base+"/products"+id+"/recipe", strings.NewReader(`{"lines":[]}`)),
		httptest.NewRequest(http.MethodGet, base+"/products"+id+"/prices"+id, nil),
		httptest.NewRequest(http.MethodPut, base+"/products"+id+"/prices"+id, strings.NewReader(`{"kind":"external"}`)),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM product_categories) +
		(SELECT count(*) FROM products) + (SELECT count(*) FROM product_point_prices)`).Scan(&n); err != nil || n != 0 {
		t.Errorf("the catalogue was written while the feature is off: %d %v", n, err)
	}
}

func TestCatalogueOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	code := func(rec *httptest.ResponseRecorder) string {
		var body struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return body.Code
	}

	rec := do(http.MethodPost, "/product-categories", `{"name":" Dairy "}`)
	var dairy struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Hidden   bool   `json:"hidden"`
		Products int    `json:"products"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &dairy); err != nil || rec.Code != http.StatusCreated ||
		dairy.Name != "Dairy" || dairy.Hidden {
		t.Fatalf("create a category: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, "/product-categories", `{"name":"DAIRY"}`); rec.Code != http.StatusConflict ||
		code(rec) != "product_category_name_taken" {
		t.Errorf("a name taken: %d %s", rec.Code, rec.Body)
	}

	rec = do(http.MethodPost, "/products", `{"name":"Milk","category_id":"`+dairy.ID+`","base_unit":"ml",
		"ingredient":true,"product":false}`)
	var milk map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &milk); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create a card: %d %s", rec.Code, rec.Body)
	}
	if milk["category_name"] != "Dairy" || milk["base_unit"] != "ml" || milk["ingredient"] != true ||
		milk["product"] != false || milk["hidden"] != false || milk["points_sold"] != float64(0) {
		t.Errorf("created = %v", milk)
	}
	if _, ok := milk["recipe_yield"]; ok {
		t.Errorf("a card with no recipe answers recipe_yield: %v", milk)
	}
	for _, c := range []struct{ body, code string }{
		{`{"name":"Cup","category_id":"` + dairy.ID + `","base_unit":"pcs","ingredient":false,"product":false}`, "product_marks"},
		{`{"name":"Cup","category_id":"` + dairy.ID + `","base_unit":"kg","ingredient":true,"product":false}`, "product_unit"},
		{`{"name":" ","category_id":"` + dairy.ID + `","base_unit":"pcs","ingredient":true,"product":false}`, "product_name"},
		{`{"name":"Cup","category_id":"` + dairy.ID + `","base_unit":"pcs","product":false}`, "invalid_request"},
	} {
		if rec := do(http.MethodPost, "/products", c.body); rec.Code != http.StatusBadRequest || code(rec) != c.code {
			t.Errorf("%s: %d %s, want 400 %s", c.body, rec.Code, rec.Body, c.code)
		}
	}
	if rec := do(http.MethodPost, "/products", `{"name":"milk","category_id":"`+dairy.ID+`","base_unit":"ml",
		"ingredient":true,"product":true}`); rec.Code != http.StatusConflict || code(rec) != "product_name_taken" {
		t.Errorf("a card's name taken: %d %s", rec.Code, rec.Body)
	}

	if rec := do(http.MethodGet, "/products?kind=products", ""); rec.Code != http.StatusOK ||
		strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("products only: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products?kind=everything", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown kind: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products?search="+strings.Repeat("a", 101), ""); rec.Code != http.StatusBadRequest {
		t.Errorf("a search of 101 characters: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPut, "/product-categories/"+dairy.ID, `{"name":"Dairy"}`); rec.Code != http.StatusBadRequest ||
		code(rec) != "invalid_request" {
		t.Errorf("a category's change without hidden: %d %s", rec.Code, rec.Body)
	}
	rec = do(http.MethodGet, "/products?search=MIL&kind=ingredients&category="+dairy.ID, "")
	var list []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list) != 1 ||
		list[0]["name"] != "Milk" {
		t.Errorf("search: %d %s", rec.Code, rec.Body)
	}

	id := milk["id"].(string)
	if rec := do(http.MethodPut, "/products/"+id, `{"name":"Milk","category_id":"`+dairy.ID+`",
		"base_unit":"ml","ingredient":true,"product":false}`); rec.Code != http.StatusBadRequest ||
		code(rec) != "invalid_request" {
		t.Errorf("a card's change without hidden: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPut, "/products/"+id, `{"name":"Whole milk","category_id":"`+dairy.ID+`",
		"base_unit":"ml","ingredient":true,"product":false,"hidden":true}`); rec.Code != http.StatusOK {
		t.Errorf("hide the card: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products", ""); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("a hidden card is listed by default: %s", rec.Body)
	}
	if rec := do(http.MethodGet, "/products?hidden=true", ""); !strings.Contains(rec.Body.String(), "Whole milk") {
		t.Errorf("a hidden card is not listed on request: %s", rec.Body)
	}
	rec = do(http.MethodPost, "/products", `{"name":"Cream","category_id":"`+dairy.ID+`","base_unit":"ml",
		"ingredient":true,"product":false}`)
	var cream struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cream); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create a shown card: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products?hidden=true", ""); strings.Contains(rec.Body.String(), "Cream") {
		t.Errorf("a shown card is listed among the hidden: %s", rec.Body)
	}
	if rec := do(http.MethodDelete, "/products/"+cream.ID, ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete the shown card: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodDelete, "/product-categories/"+dairy.ID, ""); rec.Code != http.StatusConflict ||
		code(rec) != "product_category_has_products" {
		t.Errorf("delete a category with a card: %d %s", rec.Code, rec.Body)
	}
	rec = do(http.MethodPost, "/products", `{"name":"Latte","category_id":"`+dairy.ID+`","base_unit":"pcs",
		"ingredient":false,"product":true}`)
	var latte map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &latte); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create a latte: %d %s", rec.Code, rec.Body)
	}
	recipePath := "/products/" + latte["id"].(string) + "/recipe"
	if rec := do(http.MethodPut, recipePath, `{"yield":"1"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a recipe without lines: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPut, recipePath, `{"yield":"1","lines":[{"input_product_id":"`+id+`","quantity":"100",
		"unit":"g"}]}`); rec.Code != http.StatusBadRequest || code(rec) != "recipe_unit" {
		t.Errorf("milk in grams: %d %s", rec.Code, rec.Body)
	}
	rec = do(http.MethodPut, recipePath, `{"yield":"2","minutes":"3","lines":[{"input_product_id":"`+id+`",
		"quantity":"0.5","unit":"l"}]}`)
	var saved struct {
		Yield   string `json:"yield"`
		Minutes string `json:"minutes"`
		Lines   []struct {
			Quantity string `json:"quantity"`
			PerOne   string `json:"per_one"`
		} `json:"lines"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil || rec.Code != http.StatusOK ||
		saved.Yield != "2.0000" || saved.Minutes != "3.00" || len(saved.Lines) != 1 ||
		saved.Lines[0].Quantity != "500.0000" || saved.Lines[0].PerOne != "250.0000" {
		t.Errorf("save a recipe: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, recipePath, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(),
		`"per_one":"250.0000"`) {
		t.Errorf("read the recipe: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodDelete, "/products/"+id, ""); rec.Code != http.StatusConflict || code(rec) != "product_in_use" ||
		!strings.Contains(rec.Body.String(), `"uses":[{"kind":"recipe"`) || !strings.Contains(rec.Body.String(), `"name":"Latte"`) {
		t.Errorf("delete a card in a recipe: %d %s", rec.Code, rec.Body)
	}
	// The same is said before deleting is asked (#1392).
	if rec := do(http.MethodGet, "/products/"+id+"/uses", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `[{"kind":"recipe"`) {
		t.Errorf("where a card is in use: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/product-categories/"+dairy.ID+"/open-counts", ""); rec.Code != http.StatusOK ||
		strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("the open counts of a category: %d %s", rec.Code, rec.Body)
	}
	// Prices of the latte at a point.
	const pointID = "00000000-0000-0000-0000-0000000000f7"
	if _, err := pool.Exec(context.Background(), `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at,
		updated_at) VALUES ($1, $2, 'Mira', 'UTC', '2026-01-01', now(), now())`, pointID, costsOrgID); err != nil {
		t.Fatal(err)
	}
	pricesPath := "/products/" + latte["id"].(string) + "/prices/" + pointID
	if rec := do(http.MethodPut, pricesPath, `{"kind":"wholesale","price":"1"}`); rec.Code != http.StatusBadRequest ||
		code(rec) != "invalid_request" {
		t.Errorf("an unknown kind of price: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPut, pricesPath, `{"kind":"external","price":"1.234"}`); rec.Code != http.StatusBadRequest ||
		code(rec) != "price_amount" {
		t.Errorf("three decimals: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPut, pricesPath, `{"kind":"internal","price":"1"}`); rec.Code != http.StatusConflict ||
		code(rec) != "price_needs_recipe" {
		t.Errorf("an internal price of a latte: %d %s", rec.Code, rec.Body)
	}
	rec = do(http.MethodPut, pricesPath, `{"kind":"external","price":"3.5"}`)
	var prices struct {
		External struct {
			Price    string `json:"price"`
			StartsOn string `json:"starts_on"`
		} `json:"external"`
		History []map[string]any `json:"history"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &prices); err != nil || rec.Code != http.StatusOK ||
		prices.External.Price != "3.50" || len(prices.History) != 1 {
		t.Errorf("set the external price: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPut, pricesPath, `{"kind":"external"}`); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), `"price"`) {
		t.Errorf("withdraw it today: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, pricesPath, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(),
		`"kind":"external"`) {
		t.Errorf("read the prices: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products/"+latte["id"].(string)+"/uses", ""); rec.Code != http.StatusOK ||
		strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("a card with a price of the past is in use: %d %s", rec.Code, rec.Body)
	}
	// The latte opened as a card (#770): its details and its recipe, with the points as a list.
	rec = do(http.MethodGet, "/products/"+latte["id"].(string), "")
	var card struct {
		Product struct {
			Name string `json:"name"`
		} `json:"product"`
		Sale     string           `json:"sale"`
		OnHand   string           `json:"on_hand"`
		GoesInto []map[string]any `json:"goes_into"`
		Recipe   *struct {
			Lines []struct {
				InputName string `json:"input_name"`
				PerOne    string `json:"per_one"`
			} `json:"lines"`
		} `json:"recipe"`
		Points []map[string]any `json:"points"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &card); err != nil || rec.Code != http.StatusOK ||
		card.Product.Name != "Latte" || card.Sale != "recipe" || card.OnHand != "0.0000" || card.GoesInto == nil ||
		card.Points == nil || card.Recipe == nil || len(card.Recipe.Lines) != 1 ||
		card.Recipe.Lines[0].InputName != "Whole milk" || card.Recipe.Lines[0].PerOne != "250.0000" {
		t.Errorf("open the latte: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products/"+id, ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"sale":"not_sold"`) || strings.Contains(rec.Body.String(), `"recipe":`) {
		t.Errorf("open the milk: %d %s", rec.Code, rec.Body)
	}
	// Which prices would end without the Product mark (#845): none, the external price was withdrawn.
	if rec := do(http.MethodGet, "/products/"+latte["id"].(string)+"/ending-prices?ingredient=false&product=false&recipe=true",
		""); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("ending prices: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products/"+latte["id"].(string)+"/ending-prices?ingredient=true&product=true&recipe=false",
		""); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("ending prices without the recipe: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products/"+latte["id"].(string)+"/ending-prices?ingredient=false", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("ending prices without the marks: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products/00000000-0000-0000-0000-0000000000e1", ""); rec.Code != http.StatusNotFound {
		t.Errorf("open a card that is not there: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/products/"+latte["id"].(string)+"?point=00000000-0000-0000-0000-0000000000e2",
		""); rec.Code != http.StatusNotFound {
		t.Errorf("a point that is not offered: %d %s", rec.Code, rec.Body)
	}
	if _, err := pool.Exec(context.Background(), `DELETE FROM product_point_prices`); err != nil {
		t.Fatal(err)
	}
	if rec := do(http.MethodPut, recipePath, `{"lines":[]}`); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), "yield") {
		t.Errorf("remove the recipe: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodDelete, "/products/"+latte["id"].(string), ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete the latte: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodDelete, "/products/"+id, ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete a card used nowhere: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodDelete, "/product-categories/"+dairy.ID, ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete an empty category: %d %s", rec.Code, rec.Body)
	}
}

// What is inside one piece of a card, the pack_contents feature (#989): taken and answered with it,
// neither taken nor answered without it.
func TestPackContentsOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	for _, on := range []bool{false, true} {
		srv := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue()
		suffix := " off"
		if on {
			srv.WithPackContents()
			suffix = " on"
		}
		h := Handler(srv, web)
		do := func(method, target, body string) *httptest.ResponseRecorder {
			t.Helper()
			r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer "+bearer)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			return rec
		}
		var category struct {
			ID string `json:"id"`
		}
		rec := do(http.MethodPost, "/product-categories", `{"name":"Packs`+suffix+`"}`)
		if err := json.Unmarshal(rec.Body.Bytes(), &category); err != nil || rec.Code != http.StatusCreated {
			t.Fatalf("a category: %d %s", rec.Code, rec.Body)
		}
		card := func(name, unit, contents string) string {
			return `{"name":"` + name + suffix + `","category_id":"` + category.ID + `","base_unit":"` + unit +
				`","ingredient":true,"product":false` + contents + `}`
		}
		rec = do(http.MethodPost, "/products", card("Milk pack", "pcs", `,"content_quantity":"1000","content_unit":"ml"`))
		var created map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != http.StatusCreated {
			t.Fatalf("%s: create: %d %s", suffix, rec.Code, rec.Body)
		}
		id := created["id"].(string)
		var stored string
		if err := pool.QueryRow(context.Background(), `SELECT COALESCE(content_quantity::text, '') || '|' ||
			COALESCE(content_unit, '') FROM products WHERE id = $1`, id).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if !on {
			if _, ok := created["content_quantity"]; ok || stored != "|" {
				t.Errorf("off: created %v, stored %q", created, stored)
			}
			// Set in the database, still not answered.
			if _, err := pool.Exec(context.Background(), `UPDATE products SET content_quantity = 1000,
				content_unit = 'ml' WHERE id = $1`, id); err != nil {
				t.Fatal(err)
			}
			rec = do(http.MethodGet, "/products/"+id, "")
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "content_") {
				t.Errorf("off: the card answers contents: %d %s", rec.Code, rec.Body)
			}
			// A change without them keeps them; refused ones are not even read.
			rec = do(http.MethodPut, "/products/"+id, strings.TrimSuffix(card("Milk pack", "pcs",
				`,"content_quantity":"-1","content_unit":"kg"`), "}")+`,"hidden":false}`)
			if err := pool.QueryRow(context.Background(), `SELECT COALESCE(content_quantity::text, '') || '|' ||
				COALESCE(content_unit, '') FROM products WHERE id = $1`, id).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "content_") || stored != "1000.0000|ml" {
				t.Errorf("off: a change: %d %s, stored %q", rec.Code, rec.Body, stored)
			}
			continue
		}
		if created["content_quantity"] != "1000.0000" || created["content_unit"] != "ml" || stored != "1000.0000|ml" {
			t.Errorf("on: created %v, stored %q", created, stored)
		}
		rec = do(http.MethodGet, "/products/"+id, "")
		var opened struct {
			Product map[string]any `json:"product"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &opened); err != nil || rec.Code != http.StatusOK ||
			opened.Product["content_quantity"] != "1000.0000" || opened.Product["content_unit"] != "ml" {
			t.Errorf("on: the card: %d %s", rec.Code, rec.Body)
		}
		rec = do(http.MethodGet, "/products?search=Milk%20pack", "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"content_quantity":"1000.0000"`) {
			t.Errorf("on: the list: %d %s", rec.Code, rec.Body)
		}
		for _, c := range []struct{ what, body string }{
			{"a card in grams", card("Flour", "g", `,"content_quantity":"1000","content_unit":"g"`)},
			{"zero", card("Can", "pcs", `,"content_quantity":"0","content_unit":"ml"`)},
			{"kilograms", card("Can", "pcs", `,"content_quantity":"6","content_unit":"kg"`)},
			{"no unit", card("Can", "pcs", `,"content_quantity":"330"`)},
		} {
			rec := do(http.MethodPost, "/products", c.body)
			var body struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if rec.Code != http.StatusBadRequest || body.Code != "product_contents" {
				t.Errorf("on: %s: %d %s, want 400 product_contents", c.what, rec.Code, rec.Body)
			}
		}
		// Pieces inside a piece (#1402).
		rec = do(http.MethodPost, "/products", card("Box of tea", "pcs", `,"content_quantity":"20","content_unit":"pcs"`))
		if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"content_quantity":"20.0000"`) ||
			!strings.Contains(rec.Body.String(), `"content_unit":"pcs"`) {
			t.Errorf("on: a box of 20 pieces: %d %s", rec.Code, rec.Body)
		}
		// A change that leaves them out clears them.
		rec = do(http.MethodPut, "/products/"+id, strings.TrimSuffix(card("Milk pack", "pcs", ""), "}")+`,"hidden":false}`)
		if err := pool.QueryRow(context.Background(), `SELECT COALESCE(content_quantity::text, '') || '|' ||
			COALESCE(content_unit, '') FROM products WHERE id = $1`, id).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "content_") || stored != "|" {
			t.Errorf("on: cleared: %d %s, stored %q", rec.Code, rec.Body, stored)
		}
	}
}

// The Consumable mark on a card, the consumables feature (#1104): taken and answered with it, the list
// filtered by it and a consumable's card naming the products it goes with; refused and not answered
// without it.
func TestConsumablesOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	for _, on := range []bool{false, true} {
		srv := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue()
		suffix := " off"
		if on {
			srv.WithConsumables()
			suffix = " on"
		}
		h := Handler(srv, web)
		do := func(method, target, body string) *httptest.ResponseRecorder {
			t.Helper()
			r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer "+bearer)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			return rec
		}
		code := func(rec *httptest.ResponseRecorder) string {
			var body struct {
				Code string `json:"code"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			return body.Code
		}
		var category struct {
			ID string `json:"id"`
		}
		rec := do(http.MethodPost, "/product-categories", `{"name":"Packaging`+suffix+`"}`)
		if err := json.Unmarshal(rec.Body.Bytes(), &category); err != nil || rec.Code != http.StatusCreated {
			t.Fatalf("a category: %d %s", rec.Code, rec.Body)
		}
		card := func(name, marks string) string {
			return `{"name":"` + name + suffix + `","category_id":"` + category.ID + `","base_unit":"pcs",` + marks + `}`
		}

		if !on {
			rec = do(http.MethodPost, "/products", card("Cup", `"ingredient":false,"product":false,"consumable":true`))
			if rec.Code != http.StatusBadRequest || code(rec) != "product_marks" {
				t.Errorf("off: a consumable: %d %s, want 400 product_marks", rec.Code, rec.Body)
			}
			rec = do(http.MethodPost, "/products", card("Lid", `"ingredient":true,"product":false`))
			if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "consumable") {
				t.Errorf("off: an ingredient: %d %s", rec.Code, rec.Body)
			}
			rec = do(http.MethodGet, "/products?kind=consumables", "")
			if rec.Code != http.StatusBadRequest || code(rec) != "invalid_request" {
				t.Errorf("off: the Consumables filter: %d %s", rec.Code, rec.Body)
			}
			if n := countRows(t, pool, `SELECT count(*) FROM products WHERE is_consumable`); n != 0 {
				t.Errorf("off: %d consumables were written", n)
			}
			continue
		}

		rec = do(http.MethodPost, "/products", card("Cup", `"ingredient":false,"product":false,"consumable":true`))
		var cup map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &cup); err != nil || rec.Code != http.StatusCreated ||
			cup["consumable"] != true || cup["ingredient"] != false || cup["product"] != false {
			t.Fatalf("on: a consumable: %d %s", rec.Code, rec.Body)
		}
		rec = do(http.MethodPost, "/products", card("Latte", `"ingredient":false,"product":true`))
		var latte map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &latte); err != nil || rec.Code != http.StatusCreated ||
			latte["consumable"] != false {
			t.Fatalf("on: a product: %d %s", rec.Code, rec.Body)
		}
		rec = do(http.MethodPost, "/products", card("Lid", `"ingredient":true,"product":false,"consumable":true`))
		if rec.Code != http.StatusBadRequest || code(rec) != "product_consumable_alone" {
			t.Errorf("on: Consumable with Ingredient: %d %s, want 400 product_consumable_alone", rec.Code, rec.Body)
		}

		rec = do(http.MethodGet, "/products?kind=consumables", "")
		var list []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list) != 1 ||
			list[0]["id"] != cup["id"] {
			t.Errorf("on: the Consumables filter: %d %s", rec.Code, rec.Body)
		}

		if _, err := pool.Exec(context.Background(), `INSERT INTO product_consumables (id, product_id, order_type,
			consumable_id, quantity, created_at, updated_at) VALUES (gen_random_uuid(), $1, 'takeaway', $2, 1, now(),
			now())`, latte["id"], cup["id"]); err != nil {
			t.Fatal(err)
		}
		rec = do(http.MethodGet, "/products/"+cup["id"].(string), "")
		var opened struct {
			Product  map[string]any      `json:"product"`
			GoesWith []map[string]string `json:"goes_with"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &opened); err != nil || rec.Code != http.StatusOK ||
			opened.Product["consumable"] != true || len(opened.GoesWith) != 1 ||
			opened.GoesWith[0]["name"] != "Latte"+suffix {
			t.Errorf("on: the consumable's card: %d %s", rec.Code, rec.Body)
		}

		// Taking the mark off while it goes with a product names the product.
		rec = do(http.MethodPut, "/products/"+cup["id"].(string),
			card("Cup", `"ingredient":true,"product":false,"consumable":false,"hidden":false`))
		var refused struct {
			Code   string `json:"code"`
			Params struct {
				Products []map[string]string `json:"products"`
			} `json:"params"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &refused); err != nil || rec.Code != http.StatusConflict ||
			refused.Code != "product_consumable_goes_with" || len(refused.Params.Products) != 1 ||
			refused.Params.Products[0]["name"] != "Latte"+suffix || refused.Params.Products[0]["id"] != latte["id"] {
			t.Errorf("on: taking the mark off: %d %s", rec.Code, rec.Body)
		}
		// A recipe on a consumable is refused.
		rec = do(http.MethodPost, "/products", card("Sugar", `"ingredient":true,"product":false`))
		var sugar map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &sugar); err != nil || rec.Code != http.StatusCreated {
			t.Fatalf("on: an ingredient: %d %s", rec.Code, rec.Body)
		}
		rec = do(http.MethodPut, "/products/"+cup["id"].(string)+"/recipe",
			`{"yield":"1","lines":[{"input_product_id":"`+sugar["id"].(string)+`","quantity":"1","unit":"pcs"}]}`)
		if rec.Code != http.StatusConflict || code(rec) != "product_consumable_recipe" {
			t.Errorf("on: a recipe on a consumable: %d %s, want 409 product_consumable_recipe", rec.Code, rec.Body)
		}
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// What goes with a product over HTTP, the consumables feature (#1106): 404 while it is off.
func TestProductConsumablesOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	for _, on := range []bool{false, true} {
		srv := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue()
		suffix := " off"
		if on {
			srv.WithConsumables()
			suffix = " on"
		}
		h := Handler(srv, web)
		do := func(method, target, body string) *httptest.ResponseRecorder {
			t.Helper()
			r := httptest.NewRequest(method, "/v1/orgs/"+costsOrgID+target, strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer "+bearer)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			return rec
		}
		var category struct {
			ID string `json:"id"`
		}
		rec := do(http.MethodPost, "/product-categories", `{"name":"Cups`+suffix+`"}`)
		if err := json.Unmarshal(rec.Body.Bytes(), &category); err != nil || rec.Code != http.StatusCreated {
			t.Fatalf("a category: %d %s", rec.Code, rec.Body)
		}
		create := func(name, marks string) string {
			t.Helper()
			rec := do(http.MethodPost, "/products", `{"name":"`+name+suffix+`","category_id":"`+category.ID+
				`","base_unit":"pcs",`+marks+`}`)
			var p map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != http.StatusCreated {
				t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
			}
			return p["id"].(string)
		}
		latte := create("Latte", `"ingredient":false,"product":true`)
		if !on {
			for _, method := range []string{http.MethodGet, http.MethodPut} {
				if rec := do(method, "/products/"+latte+"/consumables", `{"lines":[]}`); rec.Code != http.StatusNotFound {
					t.Errorf("off: %s = %d, want 404", method, rec.Code)
				}
			}
			continue
		}
		cup := create("Cup", `"ingredient":false,"product":false,"consumable":true`)
		rec = do(http.MethodPut, "/products/"+latte+"/consumables",
			`{"lines":[{"order_type":"takeaway","consumable_id":"`+cup+`","quantity":"1"}]}`)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"order_type":"takeaway"`) ||
			!strings.Contains(rec.Body.String(), `"quantity":"1.0000"`) {
			t.Errorf("save: %d %s", rec.Code, rec.Body)
		}
		rec = do(http.MethodGet, "/products/"+latte+"/consumables", "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"consumable_name":"Cup on"`) {
			t.Errorf("read: %d %s", rec.Code, rec.Body)
		}
		rec = do(http.MethodPut, "/products/"+cup+"/consumables",
			`{"lines":[{"order_type":"takeaway","consumable_id":"`+cup+`","quantity":"1"}]}`)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "consumables_not_product") {
			t.Errorf("on a consumable: %d %s", rec.Code, rec.Body)
		}
		if rec := do(http.MethodPut, "/products/"+latte+"/consumables", `{}`); rec.Code != http.StatusBadRequest {
			t.Errorf("no lines: %d %s", rec.Code, rec.Body)
		}
	}
}

// A product without a recipe (#1127): its card says it cannot be sold yet without the sales feature, and that
// a sale takes no ingredients with it.
func TestAProductWithoutARecipeOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	var id string
	if err := pool.QueryRow(context.Background(), `WITH c AS (INSERT INTO product_categories (id, org_id, name,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, 'Drinks', now(), now()) RETURNING id)
		INSERT INTO products (id, org_id, category_id, name, base_unit, is_sold, created_at, updated_at)
		SELECT gen_random_uuid(), $1, c.id, 'Tea', 'pcs', true, now(), now() FROM c RETURNING id::text`,
		costsOrgID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		sales bool
		want  string
	}{{false, "needs_recipe"}, {true, "no_ingredients"}} {
		srv := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue()
		if c.sales {
			srv.WithSales()
		}
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/products/"+id, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		Handler(srv, web).ServeHTTP(rec, r)
		var card struct {
			Sale string `json:"sale"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &card); err != nil || rec.Code != http.StatusOK || card.Sale != c.want {
			t.Errorf("sales %v: %d %s, want sale %s", c.sales, rec.Code, rec.Body, c.want)
		}
	}
}

// What a card goes into and with (#1246): with the catalogue_card_clear feature each entry says its category
// and whether it is hidden, by name; without it the id and the name only, as before.
func TestWhatACardGoesIntoOverHTTP(t *testing.T) {
	pool, signer, bearer := costsFixture(t)
	ctx := context.Background()
	const id = "00000000-0000-0000-0000-0000000012"
	for _, q := range []string{
		`INSERT INTO product_categories (id, org_id, name, created_at, updated_at) VALUES
			('` + id + `01', $1, 'Dairy', now(), now()), ('` + id + `02', $1, 'Drinks', now(), now()),
			('` + id + `03', $1, 'Bakery', now(), now())`,
		`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, is_consumable,
			recipe_yield, is_active, created_at, updated_at) VALUES
			('` + id + `11', $1, '` + id + `01', 'Milk', 'ml', true, false, false, NULL, true, now(), now()),
			('` + id + `12', $1, '` + id + `01', 'Cup', 'pcs', false, false, true, NULL, true, now(), now()),
			('` + id + `13', $1, '` + id + `02', 'Latte', 'pcs', false, true, false, 1, true, now(), now()),
			('` + id + `14', $1, '` + id + `03', 'bun', 'pcs', false, true, false, 1, false, now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q, costsOrgID); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{
		`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at) VALUES
			(gen_random_uuid(), '` + id + `13', '` + id + `11', 200, now(), now()),
			(gen_random_uuid(), '` + id + `14', '` + id + `11', 50, now(), now())`,
		`INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at,
			updated_at) VALUES (gen_random_uuid(), '` + id + `13', 'takeaway', '` + id + `12', 1, now(), now()),
			(gen_random_uuid(), '` + id + `14', 'takeaway', '` + id + `12', 1, now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	bun := map[string]any{"id": id + "14", "name": "bun"}
	latte := map[string]any{"id": id + "13", "name": "Latte"}
	clearBun := map[string]any{"id": id + "14", "name": "bun", "category_name": "Bakery", "hidden": true}
	clearLatte := map[string]any{"id": id + "13", "name": "Latte", "category_name": "Drinks", "hidden": false}
	for _, c := range []struct {
		on   bool
		want []map[string]any
	}{{false, []map[string]any{bun, latte}}, {true, []map[string]any{clearBun, clearLatte}}} {
		srv := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCatalogue().WithConsumables()
		if c.on {
			srv.WithCatalogueCardClear()
		}
		h := Handler(srv, web)
		open := func(card string) (into, with []map[string]any) {
			t.Helper()
			r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+costsOrgID+"/products/"+card, nil)
			r.Header.Set("Authorization", "Bearer "+bearer)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			var got struct {
				GoesInto []map[string]any `json:"goes_into"`
				GoesWith []map[string]any `json:"goes_with"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("on %v: open %s: %d %s", c.on, card, rec.Code, rec.Body)
			}
			return got.GoesInto, got.GoesWith
		}
		if into, _ := open(id + "11"); !reflect.DeepEqual(into, c.want) {
			t.Errorf("on %v: the milk goes into %v, want %v", c.on, into, c.want)
		}
		if _, with := open(id + "12"); !reflect.DeepEqual(with, c.want) {
			t.Errorf("on %v: the cup goes with %v, want %v", c.on, with, c.want)
		}
	}
}
