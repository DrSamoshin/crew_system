package oauth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

const claudeID = "https://claude.ai/oauth/claude-code-client-metadata"

// recorder answers requests from canned responses by URL and records every request that reaches
// it: a request it records is one that left the server.
type recorder struct {
	mu        sync.Mutex
	requested []string
	answers   map[string]func() *http.Response
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.requested = append(r.requested, req.URL.String())
	r.mu.Unlock()
	answer, ok := r.answers[req.URL.String()]
	if !ok {
		return respond(http.StatusNotFound, "", nil), nil
	}
	resp := answer()
	resp.Request = req
	return resp, nil
}

func respond(status int, body string, header http.Header) *http.Response {
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}
}

func document200(body string) func() *http.Response {
	return func() *http.Response {
		return respond(http.StatusOK, body, http.Header{"Content-Type": {"application/json"}})
	}
}

func redirectTo(location string) func() *http.Response {
	return func() *http.Response {
		return respond(http.StatusFound, "", http.Header{"Location": {location}})
	}
}

const claudeDoc = `{"client_id":"` + claudeID + `","client_name":"Claude Code",
	"redirect_uris":["http://localhost/callback","http://127.0.0.1/callback","https://claude.ai/api/mcp/auth_callback"],
	"token_endpoint_auth_method":"none"}`

func TestAClaudeDocumentIsAccepted(t *testing.T) {
	rec := &recorder{answers: map[string]func() *http.Response{claudeID: document200(claudeDoc)}}
	c, err := (&Clients{Transport: rec}).Fetch(context.Background(), claudeID)
	if err != nil {
		t.Fatal(err)
	}
	if c.ID != claudeID || c.Name != "Claude Code" || len(c.RedirectURIs) != 3 {
		t.Errorf("client = %+v", c)
	}
	comID := "https://claude.com/client.json"
	rec.answers[comID] = document200(`{"client_id":"` + comID + `","client_name":"Claude","redirect_uris":["https://claude.com/cb"]}`)
	if _, err := (&Clients{Transport: rec}).Fetch(context.Background(), comID); err != nil {
		t.Errorf("a document on claude.com: %v", err)
	}
}

func TestAnotherClientIDIsRefusedWithoutFetching(t *testing.T) {
	for _, id := range []string{
		"",
		"http://claude.ai/oauth/client", // not https
		"https://evil.com/oauth/client", // another host
		"https://claude.ai.evil.com/oauth/client",   // a suffix of the host
		"https://evilclaude.ai/oauth/client",        // a prefix of the host
		"https://sub.claude.ai/oauth/client",        // a subdomain
		"https://claude.ai:8443/oauth/client",       // another port
		"https://user@claude.ai/oauth/client",       // a user
		"https://claude.ai@evil.com/oauth/client",   // a user that looks like the host
		"https://claude.ai/oauth/client?x=1",        // a query
		"https://claude.ai/oauth/client#x",          // a fragment
		"https://claude.ai",                         // no document
		"https://claude.ai/",                        // no document
		"https://127.0.0.1/oauth/client",            // an address
		"https://localhost/oauth/client",            // loopback
		"https://169.254.169.254/latest/meta-data/", // cloud metadata
		"claude.ai/oauth/client",                    // no scheme
		"https:\\\\claude.ai\\oauth",                // backslashes
		"https://claude.ai/" + strings.Repeat("a", 300),
	} {
		rec := &recorder{}
		if _, err := (&Clients{Transport: rec}).Fetch(context.Background(), id); !errors.Is(err, ErrUnknownClient) {
			t.Errorf("%q: error %v, want %v", id, err, ErrUnknownClient)
		}
		if len(rec.requested) != 0 {
			t.Errorf("%q: fetched %v, want nothing fetched", id, rec.requested)
		}
	}
}

func TestARedirectToAnotherHostIsNotFollowed(t *testing.T) {
	for _, location := range []string{
		"https://evil.com/doc.json",
		"http://claude.ai/doc.json",
		"https://169.254.169.254/latest/meta-data/",
		"https://claude.ai.evil.com/doc.json",
	} {
		rec := &recorder{answers: map[string]func() *http.Response{
			claudeID: redirectTo(location),
			location: document200(claudeDoc),
		}}
		if _, err := (&Clients{Transport: rec}).Fetch(context.Background(), claudeID); !errors.Is(err, ErrUnknownClient) {
			t.Errorf("redirect to %s: error %v, want %v", location, err, ErrUnknownClient)
		}
		if len(rec.requested) != 1 || rec.requested[0] != claudeID {
			t.Errorf("redirect to %s: requested %v, want only the document", location, rec.requested)
		}
	}
	// A redirect within the accepted hosts is followed.
	moved := "https://claude.com/moved.json"
	rec := &recorder{answers: map[string]func() *http.Response{claudeID: redirectTo(moved), moved: document200(claudeDoc)}}
	if _, err := (&Clients{Transport: rec}).Fetch(context.Background(), claudeID); err != nil {
		t.Errorf("redirect to claude.com: %v", err)
	}
}

func TestTheGuardRefusesAnyOtherAddress(t *testing.T) {
	rec := &recorder{}
	req, _ := http.NewRequest(http.MethodGet, "https://evil.com/", nil)
	if _, err := (guard{rec}).RoundTrip(req); !errors.Is(err, ErrUnknownClient) {
		t.Errorf("error %v, want %v", err, ErrUnknownClient)
	}
	if len(rec.requested) != 0 {
		t.Errorf("requested %v", rec.requested)
	}
}

