package text

import (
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
	fs := &FontSet{dirs: []string{dir}, faces: map[faceRef]*Face{}}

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
	// loadFaceAt reaches the other face by number.
	dir := writeTTC(t, gomono.TTF, goregular.TTF)
	g, err := loadFaceAt(filepath.Join(dir, "pair.ttc"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if g.FamilyName() != "Go" || g.index != 1 {
		t.Errorf("loadFaceAt(1) = %q index %d", g.FamilyName(), g.index)
	}
	if _, err := loadFaceAt(filepath.Join(dir, "pair.ttc"), 2); err == nil {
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
