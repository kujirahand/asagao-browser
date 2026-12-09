package text

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// fontIndexCacheGuard points the font index cache at a file inside dir
// and restores the package state when the test ends.
func fontIndexCacheGuard(t *testing.T, dir string) string {
	t.Helper()
	prevEnabled, prevOverride := fontIndexCacheEnabled, fontIndexCachePathOverride
	fontIndexCacheEnabled = true
	fontIndexCachePathOverride = filepath.Join(dir, "font-index.json")
	t.Cleanup(func() {
		fontIndexCacheEnabled, fontIndexCachePathOverride = prevEnabled, prevOverride
	})
	return fontIndexCachePathOverride
}

// copyTestFonts copies up to n loadable font files that carry a family
// name from the default font directories into dir and returns dir. It
// skips the test when the machine has no usable font files.
func copyTestFonts(t *testing.T, dir string, n int) string {
	t.Helper()
	copied := 0
	for _, d := range DefaultFontDirs() {
		for _, p := range listFontFiles(d) {
			faces, err := loadAllFaces(p)
			if err != nil || len(faces) == 0 || faces[0].family == "" {
				continue
			}
			data, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			dst := filepath.Join(dir, filepath.Base(p))
			if _, err := os.Stat(dst); err == nil {
				continue // same base name already copied
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				t.Fatal(err)
			}
			copied++
			if copied >= n {
				return dir
			}
		}
		if copied > 0 {
			return dir
		}
	}
	t.Skip("no loadable font files on this machine")
	return dir
}

// buildIndexOf returns the family index a FontSet over dirs builds.
func buildIndexOf(t *testing.T, dirs []string) map[string]*family {
	t.Helper()
	fs := &FontSet{dirs: dirs}
	fs.lookup("no such family")
	return fs.index
}

func cloneIndex(index map[string]*family) map[string]family {
	out := make(map[string]family, len(index))
	for name, fam := range index {
		out[name] = *fam
	}
	return out
}