func TestABadDocumentIsRefused(t *testing.T) {
	big := `{"client_id":"` + claudeID + `","client_name":"Claude","redirect_uris":["https://claude.ai/cb"],"x":"` +
		strings.Repeat("a", maxDocument) + `"}`
	for name, answer := range map[string]func() *http.Response{
		"missing":              func() *http.Response { return respond(http.StatusNotFound, "", nil) },
		"server error":         func() *http.Response { return respond(http.StatusInternalServerError, claudeDoc, nil) },
		"malformed":            document200(`{"client_id":`),
		"not an object":        document200(`["` + claudeID + `"]`),
		"too large":            document200(big),
		"another client_id":    document200(`{"client_id":"https://claude.ai/other","client_name":"Claude","redirect_uris":["https://claude.ai/cb"]}`),
		"no client_id":         document200(`{"client_name":"Claude","redirect_uris":["https://claude.ai/cb"]}`),
		"no name":              document200(`{"client_id":"` + claudeID + `","redirect_uris":["https://claude.ai/cb"]}`),
		"blank name":           document200(`{"client_id":"` + claudeID + `","client_name":"  ","redirect_uris":["https://claude.ai/cb"]}`),
		"long name":            document200(`{"client_id":"` + claudeID + `","client_name":"` + strings.Repeat("C", 101) + `","redirect_uris":["https://claude.ai/cb"]}`),
		"no return address":    document200(`{"client_id":"` + claudeID + `","client_name":"Claude","redirect_uris":[]}`),
		"relative address":     document200(`{"client_id":"` + claudeID + `","client_name":"Claude","redirect_uris":["/cb"]}`),
		"address with a frag":  document200(`{"client_id":"` + claudeID + `","client_name":"Claude","redirect_uris":["https://claude.ai/cb#x"]}`),
		"redirects in a loop":  redirectTo(claudeID),
		"addresses not a list": document200(`{"client_id":"` + claudeID + `","client_name":"Claude","redirect_uris":"https://claude.ai/cb"}`),
	} {
		rec := &recorder{answers: map[string]func() *http.Response{claudeID: answer}}
		if _, err := (&Clients{Transport: rec}).Fetch(context.Background(), claudeID); !errors.Is(err, ErrUnknownClient) {
			t.Errorf("%s: error %v, want %v", name, err, ErrUnknownClient)
		}
	}
}

func TestTheReturnAddressMustBeTheDocuments(t *testing.T) {
	c := Client{ID: claudeID, Name: "Claude Code", RedirectURIs: []string{
		"https://claude.ai/api/mcp/auth_callback",
		"http://localhost/callback",
		"http://127.0.0.1:3000/callback",
	}}
	accepted := []string{
		"https://claude.ai/api/mcp/auth_callback",
		"http://localhost/callback",
		"http://localhost:33418/callback",
		"http://localhost:/callback", // an empty port is still the loopback's
		"http://127.0.0.1/callback",
		"http://127.0.0.1:3000/callback",
		"http://127.0.0.1:51234/callback",
	}
	for _, uri := range accepted {
		if err := c.Redirect(uri); err != nil {
			t.Errorf("%s: %v, want accepted", uri, err)
		}
	}
	refused := []string{
		"",
		"https://claude.ai/api/mcp/auth_callback/",     // another path
		"https://claude.ai/api/mcp/other",              // another path
		"https://claude.ai/api/mcp/auth_callback?x=1",  // a query
		"https://claude.ai/api/mcp/auth_callback#x",    // a fragment
		"http://claude.ai/api/mcp/auth_callback",       // another scheme
		"https://evil.com/api/mcp/auth_callback",       // another host
		"https://claude.ai:8443/api/mcp/auth_callback", // a port off loopback
		"https://Claude.ai/api/mcp/auth_callback",      // not exactly equal
		"http://localhost:8080/other",                  // loopback, another path
		"http://localhost:8080/callback?code=x",        // loopback, a query
		"https://localhost:8080/callback",              // loopback, another scheme
		"http://localhost.evil.com:8080/callback",      // a host that starts with localhost
		"http://127.0.0.2:8080/callback",               // another address
		"http://[::1]:8080/callback",                   // another loopback, not documented
		"http://user@localhost:8080/callback",          // a user
		"http://localhost:8080@evil.com/callback",      // a user that looks like the host
		"http://localhost:/callback?",                  // a query, even empty
		"http://evil.com/callback",                     // another host on the loopback's path
		"/callback",                                    // relative
		"http://localhost:8080/callback\\..\\evil",     // backslashes
		"http://127.0.0.1:3000/callback/../callback",   // not exactly equal
	}
	for _, uri := range refused {
		if err := c.Redirect(uri); !errors.Is(err, ErrUnknownRedirect) {
			t.Errorf("%q: %v, want %v", uri, err, ErrUnknownRedirect)
		}
	}
}

func TestCheckRefusesBeforeAnyRedirect(t *testing.T) {
	rec := &recorder{answers: map[string]func() *http.Response{claudeID: document200(claudeDoc)}}
	clients := &Clients{Transport: rec}
	ctx := context.Background()
	c, err := clients.Check(ctx, claudeID, "http://localhost:4000/callback")
	if err != nil || c.Name != "Claude Code" {
		t.Fatalf("check = %+v, %v", c, err)
	}
	if _, err := clients.Check(ctx, claudeID, "https://evil.com/callback"); !errors.Is(err, ErrUnknownRedirect) {
		t.Errorf("an unknown return address: %v, want %v", err, ErrUnknownRedirect)
	}
	if _, err := clients.Check(ctx, "https://evil.com/client", "https://evil.com/callback"); !errors.Is(err, ErrUnknownClient) {
		t.Errorf("an unknown application: %v, want %v", err, ErrUnknownClient)
	}
}
