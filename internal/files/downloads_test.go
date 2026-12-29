package files

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFilenameRedactionBeforeTruncation(t *testing.T) {
	scrub := func(s string) string { return strings.ReplaceAll(s, "secret", "[REDACTED]") }
	header := `attachment; filename*=utf-8''` + strings.Repeat("a", 248) + `sec%72et.pdf`
	got := Filename(header, "application/pdf", "unused", scrub)
	if strings.Contains(got, "sec") || len(got) > maxNameBytes || !strings.HasSuffix(got, ".pdf") {
		t.Errorf("expected a redacted filename before truncation, got %q", got)
	}
}

func TestFilename(t *testing.T) {
	long := strings.Repeat("é", 200) + ".pdf"
	for _, tc := range []struct{ name, cd, ct, fallback, want string }{
		{"plain", `attachment; filename="0000042.pdf"`, "application/pdf", "x", "0000042.pdf"},
		{"filename* wins", `inline; filename="Cafe.pdf"; filename*=utf-8''Caf%C3%A9.pdf`, "application/pdf", "x", "Café.pdf"},
		{"unquoted", "attachment; filename=documents.zip", "application/zip", "x", "documents.zip"},
		{"path parts", `attachment; filename*=utf-8''..%2F..%2Fetc%2Fpasswd`, "", "x", "_.._etc_passwd"},
		{"backslashes and reserved", `attachment; filename="a\\b:c*?.pdf"`, "", "x", "a_b_c__.pdf"},
		{"control characters", "attachment; filename*=utf-8''a%0Ab%00c.txt", "", "x", "abc.txt"},
		{"leading dots", `attachment; filename=".hidden"`, "", "x", "hidden"},
		{"only dots", `attachment; filename=".."`, "image/webp", "documents_thumb_retrieve-42", "documents_thumb_retrieve-42.webp"},
		{"no header", "", "image/webp", "documents_thumb_retrieve-42", "documents_thumb_retrieve-42.webp"},
		{"no header, type with params", "", "text/plain; charset=utf-8", "op-1", "op-1.txt"},
		{"no header, unknown type", "", "application/x-nothing-knows-this", "op-1", "op-1"},
		{"bad header", "attachment; filename=", "application/pdf", "op-1", "op-1.pdf"},
		{"too long", `attachment; filename*=utf-8''` + strings.Repeat("%C3%A9", 200) + ".pdf", "", "x", long[:250] + ".pdf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Filename(tc.cd, tc.ct, tc.fallback, func(s string) string { return s })
			if got != tc.want {
				t.Errorf("Filename() = %q, want %q", got, tc.want)
			}
			if len(got) > maxNameBytes {
				t.Errorf("len = %d", len(got))
			}
		})
	}
}

func TestOpenDownloadsTemporary(t *testing.T) {
	d, err := OpenDownloads("")
	if err != nil {
		t.Fatal(err)
	}
	path, _, err := d.Save(t.Context(), strings.NewReader("x"), "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(path, d.Dir()+string(filepath.Separator)) {
		t.Errorf("path %s is outside %s", path, d.Dir())
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(d.Dir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the temporary directory survived Close: %v", err)
	}
}

func TestOpenDownloadsConfigured(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "downloads")
	d, err := OpenDownloads(dir)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Errorf("mode = %v, want 0700", info.Mode().Perm())
	}
	path, _, err := d.Save(t.Context(), strings.NewReader("x"), "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("Close removed a download from a configured directory: %v", err)
	}
}

func TestOpenDownloadsRejectsAFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDownloads(f); err == nil {
		t.Error("OpenDownloads accepted a file")
	}
}

func TestSave(t *testing.T) {
	d, err := OpenDownloads(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p1, n, err := d.Save(t.Context(), strings.NewReader("hello"), "same.txt")
	if err != nil {
		t.Fatal(err)
	}
	p2, _, err := d.Save(t.Context(), strings.NewReader("world"), "same.txt")
	if err != nil {
		t.Fatal(err)
	}
	if p1 == p2 || filepath.Base(p1) != "same.txt" || filepath.Base(p2) != "same.txt" {
		t.Errorf("paths %s and %s", p1, p2)
	}
	if n != 5 {
		t.Errorf("n = %d, want 5", n)
	}
	got, err := os.ReadFile(p1)
	if err != nil || string(got) != "hello" {
		t.Errorf("first file = %q, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		for _, p := range []string{p1, filepath.Dir(p1)} {
			info, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			want := os.FileMode(0o600)
			if info.IsDir() {
				want = 0o700
			}
			if info.Mode().Perm() != want {
				t.Errorf("%s: mode %v, want %v", p, info.Mode().Perm(), want)
			}
		}
	}
	for _, bad := range []string{"", ".", "..", "a/b", "../x"} {
		if _, _, err := d.Save(t.Context(), strings.NewReader(""), bad); err == nil {
			t.Errorf("Save accepted the name %q", bad)
		}
	}
}

// failing returns some bytes, then an error.
type failing struct{ sent bool }

func (f *failing) Read(p []byte) (int, error) {
	if !f.sent {
		f.sent = true
		return copy(p, "partial"), nil
	}
	return 0, errors.New("connection reset")
}

func TestSaveRemovesPartialFiles(t *testing.T) {
	dir := t.TempDir()
	d, err := OpenDownloads(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.Save(t.Context(), &failing{}, "a.pdf"); err == nil {
		t.Error("Save succeeded on a failing reader")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := d.Save(ctx, strings.NewReader("x"), "b.pdf"); !errors.Is(err, context.Canceled) {
		t.Errorf("Save with a done context: %v", err)
	}
	pr, pw := io.Pipe()
	defer pr.Close()
	ctx, cancel = context.WithCancel(t.Context())
	go func() {
		_, _ = pw.Write([]byte("partial"))
		cancel()
		_, _ = pw.Write([]byte("more"))
		_ = pw.Close()
	}()
	if _, _, err := d.Save(ctx, pr, "c.pdf"); err == nil {
		t.Error("Save succeeded after its context was cancelled")
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
