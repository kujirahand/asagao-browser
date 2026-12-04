package driver

import (
	"os"
	"path/filepath"
	"testing"
)

// readUploadFile is the file-input read path (Issue #330): only
// regular files, and only up to maxUploadFileSize bytes, so a FIFO,
// a device or a huge file cannot hang or exhaust memory.
func TestReadUploadFile(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(good, []byte("file-contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := readUploadFile(good)
	if err != nil || string(data) != "file-contents" {
		t.Fatalf("readUploadFile(regular) = (%q, %v)", data, err)
	}
	if _, err := readUploadFile(filepath.Join(dir, "missing.txt")); err == nil {
		t.Error("readUploadFile(missing) succeeded, want an error")
	}
	if _, err := readUploadFile(dir); err == nil {
		t.Error("readUploadFile(directory) succeeded, want an error")
	}
	// /dev/null is a character device, not a regular file.
	if _, err := os.Stat("/dev/null"); err == nil {
		if _, err := readUploadFile("/dev/null"); err == nil {
			t.Error("readUploadFile(/dev/null) succeeded, want an error")
		}
	}
}

func TestReadUploadFileSizeLimit(t *testing.T) {
	saved := maxUploadFileSize
	maxUploadFileSize = 16
	defer func() { maxUploadFileSize = saved }()

	dir := t.TempDir()
	atCap := filepath.Join(dir, "at.txt")
	if err := os.WriteFile(atCap, []byte("0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := readUploadFile(atCap); err != nil || len(data) != 16 {
		t.Fatalf("readUploadFile(at the cap) = (%d bytes, %v), want 16 bytes and no error", len(data), err)
	}
	over := filepath.Join(dir, "over.txt")
	if err := os.WriteFile(over, []byte("0123456789abcdefg"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readUploadFile(over); err == nil {
		t.Error("readUploadFile(one byte over the cap) succeeded, want an error")
	}
}
