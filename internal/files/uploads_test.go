package files

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// resolved is t.TempDir() with its symlinks resolved, as config stores
// upload roots (on macOS the temp dir is under the /var symlink).
func resolved(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks: %v", err)
	}
}

func TestUploadsOpen(t *testing.T) {
	a, b, outside, downloads := resolved(t), resolved(t), resolved(t), ""
	downloads = filepath.Join(a, "downloads")
	writeFile(t, filepath.Join(a, "doc.pdf"), "pdf")
	writeFile(t, filepath.Join(a, "sub", "nested.txt"), "nested")
	writeFile(t, filepath.Join(b, "other.txt"), "other")
	writeFile(t, filepath.Join(outside, "secret.txt"), "secret")
	writeFile(t, filepath.Join(downloads, "x", "got.pdf"), "downloaded")
	symlink(t, filepath.Join(a, "doc.pdf"), filepath.Join(a, "link-in.pdf"))
	symlink(t, filepath.Join(outside, "secret.txt"), filepath.Join(a, "link-out.txt"))
	symlink(t, filepath.Join(b, "other.txt"), filepath.Join(a, "link-cross.txt"))
	symlink(t, filepath.Join(downloads, "x", "got.pdf"), filepath.Join(a, "link-download.pdf"))
	// A directory outside the roots that leads into one.
	symlink(t, a, filepath.Join(outside, "to-a"))

	u, err := OpenUploads([]string{a, b}, downloads)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = u.Close() })

	for _, tc := range []struct {
		name, path, want, text string
	}{
		{"file", filepath.Join(a, "doc.pdf"), "", "pdf"},
		{"nested", filepath.Join(a, "sub", "nested.txt"), "", "nested"},
		{"second root", filepath.Join(b, "other.txt"), "", "other"},
		{"dot-dot inside", filepath.Join(a, "sub", "..", "doc.pdf"), "", "pdf"},
		{"symlink inside the root", filepath.Join(a, "link-in.pdf"), "", "pdf"},
		{"through a symlinked directory", filepath.Join(outside, "to-a", "doc.pdf"), "", "pdf"},
		{"relative", "doc.pdf", ReasonNotAbsolute, ""},
		{"outside", filepath.Join(outside, "secret.txt"), ReasonOutside, ""},
		{"dot-dot out", filepath.Join(a, "..", filepath.Base(outside), "secret.txt"), ReasonOutside, ""},
		{"symlink out of the root", filepath.Join(a, "link-out.txt"), ReasonOutside, ""},
		{"symlink into another root", filepath.Join(a, "link-cross.txt"), ReasonOutside, ""},
		{"missing", filepath.Join(a, "nope.pdf"), ReasonNotFound, ""},
		{"directory", filepath.Join(a, "sub"), ReasonNotRegular, ""},
		{"the root itself", a, ReasonNotRegular, ""},
		{"in the download directory", filepath.Join(downloads, "x", "got.pdf"), ReasonInDownloads, ""},
		{"symlink into the download directory", filepath.Join(a, "link-download.pdf"), ReasonInDownloads, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := u.Open(tc.path)
			if tc.want != "" {
				var ue *UploadError
				if !errors.As(err, &ue) || ue.Reason != tc.want {
					t.Errorf("Open(%s) = %v, want %q", tc.path, err, tc.want)
				}
				if f != nil {
					_ = f.Close()
				}
				return
			}
			if err != nil {
				t.Fatalf("Open(%s): %v", tc.path, err)
			}
			defer f.Close()
			got, err := io.ReadAll(f)
			if err != nil || string(got) != tc.text || f.Size != int64(len(tc.text)) {
				t.Errorf("read %q (size %d), %v; want %q", got, f.Size, err, tc.text)
			}
			if f.Name != filepath.Base(tc.path) {
				t.Errorf("Name = %q", f.Name)
			}
		})
	}
}

func TestUploadsDisabled(t *testing.T) {
	for _, u := range []*Uploads{nil, {}} {
		var ue *UploadError
		if _, err := u.Open("/x"); !errors.As(err, &ue) || ue.Reason != ReasonDisabled {
			t.Errorf("Open = %v, want disabled", err)
		}
	}
}

func TestOverlap(t *testing.T) {
	sep := string(filepath.Separator)
	root := filepath.VolumeName(os.TempDir()) + sep
	p := func(parts ...string) string { return root + filepath.Join(parts...) }
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{p("a"), p("a"), true},
		{p("a"), p("a", "b"), true},
		{p("a", "b"), p("a"), true},
		{p("a"), p("ab"), false},
		{p("a", "b"), p("a", "c"), false},
	} {
		if got := Overlap(tc.a, tc.b); got != tc.want {
			t.Errorf("Overlap(%s, %s) = %v", tc.a, tc.b, got)
		}
	}
}
