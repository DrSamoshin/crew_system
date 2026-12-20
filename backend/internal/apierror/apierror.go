// Package apierror writes the answers that are not a success.
//
// Every such answer is the contract's Error: a code and its parameters, never text, so the web
// writes the sentence in the person's language. See docs/web/languages.md#errors-from-the-server.
package apierror

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// Write answers a generic error with its code.
func Write(w http.ResponseWriter, status int, code api.ErrorCode) {
	Refuse(w, status, code, nil)
}

// Refuse answers a refusal: the code with the parameters its sentence needs (none when params is
// empty).
func Refuse(w http.ResponseWriter, status int, code api.ErrorCode, params map[string]any) {
	answer := api.Error{Code: code}
	if len(params) > 0 {
		answer.Params = &params
	}
	write(w, status, answer)
}

// InvalidParams answers a request whose path or query does not fit the contract, for the
// generated router: invalid_request.
func InvalidParams(w http.ResponseWriter, _ *http.Request, _ error) {
	write(w, http.StatusBadRequest, api.Error{Code: api.ErrorCodeInvalidRequest})
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("write response", "error", err)
	}
}
