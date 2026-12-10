package fontfetch

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
)

const (
	fontName    = "test.ttf"
	licenseName = "LICENSE.txt"
)

var licenseData = []byte("dummy license text\n")

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

type zentry struct {
	name string
	data []byte
	mode os.FileMode
}

func makeZip(t *testing.T, entries []zentry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			hdr.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(e.data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func stdZip(t *testing.T) []byte {
	return makeZip(t, []zentry{
		{name: fontName, data: goregular.TTF},
		{name: licenseName, data: licenseData},
	})
}

func zipPkg(url string, body []byte) fontdefaults.Package {
	return fontdefaults.Package{
		LicenseFile: licenseName,
		Download: &fontdefaults.Download{
			URL:    url,
			SHA256: sum(body),
			Size:   int64(len(body)),
			Format: "zip",
			Files: map[string]fontdefaults.File{
				fontName:    {SHA256: sum(goregular.TTF)},
				licenseName: {SHA256: sum(licenseData)},
			},
		},
	}
}

func serve(t *testing.T, h http.HandlerFunc) *httptest.Server {
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func serveBytes(t *testing.T, body []byte) *httptest.Server {
	return serve(t, func(w http.ResponseWriter, r *http.Request) { w.Write(body) })
}

var t0 = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

func newFetcher(t *testing.T, srv *httptest.Server) *Fetcher {
	return &Fetcher{
		Root:   filepath.Join(t.TempDir(), "fonts"),
		Client: srv.Client(),
		Now:    func() time.Time { return t0 },
	}
}

func noTemp(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tmpPrefix) {
			t.Errorf("temp leftover %q", e.Name())
		}
	}
}

func readStateFile(t *testing.T, root string) stateFile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, stateName))
	if err != nil {
		t.Fatal(err)
	}
	var s stateFile
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFetchZipHappyPath(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL+"/pkg.zip", body)

	if err := f.Fetch(context.Background(), "pkg", pkg); err != nil {
		t.Fatal(err)
	}
	dir, ok := f.InstalledDir("pkg", pkg)
	if !ok {
		t.Fatal("not installed")
	}
	for _, name := range []string{fontName, licenseName} {
		fi, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("%s perm = %v", name, fi.Mode().Perm())
		}
	}
	if fi, err := os.Stat(f.Root); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("root perm: %v %v", fi, err)
	}
	st := readStateFile(t, f.Root).Packages["pkg"]
	if st.SHA256 != pkg.Download.SHA256 || st.LastError != "" || st.Integrity || st.LastAttempt == "" {
		t.Errorf("state = %+v", st)
	}
	if fi, _ := os.Stat(filepath.Join(f.Root, stateName)); fi.Mode().Perm() != 0o600 {
		t.Errorf("state perm = %v", fi.Mode().Perm())
	}
	noTemp(t, f.Root)
	if _, err := os.Stat(filepath.Join(f.Root, lockName)); !os.IsNotExist(err) {
		t.Error("lock not released")
	}
	// Second fetch is a no-op success.
	if err := f.Fetch(context.Background(), "pkg", pkg); err != nil {
		t.Fatal(err)
	}
	tbl := &fontdefaults.Table{Packages: map[string]fontdefaults.Package{"pkg": pkg, "other": zipPkg("https://x/y.zip", body)}}
	if dirs := f.InstalledDirs(tbl); len(dirs) != 1 || dirs[0] != dir {
		t.Errorf("InstalledDirs = %v", dirs)
	}
}

