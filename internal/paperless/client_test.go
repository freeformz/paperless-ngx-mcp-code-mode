package paperless

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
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
	if a := got.Get("Accept"); a != "application/pdf; version="+APIVersion {
		t.Errorf("caller's Accept = %q, want it with the version pinned", a)
	}
}

func TestPinVersion(t *testing.T) {
	tests := map[string]string{
		"":                                   Accept,
		"application/pdf":                    "application/pdf; version=10",
		"application/json; version=999":      "application/json; version=999",
		"application/json, text/plain;q=0.5": "application/json; version=10, text/plain;q=0.5; version=10",
		"application/json,":                  "application/json; version=10",
		" , ":                                Accept,
		"application/json; Version=9":        "application/json; Version=9",
		"application/json; api-version=2":    "application/json; api-version=2; version=10",
	}
	for in, want := range tests {
		if got := pinVersion(in); got != want {
			t.Errorf("pinVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDoJoinsAcceptLines(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Get("Accept") }))
	defer srv.Close()
	c := newClient(t, srv.URL, time.Second)
	get(t, c, c.URL("/"), http.Header{"Accept": {"application/json", "text/plain"}})
	if want := "application/json; version=10, text/plain; version=10"; got != want {
		t.Errorf("Accept = %q, want %q", got, want)
	}
}

func TestHostPort(t *testing.T) {
	same := [][2]string{
		{"host.example", "HOST.example:443"},
		{"host.example", "host.example."},
		{"[::1]", "[::1]:443"},
	}
	for _, p := range same {
		if a, b := hostPort("https", p[0]), hostPort("https", p[1]); a != b {
			t.Errorf("hostPort(%q) = %q, hostPort(%q) = %q, want equal", p[0], a, p[1], b)
		}
	}
	if hostPort("https", "host.example") == hostPort("https", "host.example:8443") {
		t.Error("a different port compared equal")
	}
	if hostPort("http", "host.example") == hostPort("https", "host.example") {
		t.Error("http and https default ports compared equal")
	}
}

func TestNoProxyFromEnvironment(t *testing.T) {
	c := newClient(t, "https://host.example", time.Second)
	tr, ok := c.http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport is %T", c.http.Transport)
	}
	if tr.Proxy != nil {
		t.Error("the transport uses a proxy function, which reads HTTP_PROXY and friends")
	}
}

func TestOriginURLDropsBasePath(t *testing.T) {
	c := newClient(t, "https://host.example/paperless/", time.Second)
	if got, want := c.OriginURL("/paperless/api/documents/"), "https://host.example/paperless/api/documents/"; got != want {
		t.Errorf("OriginURL = %q, want %q", got, want)
	}
}

func TestScrub(t *testing.T) {
	c := newClient(t, "https://host.example", time.Second)
	if got, want := c.Scrub("a "+testToken+" b"), "a [REDACTED] b"; got != want {
		t.Errorf("Scrub = %q, want %q", got, want)
	}
}

func TestURLKeepsBasePath(t *testing.T) {
	c := newClient(t, "https://host.example/paperless/", time.Second)
	if got, want := c.URL("/api/schema/"), "https://host.example/paperless/api/schema/"; got != want {
		t.Errorf("URL = %q, want %q", got, want)
	}
}

func TestDoRefusesOtherOrigins(t *testing.T) {
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer other.Close()
	c := newClient(t, "https://host.example/paperless", time.Second)

	for _, u := range []string{other.URL + "/api/", "http://host.example/paperless/api/", "https://elsewhere.example/paperless/api/"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Do(req); err == nil || !strings.Contains(err.Error(), "refusing to send the token") {
			t.Errorf("Do(%s) = %v, want a refusal", u, err)
		}
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, other.URL+"/api/", nil)
	if err != nil {
		t.Fatal(err)
	}
	c = newClient(t, other.URL, time.Second)
	req.Host = "elsewhere.example"
	if _, err := c.Do(req); err == nil || !strings.Contains(err.Error(), "with Host") {
		t.Errorf("Do() with another Host = %v, want a refusal", err)
	}
	if hit {
		t.Error("a request for another origin was sent")
	}
}

func TestDoDoesNotFollowRedirects(t *testing.T) {
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token-in-location/":
			http.Redirect(w, r, other.URL+"/login?t="+testToken, http.StatusFound)
		case "/not-modified/":
			w.WriteHeader(http.StatusNotModified)
		default:
			http.Redirect(w, r, other.URL+"/paperless"+r.URL.RequestURI(), http.StatusMovedPermanently)
		}
	}))
	defer srv.Close()
	c := newClient(t, srv.URL, time.Second)

	err := c.Check(get(t, c, c.URL("/api/schema/?format=json"), nil))
	var se *StatusError
	if !errors.As(err, &se) {
		t.Fatalf("Check() = %v, want a StatusError", err)
	}
	if se.Status != http.StatusMovedPermanently || se.Location != other.URL+"/paperless/api/schema/?format=json" {
		t.Errorf("StatusError = %d to %q", se.Status, se.Location)
	}
	if want := "redirects to " + se.Location + "; redirects aren't followed"; !strings.Contains(err.Error(), want) {
		t.Errorf("message %q lacks %q", err, want)
	}

	err = c.Check(get(t, c, c.URL("/token-in-location/"), nil))
	if err == nil || strings.Contains(err.Error(), testToken) || !strings.Contains(err.Error(), "/login?t=[REDACTED]") {
		t.Errorf("Check() = %v, want the token removed from the Location", err)
	}

	err = c.Check(get(t, c, c.URL("/not-modified/"), nil))
	if err == nil || strings.Contains(err.Error(), "redirect") {
		t.Errorf("Check(304) = %v, want no redirect hint", err)
	}

	if hit {
		t.Error("a redirect was followed")
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		status   int
		body     string
		wantHint string
	}{
		{http.StatusUnauthorized, "", "PAPERLESS_TOKEN was rejected"},
		{http.StatusInternalServerError, "{\n    \"error\": \"boom\"\n}", `500 Internal Server Error: {"error":"boom"}`},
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
	if err := c.Check(get(t, c, c.URL("/"), nil)); !errors.As(err, &se) {
		t.Fatalf("long body: Check() = %v, want a StatusError", err)
	}
	if len(se.Body) != statusBodyLimit {
		t.Errorf("long body: kept %d bytes, want %d", len(se.Body), statusBodyLimit)
	}

	if err := c.Check(&http.Response{StatusCode: http.StatusNoContent}); err != nil {
		t.Errorf("Check(204) = %v", err)
	}
}

