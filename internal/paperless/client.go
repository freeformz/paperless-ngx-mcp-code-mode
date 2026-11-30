// Package paperless is the HTTP client for a Paperless-ngx instance. It adds
// the token and the pinned API version to every request, sends requests only
// to PAPERLESS_URL's origin, doesn't follow redirects, and keeps the token out
// of every error it returns.
package paperless

import (
	"bytes"
	"encoding/json"
	"errors"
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
	return &Client{
		base:   base.String(),
		origin: &url.URL{Scheme: u.Scheme, Host: u.Host},
		token:  token.Reveal(),
		http: &http.Client{
			Timeout: timeout,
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

// Do sends req with the token, and with Accept unless req already sets it.
// It refuses, without sending anything, a request for any origin but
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
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", Accept)
	}
	return c.http.Do(req)
}

// Check returns nil for a 2xx response. Otherwise it reads the start of the
// body, closes it, and returns a *StatusError.
func (c *Client) Check(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	defer resp.Body.Close()
	// Read past the limit by the token's length, so that a token crossing the
	// limit is still whole when it is replaced, and none of it survives the cut.
	body, _ := io.ReadAll(io.LimitReader(resp.Body, int64(statusBodyLimit+len(c.token))))
	// Paperless indents its JSON errors; keep the message on one line.
	var compact bytes.Buffer
	if json.Compact(&compact, body) == nil {
		body = compact.Bytes()
	}
	text := c.scrub(strings.TrimSpace(string(body)))
	if len(text) > statusBodyLimit {
		text = strings.ToValidUTF8(text[:statusBodyLimit], "")
	}
	se := &StatusError{
		Method: resp.Request.Method,
		URL:    resp.Request.URL.Redacted(),
		Status: resp.StatusCode,
		Body:   text,
	}
	if loc, err := resp.Location(); err == nil {
		se.Location = loc.Redacted()
	} else if !errors.Is(err, http.ErrNoLocation) {
		se.Location = "an invalid Location"
	}
	return se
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
	// Location is where a redirect pointed, if the response had one.
	Location string
	// Body is the start of the response body, with the token removed.
	Body string
}

func (e *StatusError) Error() string {
	msg := fmt.Sprintf("%s %s: %d %s", e.Method, e.URL, e.Status, http.StatusText(e.Status))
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
	case e.Status >= 300 && e.Status < 400 && e.Location != "":
		return "redirects to " + e.Location + "; set PAPERLESS_URL to the URL it redirects to"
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
