package paperlesstest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/testcontainers/testcontainers-go"
)

// With Tika and Gotenberg, paperless consumes an email and archives it as
// a PDF, which the eval's merge tasks need.
func TestTika(t *testing.T) {
	if testing.Short() {
		t.Skip("paperlesstest: -short skips tests that start containers")
	}
	testcontainers.SkipIfProviderIsNotHealthy(t)
	in, err := Run(t.Context(), WithTika())
	if in != nil {
		t.Cleanup(func() { in.Close(context.Background()) })
	}
	if err != nil {
		t.Fatal(err)
	}
	eml := "From: Billing <billing@example.com>\r\nTo: alex@example.com\r\nSubject: Invoice 42\r\n" +
		"Date: Thu, 12 Jun 2025 09:30:00 +0000\r\nMessage-ID: <42@example.com>\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\nYour invoice 42 for EUR 10.00 is due on 1 July 2025.\r\n"
	id, err := in.Upload(t.Context(), "invoice-42.eml", "message/rfc822", []byte(eml), nil)
	if err != nil {
		t.Fatal(err)
	}
	req, err := in.NewRequest(t.Context(), http.MethodGet, fmt.Sprintf("/api/documents/%d/?fields=mime_type,content,archived_file_name", id), nil)
	if err != nil {
		t.Fatal(err)
	}
	status, out, err := do(req)
	if err != nil || status != http.StatusOK {
		t.Fatalf("GET document: %d %v %s", status, err, out)
	}
	var doc struct {
		MimeType         string  `json:"mime_type"`
		Content          string  `json:"content"`
		ArchivedFileName *string `json:"archived_file_name"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.MimeType != "message/rfc822" || doc.ArchivedFileName == nil {
		t.Errorf("document = %s", out)
	}
}
