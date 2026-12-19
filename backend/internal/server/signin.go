package server

import (
	"net/http"

	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
)

// SignIn serves the two steps of signing in; see package signin. Each answers false when the
// provider is unknown or off.
type SignIn interface {
	// Providers returns the providers that are on.
	Providers() []string
	Start(w http.ResponseWriter, r *http.Request, provider, returnTo string) bool
	Callback(w http.ResponseWriter, r *http.Request, action, provider, code, state, appleUser string) bool
	Refresh(w http.ResponseWriter, r *http.Request)
	SignOut(w http.ResponseWriter, r *http.Request, action string)
}

// RefreshSession issues an access token from the refresh cookie.
func (s *Server) RefreshSession(w http.ResponseWriter, r *http.Request) {
	if s.signIn == nil {
		notFound(w, r)
		return
	}
	s.signIn.Refresh(w, r)
}

// SignOut ends the session of the refresh cookie.
func (s *Server) SignOut(w http.ResponseWriter, r *http.Request) {
	if s.signIn == nil {
		notFound(w, r)
		return
	}
	s.signIn.SignOut(w, r, "signOut")
}

// WithSignIn turns the sign-in endpoints on; without it they answer 404. It is given only while
// the sign_in flag is on.
func (s *Server) WithSignIn(h SignIn) *Server {
	s.signIn = h
	return s
}

// ListSignInProviders answers the providers that are on; public, without a token.
func (s *Server) ListSignInProviders(w http.ResponseWriter, r *http.Request) {
	if s.signIn == nil {
		notFound(w, r)
		return
	}
	providers := s.signIn.Providers()
	if providers == nil {
		providers = []string{}
	}
	writeJSON(w, http.StatusOK, providers)
}

// StartSignIn sends the browser to Google or Apple.
func (s *Server) StartSignIn(w http.ResponseWriter, r *http.Request, provider api.StartSignInParamsProvider,
	params api.StartSignInParams) {
	returnTo := ""
	if params.ReturnTo != nil {
		returnTo = *params.ReturnTo
	}
	if s.signIn == nil || !s.signIn.Start(w, r, string(provider), returnTo) {
		notFound(w, r)
	}
}

// SignInCallback is where Google returns.
func (s *Server) SignInCallback(w http.ResponseWriter, r *http.Request,
	provider api.SignInCallbackParamsProvider, params api.SignInCallbackParams) {
	if s.signIn == nil {
		notFound(w, r)
		return
	}
	code := ""
	if params.Code != nil {
		code = *params.Code
	} else if !apierror.On(r.Context()) {
		// Without codes a callback with no code is refused as it was while the contract required it.
		apierror.InvalidParams(w, r, &api.RequiredParamError{ParamName: "code"})
		return
	}
	if !s.signIn.Callback(w, r, "signInCallback", string(provider), code, params.State, "") {
		notFound(w, r)
	}
}

// SignInCallbackForm is where Apple returns, with a cross-site form_post.
func (s *Server) SignInCallbackForm(w http.ResponseWriter, r *http.Request,
	provider api.SignInCallbackFormParamsProvider) {
	if s.signIn == nil {
		notFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		apierror.Write(w, r, http.StatusBadRequest, api.ErrorCodeInvalidRequest, "the form could not be read")
		return
	}
	code, state := r.PostForm.Get("code"), r.PostForm.Get("state")
	// With codes the callback itself redirects a sign-in it cannot complete: an empty state is not
	// valid, and an empty code is one the provider does not confirm.
	if (code == "" || state == "") && !apierror.On(r.Context()) {
		// Only without codes: with them the callback redirects an incomplete sign-in itself.
		writeJSON(w, http.StatusBadRequest, api.ErrorText{Error: "the sign-in could not be completed"})
		return
	}
	if !s.signIn.Callback(w, r, "signInCallbackForm", string(provider), code, state,
		r.PostForm.Get("user")) {
		notFound(w, r)
	}
}