// A cached index must be identical to a direct scan, a cache hit must
// not re-read the font files, and changing a font file (mtime) must
// invalidate the cache.
func TestFontIndexCacheRoundTripAndInvalidation(t *testing.T) {
	fontDir := copyTestFonts(t, t.TempDir(), 3)
	cachePath := fontIndexCacheGuard(t, t.TempDir())

	// Reference: cache disabled, direct scan.
	fontIndexCacheEnabled = false
	want := cloneIndex(buildIndexOf(t, []string{fontDir}))
	if len(want) == 0 {
		t.Fatal("reference index is empty")
	}
	fontIndexCacheEnabled = true

	// First build with the cache on: a miss, a scan, and a save.
	got := cloneIndex(buildIndexOf(t, []string{fontDir}))
	if !reflect.DeepEqual(got, want) {
		t.Fatal("first cached build differs from direct scan")
	}
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("cache file not written: %v", err)
	}

	// Corrupt every font file in place (same size, same mtime, so the
	// files are indistinguishable to the fingerprint): a rescan would
	// now find nothing, so an identical index proves the second build
	// was served from the cache without re-reading the font files.
	type fileState struct {
		data  []byte
		mtime time.Time
	}
	states := map[string]fileState{}
	for _, p := range listFontFiles(fontDir) {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		states[p] = fileState{data, fi.ModTime()}
		garbage := make([]byte, len(data))
		if err := os.WriteFile(p, garbage, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, fi.ModTime(), fi.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	got = cloneIndex(buildIndexOf(t, []string{fontDir}))
	if !reflect.DeepEqual(got, want) {
		t.Fatal("second build differs: cache hit did not serve the saved index")
	}

	// Touch one file's mtime: the fingerprint changes, the cache is
	// invalidated, and the rescan sees the corrupted files.
	for p, st := range states {
		if err := os.Chtimes(p, st.mtime, st.mtime.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		break
	}
	got = cloneIndex(buildIndexOf(t, []string{fontDir}))
	if reflect.DeepEqual(got, want) {
		t.Fatal("index unchanged after mtime change: cache was not invalidated")
	}

	// Restore the original bytes and mtimes: the fingerprint returns
	// to a value whose saved entry was replaced by the corrupted scan,
	// so this build rescans and reproduces the reference index.
	for p, st := range states {
		if err := os.WriteFile(p, st.data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, st.mtime, st.mtime); err != nil {
			t.Fatal(err)
		}
	}
	got = cloneIndex(buildIndexOf(t, []string{fontDir}))
	if !reflect.DeepEqual(got, want) {
		t.Fatal("build after restoring the fonts differs from direct scan")
	}
}

// A corrupt cache file is a miss, not an error.
func TestFontIndexCacheCorruptFile(t *testing.T) {
	fontDir := copyTestFonts(t, t.TempDir(), 2)
	cachePath := fontIndexCacheGuard(t, t.TempDir())
	if err := os.WriteFile(cachePath, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	fontIndexCacheEnabled = false
	want := cloneIndex(buildIndexOf(t, []string{fontDir}))
	fontIndexCacheEnabled = true
	got := cloneIndex(buildIndexOf(t, []string{fontDir}))
	if !reflect.DeepEqual(got, want) {
		t.Fatal("build with a corrupt cache file differs from direct scan")
	}
}

// With the cache disabled, an existing cache file must be ignored and
// left untouched.
func TestFontIndexCacheDisabledIgnoresFile(t *testing.T) {
	fontDir := copyTestFonts(t, t.TempDir(), 2)
	cachePath := fontIndexCacheGuard(t, t.TempDir())
	buildIndexOf(t, []string{fontDir}) // writes the cache
	before, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	fontIndexCacheEnabled = false
	buildIndexOf(t, []string{fontDir})
	after, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("disabled cache still wrote the cache file")
	}
}

func TestScanFontFilesDedupAndFingerprint(t *testing.T) {
	fontDir := copyTestFonts(t, t.TempDir(), 2)
	files1, fp1 := scanFontFiles([]string{fontDir, fontDir})
	files2, fp2 := scanFontFiles([]string{fontDir})
	if !reflect.DeepEqual(files1, files2) {
		t.Fatalf("duplicate dir changed the file list: %d vs %d files", len(files1), len(files2))
	}
	if fp1 != fp2 {
		t.Fatal("duplicate dir changed the fingerprint")
	}
	_, fp3 := scanFontFiles([]string{fontDir})
	if fp1 != fp3 {
		t.Fatal("fingerprint is not stable across scans of the same files")
	}
	// A new font file in the directory changes the fingerprint.
	src := files1[0]
	dst := filepath.Join(fontDir, "extra-copy.ttf")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, fp4 := scanFontFiles([]string{fontDir}); fp4 == fp1 {
		t.Fatal("adding a font file did not change the fingerprint")
	}
}

func TestFontIndexCacheSaveLoadMismatch(t *testing.T) {
	fontIndexCacheGuard(t, t.TempDir())
	index := map[string]*family{
		"dejavu sans": {
			regular: faceRef{path: "/fonts/DejaVuSans.ttf", idx: 0},
			bold:    faceRef{path: "/fonts/DejaVuSans-Bold.ttf", idx: 0},
			italic:  faceRef{path: "/fonts/DejaVuSans.ttf", idx: 2},
		},
	}
	files := []string{"/fonts/DejaVuSans.ttf", "/fonts/DejaVuSans-Bold.ttf"}
	saveFontIndexCache("fp-a", index)
	got, ok := loadFontIndexCache("fp-a", files)
	if !ok {
		t.Fatal("saved index did not load")
	}
	if !reflect.DeepEqual(cloneIndex(got), cloneIndex(index)) {
		t.Fatalf("loaded index differs: %+v", got)
	}
	if _, ok := loadFontIndexCache("fp-b", files); ok {
		t.Fatal("load with a different fingerprint hit")
	}
	// A file written by a newer format version must not load.
	path, _ := fontIndexCachePath()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var disk fontIndexDisk
	if err := json.Unmarshal(data, &disk); err != nil {
		t.Fatal(err)
	}
	disk.Version = fontIndexCacheVersion + 1
	out, err := json.Marshal(disk)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadFontIndexCache("fp-a", files); ok {
		t.Fatal("load with a newer version hit")
	}
	// References a real scan cannot produce are corrupt: a face index
	// below zero, or a path outside the scanned file list.
	bad := map[string]*family{
		"dejavu sans": {regular: faceRef{path: "/fonts/DejaVuSans.ttf", idx: -1}},
	}
	saveFontIndexCache("fp-c", bad)
	if _, ok := loadFontIndexCache("fp-c", files); ok {
		t.Fatal("load with a negative face index hit")
	}
	bad["dejavu sans"].regular = faceRef{path: "/fonts/NotScanned.ttf", idx: 0}
	saveFontIndexCache("fp-c", bad)
	if _, ok := loadFontIndexCache("fp-c", files); ok {
		t.Fatal("load with a path outside the scanned files hit")
	}
}