// statusErr serves one response with status and body and returns Check's
// StatusError for it.
func statusErr(t *testing.T, status int, body string) *StatusError {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	defer srv.Close()
	c := newClient(t, srv.URL, time.Second)
	err := c.Check(get(t, c, c.URL("/"), nil))
	var se *StatusError
	if !errors.As(err, &se) {
		t.Fatalf("Check() = %v, want a StatusError", err)
	}
	return se
}

func TestCheckKeepsTokenOutOfBody(t *testing.T) {
	bodies := map[string]string{
		// Replacing the first copy shortens the text and pulls the second one,
		// which starts just past the cut, back inside it.
		"two tokens": strings.Repeat("x", 100) + testToken + strings.Repeat("y", statusBodyLimit+1-100-len(testToken)) + testToken + strings.Repeat("z", 100),
	}
	for at := statusBodyLimit - 12; at <= statusBodyLimit; at += 6 {
		bodies[fmt.Sprintf("crossing the cut at %d", at)] = strings.Repeat("x", at) + testToken + strings.Repeat("y", 100)
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			se := statusErr(t, http.StatusInternalServerError, body)
			if len(se.Body) > statusBodyLimit {
				t.Errorf("kept %d bytes, want at most %d", len(se.Body), statusBodyLimit)
			}
			for n := len(testToken); n >= 4; n-- {
				if strings.Contains(se.Body, testToken[:n]) {
					t.Fatalf("body keeps %d bytes of the token: ...%q", n, se.Body[max(0, len(se.Body)-60):])
				}
			}
		})
	}
}

func TestCheckBodyText(t *testing.T) {
	// A body that ends like the token starts is left alone when it was read
	// in full.
	if se := statusErr(t, http.StatusNotFound, "not found: "+testToken[:3]); se.Body != "not found: "+testToken[:3] {
		t.Errorf("short body = %q, want it unchanged", se.Body)
	}
	// Invalid UTF-8 inside the token must not hide it from scrubbing.
	body := testToken[:5] + "\xff" + testToken[5:] + strings.Repeat("x", statusBodyLimit)
	if se := statusErr(t, http.StatusInternalServerError, body); strings.Contains(se.Body, testToken) {
		t.Errorf("body keeps a token split by invalid UTF-8: %q", se.Body[:40])
	}
	// Non-JSON bodies are put on one line too.
	if se := statusErr(t, http.StatusBadGateway, "<html>\n  <body>bad\n  gateway</body>\n</html>\n"); se.Body != "<html> <body>bad gateway</body> </html>" {
		t.Errorf("HTML body = %q, want it on one line", se.Body)
	}
}

func TestTrimTokenStart(t *testing.T) {
	c := newClient(t, "https://host.example", time.Second)
	tests := map[string]string{
		"abc" + testToken[:7]: "abc",
		"abc" + testToken[:1]: "abc",
		"abc":                 "abc",
		"":                    "",
	}
	for in, want := range tests {
		if got := c.trimTokenStart(in); got != want {
			t.Errorf("trimTokenStart(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckCompactsLongJSON(t *testing.T) {
	body := "{\n" + strings.Repeat("    \"field\": [\n        \"This field is required.\"\n    ],\n", 40) + "    \"last\": 1\n}"
	se := statusErr(t, http.StatusBadRequest, body)
	if strings.Contains(se.Body, "\n") || !strings.HasPrefix(se.Body, `{"field":["This field is required."]`) {
		t.Errorf("body is not compacted: %q", se.Body)
	}
}

func TestCheckWithoutRequest(t *testing.T) {
	c := newClient(t, "https://host.example", time.Second)
	err := c.Check(&http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(strings.NewReader("down"))})
	var se *StatusError
	if !errors.As(err, &se) || err.Error() != "502 Bad Gateway: down" {
		t.Errorf("Check() = %v", err)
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
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, c.URL("/"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Do(req); err == nil {
		t.Fatal("Do() succeeded past the timeout")
	}
}
