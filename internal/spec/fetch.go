// Package spec loads the Paperless-ngx OpenAPI schema and turns it into the
// operation model, TypeScript declarations and search index the tools use.
// See docs/PRD.md section 5.1.
package spec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	neturl "net/url"
	"strings"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperless"
)

// SchemaPath is where Paperless-ngx serves its schema, relative to
// PAPERLESS_URL.
const SchemaPath = "/api/schema/?format=json"

// maxSchemaBytes bounds the schema download. 3.5.1's is about 700KB.
const maxSchemaBytes = 64 << 20

// Document is a fetched schema document, as served.
type Document struct {
	// Raw is the response body, byte for byte.
	Raw []byte
	// SHA256 is the hex SHA-256 of Raw, the content part of the cache key.
	SHA256 string
	// OpenAPI is the document's openapi field, such as "3.0.3".
	OpenAPI string
	// InfoVersion is info.version, such as "6.0.0 (10)".
	InfoVersion string
}

// Fetch downloads the schema at the client's pinned API version and checks
// that it is an OpenAPI 3 document for that version. Every error says what
// was fetched from where.
func Fetch(ctx context.Context, c *paperless.Client) (*Document, error) {
	url := c.URL(SchemaPath)
	s, err := fetch(ctx, c, url)
	var se *paperless.StatusError
	var ue *neturl.Error
	switch {
	case err == nil:
		return s, nil
	case errors.As(err, &se), errors.As(err, &ue):
		// These already name the request.
		return nil, fmt.Errorf("fetching schema: %w", err)
	default:
		return nil, fmt.Errorf("fetching schema from %s: %w", url, err)
	}
}

func fetch(ctx context.Context, c *paperless.Client, url string) (*Document, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if err := c.Check(resp); err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// drf-spectacular serves the schema as application/json for our Accept
	// header, and as application/vnd.oai.openapi+json for others.
	if mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); mt != "application/json" && !strings.HasSuffix(mt, "+json") {
		return nil, fmt.Errorf("response is %q, not JSON", resp.Header.Get("Content-Type"))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSchemaBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}
	if len(raw) > maxSchemaBytes {
		return nil, fmt.Errorf("schema is larger than %d bytes", maxSchemaBytes)
	}

	var doc struct {
		OpenAPI string          `json:"openapi"`
		Paths   json.RawMessage `json:"paths"`
		Info    struct {
			Version string `json:"version"`
		} `json:"info"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("schema is not valid JSON: %w", err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.") {
		return nil, fmt.Errorf("not an OpenAPI 3 document (openapi is %q)", doc.OpenAPI)
	}
	if p := strings.TrimSpace(string(doc.Paths)); !strings.HasPrefix(p, "{") {
		return nil, fmt.Errorf("schema has no paths object")
	}
	// drf-spectacular appends the requested API version to info.version.
	if want := "(" + paperless.APIVersion + ")"; !strings.HasSuffix(doc.Info.Version, want) {
		return nil, fmt.Errorf("schema is for API %q, want version %s", doc.Info.Version, paperless.APIVersion)
	}

	sum := sha256.Sum256(raw)
	return &Document{
		Raw:         raw,
		SHA256:      hex.EncodeToString(sum[:]),
		OpenAPI:     doc.OpenAPI,
		InfoVersion: doc.Info.Version,
	}, nil
}
