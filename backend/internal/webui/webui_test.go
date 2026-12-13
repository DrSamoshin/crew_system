package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestNewHandler(t *testing.T) {
	h := NewHandler(fstest.MapFS{
		"index.html":    {Data: []byte("<html>app</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	})

	if rec := get(t, h, "/"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "app") {
		t.Errorf("GET / = %d %q, want the index", rec.Code, rec.Body.String())
	}
	if rec := get(t, h, "/assets/app.js"); rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Errorf("GET /assets/app.js = %d %q, want the file", rec.Code, rec.Body.String())
	}
	if rec := get(t, h, "/staff/42"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "app") {
		t.Errorf("GET /staff/42 = %d %q, want the index for the web router", rec.Code, rec.Body.String())
	}
}

func TestNewHandlerWithoutBuild(t *testing.T) {
	h := NewHandler(fstest.MapFS{".gitkeep": {}})
	if rec := get(t, h, "/"); rec.Code != http.StatusNotFound {
		t.Errorf("GET / = %d, want 404 without a web build", rec.Code)
	}
}
