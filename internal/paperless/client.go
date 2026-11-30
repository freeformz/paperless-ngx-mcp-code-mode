// Package paperless is the HTTP client for a Paperless-ngx instance. It adds
// the token and the pinned API version to every request, sends requests only
// to PAPERLESS_URL's origin, doesn't follow redirects, and keeps the token out
// of every error it returns.
package paperless

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/config"
)

// APIVersion is the Paperless-ngx API version the server talks to. The
// schema is fetched at the same version, so it describes this API.
const APIVersion = "10"

// Accept is the Accept header that pins APIVersion.
const Accept = "application/json; version=" + APIVersion

// statusBodyLimit is how much of a non-2xx response body StatusError keeps.
const statusBodyLimit = 512

// statusReadLimit is how much of a non-2xx response body Check reads: enough
// to compact a JSON error and remove the token before cutting to
// statusBodyLimit.
const statusReadLimit = 64 << 10

// Client sends requests to one Paperless-ngx instance.
type Client struct {
	base   string   // PAPERLESS_URL, with no trailing slash
	origin *url.URL // PAPERLESS_URL's scheme and host, the only place requests go
	token  string
	http   *http.Client
}

// New returns a client for the instance at base. Each request, including
// reading its body, is bounded by timeout.
func New(base config.BaseURL, token config.Token, timeout time.Duration) *Client {
	u := base.URL()
	if u == nil {
		u = &url.URL{}
	}
	transport := &http.Transport{}
	if dt, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = dt.Clone()
	}
	// The default transport reads HTTP_PROXY, HTTPS_PROXY and NO_PROXY from
	// the environment, outside internal/config, and would send the token to
	// that proxy. Requests go straight to PAPERLESS_URL instead.
	transport.Proxy = nil
	return &Client{
		base:   base.String(),
		origin: &url.URL{Scheme: u.Scheme, Host: u.Host},
		token:  token.Reveal(),
		http: &http.Client{
			Timeout:   timeout,
			Transport: transport,
			// A redirect is returned as a response, which Check reports, so
			// the token never follows one to another URL.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// URL joins path, which starts with "/", onto PAPERLESS_URL, keeping
// PAPERLESS_URL's own path. That is right for fixed paths such as
// /api/schema/. The paths in the schema already carry an instance's
// FORCE_SCRIPT_NAME prefix, so they must be joined onto the origin instead.
func (c *Client) URL(path string) string { return c.base + path }

// Do sends req with the token and the pinned API version: Accept is Accept
// when req doesn't set it, and otherwise each of req's media ranges without a
// version gets "; version=" + APIVersion. It refuses, without sending anything, a request for any origin but
// PAPERLESS_URL's. Like http.Client.Do, it returns any response, 2xx or not;
// see Check.
//
// Its errors can't contain the token: the token is only ever in a header,
// net/http's errors quote the URL but no headers, and config.BaseURL rejects
// credentials in PAPERLESS_URL.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != c.origin.Scheme || !strings.EqualFold(req.URL.Host, c.origin.Host) {
		return nil, fmt.Errorf("refusing to send the token to %s: requests may only go to %s", req.URL.Redacted(), c.origin)
	}
	req.Header.Set("Authorization", "Token "+c.token)
	req.Header.Set("Accept", pinVersion(req.Header.Get("Accept")))
	return c.http.Do(req)
}

// pinVersion adds the API version to each media range in accept that has
// none. An empty accept becomes Accept.
func pinVersion(accept string) string {
	if strings.TrimSpace(accept) == "" {
		return Accept
	}
	ranges := strings.Split(accept, ",")
	for i, r := range ranges {
		r = strings.TrimSpace(r)
		if !strings.Contains(r, "version=") {
			r += "; version=" + APIVersion
		}
		ranges[i] = r
	}
	return strings.Join(ranges, ", ")
}

