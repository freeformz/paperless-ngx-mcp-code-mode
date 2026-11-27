package paperless

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/config"
)

const testToken = "s3cret-token-value"

func newClient(t *testing.T, base string, timeout time.Duration) *Client {
	t.Helper()
	var u config.BaseURL
	if err := u.UnmarshalText([]byte(base)); err != nil {
		t.Fatal(err)
	}
	var tok config.Token
	if err := tok.UnmarshalText([]byte(testToken)); err != nil {
		t.Fatal(err)
	}
	return New(u, tok, timeout)
}

func get(t *testing.T, c *Client, url string, header http.Header) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	maps.Copy(req.Header, header)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestDoSetsHeaders(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Clone() }))
	defer srv.Close()
	c := newClient(t, srv.URL, time.Second)

	get(t, c, c.URL("/api/"), nil)
	if a := got.Get("Authorization"); a != "Token "+testToken {
		t.Errorf("Authorization = %q", a)
	}
	if a := got.Get("Accept"); a != Accept {
		t.Errorf("Accept = %q, want %q", a, Accept)
	}

	get(t, c, c.URL("/api/"), http.Header{"Accept": {"application/pdf"}})
	if a := got.Get("Accept"); a != "application/pdf" {
		t.Errorf("caller's Accept was replaced: %q", a)
	}
}

func TestURLKeepsBasePath(t *testing.T) {
	c := newClient(t, "https://host.example/paperless/", time.Second)
	if got, want := c.URL("/api/schema/"), "https://host.example/paperless/api/schema/"; got != want {
		t.Errorf("URL = %q, want %q", got, want)
	}
}

func TestRedirects(t *testing.T) {
	var gotAuth string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
	}))
	defer target.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/same", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/final", http.StatusFound) })
	mux.HandleFunc("/final", func(w http.ResponseWriter, r *http.Request) { gotAuth = r.Header.Get("Authorization") })
	mux.HandleFunc("/other", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL+"/x", http.StatusFound) })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := newClient(t, srv.URL, time.Second)

	gotAuth = ""
	get(t, c, c.URL("/same"), nil)
	if gotAuth != "Token "+testToken {
		t.Errorf("same-origin redirect: Authorization = %q, want the token", gotAuth)
	}

	gotAuth = "unset"
	get(t, c, c.URL("/other"), nil)
	if gotAuth != "" {
		t.Errorf("cross-origin redirect: Authorization = %q, want none", gotAuth)
	}

	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, c.URL("/loop"), nil)
	_, err := c.Do(req)
	if err == nil || !strings.Contains(err.Error(), "stopped after 10 redirects") {
		t.Errorf("redirect loop: err = %v", err)
	}
}

func TestCheckRedirectDropsAuthOnSchemeChange(t *testing.T) {
	first := &http.Request{URL: &url.URL{Scheme: "https", Host: "host.example"}}
	next := &http.Request{URL: &url.URL{Scheme: "http", Host: "host.example"}, Header: http.Header{"Authorization": {"Token x"}}}
	if err := checkRedirect(next, []*http.Request{first}); err != nil {
		t.Fatal(err)
	}
	if next.Header.Get("Authorization") != "" {
		t.Error("https to http redirect kept the token")
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		status   int
		body     string
		wantHint string
	}{
		{http.StatusUnauthorized, "{\n    \"detail\": \"Invalid token.\"\n}", `PAPERLESS_TOKEN was rejected): {"detail":"Invalid token."}`},
		{http.StatusForbidden, "", "lacks permission"},
		{http.StatusNotFound, "", "is PAPERLESS_URL"},
		{http.StatusNotAcceptable, "", "doesn't support API version 10"},
		{http.StatusInternalServerError, "boom " + testToken, ""},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			c := newClient(t, srv.URL, time.Second)
			err := c.Check(get(t, c, c.URL("/api/x/"), nil))
			var se *StatusError
			if !errors.As(err, &se) || se.Status != tt.status {
				t.Fatalf("Check() = %v, want a StatusError with status %d", err, tt.status)
			}
			msg := err.Error()
			if !strings.Contains(msg, tt.wantHint) || !strings.Contains(msg, "GET "+srv.URL+"/api/x/") {
				t.Errorf("message %q lacks the request or hint %q", msg, tt.wantHint)
			}
			if strings.Contains(msg, testToken) {
				t.Errorf("message leaks the token: %q", msg)
			}
		})
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		io.WriteString(w, strings.Repeat("x", 10_000))
	}))
	defer srv.Close()
	c := newClient(t, srv.URL, time.Second)
	var se *StatusError
	if err := c.Check(get(t, c, c.URL("/"), nil)); !errors.As(err, &se) || len(se.Body) != statusBodyLimit {
		t.Errorf("long body: kept %d bytes, want %d", len(se.Body), statusBodyLimit)
	}

	if err := c.Check(&http.Response{StatusCode: http.StatusNoContent}); err != nil {
		t.Errorf("Check(204) = %v", err)
	}
}

func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	c := newClient(t, srv.URL, 50*time.Millisecond)
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, c.URL("/"), nil)
	if _, err := c.Do(req); err == nil {
		t.Fatal("Do() succeeded past the timeout")
	}
}

func TestScrubErr(t *testing.T) {
	c := newClient(t, "https://host.example", time.Second)
	plain := errors.New("no secret here")
	if got := c.scrubErr(plain); got != plain {
		t.Errorf("scrubErr changed an error without the token: %v", got)
	}
	leaky := fmt.Errorf("dial with %s: %w", testToken, context.DeadlineExceeded)
	got := c.scrubErr(leaky)
	if strings.Contains(got.Error(), testToken) || !strings.Contains(got.Error(), "[REDACTED]") {
		t.Errorf("scrubErr() = %q", got)
	}
	if !errors.Is(got, context.DeadlineExceeded) {
		t.Error("scrubErr() lost errors.Is(context.DeadlineExceeded)")
	}
	if errors.Unwrap(got) != nil {
		t.Error("scrubErr() exposes the original error through Unwrap")
	}
}
