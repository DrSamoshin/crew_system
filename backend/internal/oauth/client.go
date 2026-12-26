// Package oauth is the authorisation server Claude connects through: which application may ask
// for consent and where it may return.
//
// An application is identified by its published client metadata document (CIMD): its client_id is
// the https address of the document. Only documents on claude.ai and claude.com are accepted, and
// the server fetches no other address — a client_id elsewhere is refused before any request
// leaves, and so is a redirect to another host.
//
// See docs/operations/access/claude.md#connecting.
package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Refusals of an authorisation request. Neither is ever sent back to the application: an unknown
// application or return address is refused on the server's own page, since redirecting to an
// address nobody vouched for would hand the refusal — or the user — to a stranger.
// See docs/web/claude.md#consent.
var (
	// ErrUnknownClient is a client_id that is not an accepted document, or whose document is
	// missing, malformed or too large.
	ErrUnknownClient = errors.New("oauth: unknown application")
	// ErrUnknownRedirect is a redirect_uri that is not one of the document's.
	ErrUnknownRedirect = errors.New("oauth: unknown return address")
)

// allowedHosts are the only hosts whose documents are accepted and fetched.
var allowedHosts = map[string]bool{"claude.ai": true, "claude.com": true}

// Limits of a document and of fetching it.
const (
	// maxDocument bounds the document read: a client metadata document is a few hundred bytes.
	maxDocument = 5 * 1024
	// fetchTimeout bounds the whole fetch, redirects included.
	fetchTimeout = 5 * time.Second
	// maxRedirects bounds the redirects followed, each to an allowed host.
	maxRedirects = 3
	// maxName is the length of connections.client_name.
	maxName = 100
	// maxRedirectURI is the length of authorisation_codes.redirect_uri.
	maxRedirectURI = 500
	// maxClientID is the length of connections.client_id.
	maxClientID = 255
)

// Client is an application as its document describes it.
type Client struct {
	// ID is the address of the document.
	ID string
	// Name is how the document names the application: "Claude", "Claude Code".
	Name string
	// RedirectURIs are the addresses the application may return to.
	RedirectURIs []string
}

// accepted reports whether u is an address whose document may be fetched: https, on claude.ai or
// claude.com exactly, on the default port, with no user, query or fragment. It is checked on the
// client_id and on every redirect alike, so a redirect even within these hosts to an address with a
// query is refused: deliberately stricter than refusing other hosts.
func accepted(u *url.URL) bool {
	return u.Scheme == "https" && allowedHosts[u.Host] && u.User == nil && u.Opaque == "" &&
		u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery
}

// clientURL parses a client_id and reports whether it is an accepted address.
func clientURL(clientID string) (*url.URL, bool) {
	if clientID == "" || len(clientID) > maxClientID || strings.ContainsAny(clientID, "#\\ \t\r\n") {
		return nil, false
	}
	u, err := url.Parse(clientID)
	if err != nil || !accepted(u) || u.Path == "" || u.Path == "/" {
		return nil, false
	}
	return u, true
}

// Clients fetches application documents.
type Clients struct {
	// Transport makes the requests; nil is http.DefaultTransport. Every request it is given is to an
	// accepted address.
	Transport http.RoundTripper
}

// guard refuses a request to any address that is not accepted, whatever asked for it: the last
// line before a request leaves.
type guard struct{ next http.RoundTripper }

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if !accepted(r.URL) {
		return nil, ErrUnknownClient
	}
	return g.next.RoundTrip(r)
}

