//go:build !windows

package driver

import (
	"os"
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

// The Stat-to-open swap race: the pre-open check sees a regular
// file, but by the time the path is opened it has been replaced
// with a FIFO. The non-blocking open returns at once and the
// post-open Stat must reject it — without either, the open or the
// read would block (Issue #330).
func TestReadUploadFileSwappedToFIFO(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "swapped")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("cannot create a FIFO here: %v", err)
	}
	regular := filepath.Join(dir, "regular.txt")
	if err := os.WriteFile(regular, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	regInfo, err := os.Stat(regular)
	if err != nil {
		t.Fatal(err)
	}
	saved := statUploadFile
	statUploadFile = func(name string) (os.FileInfo, error) {
		if name == fifo {
			return regInfo, nil // lie: the swap happened after this
		}
		return saved(name)
	}
	defer func() { statUploadFile = saved }()

	if _, err := readUploadFile(fifo); err == nil {
		t.Error("readUploadFile(swapped-to-FIFO) succeeded, want an error")
	}
}
