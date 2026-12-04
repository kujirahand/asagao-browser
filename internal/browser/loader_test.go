package browser

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The cookie store's parent directory and the HTTP cache directory
// hold browsing state, so NewLoaderAt creates them with 0o700
// permissions (Issue #330). Before the fix they were created with
// 0o755, and the stores' own later 0o700 MkdirAll could not tighten
// a directory that already existed.
func TestNewLoaderAtDirPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission bits are not meaningful on Windows")
	}
	root := t.TempDir()
	cookiePath := filepath.Join(root, "profile", "cookies.json")
	cacheDir := filepath.Join(root, "profile", "cache")
	_ = NewLoaderAt(io.Discard, cookiePath, cacheDir)
	for _, dir := range []string{filepath.Dir(cookiePath), cacheDir} {
		fi, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if perm := fi.Mode().Perm(); perm != 0o700 {
			t.Errorf("%s mode = %v, want 0700", dir, perm)
		}
	}
}
