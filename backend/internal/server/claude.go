package server

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/claude"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/oauth"
)

// WithClaude turns on the claude feature: in the roles endpoints the rights catalogue offers its
// rights and a role can be given them; the authorisation server is described at
// /.well-known/oauth-protected-resource and /.well-known/oauth-authorization-server; and /mcp
// answers. It is given only while the claude flag is on, and needs the organisation endpoints
// (WithOrgs), whose public address the documents are built on.
// See docs/operations/access/claude.md#connecting.
func (s *Server) WithClaude() *Server {
	s.claude = true
	if s.claudeClients == nil {
		s.claudeClients = &oauth.Clients{}
	}
	return s
}

// The paths of the authorisation server and of the MCP server.
const (
	mcpPath                   = "/mcp"
	protectedResourcePath     = "/.well-known/oauth-protected-resource"
	authorizationServerPath   = "/.well-known/oauth-authorization-server"
	authorizationEndpointPath = "/oauth/authorize"
	tokenEndpointPath         = "/oauth/token" //nolint:gosec // G101: a path, not a credential
)

// claudeRoutes adds the authorisation server's documents and /mcp to mux. With the claude flag off
// they are not served: each answers 404 rather than reaching the web, which would answer 200.
func (s *Server) claudeRoutes(mux *http.ServeMux) {
	if !s.claude || s.orgs == nil {
		mux.HandleFunc(mcpPath, notFound)
		mux.HandleFunc(protectedResourcePath, notFound)
		mux.HandleFunc(authorizationServerPath, notFound)
		mux.HandleFunc(tokenEndpointPath, notFound)
		return
	}
	mux.HandleFunc("POST "+tokenEndpointPath, s.token)
	mux.HandleFunc(tokenEndpointPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("GET "+protectedResourcePath, s.protectedResource)
	mux.HandleFunc("GET "+authorizationServerPath, s.authorizationServer)
	// Another method is refused here rather than reaching the web.
	mux.HandleFunc(protectedResourcePath, getOnly)
	mux.HandleFunc(authorizationServerPath, getOnly)
	mux.HandleFunc(mcpPath, s.mcp)
}

// getOnly answers a document asked for with another method than GET.
func getOnly(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Allow", "GET, HEAD")
	w.WriteHeader(http.StatusMethodNotAllowed)
}

// protectedResource is the protected-resource metadata (RFC 9728) of /mcp: the resource and the
// authorisation server that issues its tokens.
func (s *Server) protectedResource(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 s.orgs.PublicURL + mcpPath,
		"authorization_servers":    []string{s.orgs.PublicURL},
		"bearer_methods_supported": []string{"header"},
	})
}

// authorizationServer is the authorisation-server metadata (RFC 8414): the authorize and token
// endpoints, the code flow with PKCE S256 only, public clients identified by their client metadata
// documents, with no secret and no registration.
func (s *Server) authorizationServer(w http.ResponseWriter, _ *http.Request) {
	base := s.orgs.PublicURL
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + authorizationEndpointPath,
		"token_endpoint":                        base + tokenEndpointPath,
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"client_id_metadata_document_supported": true,
	})
}

// mcp answers an unauthorised request with 401 and the address of the protected-resource
// metadata, where Claude finds the authorisation server. Until the MCP server is built every
// request is unauthorised.
func (s *Server) mcp(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("WWW-Authenticate",
		`Bearer resource_metadata="`+s.orgs.PublicURL+protectedResourcePath+`"`)
	w.WriteHeader(http.StatusUnauthorized)
}

// claudeSubject returns the signed-in user for the consent endpoints: 404 while the feature is off.
func (s *Server) claudeSubject(w http.ResponseWriter, r *http.Request) *access.Subject {
	if !s.claude {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{})
}

// claudeFailed answers a refused authorisation. None of the refusals is sent back to the
// application: the page shows it.
func claudeFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, oauth.ErrUnknownClient):
		apierror.Write(w, http.StatusUnprocessableEntity, api.ErrorCodeClaudeUnknownApplication)
	case errors.Is(err, oauth.ErrUnknownRedirect):
		apierror.Write(w, http.StatusUnprocessableEntity, api.ErrorCodeClaudeUnknownReturnAddress)
	case errors.Is(err, claude.ErrRequest):
		apierror.Write(w, http.StatusUnprocessableEntity, api.ErrorCodeClaudeAuthorisationRequest)
	case errors.Is(err, claude.ErrNothingToAllow):
		apierror.Write(w, http.StatusUnprocessableEntity, api.ErrorCodeClaudeNothingToAllow)
	default:
		fail(w, r, err)
	}
}

