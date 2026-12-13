package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

var web = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("web"))
})

func serve(t *testing.T, db Pinger, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	Handler(New(db, "abc1234"), web).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return body
}

func TestReady(t *testing.T) {
	rec := serve(t, pinger{}, "/health/ready")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := decode(t, rec)["status"]; got != "ok" {
		t.Errorf("status field = %q, want ok", got)
	}
}

func TestReadyDatabaseUnreachable(t *testing.T) {
	rec := serve(t, pinger{err: errors.New("down")}, "/health/ready")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if got := decode(t, rec)["status"]; got != "unavailable" {
		t.Errorf("status field = %q, want unavailable", got)
	}
}

func TestLiveDoesNotTouchTheDatabase(t *testing.T) {
	rec := serve(t, pinger{err: errors.New("down")}, "/health/live")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := decode(t, rec)["status"]; got != "ok" {
		t.Errorf("status field = %q, want ok", got)
	}
}

func TestHealthIsNotUnderV1(t *testing.T) {
	if rec := serve(t, pinger{}, "/v1/health"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /v1/health = %d, want 404", rec.Code)
	}
}

func TestVersion(t *testing.T) {
	rec := serve(t, pinger{}, "/v1/version")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := decode(t, rec)["sha"]; got != "abc1234" {
		t.Errorf("sha = %q, want abc1234", got)
	}
}

func TestUnknownAPIOrProbePathIsNotTheWeb(t *testing.T) {
	for _, target := range []string{"/v1/nothing", "/health/readyy", "/health/"} {
		if rec := serve(t, pinger{}, target); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", target, rec.Code)
		}
	}
}

func TestOtherPathsGoToTheWeb(t *testing.T) {
	for _, target := range []string{"/", "/staff"} {
		rec := serve(t, pinger{}, target)
		if rec.Code != http.StatusOK || rec.Body.String() != "web" {
			t.Errorf("GET %s = %d %q, want the web", target, rec.Code, rec.Body.String())
		}
	}
}
