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

// #340: my access says whether I hold the organisation's Owner role today, behind landing.
func TestMyAccessSaysWhetherIAmAnOwner(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		org       = "00000000-0000-0000-0000-0000000003a1"
		ownerUser = "00000000-0000-0000-0000-0000000003a2"
		baristaU  = "00000000-0000-0000-0000-0000000003a3"
		formerU   = "00000000-0000-0000-0000-0000000003a4"
		ownerRole = "00000000-0000-0000-0000-0000000003a5"
		barista   = "00000000-0000-0000-0000-0000000003a6"
	)
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES
			('` + ownerUser + `', 'O', now(), now()), ('` + baristaU + `', 'B', now(), now()),
			('` + formerU + `', 'F', now(), now()), ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + org + `', 'Coffee', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at) VALUES
			('` + ownerRole + `', 'org', '` + org + `', 'Owner', true, now(), now()),
			('` + barista + `', 'org', '` + org + `', 'Barista', false, now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right") VALUES
			(gen_random_uuid(), '` + ownerRole + `', 'org.staff.view'),
			(gen_random_uuid(), '` + barista + `', 'point.shifts.view')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at) VALUES
			('00000000-0000-0000-0000-0000000003b1', '` + org + `', '` + ownerUser + `', 'O', now(), now()),
			('00000000-0000-0000-0000-0000000003b2', '` + org + `', '` + baristaU + `', 'B', now(), now()),
			('00000000-0000-0000-0000-0000000003b3', '` + org + `', '` + formerU + `', 'F', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, ends_on, created_at, updated_at) VALUES
			(gen_random_uuid(), '00000000-0000-0000-0000-0000000003b1', '` + ownerRole + `', '2026-01-01', NULL, now(), now()),
			(gen_random_uuid(), '00000000-0000-0000-0000-0000000003b2', '` + barista + `', '2026-01-01', NULL, now(), now()),
			(gen_random_uuid(), '00000000-0000-0000-0000-0000000003b3', '` + barista + `', '2026-01-01', NULL, now(), now()),
			(gen_random_uuid(), '00000000-0000-0000-0000-0000000003b3', '` + ownerRole + `', '2026-01-01', '2026-02-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	myAccess := func(srv *Server, user string) api.MyAccess {
		t.Helper()
		bearer, _ := signer.Issue(user, time.Now())
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+org+"/me/access", nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		Handler(srv, web).ServeHTTP(rec, r)
		var out api.MyAccess
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", user, rec.Code, rec.Body)
		}
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return out
	}
	on := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithLanding()
	for _, c := range []struct {
		what, user string
		want       bool
	}{
		{"the owner", ownerUser, true},
		{"a barista", baristaU, false},
		{"a former owner", formerU, false},
		{"an administrator through a platform role", adminUserID, false},
	} {
		got := myAccess(on, c.user)
		if got.Owner == nil || *got.Owner != c.want {
			t.Errorf("%s: owner %v, want %v", c.what, got.Owner, c.want)
		}
	}
	off := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer})
	if got := myAccess(off, ownerUser); got.Owner != nil {
		t.Errorf("while landing is off: owner %v, want absent", *got.Owner)
	}
}

// #335: my vacation balance, behind my_vacation_balance.
func TestMyVacationBalanceOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		org      = "00000000-0000-0000-0000-0000000003c1"
		employee = "00000000-0000-0000-0000-0000000003c2"
		outsider = "00000000-0000-0000-0000-0000000003c3"
		role     = "00000000-0000-0000-0000-0000000003c4"
	)
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES
			('` + employee + `', 'E', now(), now()), ('` + outsider + `', 'O', now(), now())`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + org + `', 'Coffee', now(), now())`,
		`INSERT INTO vacation_norms (id, org_id, days_per_year, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + org + `', 73, '2026-01-01', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('` + role + `', 'org', '` + org + `', 'Barista', now(), now())`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES ('00000000-0000-0000-0000-0000000003d1', '` + org + `', '` + employee + `', 'E', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '00000000-0000-0000-0000-0000000003d1', '` + role + `', '2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	get := func(srv *Server, user string) *httptest.ResponseRecorder {
		bearer, _ := signer.Issue(user, time.Now())
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+org+"/me/vacation-balance?on=2026-01-10", nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		Handler(srv, web).ServeHTTP(rec, r)
		return rec
	}
	off := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer})
	if rec := get(off, employee); rec.Code != http.StatusNotFound {
		t.Errorf("while my_vacation_balance is off: %d, want 404", rec.Code)
	}
	on := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}).WithMyVacationBalance()
	rec := get(on, employee)
	if rec.Code != http.StatusOK {
		t.Fatalf("my balance: %d %s", rec.Code, rec.Body)
	}
	var b api.VacationBalance
	if err := json.NewDecoder(rec.Body).Decode(&b); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// 10 days at 73 a year: 2 days accrued, none used.
	if b.On.Format(time.DateOnly) != "2026-01-10" || b.Accrued != 2 || b.Used != 0 || b.Balance != 2 ||
		b.LeftAfter != nil {
		t.Errorf("balance = %+v, want 2 accrued on 2026-01-10", b)
	}
	if rec := get(on, outsider); rec.Code != http.StatusNotFound {
		t.Errorf("a user with no employee: %d, want 404", rec.Code)
	}
}
