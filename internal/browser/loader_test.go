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
		assertPrivateDir(t, dir, fi)
	}

	// A directory an older version created with 0o755 is tightened
	// on the next load, not left public.
	loose := filepath.Join(root, "loose")
	if err := os.MkdirAll(filepath.Join(loose, "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(loose, "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(loose, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = NewLoaderAt(io.Discard, filepath.Join(loose, "cookies.json"), filepath.Join(loose, "cache"))
	// The cookie parent directory is tightened by the loader
	// itself (the cache directory inside it is also tightened by
	// the cache store, so it cannot isolate the loader's part).
	fi, err := os.Stat(loose)
	if err != nil {
		t.Fatal(err)
	}
	assertPrivateDir(t, loose, fi)
}

// assertPrivateDir checks the security property — owner rwx, no
// group/other access — rather than an exact mode, so a stricter
// umask cannot fail the test spuriously.
func assertPrivateDir(t *testing.T, dir string, fi os.FileInfo) {
	t.Helper()
	if perm := fi.Mode().Perm(); perm&0o077 != 0 || perm&0o700 != 0o700 {
		t.Errorf("%s mode = %v, want owner-only 0700", dir, perm)
	}
}
