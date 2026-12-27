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
