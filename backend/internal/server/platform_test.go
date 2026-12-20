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
	if created.Link != "https://crew.example/register/"+created.Code || created.Status != api.RegistrationInvitationStatusValid {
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
	if len(list) != 1 || list[0].Status != api.RegistrationInvitationStatusRevoked {
		t.Errorf("list = %+v", list)
	}
}

func TestMyEndpointsAnswer404WhileOff(t *testing.T) {
	h := Handler(New(pinger{}, "abc"), web)
	for _, target := range []string{"/v1/me", "/v1/me/organisations",
		"/v1/orgs/00000000-0000-0000-0000-000000000001/me/access"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", target, rec.Code)
		}
	}
}

func TestMyAccessOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const userID = "00000000-0000-0000-0000-0000000000b1"
	const orgID = "00000000-0000-0000-0000-0000000000b2"
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + userID + `', 'U', now(), now())`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + orgID + `', 'Coffee', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(userID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	get := func(target string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	rec := get("/v1/me/organisations")
	var mine api.MyOrganisations
	if err := json.NewDecoder(rec.Body).Decode(&mine); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("mine: %d %v", rec.Code, err)
	}
	if mine.Platform || len(mine.Organisations) != 0 {
		t.Errorf("a user with no organisation got %+v", mine)
	}
	if mine.Currency != nil {
		t.Errorf("currency while the feature is off: %q, want none", *mine.Currency)
	}
	if rec := get("/v1/orgs/" + orgID + "/me/access"); rec.Code != http.StatusNotFound {
		t.Errorf("an organisation the user is not in: %d, want 404", rec.Code)
	}

	// With the currency feature the deployment's currency comes next to platform.
	h = Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithCurrency("EUR"), web)
	rec = get("/v1/me/organisations")
	mine = api.MyOrganisations{}
	if err := json.NewDecoder(rec.Body).Decode(&mine); err != nil || rec.Code != http.StatusOK ||
		mine.Currency == nil || *mine.Currency != "EUR" {
		t.Errorf("currency with the feature on: %d %v %+v, want EUR", rec.Code, err, mine)
	}
}

func TestPlatformOrganisationsAnswer404WhileOff(t *testing.T) {
	h := Handler(New(pinger{}, "abc"), web)
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/platform/organisations", nil),
		httptest.NewRequest(http.MethodPost, "/v1/platform/organisations/00000000-0000-0000-0000-000000000001/deactivate", nil),
		httptest.NewRequest(http.MethodPost, "/v1/platform/organisations/00000000-0000-0000-0000-000000000001/reactivate", nil),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestRegistrationEndpointsAnswer404WhileOff(t *testing.T) {
	h := Handler(New(pinger{}, "abc"), web)
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/registration-invitations/ABC", nil),
		httptest.NewRequest(http.MethodPost, "/v1/registration-invitations/ABC/accept", nil),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestRegistrationOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const userID = "00000000-0000-0000-0000-0000000000d1"
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'Anna', now(), now())`, userID); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ code, expires string }{{"VALIDCODE", "2099-01-01"}, {"OLDCODE", "2000-01-01"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO registration_invitations (id, code, expires_at, created_by,
			created_at) VALUES (gen_random_uuid(), $1, $2, $3, now())`, c.code, c.expires, userID); err != nil {
			t.Fatal(err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(userID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	do := func(method, target, auth, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if auth != "" {
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	// Before signing in: no token needed.
	rec := do(http.MethodGet, "/v1/registration-invitations/VALIDCODE", "", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"valid"`) {
		t.Errorf("public read: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodGet, "/v1/registration-invitations/NOPE", "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown code: %d, want 404", rec.Code)
	}
	if rec := do(http.MethodPost, "/v1/registration-invitations/VALIDCODE/accept", "", `{"name":"Coffee"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("accept without a token: %d, want 401", rec.Code)
	}
	rec = do(http.MethodPost, "/v1/registration-invitations/OLDCODE/accept", bearer, `{"name":"Coffee"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"invitation_expired"`) {
		t.Errorf("accept expired: %d %s, want 409 invitation_expired", rec.Code, rec.Body)
	}
	rec = do(http.MethodPost, "/v1/registration-invitations/VALIDCODE/accept", bearer, `{"name":" Coffee "}`)
	var org api.OrganisationRef
	if err := json.NewDecoder(rec.Body).Decode(&org); err != nil || rec.Code != http.StatusCreated || org.Name != "Coffee" {
		t.Errorf("accept: %d %+v %v", rec.Code, org, err)
	}
}

func TestMeOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const userID = "00000000-0000-0000-0000-0000000000b7"
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ('`+userID+`', 'Tomas Paulauskas', now(), now())`); err != nil {
		t.Fatal(err)
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(userID, time.Now())
	get := func(h http.Handler, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	if rec := get(off, bearer); rec.Code != http.StatusNotFound {
		t.Errorf("while the me feature is off: %d, want 404", rec.Code)
	}

	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithMe(), web)
	rec := get(on, bearer)
	var me map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&me); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/me: %d %v", rec.Code, err)
	}
	// The user's id and name, and nothing about any organisation.
	if len(me) != 2 || me["id"] != userID || me["display_name"] != "Tomas Paulauskas" {
		t.Errorf("GET /v1/me = %v, want the id and the display name only", me)
	}
	if rec := get(on, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a token: %d, want 401", rec.Code)
	}
	if rec := get(on, "not-a-token"); rec.Code != http.StatusUnauthorized {
		t.Errorf("with a bad token: %d, want 401", rec.Code)
	}
	stranger, _ := signer.Issue("00000000-0000-0000-0000-0000000000b8", time.Now())
	if rec := get(on, stranger); rec.Code != http.StatusUnauthorized {
		t.Errorf("a token of no user: %d, want 401", rec.Code)
	}
}

func TestMeEmailOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const withEmail = "00000000-0000-0000-0000-0000000000c1"
	const withoutEmail = "00000000-0000-0000-0000-0000000000c2"
	const sameEmail = "00000000-0000-0000-0000-0000000000c3"
	const emptyEmail = "00000000-0000-0000-0000-0000000000c4"
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, email, created_at, updated_at)
		VALUES ('`+withEmail+`', 'Tomas Paulauskas', 'tomas@example.com', now(), now()),
		       ('`+withoutEmail+`', 'Ona Kazlauskiene', NULL, now(), now()),
		       ('`+sameEmail+`', 'Tomas Other', 'tomas@example.com', now(), now()),
		       ('`+emptyEmail+`', 'Jonas Petraitis', '', now(), now())`); err != nil {
		t.Fatal(err)
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	me := func(h http.Handler, userID string) map[string]any {
		t.Helper()
		bearer, _ := signer.Issue(userID, time.Now())
		r := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		var body map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/me as %s: %d %v", userID, rec.Code, err)
		}
		return body
	}

	// With the me_email feature off the answer is as before: the id and the name only.
	off := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithMe(), web)
	if got := me(off, withEmail); len(got) != 2 || got["email"] != nil {
		t.Errorf("while me_email is off: %v, want the id and the display name only", got)
	}

	on := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithMe().WithMeEmail(),
		web)
	got := me(on, withEmail)
	if len(got) != 3 || got["id"] != withEmail || got["display_name"] != "Tomas Paulauskas" ||
		got["email"] != "tomas@example.com" {
		t.Errorf("GET /v1/me = %v, want the id, the name and the email", got)
	}
	// No email from the provider: the field is absent, and still nothing about any organisation.
	if got := me(on, withoutEmail); len(got) != 2 || got["display_name"] != "Ona Kazlauskiene" {
		t.Errorf("GET /v1/me without an email = %v, want the id and the display name only", got)
	}
	if _, ok := me(on, withoutEmail)["email"]; ok {
		t.Error("GET /v1/me without an email answers an email field, want it absent")
	}
	if _, ok := me(on, emptyEmail)["email"]; ok {
		t.Error("GET /v1/me with an empty email answers an email field, want it absent")
	}
	// The email never identifies: another user with the same email is still themselves.
	if got := me(on, sameEmail); got["id"] != sameEmail || got["display_name"] != "Tomas Other" {
		t.Errorf("GET /v1/me for a user sharing an email = %v, want that user", got)
	}
}
