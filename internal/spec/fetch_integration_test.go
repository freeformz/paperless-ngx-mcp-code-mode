package spec

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperless"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
)

// TestFetchFromPaperless runs Fetch against the real image.
func TestFetchFromPaperless(t *testing.T) {
	p := paperlesstest.Start(t)

	t.Run("fixture", func(t *testing.T) {
		s, err := Fetch(t.Context(), newClient(t, p.URL, p.Token))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(s.Raw, fixture(t)) {
			t.Errorf("%s serves a schema that differs from testdata/schema.json; run make schema-fixture", paperlesstest.Image)
		}
	})

	// The schema endpoint allows anonymous access, but DRF still rejects a
	// token it doesn't know, so Fetch also checks PAPERLESS_TOKEN.
	t.Run("wrong token", func(t *testing.T) {
		_, err := Fetch(t.Context(), newClient(t, p.URL, "not-a-real-token"))
		var se *paperless.StatusError
		if !errors.As(err, &se) || se.Status != http.StatusUnauthorized {
			t.Fatalf("Fetch() = %v, want a 401 StatusError", err)
		}
		if want := `(PAPERLESS_TOKEN was rejected): {"detail":"Invalid token."}`; !strings.HasSuffix(err.Error(), want) {
			t.Errorf("error = %q, want it to end with the hint and paperless's compacted body %q", err, want)
		}
	})

	// An API version the instance doesn't support gets 406, the answer an
	// older paperless-ngx gives to version=10.
	t.Run("unsupported version", func(t *testing.T) {
		c := newClient(t, p.URL, p.Token)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, c.URL(SchemaPath), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept", "application/json; version=999")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		err = c.Check(resp)
		var se *paperless.StatusError
		if !errors.As(err, &se) || se.Status != http.StatusNotAcceptable {
			t.Fatalf("Check() = %v, want a 406 StatusError", err)
		}
		if !strings.Contains(err.Error(), "doesn't support API version") {
			t.Errorf("error lacks the version hint: %v", err)
		}
	})
}
