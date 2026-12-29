// Package files holds the server's binary I/O on the local disk: where
// downloaded response bodies are written. See docs/PRD.md section 5.4.
package files

import (
	"context"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxNameBytes caps a downloaded file's name, the usual file system limit.
const maxNameBytes = 255

// Downloaded is what a call to a binary operation returns: its response body,
// written to a file. The TypeScript declaration is spec.DownloadedFile.
type Downloaded struct {
	// Path is where the file is, inside the download directory.
	Path        string `json:"path"`
	ContentType string `json:"contentType"`
	Bytes       int64  `json:"bytes"`
	// Filename is the file's name as paperless gave it, made safe, or a
	// name made from the call when paperless gave none.
	Filename string `json:"filename"`
}

// Downloads is the directory downloads are written to. Each download gets a
// folder of its own, so names never collide and nothing is overwritten.
type Downloads struct {
	dir  string
	temp bool
}

// OpenDownloads prepares dir, PAPERLESS_MCP_DOWNLOAD_DIR, creating it with
// mode 0700 if it doesn't exist. With dir empty it creates a temporary
// directory instead, which Close removes. The server never deletes anything
// from a directory the user chose.
func OpenDownloads(dir string) (*Downloads, error) {
	if dir == "" {
		tmp, err := os.MkdirTemp("", "paperless-ngx-mcp-code-mode-downloads-")
		if err != nil {
			return nil, fmt.Errorf("creating the download directory: %w", err)
		}
		resolved, err := filepath.EvalSymlinks(tmp)
		if err != nil {
			_ = os.RemoveAll(tmp)
			return nil, fmt.Errorf("the download directory: %w", err)
		}
		return &Downloads{dir: resolved, temp: true}, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("creating the download directory: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("the download directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("the download directory %s is not a directory", dir)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("the download directory: %w", err)
	}
	return &Downloads{dir: resolved}, nil
}

// Dir is the download directory, with its symlinks resolved.
func (d *Downloads) Dir() string { return d.dir }

// Close removes the directory if OpenDownloads created it as a temporary one,
// and does nothing otherwise.
func (d *Downloads) Close() error {
	if !d.temp {
		return nil
	}
	return os.RemoveAll(d.dir)
}

// Save writes r to a new folder in the directory, as a file called name
// (which must already be safe, see Filename), and returns its path and
// size. Reading r stops when ctx is done. If anything fails, Save removes
// what it wrote, so a path it returns always holds a whole file.
func (d *Downloads) Save(ctx context.Context, r io.Reader, name string) (path string, n int64, err error) {
	if name == "" || name != filepath.Base(name) || name == "." || name == ".." {
		return "", 0, fmt.Errorf("unsafe file name %q", name)
	}
	folder, err := os.MkdirTemp(d.dir, "")
	if err != nil {
		return "", 0, fmt.Errorf("creating a folder for the download: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(folder)
		}
	}()
	path = filepath.Join(folder, name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", 0, fmt.Errorf("creating the download: %w", err)
	}
	n, err = io.Copy(f, ctxReader{ctx, r})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", 0, err
	}
	return path, n, nil
}

// ctxReader stops reading once ctx is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// Filename is the safe name for a download: the filename in the response's
// Content-Disposition header (filename* first, decoded from UTF-8), reduced
// to a base name without control characters, path separators, characters
// Windows forbids or leading dots, and cut to 255 bytes keeping its
// extension. Without a usable name in the header, it is fallback plus an
// extension for contentType. Scrub removes secrets after MIME decoding but before truncation.
func Filename(contentDisposition, contentType, fallback string, scrub func(string) string) string {
	if _, params, err := mime.ParseMediaType(contentDisposition); err == nil {
		if name := sanitize(scrub(params["filename"])); name != "" {
			return name
		}
	}
	return sanitize(scrub(fallback + extension(contentType)))
}

// extensions are the extensions for the types paperless returns; other
// types use the first one mime knows.
var extensions = map[string]string{
	"application/pdf":  ".pdf",
	"application/zip":  ".zip",
	"application/json": ".json",
	"image/jpeg":       ".jpg",
	"image/png":        ".png",
	"image/webp":       ".webp",
	"image/gif":        ".gif",
	"image/tiff":       ".tiff",
	"text/plain":       ".txt",
	"text/csv":         ".csv",
}

func extension(contentType string) string {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	if ext, ok := extensions[mt]; ok {
		return ext
	}
	if exts, _ := mime.ExtensionsByType(mt); len(exts) > 0 {
		return exts[0]
	}
	return ""
}

func sanitize(name string) string {
	name = strings.Map(func(r rune) rune {
		switch {
		case r == utf8.RuneError, unicode.IsControl(r):
			return -1
		case strings.ContainsRune(`/\\:*?"<>|`, r):
			return '_'
		}
		return r
	}, name)
	name = strings.TrimLeft(strings.TrimSpace(name), ". ")
	name = strings.TrimRight(name, ". ")
	if len(name) <= maxNameBytes {
		return name
	}
	ext := filepath.Ext(name)
	if len(ext) > 16 {
		ext = ""
	}
	stem := name[:maxNameBytes-len(ext)]
	for !utf8.ValidString(stem) {
		stem = stem[:len(stem)-1]
	}
	return stem + ext
}