func TestFetchHashMismatch(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	pkg.Download.SHA256 = sum([]byte("other"))

	err := f.Fetch(context.Background(), "pkg", pkg)
	if !errors.Is(err, ErrIntegrity) {
		t.Fatalf("err = %v", err)
	}
	if _, ok := f.InstalledDir("pkg", pkg); ok {
		t.Error("installed")
	}
	if _, err := os.Stat(filepath.Join(f.Root, "pkg")); !os.IsNotExist(err) {
		t.Error("package dir exists")
	}
	noTemp(t, f.Root)
	if f.ShouldFetch("pkg", pkg, t0.Add(48*time.Hour)) {
		t.Error("ShouldFetch true for same hash after integrity failure")
	}
	pkg2 := zipPkg(srv.URL, body) // a new release: different hash
	if !f.ShouldFetch("pkg", pkg2, t0.Add(time.Minute)) {
		t.Error("ShouldFetch false after hash change")
	}
}

func TestFetchSizeExceeded(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	pkg.Download.Size = int64(len(body)) - 10

	if err := f.Fetch(context.Background(), "pkg", pkg); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("err = %v", err)
	}
	noTemp(t, f.Root)
	if _, ok := f.InstalledDir("pkg", pkg); ok {
		t.Error("installed")
	}
}

func TestFetchSizeExceededChunked(t *testing.T) {
	body := stdZip(t)
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush() // forces chunked, no Content-Length
		w.Write(body)
	})
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	pkg.Download.Size = int64(len(body)) - 10
	if err := f.Fetch(context.Background(), "pkg", pkg); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("err = %v", err)
	}
	noTemp(t, f.Root)
}

func TestFetchZipSlipAndSymlink(t *testing.T) {
	body := makeZip(t, []zentry{
		{name: "../evil.ttf", data: []byte("evil")},
		{name: "/abs/evil2.ttf", data: []byte("evil")},
		{name: "evil-link", data: []byte("/etc/passwd"), mode: os.ModeSymlink | 0o777},
		{name: fontName, data: []byte("/etc/passwd"), mode: os.ModeSymlink | 0o777},
		{name: "somedir/", data: nil, mode: os.ModeDir | 0o755},
		{name: "nested/dir/" + fontName, data: goregular.TTF},
		{name: licenseName, data: licenseData},
	})
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)

	if err := f.Fetch(context.Background(), "pkg", pkg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(f.Root, "pkg")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
		fi, err := os.Lstat(filepath.Join(dir, e.Name()))
		if err != nil || !fi.Mode().IsRegular() {
			t.Errorf("%s is not a regular file: %v %v", e.Name(), fi, err)
		}
	}
	if len(names) != 2 {
		t.Errorf("entries = %v", names)
	}
	for _, p := range []string{
		filepath.Join(f.Root, "evil.ttf"),
		filepath.Join(filepath.Dir(f.Root), "evil.ttf"),
		filepath.Join(dir, "evil-link"),
		filepath.Join(dir, "evil2.ttf"),
	} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("%s should not exist (%v)", p, err)
		}
	}
	if _, ok := f.InstalledDir("pkg", pkg); !ok {
		t.Error("not verified")
	}
}

func TestFetchZipMissingFile(t *testing.T) {
	body := makeZip(t, []zentry{{name: fontName, data: goregular.TTF}})
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	if err := f.Fetch(context.Background(), "pkg", pkg); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("err = %v", err)
	}
	noTemp(t, f.Root)
}

