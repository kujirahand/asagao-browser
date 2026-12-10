// Package fontfetch downloads, verifies, extracts and manages the fallback
// font packages described by internal/fontdefaults (Issue #340, Issue #298
// §8.3/§8.4).
//
// The only download source is the fixed URL and SHA-256 recorded in
// defaults.json. Everything is verified before it is renamed into place, so a
// package directory is either complete and verified or absent. The package
// does not go through netload, cookies or reqguard, and does not follow
// ASAGAO_CACHE_DIR (decision D13).
package fontfetch

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
)

const (
	maxDownloadBytes = 64 << 20 // absolute cap for a download
	maxFileBytes     = 64 << 20 // absolute cap for one extracted file
	maxRedirects     = 5
	fetchTimeout     = 120 * time.Second
	lockStaleAfter   = 10 * time.Minute
	retryAfter       = 24 * time.Hour

	tmpPrefix = ".tmp-"
	lockName  = ".lock"
	stateName = "state.json"
)

var (
	// ErrLocked is returned by Fetch when another fetch holds the lock.
	ErrLocked = errors.New("fontfetch: another font fetch is in progress")
	// ErrIntegrity marks hash, size, redirect and format failures. They are
	// not retried until the download's SHA-256 changes.
	ErrIntegrity = errors.New("fontfetch: integrity check failed")
)

func integrityf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrIntegrity, fmt.Sprintf(format, args...))
}

// Fetcher fetches and manages font packages under Root.
type Fetcher struct {
	Root   string           // base dir; "" means DefaultRoot()
	Client *http.Client     // nil means the default restricted client
	Now    func() time.Time // nil means time.Now
}

// DefaultRoot returns os.UserCacheDir()/asagao-browser/fonts.
func DefaultRoot() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "asagao-browser", "fonts"), nil
}

func (f *Fetcher) root() (string, error) {
	if f.Root != "" {
		return f.Root, nil
	}
	return DefaultRoot()
}

func (f *Fetcher) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

