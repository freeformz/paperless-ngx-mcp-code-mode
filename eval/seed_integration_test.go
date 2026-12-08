package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
)

// The seed loads into the pinned paperless-ngx, and the facts the tasks rely
// on (seed.yaml's header) hold there.
func TestSeedApplies(t *testing.T) {
	in := paperlesstest.Start(t)
	s, err := LoadSeed("seed")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	count := func(path string) int64 {
		t.Helper()
		b, err := send(t.Context(), in, http.MethodGet, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		v, err := decodeJSON(b)
		if err != nil {
			t.Fatal(err)
		}
		n, _ := v.(map[string]any)["count"].(int64)
		return n
	}
	for path, want := range map[string]int64{
		"/api/documents/?fields=id": int64(len(s.Documents)) - 1, // one is in the trash
		"/api/documents/?fields=id&tags__name__iexact=invoice&created__year=2025":               11,
		"/api/documents/?fields=id&tags__name__iexact=paid":                                     3,
		"/api/documents/?fields=id&custom_field_query=%5B%22Amount%22%2C%22exists%22%2Ctrue%5D": 19,
		"/api/trash/": 1,
		"/api/documents/?fields=id&document_type__name__iexact=Invoice&is_tagged=0&created__year=2025": 2,
	} {
		if got := count(path); got != want {
			t.Errorf("GET %s: count = %d, want %d", path, got, want)
		}
	}

	// The lease's original comes back byte for byte, as download-lease's
	// check expects.
	b, err := send(t.Context(), in, http.MethodGet, "/api/documents/?fields=id&title__iexact=Lease+agreement+1+Example+Way", nil)
	if err != nil {
		t.Fatal(err)
	}
	v, err := decodeJSON(b)
	if err != nil {
		t.Fatal(err)
	}
	results, _ := v.(map[string]any)["results"].([]any)
	if len(results) != 1 {
		t.Fatalf("lease: %s", b)
	}
	id := results[0].(map[string]any)["id"].(int64)
	req, err := in.NewRequest(t.Context(), http.MethodGet, fmt.Sprintf("/api/documents/%d/download/?original=true", id), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	h := sha256.New()
	if _, err := io.Copy(h, resp.Body); err != nil {
		t.Fatal(err)
	}
	files, err := s.Files()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := hex.EncodeToString(h.Sum(nil)), files["lease-agreement.pdf"].(map[string]any)["sha256"]; got != want {
		t.Errorf("lease original sha256 = %s, want %s", got, want)
	}
}
