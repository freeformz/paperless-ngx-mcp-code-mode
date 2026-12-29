// Package paperless is the HTTP client for a Paperless-ngx instance. It adds
// the token and the pinned API version to every request, sends requests only
// to PAPERLESS_URL's origin, doesn't follow redirects, and keeps the token out
// of every error it returns. Scrub and ScrubJSON remove it from what paperless
// sends back.
package paperless

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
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
	host   string   // origin's host:port, normalised by hostPort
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
		host:   hostPort(u.Scheme, u.Host),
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

// OriginURL joins path, a path from the schema, onto PAPERLESS_URL's origin.
// Schema paths already carry any FORCE_SCRIPT_NAME prefix.
func (c *Client) OriginURL(path string) string { return c.origin.String() + path }

// Do sends req with the token and the pinned API version. With no Accept
// header, req gets Accept; otherwise each of its media ranges without a
// version parameter gets version=APIVersion. Do refuses, without sending
// anything, a request whose URL or Host header names any origin but
// PAPERLESS_URL's. Like http.Client.Do, it returns any response, 2xx or not;
// see Check.
//
// Its errors can't contain the token: the token is only ever in a header,
// net/http's errors quote the URL but no headers, and config.BaseURL rejects
// credentials in PAPERLESS_URL.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != c.origin.Scheme || hostPort(req.URL.Scheme, req.URL.Host) != c.host {
		return nil, fmt.Errorf("refusing to send the token to %s: requests may only go to %s", req.URL.Redacted(), c.origin)
	}
	if req.Host != "" && hostPort(req.URL.Scheme, req.Host) != c.host {
		return nil, fmt.Errorf("refusing to send the token with Host %q: requests may only go to %s", req.Host, c.origin)
	}
	req.Header.Set("Authorization", "Token "+c.token)
	req.Header.Set("Accept", pinVersion(strings.Join(req.Header.Values("Accept"), ", ")))
	return c.http.Do(req)
}

// hostPort normalises host (host or host:port) for comparing origins: the
// host name in lower case without a trailing dot, and the scheme's default
// port when host has none.
func hostPort(scheme, host string) string {
	u := url.URL{Host: host}
	name, port := strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), u.Port()
	if port == "" {
		switch scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	return net.JoinHostPort(name, port)
}

// pinVersion adds version=APIVersion to each media range in accept (one or
// more comma-separated ranges) that has no version parameter, and drops
// empty ranges. A range it can't parse is kept as it is. With no ranges it
// returns Accept.
func pinVersion(accept string) string {
	var ranges []string
	for r := range strings.SplitSeq(accept, ",") {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		// ParseMediaType lowercases parameter names, so Version=9 counts.
		if _, params, err := mime.ParseMediaType(r); err == nil {
			if _, ok := params["version"]; !ok {
				r += "; version=" + APIVersion
			}
		}
		ranges = append(ranges, r)
	}
	if len(ranges) == 0 {
		return Accept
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
		se.Body = c.statusBody(body, len(body) == statusReadLimit)
	}
	if resp.Request != nil {
		se.Method = resp.Request.Method
		se.URL = resp.Request.URL.Redacted()
	}
	if isRedirect(resp.StatusCode) {
		if loc, err := resp.Location(); err == nil {
			// A redirect can carry the token in its query, so scrub it like
			// the body.
			se.Location = c.Scrub(loc.Redacted())
		}
	}
	return se
}

// isRedirect reports whether status is one net/http would follow. 300 and
// 304 aren't redirects.
func isRedirect(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// statusBody turns the start of an error body into one line of at most
// statusBodyLimit bytes with no part of the token in it. truncated says the
// read stopped at statusReadLimit, so body may end in part of a token.
func (c *Client) statusBody(body []byte, truncated bool) string {
	// Drop invalid UTF-8 first: dropping it after scrubbing could join the
	// pieces of a token that it had split.
	text := strings.ToValidUTF8(string(body), "")
	// Keep the message on one line: compact JSON (paperless indents its
	// errors), and collapse whitespace in anything else.
	var compact bytes.Buffer
	if json.Compact(&compact, []byte(text)) == nil {
		text = compact.String()
	} else {
		text = strings.Join(strings.Fields(text), " ")
	}
	// Remove the token before cutting, so the cut can't split one.
	text = c.Scrub(text)
	if truncated {
		// The read limit may have split a token, leaving its start at the
		// end, where scrub can't recognise it.
		text = c.trimTokenStart(text)
	}
	if len(text) > statusBodyLimit {
		text = strings.ToValidUTF8(text[:statusBodyLimit], "")
	}
	return text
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

// Redacted is what takes a credential's place.
const Redacted = "[REDACTED]"

// Scrub replaces the token in s with [REDACTED].
func (c *Client) Scrub(s string) string {
	if c.token == "" {
		return s
	}
	return strings.ReplaceAll(s, c.token, Redacted)
}

// ScrubJSON is Scrub for data, which must be valid JSON: it removes the token
// from every string and object key that holds it once decoded, however it is
// escaped. Data without the token is returned as it is; otherwise it is encoded
// again, with numbers as they were written.
func (c *Client) ScrubJSON(data []byte) ([]byte, error) {
	if !json.Valid(data) {
		return nil, fmt.Errorf("scrubbing: not valid JSON")
	}
	// Only an escape can hide the token from a search of the bytes.
	if c.token == "" || !bytes.Contains(data, []byte(c.token)) && bytes.IndexByte(data, '\\') < 0 {
		return data, nil
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, fmt.Errorf("scrubbing: %w", err)
	}
	v, changed := c.scrubValue(v)
	if !changed {
		return data, nil
	}
	out, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("scrubbing: %w", err)
	}
	return out, nil
}

// scrubValue scrubs a decoded JSON value, and reports whether it held the
// token.
func (c *Client) scrubValue(v any) (any, bool) {
	changed := false
	switch x := v.(type) {
	case string:
		s := c.Scrub(x)
		return s, s != x
	case []any:
		for i := range x {
			item, ch := c.scrubValue(x[i])
			x[i], changed = item, changed || ch
		}
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			key := c.Scrub(k)
			item, ch := c.scrubValue(val)
			out[key], changed = item, changed || ch || key != k
		}
		return out, changed
	}
	return v, changed
}

// StatusError is a non-2xx response.
type StatusError struct {
	Method string
	URL    string
	Status int
	// Location is where a redirect pointed, if it had a valid Location,
	// with the token removed.
	Location string
	// Body is the start of the response body, with the token removed.
	Body string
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
	case isRedirect(e.Status) && e.Location != "":
		return "redirects to " + e.Location + "; redirects aren't followed, so set PAPERLESS_URL to the address that answers directly"
	case isRedirect(e.Status):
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
