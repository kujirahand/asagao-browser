//go:build windows

package driver

import "os"

// openUploadFile opens path for reading. Windows has no
// blocking-open FIFO semantics for ordinary file paths, so a plain
// open is enough; the caller still verifies with f.Stat that the
// opened file is regular.
func openUploadFile(path string) (*os.File, error) {
	return os.Open(path)
}
