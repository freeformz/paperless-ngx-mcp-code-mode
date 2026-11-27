package paperlesstest_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"testing"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
)

func TestInstance(t *testing.T) {
	p := paperlesstest.Start(t)

	get := func(t *testing.T, path string) []byte {
		t.Helper()
		req, err := p.NewRequest(t.Context(), http.MethodGet, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %s: %s", path, resp.Status, body)
		}
		return body
	}

	// The recorded fixture must be exactly what the pinned image serves.
	t.Run("schema matches fixture", func(t *testing.T) {
		want, err := os.ReadFile("../../testdata/schema.json")
		if err != nil {
			t.Fatal(err)
		}
		got := get(t, "/api/schema/?format=json")
		if !bytes.Equal(got, want) {
			t.Errorf("%s serves a schema (%d bytes) that differs from testdata/schema.json (%d bytes); run make schema-fixture",
				paperlesstest.Image(), len(got), len(want))
		}
	})

	t.Run("token authenticates", func(t *testing.T) {
		var page struct {
			Count *int `json:"count"`
		}
		if err := json.Unmarshal(get(t, "/api/documents/"), &page); err != nil {
			t.Fatal(err)
		}
		if page.Count == nil || *page.Count != 0 {
			t.Errorf("fresh instance: documents count = %v, want 0", page.Count)
		}
	})
}
