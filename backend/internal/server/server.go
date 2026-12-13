// Package server implements the HTTP API generated from api/openapi.yaml and serves the web.
package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// Pinger reports whether the database answers.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Server implements api.ServerInterface.
type Server struct {
	db      Pinger
	version string
}

var _ api.ServerInterface = (*Server)(nil)

// New returns the API implementation. version is the commit sha of the build.
func New(db Pinger, version string) *Server {
	return &Server{db: db, version: version}
}

// healthTimeout bounds how long the health check waits for the database.
const healthTimeout = 2 * time.Second

// GetHealth answers 200 when the database answers and 503 otherwise.
func (s *Server) GetHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		slog.WarnContext(ctx, "health: database unreachable", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, api.Health{Status: "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, api.Health{Status: "ok"})
}

// GetVersion answers the commit sha the binary was built from.
func (s *Server) GetVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, api.Version{Sha: s.version})
}

// Handler routes /v1 to the API and everything else to web.
func Handler(s *Server, web http.Handler) http.Handler {
	mux := http.NewServeMux()
	api.HandlerFromMux(s, mux)
	mux.HandleFunc("/v1/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	mux.Handle("/", web)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("write response", "error", err)
	}
}
