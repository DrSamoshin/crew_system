package server

import (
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