func TestFetchRedirects(t *testing.T) {
	body := stdZip(t)
	t.Run("to http", func(t *testing.T) {
		srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://127.0.0.1:1/pkg.zip", http.StatusFound)
		})
		f := newFetcher(t, srv)
		err := f.Fetch(context.Background(), "pkg", zipPkg(srv.URL, body))
		if !errors.Is(err, ErrIntegrity) {
			t.Fatalf("err = %v", err)
		}
		noTemp(t, f.Root)
	})
	t.Run("too many", func(t *testing.T) {
		srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/next"+r.URL.Path, http.StatusFound)
		})
		f := newFetcher(t, srv)
		err := f.Fetch(context.Background(), "pkg", zipPkg(srv.URL, body))
		if !errors.Is(err, ErrIntegrity) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("five ok", func(t *testing.T) {
		var srv *httptest.Server
		srv = serve(t, func(w http.ResponseWriter, r *http.Request) {
			n := 0
			fmt.Sscanf(r.URL.Path, "/r%d", &n)
			if n < 5 {
				http.Redirect(w, r, fmt.Sprintf("/r%d", n+1), http.StatusFound)
				return
			}
			w.Write(body)
		})
		f := newFetcher(t, srv)
		if err := f.Fetch(context.Background(), "pkg", zipPkg(srv.URL+"/r0", body)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("http url rejected", func(t *testing.T) {
		f := &Fetcher{Root: filepath.Join(t.TempDir(), "fonts")}
		err := f.Fetch(context.Background(), "pkg", zipPkg("http://example.com/a.zip", body))
		if !errors.Is(err, ErrIntegrity) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestFetchTruncated(t *testing.T) {
	body := stdZip(t)
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.Write(body[:len(body)/2])
	})
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	err := f.Fetch(context.Background(), "pkg", pkg)
	if err == nil {
		t.Fatal("expected error")
	}
	if errors.Is(err, ErrIntegrity) {
		t.Errorf("truncation should be transient: %v", err)
	}
	noTemp(t, f.Root)
	if _, ok := f.InstalledDir("pkg", pkg); ok {
		t.Error("installed")
	}
}

func TestLock(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	if err := os.MkdirAll(f.Root, 0o700); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(f.Root, lockName)
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.Fetch(context.Background(), "pkg", pkg); !errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Error("foreign lock was removed")
	}
	old := time.Now().Add(-11 * time.Minute)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	if err := f.Fetch(context.Background(), "pkg", pkg); err != nil {
		t.Fatalf("stale lock not stolen: %v", err)
	}
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Error("lock not released")
	}
}

func TestStaleTempCleanup(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	os.MkdirAll(filepath.Join(f.Root, tmpPrefix+"old", "x"), 0o700)
	os.WriteFile(filepath.Join(f.Root, tmpPrefix+"oldfile"), []byte("x"), 0o600)
	if err := f.Fetch(context.Background(), "pkg", zipPkg(srv.URL, body)); err != nil {
		t.Fatal(err)
	}
	noTemp(t, f.Root)
}

func TestRetryAfterTransientFailure(t *testing.T) {
	body := stdZip(t)
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	err := f.Fetch(context.Background(), "pkg", pkg)
	if err == nil || errors.Is(err, ErrIntegrity) {
		t.Fatalf("err = %v", err)
	}
	st := readStateFile(t, f.Root).Packages["pkg"]
	if st.LastError == "" || st.Integrity {
		t.Errorf("state = %+v", st)
	}
	if f.ShouldFetch("pkg", pkg, t0.Add(time.Hour)) {
		t.Error("ShouldFetch true at +1h")
	}
	if !f.ShouldFetch("pkg", pkg, t0.Add(25*time.Hour)) {
		t.Error("ShouldFetch false at +25h")
	}
	// A package never attempted should be fetched.
	if !f.ShouldFetch("never", pkg, t0) {
		t.Error("ShouldFetch false for new package")
	}
}

func TestCorruptInstall(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	if err := f.Fetch(context.Background(), "pkg", pkg); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(f.Root, "pkg", fontName)
	b, _ := os.ReadFile(p)
	b[len(b)/2] ^= 0xff
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.InstalledDir("pkg", pkg); ok {
		t.Fatal("corrupt package reported installed")
	}
	if _, err := os.Stat(filepath.Join(f.Root, "pkg")); !os.IsNotExist(err) {
		t.Error("corrupt dir not removed")
	}
	if err := f.Fetch(context.Background(), "pkg", pkg); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.InstalledDir("pkg", pkg); !ok {
		t.Error("not reinstalled")
	}
}

func TestFetchFileFormat(t *testing.T) {
	srv := serveBytes(t, goregular.TTF)
	f := newFetcher(t, srv)
	pkg := fontdefaults.Package{Download: &fontdefaults.Download{
		URL:    srv.URL + "/dl/Single.ttf?x=1",
		SHA256: sum(goregular.TTF),
		Size:   int64(len(goregular.TTF)),
		Format: "file",
	}}
	if err := f.Fetch(context.Background(), "single", pkg); err != nil {
		t.Fatal(err)
	}
	dir, ok := f.InstalledDir("single", pkg)
	if !ok {
		t.Fatal("not installed")
	}
	b, err := os.ReadFile(filepath.Join(dir, "Single.ttf"))
	if err != nil || !bytes.Equal(b, goregular.TTF) {
		t.Fatalf("content mismatch: %v", err)
	}
	fi, _ := os.Stat(filepath.Join(dir, "Single.ttf"))
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("perm = %v", fi.Mode().Perm())
	}
	noTemp(t, f.Root)
}

