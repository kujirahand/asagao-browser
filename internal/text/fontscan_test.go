package text

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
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

// TestScanFacesBoldFromOS2Selection checks that a face whose subfamily
// does not say Bold is still reported bold when the OS/2 fsSelection
// bold bit is set, matching faceNames. No installed font in the other
// tests isolates this path (their bold faces also say Bold in the
// subfamily), so it is synthesized here from Go Regular.
func TestScanFacesBoldFromOS2Selection(t *testing.T) {
	data := append([]byte(nil), goregular.TTF...)
	n := int(binary.BigEndian.Uint16(data[4:]))
	found := false
	for i := 0; i < n; i++ {
		r := data[12+16*i:]
		if string(r[:4]) == "OS/2" {
			off := int(binary.BigEndian.Uint32(r[8:]))
			data[off+63] |= 0x20 // fsSelection low byte, bold bit
			found = true
		}
	}
	if !found {
		t.Fatal("test setup: Go Regular has no OS/2 table")
	}
	p := filepath.Join(t.TempDir(), "Go-FauxBold.ttf")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	checkScanMatchesLoad(t, p)
	faces, err := scanFaces(p)
	if err != nil || len(faces) != 1 || !faces[0].bold {
		t.Fatalf("scanFaces = %+v, %v, want one bold face", faces, err)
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

// TestIndexSkipsFaceThatFailsToLoadConcurrent is the concurrent version
// of TestIndexSkipsFaceThatFailsToLoad: when several callers pick the
// same broken face, the ones whose drop finds the candidate already
// removed must retry with the replacement face, not report nil.
func TestIndexSkipsFaceThatFailsToLoadConcurrent(t *testing.T) {
	broken := append([]byte(nil), goregular.TTF...)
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
	fs := &FontSet{dirs: []string{dir}}
	const callers = 16
	var wg sync.WaitGroup
	fails := make(chan string, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				f := fs.FaceFor([]string{"Go"}, false, false)
				if f == nil || filepath.Base(f.Path()) != "B-Regular.ttf" {
					fails <- "FaceFor(Go) did not return B-Regular.ttf"
					return
				}
			}
		}()
	}
	wg.Wait()
	close(fails)
	for msg := range fails {
		t.Fatal(msg)
	}
}

// TestLoadSlotRetriesAfterConcurrentDrop simulates two callers picking
// the same broken face: the first drops it and the slot moves to the
// next candidate, so the second caller's failed drop must retry with
// the new slot face instead of returning nil.
func TestLoadSlotRetriesAfterConcurrentDrop(t *testing.T) {
	broken := append([]byte(nil), goregular.TTF...)
	r0, r1 := broken[12:28], broken[28:44]
	tmp := append([]byte(nil), r0...)
	copy(r0, r1)
	copy(r1, tmp)
	dir := t.TempDir()
	badPath := filepath.Join(dir, "A-broken.ttf")
	goodPath := filepath.Join(dir, "B-Regular.ttf")
	if err := os.WriteFile(badPath, broken, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goodPath, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	fam := &family{cands: []faceInfo{
		{path: badPath, index: 0, family: "Go", subfamily: "regular"},
		{path: goodPath, index: 0, family: "Go", subfamily: "regular"},
	}}
	fam.choose()
	badRef := fam.regular
	if badRef.path != badPath {
		t.Fatalf("test setup: regular = %v, want the broken face first", badRef)
	}
	// The other caller drops the broken face before this caller's
	// drop runs.
	if !fam.drop(badRef) {
		t.Fatal("test setup: drop of the broken face failed")
	}
	fs := &FontSet{dirs: []string{dir}}
	calls := 0
	slot := func(f *family) faceRef {
		calls++
		if calls == 1 {
			return badRef // the face this caller picked before the drop
		}
		return f.regular
	}
	f := fs.loadSlot(fam, slot)
	if f == nil || filepath.Base(f.Path()) != "B-Regular.ttf" {
		t.Fatalf("loadSlot = %v, want the face of B-Regular.ttf", f)
	}
}

// TestScanFacesAcceptsFontWithoutOutlineTable covers bitmap-only fonts such
// as Noto Color Emoji (CBDT/CBLC), which have neither glyf nor CFF but
// load: the scan must index them too (noOutlineFont).
func TestScanFacesAcceptsFontWithoutOutlineTable(t *testing.T) {
	data := noOutlineFont(t)
	p := filepath.Join(t.TempDir(), "NoOutline.ttf")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAllFaces(p); err != nil {
		t.Fatalf("test setup: a CBLC font without glyf does not load: %v", err)
	}
	checkScanMatchesLoad(t, p)
	if faces, err := scanFaces(p); err != nil || len(faces) != 1 || faces[0].family != "Go" {
		t.Fatalf("scanFaces = %+v, %v", faces, err)
	}
}

// noOutlineFont returns Go Regular with its glyf and loca entries renamed
// away and a CBLC entry added (pointing at the post table, since sfnt only
// checks that CBLC is present), the table layout of a CBDT color font.
func noOutlineFont(t *testing.T) []byte {
	t.Helper()
	src := goregular.TTF
	n := int(binary.BigEndian.Uint16(src[4:]))
	type rec struct {
		tag          string
		sum, off, ln uint32
	}
	var recs []rec
	var post rec
	for i := 0; i < n; i++ {
		r := src[12+16*i:]
		e := rec{string(r[:4]), binary.BigEndian.Uint32(r[4:]), binary.BigEndian.Uint32(r[8:]) + 16, binary.BigEndian.Uint32(r[12:])}
		switch e.tag {
		case "glyf", "loca":
			e.tag = e.tag[:3] + "X" // glyX / locX keep the directory sorted
		case "post":
			post = e
		}
		recs = append(recs, e)
	}
	if post.tag == "" {
		t.Fatal("test setup: Go Regular has no post table")
	}
	recs = append([]rec{{"CBLC", post.sum, post.off, post.ln}}, recs...) // "CBLC" sorts first
	out := make([]byte, 12+16*len(recs))
	copy(out, src[:12])
	binary.BigEndian.PutUint16(out[4:], uint16(len(recs)))
	for i, e := range recs {
		r := out[12+16*i:]
		copy(r, e.tag)
		binary.BigEndian.PutUint32(r[4:], e.sum)
		binary.BigEndian.PutUint32(r[8:], e.off)
		binary.BigEndian.PutUint32(r[12:], e.ln)
	}
	return append(out, src[12+16*n:]...)
}
