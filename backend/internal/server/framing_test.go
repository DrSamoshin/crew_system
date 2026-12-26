package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/DrSamoshin/crew_system/backend/internal/webui"
)

func TestEveryAnswerForbidsFraming(t *testing.T) {
	site := webui.NewHandler(fstest.MapFS{
		"index.html":    {Data: []byte("<html>app</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	})
	h := Handler(New(pinger{}, "abc1234"), site)

	for _, c := range []struct {
		method, target string
		status         int
	}{
		{http.MethodGet, "/", http.StatusOK},                   // the web's index
		{http.MethodGet, "/staff/42", http.StatusOK},           // the index for the web's router
		{http.MethodGet, "/assets/app.js", http.StatusOK},      // a static file
		{http.MethodGet, "/v1/version", http.StatusOK},         // an API answer
		{http.MethodGet, "/v1/nothing", http.StatusNotFound},   // an error answer
		{http.MethodGet, "/health/live", http.StatusOK},        // a probe
		{http.MethodPost, "/health/live", http.StatusNotFound}, // another method
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.target, nil))
		if rec.Code != c.status {
			t.Errorf("%s %s = %d, want %d", c.method, c.target, rec.Code, c.status)
		}
		assertNoFraming(t, c.method+" "+c.target, rec)
	}
}

func TestErrorWithoutWebBuildForbidsFraming(t *testing.T) {
	h := Handler(New(pinger{}, "abc1234"), webui.NewHandler(fstest.MapFS{".gitkeep": {}}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET / = %d, want 404 without a web build", rec.Code)
	}
	assertNoFraming(t, "GET / without a web build", rec)
}

// assertNoFraming checks each framing header is present exactly once with only the expected value.
func assertNoFraming(t *testing.T, what string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Values("Content-Security-Policy"); len(got) != 1 || got[0] != "frame-ancestors 'none'" {
		t.Errorf("%s: Content-Security-Policy = %q, want only frame-ancestors 'none'", what, got)
	}
	if got := rec.Header().Values("X-Frame-Options"); len(got) != 1 || got[0] != "DENY" {
		t.Errorf("%s: X-Frame-Options = %q, want DENY", what, got)
	}
}
