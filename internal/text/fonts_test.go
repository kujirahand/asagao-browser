package text

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFontsRejectsFontWithoutJapaneseGlyphs(t *testing.T) {
	const src = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skipf("DejaVu Sans not available: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "DejaVuSans.ttf"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFonts([]string{dir}); err == nil {
		t.Fatal("LoadFonts accepted a font without Japanese glyphs, want error")
	}
}

func TestLoadFontsEarlierDirWinsOverNamePriority(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "fonts", "ipaexg.ttf"))
	if err != nil {
		t.Skipf("IPAex font not available: %v", err)
	}
	dir1, dir2 := t.TempDir(), t.TempDir()
	want := filepath.Join(dir1, "Custom.ttf")
	if err := os.WriteFile(want, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir2, "NotoSansCJK-Regular.ttc"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	fonts, err := LoadFonts([]string{dir1, dir2})
	if err != nil {
		t.Fatal(err)
	}
	if got := fonts.Regular.path; got != want {
		t.Errorf("Regular loaded from %q, want %q", got, want)
	}
}

func TestLoadFontsRejectsSymbolsFallbackFont(t *testing.T) {
	const src = "/System/Library/Fonts/CJKSymbolsFallback.ttc"
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skipf("CJKSymbolsFallback.ttc not available: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CJKSymbolsFallback.ttc"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if f, err := LoadFonts([]string{dir}); err == nil {
		t.Fatalf("LoadFonts accepted %s: gid(あ)=%d(segs=%d) gid(漢)=%d(segs=%d) gid(A)=%d(segs=%d)",
			f.Regular.path,
			f.Regular.GlyphID('あ'), len(f.Regular.GlyphOutline(f.Regular.GlyphID('あ'))),
			f.Regular.GlyphID('漢'), len(f.Regular.GlyphOutline(f.Regular.GlyphID('漢'))),
			f.Regular.GlyphID('A'), len(f.Regular.GlyphOutline(f.Regular.GlyphID('A'))),
		)
	}
}

func TestLoadFontsDefaultHasJapaneseAndASCII(t *testing.T) {
	fonts, err := LoadFonts(nil)
	if err != nil {
		t.Skipf("no system Japanese font available: %v", err)
	}
	for _, tc := range []struct {
		name string
		face *Face
	}{
		{"Regular", fonts.Regular},
		{"Bold", fonts.Bold},
	} {
		for _, r := range []rune{'あ', '漢', 'A'} {
			gid := tc.face.GlyphID(r)
			if gid == 0 {
				t.Errorf("%s (%s): missing glyph for %q", tc.name, tc.face.path, r)
				continue
			}
			if len(tc.face.GlyphOutline(gid)) == 0 {
				t.Errorf("%s (%s): empty outline for %q (gid=%d)", tc.name, tc.face.path, r, gid)
			}
		}
	}
}