func validID(id string) error {
	// ".lock" and "state.json" name files fontfetch itself keeps in the
	// root; a package using one of them would destroy the lock or state.
	if id == "" || id == "." || id == ".." || id == lockName || id == stateName || strings.ContainsAny(id, `/\`) || strings.HasPrefix(id, tmpPrefix) {
		return fmt.Errorf("fontfetch: invalid package id %q", id)
	}
	return nil
}

func validBaseName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
}

// expectedFiles returns the file name -> SHA-256 map a package must contain.
func expectedFiles(pkg fontdefaults.Package) (map[string]string, error) {
	d := pkg.Download
	switch d.Format {
	case "zip":
		if len(d.Files) == 0 {
			return nil, integrityf("zip package lists no files")
		}
		if pkg.LicenseFile != "" {
			if !validBaseName(pkg.LicenseFile) {
				return nil, integrityf("invalid license file name %q", pkg.LicenseFile)
			}
			if _, ok := d.Files[pkg.LicenseFile]; !ok {
				return nil, integrityf("license file %q is not part of the download", pkg.LicenseFile)
			}
		}
		m := make(map[string]string, len(d.Files))
		for name, file := range d.Files {
			if !validBaseName(name) {
				return nil, fmt.Errorf("fontfetch: invalid file name %q", name)
			}
			m[name] = strings.ToLower(file.SHA256)
		}
		return m, nil
	case "file":
		u, err := url.Parse(d.URL)
		if err != nil {
			return nil, fmt.Errorf("fontfetch: bad url: %w", err)
		}
		name := path.Base(u.Path)
		if !validBaseName(name) {
			return nil, fmt.Errorf("fontfetch: cannot derive file name from %q", d.URL)
		}
		return map[string]string{name: strings.ToLower(d.SHA256)}, nil
	}
	return nil, integrityf("unsupported format %q", d.Format)
}

func hashFile(p string) (string, error) {
	fh, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer fh.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(fh, maxFileBytes+1))
	if err != nil {
		return "", err
	}
	if n > maxFileBytes {
		return "", errors.New("file too large")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func verifyDir(dir string, want map[string]string) bool {
	for name, sum := range want {
		fi, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || !fi.Mode().IsRegular() {
			return false
		}
		got, err := hashFile(filepath.Join(dir, name))
		if err != nil || got != sum {
			return false
		}
	}
	return true
}

// InstalledDir returns the package directory and true when the package is
// installed and every listed file verifies. A corrupt installation is deleted.
func (f *Fetcher) InstalledDir(id string, pkg fontdefaults.Package) (string, bool) {
	if validID(id) != nil || pkg.Download == nil {
		return "", false
	}
	root, err := f.root()
	if err != nil {
		return "", false
	}
	want, err := expectedFiles(pkg)
	if err != nil {
		return "", false
	}
	dir := filepath.Join(root, id)
	if _, err := os.Lstat(dir); err != nil {
		return "", false
	}
	if verifyDir(dir, want) {
		return dir, true
	}
	os.RemoveAll(dir)
	return "", false
}

// InstalledDirs returns the directories of all verified packages in t, sorted
// by package id.
func (f *Fetcher) InstalledDirs(t *fontdefaults.Table) []string {
	if t == nil {
		return nil
	}
	ids := make([]string, 0, len(t.Packages))
	for id := range t.Packages {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var dirs []string
	for _, id := range ids {
		if dir, ok := f.InstalledDir(id, t.Packages[id]); ok {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// ---- state ----

type pkgState struct {
	LastAttempt string `json:"lastAttempt"`
	LastError   string `json:"lastError"`
	SHA256      string `json:"sha256"`
	Integrity   bool   `json:"integrity"`
}

type stateFile struct {
	Packages map[string]pkgState `json:"packages"`
}

func readState(root string) stateFile {
	var s stateFile
	b, err := os.ReadFile(filepath.Join(root, stateName))
	if err != nil || json.Unmarshal(b, &s) != nil || s.Packages == nil {
		return stateFile{Packages: map[string]pkgState{}}
	}
	return s
}

func writeState(root string, s stateFile) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(root, tmpPrefix+"state-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(name)
		return errors.Join(werr, cerr)
	}
	if err := os.Chmod(name, 0o600); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, filepath.Join(root, stateName)); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// ShouldFetch reports whether a fetch of the package is worth attempting now.
func (f *Fetcher) ShouldFetch(id string, pkg fontdefaults.Package, now time.Time) bool {
	if validID(id) != nil || pkg.Download == nil {
		return false
	}
	if _, err := expectedFiles(pkg); err != nil {
		return false // broken metadata cannot heal by retrying
	}
	if _, ok := f.InstalledDir(id, pkg); ok {
		return false
	}
	root, err := f.root()
	if err != nil {
		return false
	}
	st, ok := readState(root).Packages[id]
	if !ok || st.LastError == "" {
		return true
	}
	if !strings.EqualFold(st.SHA256, pkg.Download.SHA256) {
		return true // a new release: retry regardless of the earlier failure
	}
	if st.Integrity {
		return false
	}
	if t, err := time.Parse(time.RFC3339, st.LastAttempt); err == nil && now.Sub(t) < retryAfter {
		return false
	}
	return true
}

// ---- locking ----

func acquireLock(root string) (func(), error) {
	p := filepath.Join(root, lockName)
	token := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	for attempt := 0; attempt < 2; attempt++ {
		fh, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fh.WriteString(token)
			fh.Close()
			// Release removes the lock only while it is still ours: a
			// fetch that overran the stale threshold may have had its
			// lock stolen and replaced by a new owner's.
			return func() {
				if b, err := os.ReadFile(p); err == nil && string(b) == token {
					os.Remove(p)
				}
			}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		fi, serr := os.Stat(p)
		if serr != nil {
			continue // vanished; retry
		}
		if time.Since(fi.ModTime()) <= lockStaleAfter {
			return nil, ErrLocked
		}
		os.Remove(p)
	}
	return nil, ErrLocked
}

func cleanStale(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tmpPrefix) {
			os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
}

// ---- fetch ----

func checkHTTPS(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return integrityf("bad url: %v", err)
	}
	if u.Scheme != "https" || u.Host == "" {
		return integrityf("only https urls are allowed: %q", raw)
	}
	return nil
}

func (f *Fetcher) client() *http.Client {
	var c http.Client
	if f.Client != nil {
		c = *f.Client
	} else {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = http.ProxyFromEnvironment
		c.Transport = tr
	}
	c.Timeout = fetchTimeout
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return integrityf("too many redirects")
		}
		return checkHTTPS(req.URL.String())
	}
	return &c
}

// Fetch downloads, verifies and installs the package. It is a no-op when the
// package is already installed and verified. It returns ErrLocked when
// another fetch holds the lock, and an error wrapping ErrIntegrity for
// hash, size, redirect and format failures. State is recorded on success and
// on failure.
func (f *Fetcher) Fetch(ctx context.Context, id string, pkg fontdefaults.Package) error {
	if err := validID(id); err != nil {
		return err
	}
	d := pkg.Download
	if d == nil {
		return fmt.Errorf("fontfetch: package %q has no download", id)
	}
	want, err := expectedFiles(pkg)
	if err != nil {
		return err
	}
	root, err := f.root()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	if fi, err := os.Lstat(root); err == nil && fi.IsDir() {
		_ = os.Chmod(root, 0o700) // MkdirAll does not fix an existing dir
	}
	release, err := acquireLock(root)
	if err != nil {
		return err
	}
	defer release()
	cleanStale(root)

	if _, ok := f.InstalledDir(id, pkg); ok {
		return nil
	}

	ferr := f.install(ctx, root, id, d, want)

	st := pkgState{LastAttempt: f.now().UTC().Format(time.RFC3339), SHA256: d.SHA256}
	if ferr != nil {
		st.LastError = ferr.Error()
		st.Integrity = errors.Is(ferr, ErrIntegrity)
	}
	s := readState(root)
	s.Packages[id] = st
	if werr := writeState(root, s); werr != nil {
		return errors.Join(ferr, werr)
	}
	return ferr
}

func (f *Fetcher) install(ctx context.Context, root, id string, d *fontdefaults.Download, want map[string]string) error {
	if err := checkHTTPS(d.URL); err != nil {
		return err
	}
	limit := d.Size
	if limit <= 0 {
		return integrityf("invalid download size %d", d.Size)
	}
	if limit > maxDownloadBytes {
		limit = maxDownloadBytes
	}

	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL, nil)
	if err != nil {
		return err
	}
	resp, err := f.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fontfetch: unexpected http status %s", resp.Status)
	}
	if resp.ContentLength > limit {
		return integrityf("download larger than expected (%d > %d)", resp.ContentLength, limit)
	}

	tmp, err := os.CreateTemp(root, tmpPrefix+"dl-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, limit+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > limit {
		return integrityf("download larger than expected (> %d bytes)", limit)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != strings.ToLower(d.SHA256) {
		return integrityf("sha256 mismatch: got %s", got)
	}

	stage, err := os.MkdirTemp(root, tmpPrefix+"pkg-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	switch d.Format {
	case "zip":
		if err := extractZip(tmpPath, n, stage, want); err != nil {
			return err
		}
	case "file":
		for name := range want {
			if err := os.Rename(tmpPath, filepath.Join(stage, name)); err != nil {
				return err
			}
		}
	}
	if !verifyDir(stage, want) {
		return integrityf("extracted files failed verification")
	}

	final := filepath.Join(root, id)
	if err := os.Rename(stage, final); err != nil {
		// A leftover (corrupt) directory is in the way; drop it and retry
		// once. Verified installs returned earlier, so this never removes
		// a good package.
		if rerr := os.RemoveAll(final); rerr != nil {
			return rerr
		}
		return os.Rename(stage, final)
	}
	return nil
}

func extractZip(zipPath string, size int64, dest string, want map[string]string) error {
	fh, err := os.Open(zipPath)
	if err != nil {
		return err
	}
	defer fh.Close()
	zr, err := zip.NewReader(fh, size)
	if err != nil {
		return integrityf("bad zip: %v", err)
	}
	done := make(map[string]bool, len(want))
	for _, zf := range zr.File {
		if !zf.Mode().IsRegular() {
			continue // directories, symlinks, devices...
		}
		name := path.Base(strings.ReplaceAll(zf.Name, `\`, "/"))
		sum, listed := want[name]
		if !listed {
			continue
		}
		if done[name] {
			return integrityf("duplicate zip entry for %q", name)
		}
		if zf.UncompressedSize64 > maxFileBytes {
			return integrityf("zip entry %q too large", name)
		}
		if err := extractEntry(zf, filepath.Join(dest, name), sum); err != nil {
			return err
		}
		done[name] = true
	}
	for name := range want {
		if !done[name] {
			return integrityf("zip is missing %q", name)
		}
	}
	return nil
}

func extractEntry(zf *zip.File, out, sum string) error {
	rc, err := zf.Open()
	if err != nil {
		return integrityf("bad zip entry: %v", err)
	}
	defer rc.Close()
	w, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(rc, maxFileBytes+1))
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return integrityf("reading zip entry: %v", err)
	}
	if n > maxFileBytes {
		return integrityf("zip entry too large")
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		return integrityf("sha256 mismatch for %q", filepath.Base(out))
	}
	return nil
}

// PackageForLang picks the first fallback package for lang that has a
// Download. ok is false when none is downloadable. The lookup follows
// Table.FallbackPackageIDs, i.e. the same order Resolve uses, ending at
// the table's "*" catch-all: a package listed under "*" is the designated
// fallback for languages without their own entry, not another language's
// package. (In the embedded table the "*" package has no Download, so in
// practice only language-specific packages are ever fetched.)
func PackageForLang(t *fontdefaults.Table, lang string) (id string, pkg fontdefaults.Package, ok bool) {
	if t == nil {
		return "", fontdefaults.Package{}, false
	}
	for _, id := range t.FallbackPackageIDs(lang) {
		if p := t.Packages[id]; p.Download != nil {
			return id, p, true
		}
	}
	return "", fontdefaults.Package{}, false
}
