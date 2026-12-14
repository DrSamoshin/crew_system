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

func TestInvitationsAnswer404WhileStaffIsOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	employee := "/v1/orgs/" + staffOrgID + "/staff/00000000-0000-0000-0000-000000000001"
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/invitations/ABCDEFGHJK", nil),
		httptest.NewRequest(http.MethodPost, "/v1/invitations/ABCDEFGHJK/accept", nil),
		httptest.NewRequest(http.MethodPost, employee+"/invitations", nil),
		httptest.NewRequest(http.MethodPost, employee+"/invitations/00000000-0000-0000-0000-000000000002/revoke", nil),
		httptest.NewRequest(http.MethodDelete, employee+"/user", nil),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestInvitationsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		newUser  = "00000000-0000-0000-0000-0000000000b9"
		employee = "00000000-0000-0000-0000-0000000000e9"
	)
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now()),
			('` + newUser + `', 'Anna', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + staffOrgID + `', 'Coffee', now(), now())`,
		`INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			VALUES ('` + employee + `', '` + staffOrgID + `', 'Anna Petrova', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	admin, _ := signer.Issue(adminUserID, time.Now())
	anna, _ := signer.Issue(newUser, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		PublicURL: "https://crew.example"}).WithStaff(), web)
	do := func(method, target, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, nil)
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	base := "/v1/orgs/" + staffOrgID + "/staff/" + employee

	rec := do(http.MethodPost, base+"/invitations", admin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var inv api.EmployeeInvitation
	if err := json.NewDecoder(rec.Body).Decode(&inv); err != nil || inv.Link != "https://crew.example/invite/"+inv.Code {
		t.Fatalf("invitation = %+v, %v", inv, err)
	}

	rec = do(http.MethodGet, "/v1/invitations/"+inv.Code, "")
	var info api.EmployeeInvitationInfo
	if err := json.NewDecoder(rec.Body).Decode(&info); err != nil || rec.Code != http.StatusOK ||
		info.Status != api.EmployeeInvitationInfoStatusValid || info.Organisation == nil || *info.Organisation != "Coffee" ||
		info.Employee == nil || *info.Employee != "Anna Petrova" {
		t.Errorf("public read: %d %+v %v", rec.Code, info, err)
	}

	if rec := do(http.MethodPost, "/v1/invitations/"+inv.Code+"/accept", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("accept without signing in: %d, want 401", rec.Code)
	}
	rec = do(http.MethodPost, "/v1/invitations/"+inv.Code+"/accept", anna)
	var accepted api.AcceptedInvitation
	if err := json.NewDecoder(rec.Body).Decode(&accepted); err != nil || rec.Code != http.StatusOK ||
		accepted.EmployeeId.String() != employee {
		t.Fatalf("accept: %d %+v %v", rec.Code, accepted, err)
	}
	rec = do(http.MethodPost, "/v1/invitations/"+inv.Code+"/accept", anna)
	var refusal api.InvitationRefusal
	if err := json.NewDecoder(rec.Body).Decode(&refusal); err != nil || rec.Code != http.StatusConflict ||
		refusal.Status != api.InvitationRefusalStatusUsed {
		t.Errorf("accept twice: %d %+v %v", rec.Code, refusal, err)
	}
	if rec := do(http.MethodPost, base+"/invitations", admin); rec.Code != http.StatusConflict {
		t.Errorf("invite a linked employee: %d, want 409", rec.Code)
	}

	if rec := do(http.MethodDelete, base+"/user", admin); rec.Code != http.StatusNoContent {
		t.Errorf("unlink: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodDelete, base+"/user", admin); rec.Code != http.StatusConflict {
		t.Errorf("unlink twice: %d, want 409", rec.Code)
	}

	rec = do(http.MethodPost, base+"/invitations", admin)
	if err := json.NewDecoder(rec.Body).Decode(&inv); err != nil {
		t.Fatal(err)
	}
	if rec := do(http.MethodPost, base+"/invitations/"+inv.Id.String()+"/revoke", admin); rec.Code != http.StatusNoContent {
		t.Errorf("revoke: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodPost, base+"/invitations/"+inv.Id.String()+"/revoke", admin); rec.Code != http.StatusConflict {
		t.Errorf("revoke twice: %d, want 409", rec.Code)
	}
	if rec := do(http.MethodGet, "/v1/invitations/NOSUCHCODE", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown code: %d, want 404", rec.Code)
	}
	if !strings.HasPrefix(inv.Link, "https://") {
		t.Errorf("link %q", inv.Link)
	}
}
