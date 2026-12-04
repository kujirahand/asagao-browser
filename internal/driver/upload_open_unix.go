//go:build !windows

package driver

import (
	"os"
	"syscall"
)

// openUploadFile opens path for reading without ever blocking:
// O_NONBLOCK makes opening a FIFO return at once instead of waiting
// for a writer, and it has no effect on reads from a regular file.
// The caller verifies with f.Stat that the opened file is regular,
// which closes the Stat-to-open swap race: whatever the path was
// replaced with, a non-regular file is rejected after the open
// instead of hanging it.
func openUploadFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
