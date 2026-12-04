//go:build !windows

package driver

import (
	"path/filepath"
	"syscall"
	"testing"
)

// A FIFO must be refused by the pre-open Stat check in
// readUploadFile: opening it for reading would block until a writer
// appears (Issue #330).
func TestReadUploadFileFIFO(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("cannot create a FIFO here: %v", err)
	}
	if _, err := readUploadFile(fifo); err == nil {
		t.Error("readUploadFile(FIFO) succeeded, want an error")
	}
}