// ReadClaudeConsent answers what the consent page shows. See docs/web/claude.md#consent.
func (s *Server) ReadClaudeConsent(w http.ResponseWriter, r *http.Request, params api.ReadClaudeConsentParams) {
	subject := s.claudeSubject(w, r)
	if subject == nil {
		return
	}
	c, err := claude.Read(r.Context(), s.orgs.Pool, s.claudeClients, subject.UserID, claude.Request{
		ClientID: params.ClientId, RedirectURI: params.RedirectUri, ResponseType: params.ResponseType,
		CodeChallenge: params.CodeChallenge, CodeChallengeMethod: params.CodeChallengeMethod,
	}, s.orgs.Now())
	if err != nil {
		claudeFailed(w, r, err)
		return
	}
	out := api.ClaudeConsent{Application: c.Application, ReturnHost: c.ReturnHost, UserName: c.UserName,
		Organisations: make([]api.ClaudeOrganisation, 0, len(c.Organisations))}
	for _, o := range c.Organisations {
		out.Organisations = append(out.Organisations, api.ClaudeOrganisation{Id: o.ID.Bytes, Name: o.Name})
	}
	writeJSON(w, http.StatusOK, out)
}

// AllowClaude connects Claude and answers where the browser returns, with the code.
func (s *Server) AllowClaude(w http.ResponseWriter, r *http.Request) {
	subject := s.claudeSubject(w, r)
	if subject == nil {
		return
	}
	var body api.ClaudeAuthorisation
	if !readBody(w, r, &body) {
		return
	}
	state := ""
	if body.State != nil {
		state = *body.State
	}
	back, err := claude.Allow(r.Context(), s.orgs.Pool, s.claudeClients, subject.UserID, claude.Request{
		ClientID: body.ClientId, RedirectURI: body.RedirectUri, ResponseType: body.ResponseType,
		CodeChallenge: body.CodeChallenge, CodeChallengeMethod: body.CodeChallengeMethod, State: state,
	}, "", s.orgs.Now())
	if err != nil {
		claudeFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.ClaudeReturn{Redirect: back})
}

// CancelClaude answers where the browser returns after Cancel, with access_denied.
func (s *Server) CancelClaude(w http.ResponseWriter, r *http.Request) {
	subject := s.claudeSubject(w, r)
	if subject == nil {
		return
	}
	var body api.ClaudeCancel
	if !readBody(w, r, &body) {
		return
	}
	state := ""
	if body.State != nil {
		state = *body.State
	}
	back, err := claude.Cancel(r.Context(), s.claudeClients, body.ClientId, body.RedirectUri, state)
	if err != nil {
		claudeFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.ClaudeReturn{Redirect: back})
}

// oauthError answers the token endpoint's refusal as RFC 6749 says: a code and nothing that would
// tell a stranger which check failed.
func oauthError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, map[string]string{"error": code})
}

// token is the token endpoint: the code exchanged for tokens, or a refresh token for new ones.
// Public clients, no secret: the client_id is the application's document, as at consent.
// See docs/operations/access/claude.md#connecting.
func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	form := r.PostForm
	audience := s.orgs.PublicURL + mcpPath
	// A resource indicator (RFC 8707), when sent, must name the MCP server: the only resource.
	if res := form.Get("resource"); res != "" && res != audience {
		oauthError(w, http.StatusBadRequest, "invalid_target")
		return
	}
	now := s.orgs.Now()
	var tokens claude.Tokens
	var err error
	switch form.Get("grant_type") {
	case "authorization_code":
		tokens, err = claude.Exchange(r.Context(), s.orgs.Pool, s.orgs.Tokens, audience, form.Get("client_id"),
			form.Get("code"), form.Get("redirect_uri"), form.Get("code_verifier"), now)
	case "refresh_token":
		tokens, err = claude.Refresh(r.Context(), s.orgs.Pool, s.orgs.Tokens, audience, form.Get("client_id"),
			form.Get("refresh_token"), now)
	case "":
		oauthError(w, http.StatusBadRequest, "invalid_request")
		return
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}
	if errors.Is(err, claude.ErrInvalidGrant) {
		oauthError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "token failed", "error", err)
		oauthError(w, http.StatusInternalServerError, "server_error")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  tokens.Access,
		"token_type":    "Bearer",
		"expires_in":    int(tokens.ExpiresIn.Seconds()),
		"refresh_token": tokens.Refresh,
	})
}
