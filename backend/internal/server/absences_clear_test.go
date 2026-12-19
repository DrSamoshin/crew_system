package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnAbsenceIsAskedToClearOnlyWhileTheFeatureIsOn(t *testing.T) {
	body := `{"kind":"sick_leave","starts_on":"2026-08-01","ends_on":"2026-08-02","clear_assignments":true}`
	for _, c := range []struct {
		name string
		s    *Server
		want bool
	}{
		{"off", New(pinger{}, "abc"), false},
		{"on", New(pinger{}, "abc").WithAbsenceClearsShifts(), true},
	} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		d, ok := c.s.absenceDraft(httptest.NewRecorder(), r)
		if !ok || d.Clear != c.want {
			t.Errorf("%s: Clear = %v (read %v), want %v", c.name, d.Clear, ok, c.want)
		}
	}
	// Not asked, nothing is cleared.
	r := httptest.NewRequest(http.MethodPost, "/",
		strings.NewReader(`{"kind":"sick_leave","starts_on":"2026-08-01","ends_on":"2026-08-02"}`))
	if d, _ := New(pinger{}, "abc").WithAbsenceClearsShifts().absenceDraft(httptest.NewRecorder(), r); d.Clear {
		t.Error("not asked: Clear = true")
	}
}
