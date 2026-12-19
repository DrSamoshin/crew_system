package apierror

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// answer runs h with or without codes and decodes the body as a map.
func answer(t *testing.T, codes bool, h http.HandlerFunc) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var handler http.Handler = h
	if codes {
		handler = Codes(h)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return rec, body
}

func TestWriteAnswersTheCodeWithCodesOn(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   api.ErrorCode
	}{
		{http.StatusBadRequest, api.ErrorCodeInvalidRequest},
		{http.StatusUnauthorized, api.ErrorCodeSignInAgain},
		{http.StatusNotFound, api.ErrorCodeNotFound},
		{http.StatusInternalServerError, api.ErrorCodeSomethingWentWrong},
	} {
		rec, body := answer(t, true, func(w http.ResponseWriter, r *http.Request) {
			Write(w, r, tc.status, tc.code, "some text")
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

func TestWriteAnswersTextWithCodesOff(t *testing.T) {
	rec, body := answer(t, false, func(w http.ResponseWriter, r *http.Request) {
		Write(w, r, http.StatusNotFound, api.ErrorCodeNotFound, "not found")
	})
	if rec.Code != http.StatusNotFound || len(body) != 1 || body["error"] != "not found" {
		t.Errorf("%d %v, want 404 with the text", rec.Code, body)
	}
}

func TestInvalidParams(t *testing.T) {
	err := errors.New("invalid format for parameter org_id")
	rec, body := answer(t, true, func(w http.ResponseWriter, r *http.Request) {
		InvalidParams(w, r, err)
	})
	if rec.Code != http.StatusBadRequest || len(body) != 1 || body["code"] != "invalid_request" {
		t.Errorf("codes on: %d %v, want 400 invalid_request", rec.Code, body)
	}

	rec = httptest.NewRecorder()
	InvalidParams(rec, httptest.NewRequest(http.MethodGet, "/v1/x", nil), err)
	if rec.Code != http.StatusBadRequest || rec.Body.String() != err.Error()+"\n" {
		t.Errorf("codes off: %d %q, want 400 with the text as before", rec.Code, rec.Body.String())
	}
}
