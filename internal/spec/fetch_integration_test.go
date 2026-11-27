package spec

import (
	"bytes"
	"errors"
	"net/http"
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
			t.Errorf("Fetch() = %v, want a 401 StatusError", err)
		}
	})
}
