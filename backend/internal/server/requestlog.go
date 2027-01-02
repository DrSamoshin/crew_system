package server

import (
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// unknownRoute stands in the log for the address of a request no route of the API takes.
const unknownRoute = "unknown"

// requestLog writes one line for each request under /v1 when it is answered: the method, the pattern of the
// route, the status and the duration. The address itself is never written: it holds identifiers.
//
// It wraps mux directly: mux sets the pattern on the request it is given, and a handler in between that
// gives mux a copy of the request would hide it.
func requestLog(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// mux sends /v1 itself on to /v1/.
		if r.URL.Path != "/v1" && !strings.HasPrefix(r.URL.Path, "/v1/") {
			mux.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		answer := &statusWriter{ResponseWriter: w}
		returned := false
		// Deferred, and without recover: a panic is logged here and goes on to net/http as before.
		defer func() {
			status := answer.status
			if status == 0 {
				// Nothing was written: net/http answers 200 after a return and drops the connection after a panic.
				status = http.StatusOK
				if !returned {
					status = http.StatusInternalServerError
				}
			}
			slog.InfoContext(r.Context(), "request",
				"method", r.Method,
				"route", route(r.Pattern),
				"status", status,
				"duration_ms", time.Since(start).Milliseconds())
		}()
		mux.ServeHTTP(answer, r)
		returned = true
	})
}

// route is the path of a mux pattern, without its method.
func route(pattern string) string {
	if _, path, ok := strings.Cut(pattern, " "); ok {
		pattern = path
	}
	if pattern == "" || pattern == "/v1/" {
		return unknownRoute
	}
	return pattern
}

// statusWriter remembers the status of the answer written through it. http.MaxBytesReader does not look
// beneath it: the limit of a body holds, only the connection is not closed at once when it is exceeded.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	// The first final status is the answer; those below 200 only announce it.
	if w.status == 0 && status >= http.StatusOK {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the writer beneath.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
