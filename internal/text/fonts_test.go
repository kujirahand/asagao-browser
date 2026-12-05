package text

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFontsFallsBackToLatinOnlyFont(t *testing.T) {
	const srcDir = "/usr/share/fonts/truetype/dejavu"
	dir := t.TempDir()
	for _, name := range []string{"DejaVuSans.ttf", "DejaVuSans-Bold.ttf"} {
		data, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			t.Skipf("%s not available: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fonts, err := LoadFonts([]string{dir})
	if err != nil {
		t.Fatalf("LoadFonts: %v", err)
	}
	if got, want := fonts.Regular.path, filepath.Join(dir, "DejaVuSans.ttf"); got != want {
		t.Errorf("Regular loaded from %q, want %q", got, want)
	}
	if got, want := fonts.Bold.path, filepath.Join(dir, "DejaVuSans-Bold.ttf"); got != want {
		t.Errorf("Bold loaded from %q, want %q", got, want)
	}
	if fonts.Japanese {
		t.Error("Japanese = true, want false")
	}
	if gid := fonts.Regular.GlyphID('A'); gid == 0 {
		t.Error("Regular has no glyph for 'A'")
	}
}

func TestLoadFontsJapaneseWinsOverLatinFallback(t *testing.T) {
	latin, err := os.ReadFile("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf")
	if err != nil {
		t.Skipf("DejaVu Sans not available: %v", err)
	}
	jp, err := os.ReadFile(filepath.Join("..", "..", "fonts", "ipaexg.ttf"))
	if err != nil {
		t.Skipf("IPAex font not available: %v", err)
	}
	dir1, dir2 := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir1, "DejaVuSans.ttf"), latin, 0o644); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir2, "Custom.ttf")
	if err := os.WriteFile(want, jp, 0o644); err != nil {
		t.Fatal(err)
	}
	fonts, err := LoadFonts([]string{dir1, dir2})
	if err != nil {
		t.Fatal(err)
	}
	if got := fonts.Regular.path; got != want {
		t.Errorf("Regular loaded from %q, want %q", got, want)
	}
	if !fonts.Japanese {
		t.Error("Japanese = false, want true")
	}
}

func TestDefaultFontDirsIncludeUserDirs(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home directory: %v", err)
	}
	dirs := DefaultFontDirs()
	for _, want := range []string{
		filepath.Join(home, ".local", "share", "fonts"),
		filepath.Join(home, ".fonts"),
	} {
		found := false
		for _, d := range dirs {
			if d == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("DefaultFontDirs() lacks %q", want)
		}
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
