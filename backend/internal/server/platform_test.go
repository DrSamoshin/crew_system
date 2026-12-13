package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

func TestRegistrationInvitationsAnswer404WhileOff(t *testing.T) {
	h := Handler(New(pinger{}, "abc"), web)
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/platform/registration-invitations", nil),
		httptest.NewRequest(http.MethodPost, "/v1/platform/registration-invitations", nil),
		httptest.NewRequest(http.MethodPost,
			"/v1/platform/registration-invitations/00000000-0000-0000-0000-000000000001/revoke", nil),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestRegistrationInvitationsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const adminID = "00000000-0000-0000-0000-0000000000a1"
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'Admin', now(), now())`, adminID); err != nil {
		t.Fatalf("user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO platform_assignments (id, user_id, role_id, created_at)
		SELECT gen_random_uuid(), $1, id, now() FROM roles
		WHERE level = 'platform' AND name = 'Administrator'`, adminID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	signer, err := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	now := time.Now()
	access, _ := signer.Issue(adminID, now)
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		PublicURL: "https://crew.example", RegistrationTTL: 14 * 24 * time.Hour}), web)

	do := func(method, target, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, nil)
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	if rec := do(http.MethodGet, "/v1/platform/registration-invitations", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a token: %d, want 401", rec.Code)
	}
	if rec := do(http.MethodGet, "/v1/platform/registration-invitations", "forged"); rec.Code != http.StatusUnauthorized {
		t.Errorf("a forged token: %d, want 401", rec.Code)
	}

	rec := do(http.MethodPost, "/v1/platform/registration-invitations", access)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var created api.RegistrationInvitation
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.Link != "https://crew.example/register/"+created.Code || created.Status != api.Valid {
		t.Errorf("created = %+v", created)
	}

	rec = do(http.MethodPost, "/v1/platform/registration-invitations/"+created.Id.String()+"/revoke", access)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	rec = do(http.MethodPost, "/v1/platform/registration-invitations/"+created.Id.String()+"/revoke", access)
	if rec.Code != http.StatusConflict {
		t.Errorf("revoke twice: %d, want 409", rec.Code)
	}

	rec = do(http.MethodGet, "/v1/platform/registration-invitations", access)
	var list []api.RegistrationInvitation
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("list: %d %v", rec.Code, err)
	}
	if len(list) != 1 || list[0].Status != api.Revoked {
		t.Errorf("list = %+v", list)
	}
}
