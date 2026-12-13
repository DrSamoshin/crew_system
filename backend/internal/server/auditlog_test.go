package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

func TestAuditRecordsAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	for _, s := range []*Server{
		New(pinger{}, "abc"),
		New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}),
	} {
		r := httptest.NewRequest(http.MethodGet, "/v1/platform/audit-records", nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		Handler(s, web).ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET /v1/platform/audit-records = %d, want 404", rec.Code)
		}
	}
}

func TestAuditRecordsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES
			('` + adminUserID + `', 'Admin', now(), now()), ('` + otherUserID + `', 'Other', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	admin, _ := signer.Issue(adminUserID, time.Now())
	other, _ := signer.Issue(otherUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithPlatformAdmin(), web)
	get := func(target, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	if rec := get("/v1/platform/audit-records", other); rec.Code != http.StatusNotFound {
		t.Errorf("without platform.audit.view: %d, want 404", rec.Code)
	}
	for _, limit := range []string{"0", "501"} {
		if rec := get("/v1/platform/audit-records?limit="+limit, admin); rec.Code != http.StatusBadRequest {
			t.Errorf("limit %s: %d, want 400", limit, rec.Code)
		}
	}
	// Appointing records an operation to read back; the first read is itself recorded.
	r := httptest.NewRequest(http.MethodPost, "/v1/platform/administrators",
		strings.NewReader(`{"user_id":"`+otherUserID+`"}`))
	r.Header.Set("Authorization", "Bearer "+admin)
	appoint := httptest.NewRecorder()
	h.ServeHTTP(appoint, r)
	if appoint.Code != http.StatusCreated {
		t.Fatalf("appoint: %d %s", appoint.Code, appoint.Body)
	}
	if rec := get("/v1/platform/audit-records", admin); rec.Code != http.StatusOK {
		t.Fatalf("read: %d %s", rec.Code, rec.Body)
	}

	rec := get("/v1/platform/audit-records?action=appointAdministrator&user_id="+adminUserID, admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("filtered read: %d %s", rec.Code, rec.Body)
	}
	var list []api.AuditRecord
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 1 || list[0].TargetType == nil || *list[0].TargetType != "platform_assignments" ||
		len(list[0].After) != 1 || len(list[0].Before) != 0 || list[0].OrgId != nil {
		t.Errorf("records = %+v, want the appointment with the row it created", list)
	}

	rec = get("/v1/platform/audit-records?action=listAuditRecords", admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("reads: %d %s", rec.Code, rec.Body)
	}
	list = nil
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 2 {
		t.Errorf("recorded reads = %d, want the two before this one", len(list))
	}
}
