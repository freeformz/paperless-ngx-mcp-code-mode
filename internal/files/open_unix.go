//go:build unix

package files

import "syscall"

// openFlags opens without blocking, so opening a FIFO can't hang. Reads of
// a regular file ignore it.
const openFlags = syscall.O_NONBLOCK