// Check returns nil for a 2xx response. Otherwise it reads the start of the
// body, closes it, and returns a *StatusError.
func (c *Client) Check(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	se := &StatusError{Status: resp.StatusCode}
	if resp.Body != nil {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, statusReadLimit))
		se.Body = c.statusBody(body)
	}
	if resp.Request != nil {
		se.Method = resp.Request.Method
		se.URL = resp.Request.URL.Redacted()
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if loc, err := resp.Location(); err == nil {
			se.Location = loc.Redacted()
			se.suggest = c.redirectBase(resp.Request, loc)
		}
	}
	return se
}

// statusBody turns the start of an error body into one line of at most
// statusBodyLimit bytes with no part of the token in it.
func (c *Client) statusBody(body []byte) string {
	// Paperless indents its JSON errors; keep the message on one line.
	var compact bytes.Buffer
	if json.Compact(&compact, body) == nil {
		body = compact.Bytes()
	}
	// Remove the token before cutting, so the cut can't split one. Only a
	// token that the read limit split survives, as the end of what was read;
	// trimTokenStart removes it in case that end is within the kept text
	// (which takes a token over a kilobyte long).
	text := c.scrub(strings.TrimSpace(string(body)))
	if len(text) > statusBodyLimit {
		text = strings.ToValidUTF8(text[:statusBodyLimit], "")
	}
	return c.trimTokenStart(text)
}

// trimTokenStart removes the longest end of s that is the start of the
// token.
func (c *Client) trimTokenStart(s string) string {
	for n := min(len(c.token)-1, len(s)); n > 0; n-- {
		if strings.HasSuffix(s, c.token[:n]) {
			return s[:len(s)-n]
		}
	}
	return s
}

// redirectBase is the PAPERLESS_URL that would have avoided redirecting req
// to loc: loc without the part of req's URL that follows PAPERLESS_URL. It is
// "" when loc doesn't end with that part, as for a redirect to a login page.
func (c *Client) redirectBase(req *http.Request, loc *url.URL) string {
	if req == nil {
		return ""
	}
	rest, ok := strings.CutPrefix(req.URL.String(), c.base)
	if !ok || rest == "" {
		return ""
	}
	base, ok := strings.CutSuffix(loc.Redacted(), rest)
	if !ok || base == "" {
		return ""
	}
	return base
}

// scrub replaces the token in s.
func (c *Client) scrub(s string) string {
	if c.token == "" {
		return s
	}
	return strings.ReplaceAll(s, c.token, "[REDACTED]")
}

// StatusError is a non-2xx response.
type StatusError struct {
	Method string
	URL    string
	Status int
	// Location is where a redirect pointed, if it had a valid Location.
	Location string
	// Body is the start of the response body, with the token removed.
	Body string

	suggest string // the PAPERLESS_URL a redirect suggests, if any
}

func (e *StatusError) Error() string {
	msg := fmt.Sprintf("%d %s", e.Status, http.StatusText(e.Status))
	if e.Method != "" || e.URL != "" {
		msg = e.Method + " " + e.URL + ": " + msg
	}
	if hint := e.hint(); hint != "" {
		msg += " (" + hint + ")"
	}
	if e.Body != "" {
		msg += ": " + e.Body
	}
	return msg
}

func (e *StatusError) hint() string {
	switch {
	case e.Status >= 300 && e.Status < 400 && e.suggest != "":
		return "redirects to " + e.Location + "; set PAPERLESS_URL to " + e.suggest
	case e.Status >= 300 && e.Status < 400 && e.Location != "":
		return "redirects to " + e.Location + "; redirects aren't followed"
	case e.Status >= 300 && e.Status < 400:
		return "a redirect without a valid Location; redirects aren't followed"
	case e.Status == http.StatusUnauthorized:
		return "PAPERLESS_TOKEN was rejected"
	case e.Status == http.StatusForbidden:
		return "the token's user lacks permission"
	case e.Status == http.StatusNotFound:
		return "is PAPERLESS_URL the instance's base URL?"
	case e.Status == http.StatusNotAcceptable:
		return "the instance doesn't support API version " + APIVersion
	}
	return ""
}
