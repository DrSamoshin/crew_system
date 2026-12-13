package signin

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
)

// The refresh cookie: HttpOnly, Secure, SameSite=Strict and scoped to the refresh path, so script
// on the page cannot read it and no other site can send it.
const (
	RefreshCookie = "refresh_token"
	RefreshPath   = "/v1/auth/refresh"
)

// Handler serves the two steps of a sign-in.
type Handler struct {
	conn       audit.Beginner
	states     *States
	providers  map[string]Provider
	refreshTTL time.Duration
	now        func() time.Time
}

// NewHandler returns the sign-in endpoints for the given providers, by name.
func NewHandler(conn audit.Beginner, states *States, providers map[string]Provider,
	refreshTTL time.Duration) *Handler {
	return &Handler{conn: conn, states: states, providers: providers, refreshTTL: refreshTTL,
		now: time.Now}
}

// Start sends the browser to the provider. It answers false when the provider is unknown.
func (h *Handler) Start(w http.ResponseWriter, r *http.Request, provider, returnTo string) bool {
	p, ok := h.providers[provider]
	if !ok {
		return false
	}
	page, ok := ReturnTo(returnTo)
	if !ok {
		writeError(w, http.StatusBadRequest, "this page cannot be returned to after signing in")
		return true
	}
	state, err := h.states.New(provider, page, h.now())
	if err != nil {
		slog.ErrorContext(r.Context(), "sign-in: new state", "error", err)
		writeError(w, http.StatusInternalServerError, "signing in failed")
		return true
	}
	http.Redirect(w, r, p.AuthURL(state, h.states.Verifier(state), h.states.Nonce(state)),
		http.StatusFound)
	return true
}

// Callback completes a sign-in: it checks the state, has the provider identify the person,
// records the sign-in, sets the refresh cookie and redirects to the page the sign-in started
// from. action is the operationId of the callback. appleUser is the `user` field Apple posts on
// the first sign-in. It answers false when the provider is unknown.
func (h *Handler) Callback(w http.ResponseWriter, r *http.Request, action, provider, code, state,
	appleUser string) bool {
	p, ok := h.providers[provider]
	if !ok {
		return false
	}
	ctx := r.Context()
	page, err := h.states.Verify(state, provider, h.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, "the sign-in has expired or is not valid: sign in again")
		return true
	}
	id, err := p.Identify(ctx, code, h.states.Verifier(state), h.states.Nonce(state))
	if err != nil {
		slog.WarnContext(ctx, "sign-in: identify", "provider", provider, "error", err)
		writeError(w, http.StatusBadRequest, "the provider did not confirm the sign-in: sign in again")
		return true
	}
	if provider == Apple && id.Name == "" {
		id.Name = AppleName(appleUser)
	}
	// No request id yet: the service sets none, and one sent by the client is not trusted.
	session, err := SignIn(ctx, h.conn, action, "", provider, id, h.refreshTTL, h.now())
	if err != nil {
		slog.ErrorContext(ctx, "sign-in: record", "provider", provider, "error", err)
		writeError(w, http.StatusInternalServerError, "signing in failed")
		return true
	}
	SetRefreshCookie(w, session.RefreshToken, session.ExpiresAt, h.now())
	http.Redirect(w, r, page, http.StatusFound)
	return true
}

// SetRefreshCookie gives the browser the refresh token.
func SetRefreshCookie(w http.ResponseWriter, token string, expires, now time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookie,
		Value:    token,
		Path:     RefreshPath,
		MaxAge:   int(expires.Sub(now).Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}

// writeError answers the Error schema of the contract.
func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
