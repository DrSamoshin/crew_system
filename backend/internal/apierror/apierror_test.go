package apierror

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// answer runs h and decodes the body as a map.
func answer(t *testing.T, h http.HandlerFunc) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return rec, body
}

func TestWriteAnswersTheCode(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   api.ErrorCode
	}{
		{http.StatusBadRequest, api.ErrorCodeInvalidRequest},
		{http.StatusUnauthorized, api.ErrorCodeSignInAgain},
		{http.StatusNotFound, api.ErrorCodeNotFound},
		{http.StatusInternalServerError, api.ErrorCodeSomethingWentWrong},
	} {
		rec, body := answer(t, func(w http.ResponseWriter, _ *http.Request) {
			Write(w, tc.status, tc.code)
		})
		if rec.Code != tc.status {
			t.Errorf("%s: status %d, want %d", tc.code, rec.Code, tc.status)
		}
		if rec.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%s: content type %q", tc.code, rec.Header().Get("Content-Type"))
		}
		if len(body) != 1 || body["code"] != string(tc.code) {
			t.Errorf("%s: body %v, want only the code", tc.code, body)
		}
	}
}

func TestRefuseAnswersTheCodeWithItsParams(t *testing.T) {
	rec, body := answer(t, func(w http.ResponseWriter, _ *http.Request) {
		Refuse(w, http.StatusBadRequest, api.ErrorCodeAuditLimit, map[string]any{"max": 500})
	})
	params, _ := body["params"].(map[string]any)
	if rec.Code != http.StatusBadRequest || body["code"] != "audit_limit" || params["max"] != float64(500) {
		t.Errorf("%d %v, want 400 audit_limit with max", rec.Code, body)
	}
}

func TestInvalidParams(t *testing.T) {
	rec, body := answer(t, func(w http.ResponseWriter, r *http.Request) {
		InvalidParams(w, r, errors.New("invalid format for parameter org_id"))
	})
	if rec.Code != http.StatusBadRequest || len(body) != 1 || body["code"] != "invalid_request" {
		t.Errorf("%d %v, want 400 invalid_request", rec.Code, body)
	}
}
