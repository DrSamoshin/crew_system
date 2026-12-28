package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

const pointsOrgID = "00000000-0000-0000-0000-0000000000d2"

func TestPointsAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/orgs/"+pointsOrgID+"/points", nil),
		httptest.NewRequest(http.MethodPost, "/v1/orgs/"+pointsOrgID+"/points",
			strings.NewReader(`{"name":"Mira","timezone":"Europe/Vilnius","opens_on":"2027-01-01","hours":{}}`)),
		httptest.NewRequest(http.MethodPut, "/v1/orgs/"+pointsOrgID+"/points/00000000-0000-0000-0000-0000000000ff",
			strings.NewReader(`{"name":"Mira","timezone":"Europe/Vilnius","opens_on":"2027-01-01"}`)),
		httptest.NewRequest(http.MethodGet, "/v1/orgs/"+pointsOrgID+"/points/00000000-0000-0000-0000-0000000000ff/hours", nil),
		httptest.NewRequest(http.MethodPost, "/v1/orgs/"+pointsOrgID+"/points/00000000-0000-0000-0000-0000000000ff/hours",
			strings.NewReader(`{"starts_on":"2027-01-01","hours":{}}`)),
		httptest.NewRequest(http.MethodPost, "/v1/orgs/"+pointsOrgID+"/points/00000000-0000-0000-0000-0000000000ff/close",
			strings.NewReader(`{"closes_on":"2027-01-01"}`)),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestPointsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	// The platform Administrator holds org.points.* through its platform role.
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + pointsOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return now }}).WithPoints(), web)
	do := func(method, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+pointsOrgID+"/points", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	mira := `{"name":"Mira","address":"Mira 1","timezone":"Europe/Vilnius","opens_on":"2026-01-01",
		"hours":{"monday":{"open":"08:00","close":"20:00"}}}`
	if rec := do(http.MethodPost, strings.Replace(mira, "Europe/Vilnius", "Nowhere", 1)); rec.Code != http.StatusBadRequest {
		t.Errorf("a timezone that is not IANA: %d, want 400", rec.Code)
	}
	for name, body := range map[string]string{
		"no opening date":    strings.Replace(mira, `"opens_on":"2026-01-01",`, "", 1),
		"no hours":           `{"name":"Mira","timezone":"Europe/Vilnius","opens_on":"2026-01-01"}`,
		"an unknown weekday": strings.Replace(mira, `"monday"`, `"funday"`, 1),
	} {
		if rec := do(http.MethodPost, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", name, rec.Code)
		}
	}
	rec := do(http.MethodPost, mira)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, strings.Replace(mira, `"Mira"`, `"MIRA"`, 1)); rec.Code != http.StatusConflict {
		t.Errorf("a name taken: %d, want 409", rec.Code)
	}

	rec = do(http.MethodGet, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var got []api.Point
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 1 || got[0].Name != "Mira" || got[0].Address == nil || *got[0].Address != "Mira 1" ||
		got[0].Status == nil || *got[0].Status != api.Working || got[0].Timezone == nil ||
		*got[0].Timezone != "Europe/Vilnius" || got[0].ClosesOn != nil || got[0].Hours.Monday == nil ||
		got[0].Hours.Monday.Open != "08:00" || got[0].Hours.Tuesday != nil {
		t.Errorf("points = %+v", got)
	}
}

func TestPointChangesOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + pointsOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return now }}).WithPoints(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+pointsOrgID+"/points"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rec := do(http.MethodPost, "", `{"name":"Mira","timezone":"Europe/Vilnius","opens_on":"2026-01-01",
		"hours":{"monday":{"open":"08:00","close":"20:00"}}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var p api.Point
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	id := "/" + p.Id.String()

	if rec := do(http.MethodPut, id, `{"name":"Mira","timezone":"Europe/Riga","opens_on":"2026-01-01"}`); rec.Code != http.StatusConflict {
		t.Errorf("the timezone of an opened point: %d, want 409", rec.Code)
	}
	if rec := do(http.MethodPut, id, `{"name":"Mira 2","address":"Mira 3","timezone":"Europe/Vilnius","opens_on":"2026-01-01"}`); rec.Code != http.StatusOK {
		t.Errorf("rename: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPut, "/00000000-0000-0000-0000-0000000000ff", `{"name":"X","timezone":"Europe/Vilnius","opens_on":"2026-01-01"}`); rec.Code != http.StatusNotFound {
		t.Errorf("another point: %d, want 404", rec.Code)
	}
	if rec := do(http.MethodPost, id+"/hours", `{"starts_on":"2026-12-12","hours":{}}`); rec.Code != http.StatusBadRequest {
		t.Errorf("hours from yesterday: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodPost, id+"/hours", `{"starts_on":"2027-01-01","hours":{"funday":{"open":"08:00","close":"20:00"}}}`); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown weekday: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodPost, id+"/hours", `{"starts_on":"2027-01-01","hours":{"sunday":{"open":"10:00","close":"16:00"}}}`); rec.Code != http.StatusCreated {
		t.Fatalf("hours from a later day: %d %s", rec.Code, rec.Body)
	}
	rec = do(http.MethodGet, id+"/hours", "")
	var history []api.PointHours
	if err := json.NewDecoder(rec.Body).Decode(&history); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("history: %d %v", rec.Code, err)
	}
	if len(history) != 2 || history[0].StartsOn.Format(time.DateOnly) != "2027-01-01" || history[0].Hours.Sunday == nil {
		t.Errorf("history = %+v", history)
	}
	if rec := do(http.MethodPost, id+"/close", `{"closes_on":"2026-12-12"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("closing from yesterday: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodPost, id+"/close", `{"closes_on":"2026-12-13"}`); rec.Code != http.StatusOK {
		t.Fatalf("close: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, id+"/close", `{"closes_on":"2027-01-01"}`); rec.Code != http.StatusConflict {
		t.Errorf("closing again: %d, want 409", rec.Code)
	}
}

// A point's order types (#795): answered and taken with orders_to_stock, neither without it.
func TestPointOrderTypesFollowTheFlag(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + pointsOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	orgs := &Orgs{Pool: pool, Tokens: signer}
	off := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithPoints(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithPoints().WithOrdersToStock(), web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+pointsOrgID+"/points"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	const kitchen = `{"name":"Kitchen","timezone":"Europe/Vilnius","opens_on":"2026-01-01","hours":{},
		"order_types":{"on_site":false,"takeaway":false,"to_stock":true}}`

	// Off: the types are neither taken nor answered.
	rec := do(off, http.MethodPost, "", kitchen)
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "order_types") {
		t.Fatalf("created while off: %d %s", rec.Code, rec.Body)
	}
	var toStock bool
	if err := pool.QueryRow(ctx, `SELECT orders_to_stock FROM points WHERE name = 'Kitchen'`).Scan(&toStock); err != nil ||
		toStock {
		t.Errorf("the types were taken while off: %v %v", toStock, err)
	}
	if rec := do(off, http.MethodGet, "", ""); strings.Contains(rec.Body.String(), "order_types") {
		t.Errorf("listed while off: %s", rec.Body)
	}
	var off1 []api.Point
	_ = json.Unmarshal(do(off, http.MethodGet, "", "").Body.Bytes(), &off1)
	if len(off1) != 1 {
		t.Fatalf("points while off: %+v", off1)
	}
	rec = do(off, http.MethodPut, "/"+off1[0].Id.String(), `{"name":"Kitchen","timezone":"Europe/Vilnius",
		"opens_on":"2026-01-01","order_types":{"on_site":true,"takeaway":true,"to_stock":true}}`)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "order_types") {
		t.Errorf("changed while off: %d %s", rec.Code, rec.Body)
	}
	var onSite bool
	if err := pool.QueryRow(ctx, `SELECT orders_on_site FROM points WHERE name = 'Kitchen'`).Scan(&onSite); err != nil ||
		onSite {
		t.Errorf("the types were changed while off: %v %v", onSite, err)
	}

	// On: taken when created, answered, changed on the card, an open order in the way named.
	rec = do(on, http.MethodPost, "", strings.Replace(kitchen, "Kitchen", "Workshop", 1))
	var created api.Point
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != http.StatusCreated ||
		created.OrderTypes == nil || !created.OrderTypes.ToStock || created.OrderTypes.OnSite {
		t.Fatalf("created while on: %d %s", rec.Code, rec.Body)
	}
	var list []api.Point
	if err := json.Unmarshal(do(on, http.MethodGet, "", "").Body.Bytes(), &list); err != nil || len(list) != 2 ||
		list[0].OrderTypes == nil || list[0].OrderTypes.ToStock {
		t.Errorf("listed while on: %+v %v", list, err)
	}
	id := created.Id.String()
	if _, err := pool.Exec(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 7, '2026-12-27', 'to_stock', 'point', 'open', now(),
		now())`, id); err != nil {
		t.Fatal(err)
	}
	rec = do(on, http.MethodPut, "/"+id, `{"name":"Workshop","timezone":"Europe/Vilnius","opens_on":"2026-01-01",
		"order_types":{"on_site":true,"takeaway":false,"to_stock":false}}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"order_type_open_order"`) ||
		!strings.Contains(rec.Body.String(), `"number":7`) {
		t.Errorf("turning to stock off with an open order: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPut, "/"+id, `{"name":"Workshop","timezone":"Europe/Vilnius","opens_on":"2026-01-01",
		"order_types":{"on_site":true,"takeaway":false,"to_stock":true}}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"on_site":true`) {
		t.Errorf("turning on site on: %d %s", rec.Code, rec.Body)
	}
}

// The order type Shipment (#937): answered and taken with the shipments feature, neither without it; the
// stock directory says which points may be asked for goods.
func TestPointOrderTypeShipmentFollowsTheFlag(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + pointsOrgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	orgs := &Orgs{Pool: pool, Tokens: signer}
	off := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithPoints().WithStock().WithOrdersToStock(), web)
	on := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithPoints().WithStock().WithOrdersToStock().WithShipments(),
		web)
	do := func(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+pointsOrgID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	shipment := func(name string) bool {
		t.Helper()
		var on bool
		if err := pool.QueryRow(ctx, `SELECT orders_shipment FROM points WHERE name = $1`, name).Scan(&on); err != nil {
			t.Fatal(err)
		}
		return on
	}
	const point = `{"name":"%s","timezone":"Europe/Vilnius","opens_on":"2026-01-01","hours":{},
		"order_types":{"on_site":false,"takeaway":false,"to_stock":true,"shipment":true}}`

	// Off: neither taken nor answered.
	rec := do(off, http.MethodPost, "/points", fmt.Sprintf(point, "Kitchen"))
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "shipment") || shipment("Kitchen") {
		t.Fatalf("created while off: %d %s", rec.Code, rec.Body)
	}
	if rec := do(off, http.MethodGet, "/points", ""); strings.Contains(rec.Body.String(), "shipment") {
		t.Errorf("listed while off: %s", rec.Body)
	}
	if rec := do(off, http.MethodGet, "/stock/directory", ""); strings.Contains(rec.Body.String(), "shipment") {
		t.Errorf("the directory while off: %s", rec.Body)
	}

	// On: taken when created, off when not given, answered, kept when a change does not give it.
	rec = do(on, http.MethodPost, "/points", fmt.Sprintf(point, "Workshop"))
	var created api.Point
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != http.StatusCreated ||
		created.OrderTypes == nil || created.OrderTypes.Shipment == nil || !*created.OrderTypes.Shipment ||
		!shipment("Workshop") {
		t.Fatalf("created while on: %d %s", rec.Code, rec.Body)
	}
	rec = do(on, http.MethodPost, "/points", `{"name":"Corner","timezone":"Europe/Vilnius","opens_on":"2026-01-01",
		"hours":{},"order_types":{"on_site":true,"takeaway":true,"to_stock":false}}`)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"shipment":false`) {
		t.Errorf("created without shipment: %d %s", rec.Code, rec.Body)
	}
	var list []api.Point
	if err := json.Unmarshal(do(on, http.MethodGet, "/points", "").Body.Bytes(), &list); err != nil || len(list) != 3 {
		t.Fatalf("listed while on: %+v %v", list, err)
	}
	for _, p := range list {
		if p.OrderTypes == nil || p.OrderTypes.Shipment == nil || *p.OrderTypes.Shipment != (p.Name == "Workshop") {
			t.Errorf("listed %s: %+v", p.Name, p.OrderTypes)
		}
	}
	rec = do(on, http.MethodPut, "/points/"+created.Id.String(), `{"name":"Workshop","timezone":"Europe/Vilnius",
		"opens_on":"2026-01-01","order_types":{"on_site":true,"takeaway":false,"to_stock":true}}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"shipment":true`) || !shipment("Workshop") {
		t.Errorf("a change without shipment: %d %s", rec.Code, rec.Body)
	}

	// The directory: only the Workshop may be asked.
	var dir api.StockDirectory
	if err := json.Unmarshal(do(on, http.MethodGet, "/stock/directory", "").Body.Bytes(), &dir); err != nil {
		t.Fatal(err)
	}
	asked := []string{}
	for _, p := range dir.Points {
		if p.Shipment == nil {
			t.Errorf("the directory does not say whether %s may be asked", p.Name)
		} else if *p.Shipment {
			asked = append(asked, p.Name)
		}
	}
	if strings.Join(asked, ",") != "Workshop" {
		t.Errorf("points that may be asked = %v", asked)
	}

	// An open order to ship keeps it on.
	if _, err := pool.Exec(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
		guest_name, guest_phone, guest_address, needed_on, created_at, updated_at) VALUES (gen_random_uuid(), $1, 5,
		'2026-12-27', 'shipment', 'guest', 'open', 'Ana', '+370600', 'Mira 1', '2026-12-28', now(), now())`,
		created.Id.String()); err != nil {
		t.Fatal(err)
	}
	rec = do(on, http.MethodPut, "/points/"+created.Id.String(), `{"name":"Workshop","timezone":"Europe/Vilnius",
		"opens_on":"2026-01-01","order_types":{"on_site":true,"takeaway":false,"to_stock":true,"shipment":false}}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"type":"shipment"`) ||
		!strings.Contains(rec.Body.String(), `"number":5`) || !shipment("Workshop") {
		t.Errorf("turning shipment off with an open order: %d %s", rec.Code, rec.Body)
	}
}
