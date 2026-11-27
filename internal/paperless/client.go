// Package paperless is the HTTP client for a Paperless-ngx instance. It adds
// the token and the pinned API version to every request, keeps the token off
// cross-origin redirects, and keeps it out of every error it returns.
package paperless

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/config"
)

// APIVersion is the Paperless-ngx API version the server talks to. The
// schema is fetched at the same version, so it describes this API.
const APIVersion = "10"

// Accept is the Accept header that pins APIVersion.
const Accept = "application/json; version=" + APIVersion

// maxRedirects is how many redirects a request may follow.
const maxRedirects = 10

// statusBodyLimit is how much of a non-2xx response body StatusError keeps.
const statusBodyLimit = 512

// Client sends requests to one Paperless-ngx instance.
type Client struct {
	base  string // PAPERLESS_URL, with no trailing slash
	token string
	http  *http.Client
}

// New returns a client for the instance at base. Each request, including
// reading its body, is bounded by timeout.
func New(base config.BaseURL, token config.Token, timeout time.Duration) *Client {
	return &Client{
		base:  base.String(),
		token: token.Reveal(),
		http:  &http.Client{Timeout: timeout, CheckRedirect: checkRedirect},
	}
}

// URL joins path, which starts with "/", onto PAPERLESS_URL, keeping
// PAPERLESS_URL's own path. That is right for fixed paths such as
// /api/schema/. The paths in the schema already carry an instance's
// FORCE_SCRIPT_NAME prefix, so they must be joined onto the origin instead.
func (c *Client) URL(path string) string { return c.base + path }

// checkRedirect stops after maxRedirects, and drops the token when a redirect
// leaves the original origin (scheme or host:port), so it can't leak. Copied
// from paperless-ngx-mcp.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if len(via) > 0 && (req.URL.Scheme != via[0].URL.Scheme || req.URL.Host != via[0].URL.Host) {
		req.Header.Del("Authorization")
	}
	return nil
}

// Do sends req with the token, and with Accept unless req already sets it.
// Like http.Client.Do, it returns any response, 2xx or not; see Check. Its
// errors never contain the token.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", "Token "+c.token)
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", Accept)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, c.scrubErr(err)
	}
	return resp, nil
}

// Check returns nil for a 2xx response. Otherwise it reads the start of the
// body, closes it, and returns a *StatusError.
func (c *Client) Check(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, statusBodyLimit))
	// Paperless indents its JSON errors; keep the message on one line.
	var compact bytes.Buffer
	if json.Compact(&compact, body) == nil {
		body = compact.Bytes()
	}
	return &StatusError{
		Method: resp.Request.Method,
		URL:    resp.Request.URL.Redacted(),
		Status: resp.StatusCode,
		Body:   c.scrub(strings.TrimSpace(string(body))),
	}
}

// scrub replaces the token in s.
func (c *Client) scrub(s string) string {
	if c.token == "" {
		return s
	}
	return strings.ReplaceAll(s, c.token, "[REDACTED]")
}

// scrubErr returns err, or a copy of its message without the token when the
// message contains it. The copy keeps context and deadline errors matchable
// with errors.Is.
func (c *Client) scrubErr(err error) error {
	msg := err.Error()
	clean := c.scrub(msg)
	if clean == msg {
		return err
	}
	return &scrubbedError{msg: clean, cause: err}
}

type scrubbedError struct {
	msg   string
	cause error
}

func (e *scrubbedError) Error() string { return e.msg }

// Is matches the sentinel errors callers test for, without exposing the
// original error (and the token in its message) through Unwrap.
func (e *scrubbedError) Is(target error) bool {
	return errors.Is(e.cause, target)
}

// StatusError is a non-2xx response.
type StatusError struct {
	Method string
	URL    string
	Status int
	// Body is the start of the response body, with the token removed.
	Body string
}

func (e *StatusError) Error() string {
	msg := fmt.Sprintf("%s %s: %d %s", e.Method, e.URL, e.Status, http.StatusText(e.Status))
	if hint := statusHint(e.Status); hint != "" {
		msg += " (" + hint + ")"
	}
	if e.Body != "" {
		msg += ": " + e.Body
	}
	return msg
}

func statusHint(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "PAPERLESS_TOKEN was rejected"
	case http.StatusForbidden:
		return "the token's user lacks permission"
	case http.StatusNotFound:
		return "is PAPERLESS_URL the instance's base URL?"
	case http.StatusNotAcceptable:
		return "the instance doesn't support API version " + APIVersion
	}
	return ""
}
