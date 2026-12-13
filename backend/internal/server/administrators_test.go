package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

const (
	adminUserID = "00000000-0000-0000-0000-0000000000a1"
	otherUserID = "00000000-0000-0000-0000-0000000000a2"
)

func TestAdministratorsAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	// Off on its own, and off with the organisation endpoints on.
	for _, s := range []*Server{
		New(pinger{}, "abc"),
		New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}),
	} {
		h := Handler(s, web)
		for _, r := range []*http.Request{
			httptest.NewRequest(http.MethodGet, "/v1/platform/administrators", nil),
			httptest.NewRequest(http.MethodPost, "/v1/platform/administrators",
				strings.NewReader(`{"user_id":"`+otherUserID+`"}`)),
			httptest.NewRequest(http.MethodDelete, "/v1/platform/administrators/"+otherUserID, nil),
			httptest.NewRequest(http.MethodGet, "/v1/platform/users?search=a", nil),
		} {
			r.Header.Set("Authorization", "Bearer "+bearer)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
			}
		}
	}
}

func TestAdministratorsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO users (id, display_name, email, created_at, updated_at) VALUES
			('` + adminUserID + `', 'Admin', NULL, now(), now()),
			('` + otherUserID + `', 'Anna Petrova', 'anna@example.com', now(), now())`,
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

	do := func(method, target, bearer string, body io.Reader) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, body)
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	users := func(rec *httptest.ResponseRecorder) []api.PlatformUser {
		t.Helper()
		var list []api.PlatformUser
		if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return list
	}

	if rec := do(http.MethodGet, "/v1/platform/administrators", "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a token: %d, want 401", rec.Code)
	}
	if rec := do(http.MethodGet, "/v1/platform/administrators", other, nil); rec.Code != http.StatusNotFound {
		t.Errorf("without platform.admins.view: %d, want 404", rec.Code)
	}

	rec := do(http.MethodGet, "/v1/platform/administrators", admin, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if list := users(rec); len(list) != 1 || list[0].Id.String() != adminUserID || list[0].Email != nil {
		t.Errorf("administrators = %+v, want Admin with no email", list)
	}

	rec = do(http.MethodGet, "/v1/platform/users?search=ANNA@", admin, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("search: %d %s", rec.Code, rec.Body)
	}
	found := users(rec)
	if len(found) != 1 || found[0].Id.String() != otherUserID || found[0].Email == nil ||
		*found[0].Email != "anna@example.com" {
		t.Fatalf("search = %+v, want Anna", found)
	}

	body := `{"user_id":"` + otherUserID + `"}`
	rec = do(http.MethodPost, "/v1/platform/administrators", admin, strings.NewReader(body))
	if rec.Code != http.StatusCreated {
		t.Fatalf("appoint: %d %s", rec.Code, rec.Body)
	}
	rec = do(http.MethodPost, "/v1/platform/administrators", admin, strings.NewReader(body))
	if rec.Code != http.StatusConflict {
		t.Errorf("appoint twice: %d, want 409", rec.Code)
	}
	rec = do(http.MethodPost, "/v1/platform/administrators", admin, strings.NewReader(`{`))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("an unreadable body: %d, want 400", rec.Code)
	}

	if rec := do(http.MethodDelete, "/v1/platform/administrators/"+adminUserID, admin, nil); rec.Code != http.StatusConflict {
		t.Errorf("removing oneself: %d, want 409", rec.Code)
	}
	if rec := do(http.MethodDelete, "/v1/platform/administrators/"+otherUserID, admin, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodDelete, "/v1/platform/administrators/"+otherUserID, admin, nil); rec.Code != http.StatusNotFound {
		t.Errorf("removing one who is not an administrator: %d, want 404", rec.Code)
	}
}
