// Package apierror writes the answers that are not a success.
//
// Behind the languages feature every such answer is the contract's Error: a code and its
// parameters, never text, so the web writes the sentence in the person's language. While the
// feature is off the server answers as before, the contract's ErrorText. Whether the feature is on
// travels with the request: Codes marks it, and Write reads it, so the server and the sign-in
// endpoints answer the same way. See docs/web/languages.md#errors-from-the-server.
package apierror

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

type codesKey struct{}

// Codes marks every request it passes on as answered with codes (the languages feature).
func Codes(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), codesKey{}, true)))
	})
}

// On reports whether the request is answered with codes.
func On(ctx context.Context) bool {
	on, _ := ctx.Value(codesKey{}).(bool)
	return on
}

// Write answers a generic error: the code when the request is answered with codes, the text the
// server answered before otherwise.
func Write(w http.ResponseWriter, r *http.Request, status int, code api.ErrorCode, text string) {
	Refuse(w, r, status, code, nil, text)
}

// Refuse answers a refusal: the code with the parameters its sentence needs (none when params is
// empty) when the request is answered with codes, the text the server answered before otherwise.
func Refuse(w http.ResponseWriter, r *http.Request, status int, code api.ErrorCode, params map[string]any,
	text string) {
	if On(r.Context()) {
		answer := api.Error{Code: code}
		if len(params) > 0 {
			answer.Params = &params
		}
		write(w, status, answer)
		return
	}
	write(w, status, api.ErrorText{Error: text})
}

// InvalidParams answers a request whose path or query does not fit the contract, for the
// generated router. Without codes it answers as the router did before: plain text.
func InvalidParams(w http.ResponseWriter, r *http.Request, err error) {
	if On(r.Context()) {
		write(w, http.StatusBadRequest, api.Error{Code: api.ErrorCodeInvalidRequest})
		return
	}
	http.Error(w, err.Error(), http.StatusBadRequest)
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("write response", "error", err)
	}
}