// Fetch returns the application whose document is at clientID. A client_id that is not an https
// address on claude.ai or claude.com is refused without a request; a document that is missing,
// malformed, too large, or names another client_id is refused. Every refusal is ErrUnknownClient.
func (c *Clients) Fetch(ctx context.Context, clientID string) (Client, error) {
	u, ok := clientURL(clientID)
	if !ok {
		return Client{}, ErrUnknownClient
	}
	next := c.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	hc := &http.Client{
		Transport: guard{next},
		Timeout:   fetchTimeout,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects || !accepted(r.URL) {
				return ErrUnknownClient
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Client{}, ErrUnknownClient
	}
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return Client{}, fmt.Errorf("%w: %w", ErrUnknownClient, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Client{}, fmt.Errorf("%w: status %d", ErrUnknownClient, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocument+1))
	if err != nil {
		return Client{}, fmt.Errorf("%w: %w", ErrUnknownClient, err)
	}
	if len(body) > maxDocument {
		return Client{}, fmt.Errorf("%w: document over %d bytes", ErrUnknownClient, maxDocument)
	}
	return parse(clientID, body)
}

// document is the part of a client metadata document the server reads.
type document struct {
	ClientID     string   `json:"client_id"`
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
}

// parse validates a document fetched from clientID: it names that same client_id, the
// application, and at least one absolute return address.
func parse(clientID string, body []byte) (Client, error) {
	var d document
	if err := json.Unmarshal(body, &d); err != nil {
		return Client{}, fmt.Errorf("%w: malformed document: %w", ErrUnknownClient, err)
	}
	if d.ClientID != clientID {
		return Client{}, fmt.Errorf("%w: the document names another client_id", ErrUnknownClient)
	}
	name := strings.TrimSpace(d.ClientName)
	if name == "" || utf8.RuneCountInString(name) > maxName {
		return Client{}, fmt.Errorf("%w: the document names no application", ErrUnknownClient)
	}
	if len(d.RedirectURIs) == 0 {
		return Client{}, fmt.Errorf("%w: the document names no return address", ErrUnknownClient)
	}
	for _, raw := range d.RedirectURIs {
		if _, ok := redirectURL(raw); !ok {
			return Client{}, fmt.Errorf("%w: a return address is not valid", ErrUnknownClient)
		}
	}
	return Client{ID: clientID, Name: name, RedirectURIs: d.RedirectURIs}, nil
}

// redirectURL parses a return address: absolute, with a host, no fragment and no user.
func redirectURL(raw string) (*url.URL, bool) {
	if raw == "" || len(raw) > maxRedirectURI || strings.ContainsAny(raw, "#\\ \t\r\n") {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" || u.Opaque != "" || u.User != nil || u.Fragment != "" {
		return nil, false
	}
	return u, true
}

// loopback are the hosts Claude Code returns to on a port of its choosing.
var loopback = map[string]bool{"localhost": true, "127.0.0.1": true}

// withoutPort returns raw with the port of a loopback address removed, so that two addresses
// that differ only in it compare equal; any other address is returned unchanged.
func withoutPort(raw string, u *url.URL) string {
	if !loopback[u.Hostname()] {
		return raw
	}
	prefix := u.Scheme + "://" + u.Host
	if !strings.HasPrefix(raw, prefix) {
		return raw // not written as scheme://host: compared as it is
	}
	return u.Scheme + "://" + u.Hostname() + raw[len(prefix):]
}

// Redirect checks a redirect_uri against the application's: it must equal one of them exactly.
// For localhost and 127.0.0.1, which Claude Code uses, any port is accepted and nothing else may
// differ. Refused, it is ErrUnknownRedirect.
func (c Client) Redirect(redirectURI string) error {
	u, ok := redirectURL(redirectURI)
	if !ok {
		return ErrUnknownRedirect
	}
	got := withoutPort(redirectURI, u)
	for _, registered := range c.RedirectURIs {
		if registered == redirectURI {
			return nil
		}
		r, ok := redirectURL(registered)
		if !ok || !loopback[r.Hostname()] || r.Hostname() != u.Hostname() {
			continue
		}
		if withoutPort(registered, r) == got {
			return nil
		}
	}
	return ErrUnknownRedirect
}

// Check is the first step of an authorisation request: the application by its document, then the
// return address against it. Its refusals, ErrUnknownClient and ErrUnknownRedirect, are shown on
// the server's own page and never redirected to the application.
func (c *Clients) Check(ctx context.Context, clientID, redirectURI string) (Client, error) {
	client, err := c.Fetch(ctx, clientID)
	if err != nil {
		return Client{}, err
	}
	if err := client.Redirect(redirectURI); err != nil {
		return Client{}, err
	}
	return client, nil
}
