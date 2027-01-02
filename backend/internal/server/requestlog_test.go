package server

import (
	"bytes"
	"encoding/json"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// captureLog sends the log to the returned buffer until the test ends. The standard logger is restored
// too: slog.SetDefault redirects it.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	logger, out, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(logger)
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	return &buf
}

// assertRequestLine checks the log holds exactly one line, with these values and no other field.
func assertRequestLine(t *testing.T, buf *bytes.Buffer, method, route string, status int) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("log = %q, want one line", buf.String())
	}
	var line map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &line); err != nil {
		t.Fatalf("log line %q: %v", lines[0], err)
	}
	if line["method"] != method || line["route"] != route || line["status"] != float64(status) {
		t.Errorf("log line = %s, want %s %s %d", lines[0], method, route, status)
	}
	if ms, ok := line["duration_ms"].(float64); !ok || ms < 0 {
		t.Errorf("duration_ms = %v, want a number of milliseconds", line["duration_ms"])
	}
	for field := range line {
		switch field {
		case "time", "level", "msg", "method", "route", "status", "duration_ms":
		default:
			t.Errorf("log line has the field %q: %s", field, lines[0])
		}
	}
}

func TestRequestLogOfTheAPI(t *testing.T) {
	// The marks of every feature that gives mux a copy of the request are on: the pattern is still seen.
	s := New(pinger{}, "abc1234")
	s.shipments, s.consumables, s.sales, s.monthEconomics, s.vat = true, true, true, true, true
	h := Handler(s, http.NotFoundHandler())
	const orgID = "0193c5a0-0000-7000-8000-000000000001"

	for _, c := range []struct {
		method, target, route string
		status                int
	}{
		{http.MethodGet, "/v1/version?token=secret", "/v1/version", http.StatusOK},
		{http.MethodGet, "/v1/orgs/" + orgID + "/points", "/v1/orgs/{org_id}/points", http.StatusNotFound}, // the feature is off
		{http.MethodGet, "/v1", unknownRoute, http.StatusTemporaryRedirect},
		{http.MethodGet, "/v1/secret/42?token=secret", unknownRoute, http.StatusNotFound},
		{http.MethodPost, "/v1/version", unknownRoute, http.StatusNotFound}, // another method
	} {
		t.Run(c.method+" "+c.target, func(t *testing.T) {
			buf := captureLog(t)
			r := httptest.NewRequest(c.method, c.target, strings.NewReader(`{"name":"secret"}`))
			r.Header.Set("Authorization", "Bearer secret")
			h.ServeHTTP(httptest.NewRecorder(), r)
			assertRequestLine(t, buf, c.method, c.route, c.status)
			if strings.Contains(buf.String(), "secret") || strings.Contains(buf.String(), orgID) {
				t.Errorf("log = %s, want nothing of the request in it", buf)
			}
		})
	}
}

func TestRequestLogLeavesOutProbesAndWeb(t *testing.T) {
	h := Handler(New(pinger{}, "abc1234"), http.NotFoundHandler())
	for _, target := range []string{"/health/live", "/health/ready", "/health/nothing", "/", "/assets/app.js", "/staff/42"} {
		buf := captureLog(t)
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))
		if buf.Len() != 0 {
			t.Errorf("GET %s wrote %q, want nothing", target, buf)
		}
	}
}

func TestRequestLogStatus(t *testing.T) {
	for name, c := range map[string]struct {
		handler http.HandlerFunc
		panics  bool
		status  int
	}{
		"fails":              {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }, false, http.StatusInternalServerError},
		"writes a body only": {func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }, false, http.StatusOK},
		"writes nothing":     {func(http.ResponseWriter, *http.Request) {}, false, http.StatusOK},
		"announces before": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusEarlyHints)
			w.WriteHeader(http.StatusConflict)
		}, false, http.StatusConflict},
		"panics":                  {func(http.ResponseWriter, *http.Request) { panic("secret") }, true, http.StatusInternalServerError},
		"panics after its status": {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted); panic("secret") }, true, http.StatusAccepted},
	} {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("GET /v1/things/{id}", c.handler)
			buf := captureLog(t)
			func() {
				defer func() {
					if got := recover() != nil; got != c.panics {
						t.Errorf("panic passed on = %v, want %v", got, c.panics)
					}
				}()
				requestLog(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/things/42", nil))
			}()
			assertRequestLine(t, buf, http.MethodGet, "/v1/things/{id}", c.status)
		})
	}
}
