package server

import (
	"net/http"
)

// WithClaude turns on the claude feature: in the roles endpoints the rights catalogue offers its
// rights and a role can be given them; the authorisation server is described at
// /.well-known/oauth-protected-resource and /.well-known/oauth-authorization-server; and /mcp
// answers. It is given only while the claude flag is on, and needs the organisation endpoints
// (WithOrgs), whose public address the documents are built on.
// See docs/operations/access/claude.md#connecting.
func (s *Server) WithClaude() *Server {
	s.claude = true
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
		return
	}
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
