package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The reasons an upload path is refused. They are fixed strings, so an
// upload error never carries the operating system's error text.
const (
	ReasonDisabled    = "uploads are disabled: set PAPERLESS_MCP_UPLOAD_DIRS"
	ReasonNotAbsolute = "must be an absolute path"
	ReasonOutside     = "is not inside PAPERLESS_MCP_UPLOAD_DIRS"
	ReasonInDownloads = "is inside the download directory, which is never an upload root"
	ReasonNotFound    = "not found"
	ReasonNotRegular  = "is not a regular file"
	ReasonUnreadable  = "can't be read"
)

// UploadError is why an upload path was refused; Reason is one of the
// Reason constants.
type UploadError struct{ Reason string }

func (e *UploadError) Error() string { return e.Reason }

// Uploads are the roots of PAPERLESS_MCP_UPLOAD_DIRS. Files are opened
// through an os.Root for each, so no symlink can lead out of the root the
// path resolved into, even one swapped in between checking and opening.
type Uploads struct {
	roots     []uploadRoot
	downloads string
}

type uploadRoot struct {
	dir  string
	root *os.Root
}

// Upload is an open file to upload. The caller closes it.
type Upload struct {
	*os.File
	// Name is the base name of the path the script gave.
	Name string
	Size int64
}

// OpenUploads opens dirs, which must be absolute and already resolved (as
// config.ExistingDir stores them). Files inside downloadDir, the download
// directory, are always refused. With no dirs, every upload is refused as
// disabled.
func OpenUploads(dirs []string, downloadDir string) (*Uploads, error) {
	u := &Uploads{downloads: downloadDir}
	for _, d := range dirs {
		r, err := os.OpenRoot(d)
		if err != nil {
			_ = u.Close()
			return nil, fmt.Errorf("opening the upload directory: %w", err)
		}
		u.roots = append(u.roots, uploadRoot{dir: d, root: r})
	}
	return u, nil
}

// Close closes the roots.
func (u *Uploads) Close() error {
	var errs []error
	for _, r := range u.roots {
		errs = append(errs, r.root.Close())
	}
	u.roots = nil
	return errors.Join(errs...)
}

// Open opens path for upload. The path must be absolute, and, with its
// symlinks resolved, name a regular file inside a root. A path inside a
// root by its text must stay in that root: a symlink from one root into
// another is refused. A path outside every root by its text, such as one
// through a symlinked directory, may resolve into any root. The resolved
// path is then opened through that root's os.Root, so a symlink swapped in
// after the check still can't lead out of it. Errors are *UploadError.
func (u *Uploads) Open(path string) (*Upload, error) {
	if u == nil || len(u.roots) == 0 {
		return nil, &UploadError{ReasonDisabled}
	}
	if !filepath.IsAbs(path) {
		return nil, &UploadError{ReasonNotAbsolute}
	}
	clean := filepath.Clean(path)
	named, _, isNamed := u.find(clean)
	real, err := filepath.EvalSymlinks(clean)
	if err != nil {
		if !isNamed {
			return nil, &UploadError{ReasonOutside}
		}
		return nil, &UploadError{reason(err)}
	}
	r, rel, ok := u.find(real)
	if !ok || (isNamed && r.dir != named.dir) {
		return nil, &UploadError{ReasonOutside}
	}
	if u.inDownloads(real) {
		return nil, &UploadError{ReasonInDownloads}
	}
	info, err := r.root.Stat(rel)
	if err != nil {
		return nil, &UploadError{reason(err)}
	}
	if !info.Mode().IsRegular() {
		return nil, &UploadError{ReasonNotRegular}
	}
	// openFlags keeps a FIFO swapped in after the Stat from blocking the open.
	f, err := r.root.OpenFile(rel, os.O_RDONLY|openFlags, 0)
	if err != nil {
		return nil, &UploadError{reason(err)}
	}
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		if err != nil {
			return nil, &UploadError{ReasonUnreadable}
		}
		return nil, &UploadError{ReasonNotRegular}
	}
	return &Upload{File: f, Name: filepath.Base(clean), Size: info.Size()}, nil
}

// find returns the root that path is inside, by its text, and path relative
// to it.
func (u *Uploads) find(path string) (uploadRoot, string, bool) {
	for _, r := range u.roots {
		if rel, ok := within(r.dir, path); ok {
			return r, rel, true
		}
	}
	return uploadRoot{}, "", false
}

// inDownloads reports whether path, with its symlinks resolved, is inside
// the download directory.
func (u *Uploads) inDownloads(path string) bool {
	if u.downloads == "" {
		return false
	}
	_, ok := within(u.downloads, path)
	return ok
}

// reason is the upload refusal for an error from os.Root.
func reason(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ReasonNotFound
	case strings.Contains(err.Error(), "escapes"):
		// os.Root's error for a path or symlink that leaves the root has no
		// exported sentinel.
		return ReasonOutside
	}
	return ReasonUnreadable
}

// within reports whether path is dir or inside it, by their text, and
// returns path relative to dir.
func within(dir, path string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}

// Overlap reports whether either directory is, or is inside, the other.
func Overlap(a, b string) bool {
	_, ab := within(a, b)
	_, ba := within(b, a)
	return ab || ba
}
