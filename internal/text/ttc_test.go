package text

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

// buildTTC assembles a font collection from single-face TrueType fonts. Each
// font is appended whole and its table records are shifted to absolute
// offsets in the collection file.
func buildTTC(fonts ...[]byte) []byte {
	headerLen := 12 + 4*len(fonts)
	out := make([]byte, headerLen)
	copy(out, "ttcf")
	binary.BigEndian.PutUint32(out[4:], 0x00010000)
	binary.BigEndian.PutUint32(out[8:], uint32(len(fonts)))
	for i, f := range fonts {
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		base := len(out)
		binary.BigEndian.PutUint32(out[12+4*i:], uint32(base))
		out = append(out, f...)
		numTables := int(binary.BigEndian.Uint16(out[base+4:]))
		for t := 0; t < numTables; t++ {
			rec := base + 12 + 16*t
			off := binary.BigEndian.Uint32(out[rec+8:])
			binary.BigEndian.PutUint32(out[rec+8:], off+uint32(base))
		}
	}
	return out
}

func writeTTC(t *testing.T, fonts ...[]byte) (dir string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pair.ttc"), buildTTC(fonts...), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestIndexIncludesEveryFaceOfCollection(t *testing.T) {
	dir := writeTTC(t, goregular.TTF, gomono.TTF)
	fs := &FontSet{dirs: []string{dir}}

	reg := fs.FaceFor([]string{"Go"}, false, false)
	mono := fs.FaceFor([]string{"Go Mono"}, false, false)
	if reg == nil || reg.FamilyName() != "Go" || reg.index != 0 {
		t.Fatalf("Go: got %+v", reg)
	}
	if mono == nil || mono.FamilyName() != "Go Mono" || mono.index != 1 {
		t.Fatalf("Go Mono: got %+v", mono)
	}
	if reg == mono || reg.path != mono.path {
		t.Errorf("faces must be distinct and come from the same file")
	}
	if got := fs.index["go mono"].regular; got.path != reg.path || got.idx != 1 {
		t.Errorf("go mono slot = %+v", got)
	}
	if reg.GlyphID('A') == 0 || mono.GlyphID('A') == 0 {
		t.Errorf("faces lack glyphs")
	}
	// Distinct faces have distinct metrics sources: monospace advance is equal for i and m.
	if mono.Advance('i', 10) != mono.Advance('m', 10) {
		t.Errorf("Go Mono face is not monospaced; wrong face loaded")
	}
}

func TestParseFaceStillPicksOneBaseFace(t *testing.T) {
	// Without a " JP" face, ParseFace keeps choosing the first face of a
	// collection, whatever the other faces are.
	f, err := ParseFace(buildTTC(gomono.TTF, goregular.TTF))
	if err != nil {
		t.Fatal(err)
	}
	if f.FamilyName() != "Go Mono" || f.index != 0 {
		t.Errorf("ParseFace picked %q index %d, want Go Mono index 0", f.FamilyName(), f.index)
	}
	// The indexed loader reaches the other face by number.
	dir := writeTTC(t, gomono.TTF, goregular.TTF)
	fs := &FontSet{}
	ref := faceRef{path: filepath.Join(dir, "pair.ttc"), idx: 1}
	g := fs.load(ref)
	if g == nil {
		t.Fatal("could not load face 1")
	}
	if g.FamilyName() != "Go" || g.index != 1 {
		t.Errorf("load face 1 = %q index %d", g.FamilyName(), g.index)
	}
	ref.idx = 2
	if fs.load(ref) != nil {
		t.Errorf("out-of-range face number must fail")
	}
	// The base-font path (loadFace) still goes through ParseFace.
	b, err := loadFace(filepath.Join(dir, "pair.ttc"))
	if err != nil {
		t.Fatal(err)
	}
	if b.FamilyName() != "Go Mono" {
		t.Errorf("loadFace base = %q", b.FamilyName())
	}
}

func TestCollectionFacesShareLoadedFile(t *testing.T) {
	dir := writeTTC(t, goregular.TTF, gomono.TTF)
	fs := &FontSet{dirs: []string{dir}}
	if fs.FaceFor([]string{"Go"}, false, false) == nil {
		t.Fatal("first face was not loaded")
	}
	// A loaded collection is a snapshot. Looking up another member does
	// not reread the file or allocate another copy of its backing bytes.
	if err := os.Remove(filepath.Join(dir, "pair.ttc")); err != nil {
		t.Fatal(err)
	}
	if f := fs.FaceFor([]string{"Go Mono"}, false, false); f == nil || f.FamilyName() != "Go Mono" {
		t.Fatalf("second face was not available from the loaded collection: %v", f)
	}
}

func TestParseFacePrefersJapaneseCollectionMember(t *testing.T) {
	// Replace the family with a same-length name so the name table
	// offsets stay valid.
	japanese := bytes.ReplaceAll(gomono.TTF,
		[]byte("\x00G\x00o\x00 \x00M\x00o\x00n\x00o"),
		[]byte("\x00T\x00e\x00s\x00t\x00 \x00J\x00P"))
	japanese = bytes.ReplaceAll(japanese, []byte("Go Mono"), []byte("Test JP"))
	f, err := ParseFace(buildTTC(goregular.TTF, japanese))
	if err != nil {
		t.Fatal(err)
	}
	if f.FamilyName() != "Test JP" || f.index != 1 {
		t.Errorf("ParseFace picked %q index %d, want Test JP index 1", f.FamilyName(), f.index)
	}
}
