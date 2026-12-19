package signin

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

// The refresh cookie: HttpOnly, Secure, SameSite=Strict and scoped to the refresh path, so script
// on the page cannot read it and no other site can send it.
const (
	RefreshCookie = "refresh_token"
	RefreshPath   = "/v1/auth/refresh"
)

// Handler serves signing in, refreshing a session and signing out.
type Handler struct {
	conn       audit.Beginner
	states     *States
	tokens     *token.Signer
	providers  map[string]Provider
	refreshTTL time.Duration
	now        func() time.Time
}

// NewHandler returns the sign-in endpoints for the given providers, by name. tokens signs the
// access tokens the refresh endpoint issues.
func NewHandler(conn audit.Beginner, states *States, tokens *token.Signer,
	providers map[string]Provider, refreshTTL time.Duration) *Handler {
	return &Handler{conn: conn, states: states, tokens: tokens, providers: providers,
		refreshTTL: refreshTTL, now: time.Now}
}

// Providers returns the providers that are on, Google first.
func (h *Handler) Providers() []string {
	var on []string
	for _, name := range []string{Google, Apple} {
		if _, ok := h.providers[name]; ok {
			on = append(on, name)
		}
	}
	return on
}

// Start sends the browser to the provider. It answers false when the provider is unknown.
func (h *Handler) Start(w http.ResponseWriter, r *http.Request, provider, returnTo string) bool {
	p, ok := h.providers[provider]
	if !ok {
		return false
	}
	page, ok := ReturnTo(returnTo)
	if !ok {
		apierror.Refuse(w, r, http.StatusBadRequest, api.ErrorCodeReturnToNotAllowed, nil,
			"this page cannot be returned to after signing in")
		return true
	}
	state, err := h.states.New(provider, page, h.now())
	if err != nil {
		slog.ErrorContext(r.Context(), "sign-in: new state", "error", err)
		apierror.Write(w, r, http.StatusInternalServerError, api.ErrorCodeSomethingWentWrong, "signing in failed")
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
		// page is the one the sign-in started from when the state is only too old, and empty when
		// the state cannot be trusted.
		failed(w, r, page, http.StatusBadRequest, api.ErrorCodeSignInExpired,
			"the sign-in has expired or is not valid: sign in again")
		return true
	}
	if code == "" {
		// The person cancelled at the provider, which returns no code: nothing to ask it.
		failed(w, r, page, http.StatusBadRequest, api.ErrorCodeSignInNotConfirmed,
			"the provider did not confirm the sign-in: sign in again")
		return true
	}
	id, err := p.Identify(ctx, code, h.states.Verifier(state), h.states.Nonce(state))
	if err != nil {
		slog.WarnContext(ctx, "sign-in: identify", "provider", provider, "error", err)
		failed(w, r, page, http.StatusBadRequest, api.ErrorCodeSignInNotConfirmed,
			"the provider did not confirm the sign-in: sign in again")
		return true
	}
	if provider == Apple && id.Name == "" {
		id.Name = AppleName(appleUser)
	}
	// No request id yet: the service sets none, and one sent by the client is not trusted.
	session, err := SignIn(ctx, h.conn, action, "", provider, id, h.refreshTTL, h.now())
	if err != nil {
		slog.ErrorContext(ctx, "sign-in: record", "provider", provider, "error", err)
		failed(w, r, page, http.StatusInternalServerError, api.ErrorCodeSomethingWentWrong, "signing in failed")
		return true
	}
	SetRefreshCookie(w, session.RefreshToken, session.ExpiresAt, h.now())
	http.Redirect(w, r, page, http.StatusFound)
	return true
}

// failed answers a callback that did not sign the person in. The callback is a browser navigation,
// so with codes (the languages feature) it redirects with the code to the page the sign-in started
// from — an invitation or registration page — or to /sign-in, where the page writes the sentence.
// Without codes it answers as before: status with the text, or for status 500 the generic error.
// See docs/operations/access/authentication.md#the-sign-in-flow.
func failed(w http.ResponseWriter, r *http.Request, page string, status int, code api.ErrorCode,
	text string) {
	if apierror.On(r.Context()) {
		if page == "" || page == "/" {
			page = "/sign-in"
		}
		http.Redirect(w, r, page+"?error="+url.QueryEscape(string(code)), http.StatusFound)
		return
	}
	if status == http.StatusInternalServerError {
		apierror.Write(w, r, status, code, text)
		return
	}
	writeError(w, status, text)
}

// Refresh issues an access token from the refresh cookie and rotates the cookie: the only place
// an access token is issued.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	old := ""
	if c, err := r.Cookie(RefreshCookie); err == nil {
		old = c.Value
	}
	now := h.now()
	session, err := Refresh(ctx, h.conn, old, h.refreshTTL, now)
	if errors.Is(err, ErrNoSession) {
		ClearRefreshCookie(w)
		apierror.Write(w, r, http.StatusUnauthorized, api.ErrorCodeSignInAgain,
			"the session has ended: sign in again")
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "refresh", "error", err)
		apierror.Write(w, r, http.StatusInternalServerError, api.ErrorCodeSomethingWentWrong,
			"refreshing the session failed")
		return
	}
	access, err := h.tokens.Issue(uuidString(session.UserID), now)
	if err != nil {
		slog.ErrorContext(ctx, "refresh: issue the access token", "error", err)
		apierror.Write(w, r, http.StatusInternalServerError, api.ErrorCodeSomethingWentWrong,
			"refreshing the session failed")
		return
	}
	SetRefreshCookie(w, session.RefreshToken, session.ExpiresAt, now)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	// Returning the access token is this endpoint's purpose (the contract's AccessToken), sent
	// with no-store over the same origin.
	_ = json.NewEncoder(w).Encode(api.AccessToken{ //nolint:gosec // G117: the token is the response
		AccessToken: access,
		TokenType:   api.Bearer,
		ExpiresIn:   int(h.tokens.TTL().Seconds()),
	})
}

// SignOut revokes the session of the refresh cookie and clears the cookie. action is the
// operation's operationId.
func (h *Handler) SignOut(w http.ResponseWriter, r *http.Request, action string) {
	ctx := r.Context()
	if c, err := r.Cookie(RefreshCookie); err == nil {
		err := SignOut(ctx, h.conn, action, c.Value, h.now())
		if err != nil && !errors.Is(err, ErrNoSession) {
			slog.ErrorContext(ctx, "sign out", "error", err)
			apierror.Write(w, r, http.StatusInternalServerError, api.ErrorCodeSomethingWentWrong,
				"signing out failed")
			return
		}
	}
	ClearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// ClearRefreshCookie removes the refresh token from the browser.
func ClearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookie,
		Path:     RefreshPath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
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

// writeError answers a failed callback without codes, as before: the ErrorText schema with the text.
func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
