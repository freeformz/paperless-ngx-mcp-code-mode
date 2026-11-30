package spec

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/config"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperless"
)

func newClient(t *testing.T, base, token string) *paperless.Client {
	t.Helper()
	var u config.BaseURL
	if err := u.UnmarshalText([]byte(base)); err != nil {
		t.Fatal(err)
	}
	var tok config.Token
	if err := tok.UnmarshalText([]byte(token)); err != nil {
		t.Fatal(err)
	}
	return paperless.New(u, tok, 5*time.Second)
}

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testdata/schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func serve(t *testing.T, status int, contentType string, body []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/schema/" || r.URL.Query().Get("format") != "json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetch(t *testing.T) {
	raw := fixture(t)
	srv := serve(t, http.StatusOK, "application/json", raw)
	s, err := Fetch(t.Context(), newClient(t, srv.URL, "tok"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if s.SHA256 != hex.EncodeToString(sum[:]) || string(s.Raw) != string(raw) {
		t.Error("Fetch() did not return the served bytes and their hash")
	}
	if s.OpenAPI != "3.0.3" || s.InfoVersion != "6.0.0 (10)" {
		t.Errorf("Fetch() = openapi %q, info.version %q", s.OpenAPI, s.InfoVersion)
	}
}

func TestFetchAcceptsOpenAPIMediaType(t *testing.T) {
	srv := serve(t, http.StatusOK, "application/vnd.oai.openapi+json", fixture(t))
	if _, err := Fetch(t.Context(), newClient(t, srv.URL, "tok")); err != nil {
		t.Fatal(err)
	}
}

func TestFetchUnderSubPath(t *testing.T) {
	raw := fixture(t)
	srv := httptest.NewServer(http.StripPrefix("/paperless", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/schema/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(raw)
	})))
	defer srv.Close()
	if _, err := Fetch(t.Context(), newClient(t, srv.URL+"/paperless/", "tok")); err != nil {
		t.Fatal(err)
	}
}

func TestFetchRejects(t *testing.T) {
	ok := `{"openapi":"3.0.3","info":{"version":"6.0.0 (10)"},"paths":{}}`
	tests := []struct {
		name        string
		status      int
		contentType string
		body        string
		want        string
	}{
		{"server error", http.StatusBadGateway, "text/html", "<html>bad gateway</html>", "502 Bad Gateway"},
		{"html", http.StatusOK, "text/html; charset=utf-8", "<html>login</html>", "not JSON"},
		{"invalid json", http.StatusOK, "application/json", "{", "not valid JSON"},
		{"swagger 2", http.StatusOK, "application/json", `{"swagger":"2.0","paths":{}}`, "not an OpenAPI 3 document"},
		{"no paths", http.StatusOK, "application/json", `{"openapi":"3.0.3","info":{"version":"6.0.0 (10)"}}`, "no paths object"},
		{"paths not an object", http.StatusOK, "application/json", `{"openapi":"3.0.3","info":{"version":"6.0.0 (10)"},"paths":[]}`, "no paths object"},
		{"wrong api version", http.StatusOK, "application/json", strings.Replace(ok, "(10)", "(9)", 1), `API "6.0.0 (9)", want version 10`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := serve(t, tt.status, tt.contentType, []byte(tt.body))
			_, err := Fetch(t.Context(), newClient(t, srv.URL, "tok"))
			if err == nil {
				t.Fatal("Fetch() succeeded")
			}
			msg := err.Error()
			url := srv.URL + SchemaPath
			prefix := "fetching schema from " + url + ": "
			if tt.status != http.StatusOK {
				prefix = "fetching schema: GET " + url + ": "
			}
			if !strings.HasPrefix(msg, prefix) || strings.Count(msg, url) != 1 || !strings.Contains(msg, tt.want) {
				t.Errorf("Fetch() error = %q, want prefix %q, the URL once, and %q", msg, prefix, tt.want)
			}
		})
	}

	t.Run("a StatusError stays matchable", func(t *testing.T) {
		srv := serve(t, http.StatusBadGateway, "text/plain", nil)
		_, err := Fetch(t.Context(), newClient(t, srv.URL, "tok"))
		var se *paperless.StatusError
		if !errors.As(err, &se) || se.Status != http.StatusBadGateway {
			t.Errorf("Fetch() = %v, want a 502 StatusError", err)
		}
	})

	t.Run("too large", func(t *testing.T) {
		big := make([]byte, maxSchemaBytes+1)
		srv := serve(t, http.StatusOK, "application/json", big)
		_, err := Fetch(t.Context(), newClient(t, srv.URL, "tok"))
		if err == nil || !strings.Contains(err.Error(), "larger than") {
			t.Errorf("Fetch() = %v, want a size error", err)
		}
	})
}
