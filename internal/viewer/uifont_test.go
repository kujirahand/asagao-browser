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
