package text

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

// checkScanMatchesLoad asserts that scanFaces reports, for every face that
// loadAllFaces can load from path, the same names newFace records.
func checkScanMatchesLoad(t *testing.T, path string) {
	t.Helper()
	loaded, lerr := loadAllFaces(path)
	scanned, serr := scanFaces(path)
	if lerr != nil {
		return // not a loadable font: nothing to compare
	}
	if serr != nil {
		t.Errorf("%s: scanFaces: %v (loadAllFaces found %d faces)", path, serr, len(loaded))
		return
	}
	byIndex := map[int]faceInfo{}
	for _, s := range scanned {
		byIndex[s.index] = s
	}
	for _, f := range loaded {
		s, ok := byIndex[f.index]
		if !ok {
			t.Errorf("%s#%d: face missing from scanFaces", path, f.index)
			continue
		}
		if s.path != f.path || s.family != f.family || s.subfamily != f.subfamily || s.bold != f.bold {
			t.Errorf("%s#%d: scan = {%q %q bold=%v}, load = {%q %q bold=%v}",
				path, f.index, s.family, s.subfamily, s.bold, f.family, f.subfamily, f.bold)
		}
	}
}

func TestScanFacesMatchesLoadedFaces(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string][]byte{
		"Go-Regular.ttf": goregular.TTF,
		"Go-Bold.ttf":    gobold.TTF,
		"Go-Italic.ttf":  goitalic.TTF,
		"pair.ttc":       buildTTC(goregular.TTF, gomono.TTF),
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		checkScanMatchesLoad(t, p)
	}
	faces, err := scanFaces(filepath.Join(dir, "Go-Bold.ttf"))
	if err != nil || len(faces) != 1 || faces[0].family != "Go" || !faces[0].bold {
		t.Fatalf("Go-Bold.ttf: got %+v, %v", faces, err)
	}
	faces, err = scanFaces(filepath.Join(dir, "pair.ttc"))
	if err != nil || len(faces) != 2 || faces[1].family != "Go Mono" || faces[1].index != 1 {
		t.Fatalf("pair.ttc: got %+v, %v", faces, err)
	}
}

// TestScanFacesMatchesInstalledFonts compares scanFaces with full loading
// for the fonts installed on this machine, which cover far more name-table
// layouts than the Go fonts. It is skipped in -short mode.
func TestScanFacesMatchesInstalledFonts(t *testing.T) {
	if testing.Short() {
		t.Skip("reads every installed font")
	}
	n := 0
	for _, d := range DefaultFontDirs() {
		for _, p := range listFontFiles(d) {
			checkScanMatchesLoad(t, p)
			n++
		}
	}
	t.Logf("compared %d font files", n)
}

func TestScanFacesRejectsBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	truncated := goregular.TTF[:len(goregular.TTF)/2] // tables point past the end
	badTTC := buildTTC(goregular.TTF)
	badTTC[8], badTTC[9], badTTC[10], badTTC[11] = 0xff, 0xff, 0xff, 0xff // absurd face count
	for name, data := range map[string][]byte{
		"empty.ttf":     {},
		"text.ttf":      []byte("not a font at all"),
		"truncated.ttf": truncated,
		"bad.ttc":       badTTC,
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if faces, err := scanFaces(p); err == nil {
			t.Errorf("%s: want an error, got %+v", name, faces)
		}
	}
}

// TestIndexSkipsFaceThatFailsToLoad checks that a face whose names read
// fine but which sfnt cannot load does not hide the family: the next
// candidate takes its slot.
func TestIndexSkipsFaceThatFailsToLoad(t *testing.T) {
	broken := append([]byte(nil), goregular.TTF...)
	// Swap the first two table records: the names stay readable, but sfnt
	// rejects a table directory that is out of tag order.
	r0, r1 := broken[12:28], broken[28:44]
	tmp := append([]byte(nil), r0...)
	copy(r0, r1)
	copy(r1, tmp)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "A-broken.ttf"), broken, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "B-Regular.ttf"), goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAllFaces(filepath.Join(dir, "A-broken.ttf")); err == nil {
		t.Fatal("test setup: the broken font loads")
	}
	if faces, err := scanFaces(filepath.Join(dir, "A-broken.ttf")); err != nil || len(faces) != 1 {
		t.Fatalf("test setup: the broken font does not scan: %v", err)
	}
	fs := &FontSet{dirs: []string{dir}}
	f := fs.FaceFor([]string{"Go"}, false, false)
	if f == nil || filepath.Base(f.Path()) != "B-Regular.ttf" {
		t.Fatalf("FaceFor(Go) = %v, want the face of B-Regular.ttf", f)
	}
	if !fs.HasFamily("Go") {
		t.Fatal("HasFamily(Go) = false")
	}
}
