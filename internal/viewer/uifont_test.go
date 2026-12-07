//go:build browser

package viewer

import (
	"os"
	"path/filepath"
	"testing"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"

	htext "github.com/kujirahand/asagao-browser/internal/text"
)

func TestUIShaperHasJapaneseGlyphs(t *testing.T) {
	var data []byte
	var name string
	for _, c := range []string{
		"../../fonts/ipaexg.ttf",
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
	} {
		if b, err := os.ReadFile(c); err == nil {
			data, name = b, filepath.Base(c)
			break
		}
	}
	if data == nil {
		t.Skip("no CJK font available")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
	fonts, err := htext.LoadFontSet([]string{dir}, "", "", "", "")
	if err != nil {
		t.Fatalf("LoadFontSet: %v", err)
	}
	sh := uiShaper(fonts)
	if sh == nil {
		t.Fatal("uiShaper returned nil")
	}
	faces := uiFontFaces(fonts)
	if len(faces) == 0 {
		t.Fatal("no UI font faces parsed")
	}
	want, ok := faces[0].Face.Face().NominalGlyph('プ')
	if !ok || want == 0 {
		t.Fatal("first UI face has no glyph for 'プ'")
	}
	// The first face must be the one the renderer resolved (UIFont.Index),
	// not simply member 0 of a TTC.
	uf := fonts.UIFonts()[0]
	src, err := os.ReadFile(uf.Path)
	if err != nil {
		t.Fatal(err)
	}
	coll, err := opentype.ParseCollection(src)
	if err != nil {
		t.Fatal(err)
	}
	if uf.Index >= len(coll) {
		t.Fatalf("UIFont.Index %d out of range (%d faces)", uf.Index, len(coll))
	}
	resolved, ok := coll[uf.Index].Face.Face().NominalGlyph('プ')
	if !ok || resolved != want {
		t.Errorf("first UI face glyph for 'プ' = %d, want %d from collection face %d", want, resolved, uf.Index)
	}
	// Shape the tab-title Japanese through the actual UI shaper: every
	// rune must come out as a real glyph (not .notdef/tofu), and 'プ'
	// must be drawn by the resolved OS font (the first collection face),
	// not by Gio's implicit fallback. GlyphID packs the glyph id in its
	// low 32 bits (gioui.org/text newGlyphID).
	sh.LayoutString(text.Parameters{
		Font:     font.Font{},
		PxPerEm:  fixed.I(16),
		MaxWidth: 1 << 20,
	}, "プログラム貯蔵庫")
	first := true
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		gid := uint64(g.ID) & ((1 << 32) - 1)
		if gid == 0 {
			t.Errorf("shaped glyph for a Japanese rune is .notdef (tofu)")
		}
		if first && gid != uint64(want) {
			t.Errorf("first shaped glyph id = %d, want %d from the resolved UI font", gid, want)
		}
		first = false
	}
	if first {
		t.Error("shaper produced no glyphs")
	}
}

// shapeGlyphIDs shapes s through sh and returns the glyph ids (low 32
// bits of each GlyphID).
func shapeGlyphIDs(sh *text.Shaper, s string) []uint64 {
	sh.LayoutString(text.Parameters{
		Font:     font.Font{},
		PxPerEm:  fixed.I(16),
		MaxWidth: 1 << 20,
	}, s)
	var ids []uint64
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			return ids
		}
		ids = append(ids, uint64(g.ID)&((1<<32)-1))
	}
}

func TestUIShaperHasEmojiGlyph(t *testing.T) {
	dir := t.TempDir()
	for _, src := range []string{
		"../../fonts/ipaexg.ttf",
		"/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf",
	} {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Skipf("font %s unavailable: %v", src, err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(src)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A broken emoji-named file that sorts before the real emoji font:
	// uiFontFaces must skip it and still reach the usable emoji face.
	if err := os.WriteFile(filepath.Join(dir, "AAA-emoji.ttf"), []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	fonts, err := htext.LoadFontSet([]string{dir}, "", "", "", "")
	if err != nil {
		t.Fatalf("LoadFontSet: %v", err)
	}
	// Build the shaper from uiFontFaces with system fonts disabled, so the
	// test measures the collection itself: with Gio's system fallback left
	// on, a system-installed emoji font could rescue the emoji even if the
	// collection lacked one (as happens on this Linux test machine).
	faces := uiFontFaces(fonts)
	if len(faces) == 0 {
		t.Fatal("no UI font faces parsed")
	}
	sh := text.NewShaper(text.WithCollection(faces), text.NoSystemFonts())
	// The emoji must come out as one real glyph from the color emoji font,
	// not as .notdef tofu (on systems whose text font lacks it, a non-BMP
	// rune without any covering face even shapes to two .notdef glyphs).
	ids := shapeGlyphIDs(sh, "🍯")
	if len(ids) != 1 {
		t.Fatalf("shaped %d glyphs for 🍯, want 1", len(ids))
	}
	if ids[0] == 0 {
		t.Error("🍯 shaped to .notdef (tofu) despite the emoji font")
	}
	// Normal text must still shape to real glyphs (the emoji face is last
	// in the collection and must not hijack it).
	ids = shapeGlyphIDs(sh, "プ")
	if len(ids) != 1 || ids[0] == 0 {
		t.Errorf("プ shaped to %v, want one non-.notdef glyph", ids)
	}
	// Digits are the hijack risk: the emoji font holds digit glyphs for
	// keycap sequences, so if it won over the text font, "5" would shape
	// to the emoji face's glyph instead of the resolved text face's.
	textFace := faces[0].Face.Face()
	want5, ok := textFace.NominalGlyph('5')
	if !ok || want5 == 0 {
		t.Fatal("text face has no glyph for '5'")
	}
	ids = shapeGlyphIDs(sh, "5")
	if len(ids) != 1 || ids[0] != uint64(want5) {
		t.Errorf("5 shaped to %v, want [%d] from the text face (emoji face must stay last)", ids, want5)
	}
}
