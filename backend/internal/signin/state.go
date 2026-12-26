package signin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// StateTTL is how long a sign-in may take between leaving for the provider and coming back.
const StateTTL = 10 * time.Minute

// ErrState is returned for a state that is not ours, is altered, is for another provider or has
// expired.
var ErrState = errors.New("signin: invalid state")

// States signs the OAuth state and derives the PKCE verifier and the OIDC nonce from it, so the
// callback recomputes them and nothing is stored between the two requests. The state is an HMAC
// over the provider, the page to return to, a random value and the time.
type States struct {
	key []byte
	// claude lets a sign-in come back to the consent page Claude opens (the claude feature).
	claude bool
}

// NewStates returns the state signer. The key is required configuration with no default.
func NewStates(key []byte) (*States, error) {
	if len(key) < 32 {
		return nil, errors.New("signin: the state key must be at least 32 bytes")
	}
	return &States{key: key}, nil
}

var b64 = base64.RawURLEncoding

func (s *States) mac(parts ...string) string {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(strings.Join(parts, "\x00")))
	return b64.EncodeToString(h.Sum(nil))
}

// New returns a signed state for a sign-in with the provider that comes back to returnTo.
func (s *States) New(provider, returnTo string, now time.Time) (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("signin: random: %w", err)
	}
	payload := strings.Join([]string{
		provider,
		b64.EncodeToString([]byte(returnTo)),
		b64.EncodeToString(random),
		strconv.FormatInt(now.Unix(), 10),
	}, ".")
	return payload + "." + s.mac("state", payload), nil
}

// Verify checks a state for the provider at the given time and returns the page to return to.
// A state that is signed and well formed but has expired is refused with its page all the same:
// the signature vouches for the page, so a failed sign-in can still go back to it.
func (s *States) Verify(state, provider string, now time.Time) (string, error) {
	i := strings.LastIndex(state, ".")
	if i < 0 {
		return "", ErrState
	}
	payload, sig := state[:i], state[i+1:]
	if !hmac.Equal([]byte(sig), []byte(s.mac("state", payload))) {
		return "", ErrState
	}
	parts := strings.Split(payload, ".")
	if len(parts) != 4 || parts[0] != provider {
		return "", ErrState
	}
	returnTo, err := b64.DecodeString(parts[1])
	if err != nil {
		return "", ErrState
	}
	issued, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil {
		return "", ErrState
	}
	age := now.Sub(time.Unix(issued, 0))
	if age < 0 || age > StateTTL {
		page, ok := s.ReturnTo(string(returnTo))
		if !ok {
			page = ""
		}
		return page, ErrState
	}
	return string(returnTo), nil
}

// Verifier is the PKCE verifier of a sign-in: 43 characters derived from its state.
func (s *States) Verifier(state string) string {
	return s.mac("pkce", state)
}

// Nonce is the OIDC nonce of a sign-in, derived from its state.
func (s *States) Nonce(state string) string {
	return s.mac("nonce", state)
}

// ReturnTo checks the page a sign-in comes back to: `/`, or an invitation or registration page.
// Anything else could send the person to another site.
func ReturnTo(page string) (string, bool) {
	if page == "" || page == "/" {
		return "/", true
	}
	for _, prefix := range []string{"/invite/", "/register/"} {
		code, ok := strings.CutPrefix(page, prefix)
		if ok && code != "" && isCode(code) {
			return page, true
		}
	}
	return "", false
}

// ConsentPage is the consent page Claude opens; a sign-in comes back to it with its query.
// See docs/web/claude.md#consent.
const ConsentPage = "/oauth/authorize"

// consentPageMax bounds the consent page with its query that a sign-in comes back to.
const consentPageMax = 2048

// ReturnTo checks the page a sign-in comes back to: the pages of the package's ReturnTo and, with
// the claude feature, the consent page with its query. The page stays on this site: its path is
// fixed and its query holds no space, control character, backslash or fragment.
func (s *States) ReturnTo(page string) (string, bool) {
	if p, ok := ReturnTo(page); ok {
		return p, true
	}
	query, ok := strings.CutPrefix(page, ConsentPage+"?")
	if !s.claude || !ok || query == "" || len(page) > consentPageMax {
		return "", false
	}
	for _, r := range query {
		if r <= ' ' || r >= 0x7f || r == '#' || r == '\\' {
			return "", false
		}
	}
	if _, err := url.ParseQuery(query); err != nil {
		return "", false
	}
	return page, true
}

// isCode allows the characters of an invitation code: letters and digits.
func isCode(s string) bool {
	if len(s) > 32 {
		return false
	}
	for _, r := range s {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		digit := r >= '0' && r <= '9'
		if !letter && !digit {
			return false
		}
	}
	return true
}