func TestInvalidInputs(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	for _, id := range []string{"", ".", "..", "a/b", `a\b`, "../x", ".tmp-x"} {
		if err := f.Fetch(context.Background(), id, pkg); err == nil {
			t.Errorf("id %q accepted", id)
		}
		if _, ok := f.InstalledDir(id, pkg); ok {
			t.Errorf("InstalledDir accepted %q", id)
		}
	}
	if err := f.Fetch(context.Background(), "nodl", fontdefaults.Package{}); err == nil {
		t.Error("package without Download accepted")
	}
	bad := zipPkg(srv.URL, body)
	bad.Download.Files["../x.ttf"] = fontdefaults.File{SHA256: sum(nil)}
	if err := f.Fetch(context.Background(), "bad", bad); err == nil {
		t.Error("path-like file name accepted")
	}
}

func TestCorruptStateIsEmpty(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	os.MkdirAll(f.Root, 0o700)
	os.WriteFile(filepath.Join(f.Root, stateName), []byte("{not json"), 0o600)
	pkg := zipPkg(srv.URL, body)
	if !f.ShouldFetch("pkg", pkg, t0) {
		t.Error("corrupt state should be treated as empty")
	}
	if err := f.Fetch(context.Background(), "pkg", pkg); err != nil {
		t.Fatal(err)
	}
}

// --- Supervisor-added tests for review findings (Issue #340, SOL review) ---

func TestReservedPackageIDsRejected(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	for _, id := range []string{".lock", "state.json"} {
		if err := f.Fetch(context.Background(), id, pkg); err == nil {
			t.Errorf("Fetch(%q) succeeded, want error", id)
		}
		if f.ShouldFetch(id, pkg, time.Now()) {
			t.Errorf("ShouldFetch(%q) = true, want false", id)
		}
	}
}

func TestInstalledSymlinkRejected(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	if err := f.Fetch(context.Background(), "pkg", pkg); err != nil {
		t.Fatal(err)
	}
	dir, ok := f.InstalledDir("pkg", pkg)
	if !ok {
		t.Fatal("not installed after fetch")
	}
	// Replace the font with a symlink to a copy holding the same bytes:
	// the hash matches, but a symlink must not count as an installation.
	target := filepath.Join(t.TempDir(), "copy.ttf")
	data, err := os.ReadFile(filepath.Join(dir, fontName))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, fontName)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, fontName)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, ok := f.InstalledDir("pkg", pkg); ok {
		t.Error("symlinked font accepted as installed")
	}
}

func TestLicenseFileMustBeInDownload(t *testing.T) {
	body := stdZip(t)
	srv := serveBytes(t, body)
	f := newFetcher(t, srv)
	pkg := zipPkg(srv.URL, body)
	delete(pkg.Download.Files, licenseName) // license promised but not shipped
	// Recompute nothing else: the whole-zip hash still matches, so only the
	// license check can reject this package.
	if err := f.Fetch(context.Background(), "pkg", pkg); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("err = %v, want ErrIntegrity", err)
	}
	if f.ShouldFetch("pkg", pkg, time.Now()) {
		t.Error("ShouldFetch = true for a package whose license cannot ship")
	}
}
