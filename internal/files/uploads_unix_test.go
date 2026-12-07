//go:build unix

package files

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
)

func TestUploadsOpenFIFO(t *testing.T) {
	a := resolved(t)
	if err := syscall.Mkfifo(filepath.Join(a, "fifo"), 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	u, err := OpenUploads([]string{a}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	var ue *UploadError
	if _, err := u.Open(filepath.Join(a, "fifo")); !errors.As(err, &ue) || ue.Reason != ReasonNotRegular {
		t.Errorf("Open(fifo) = %v", err)
	}
}
