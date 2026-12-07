package text

import (
	"os"
	"path/filepath"
	"testing"
)

// emojiFontSource is the color emoji font used by the EmojiUIFonts test.
const emojiFontSource = "/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf"

func copyFontToDir(t *testing.T, src, dir string) string {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Skipf("font %s unavailable: %v", src, err)
	}
	dst := filepath.Join(dir, filepath.Base(src))
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestEmojiUIFontsFound(t *testing.T) {
	dir := t.TempDir()
	// A base font is needed for LoadFontSet to resolve the set's faces.
	copyFontToDir(t, "../../fonts/ipaexg.ttf", dir)
	want := copyFontToDir(t, emojiFontSource, dir)
	fonts, err := LoadFontSet([]string{dir}, "", "", "", "")
	if err != nil {
		t.Fatalf("LoadFontSet: %v", err)
	}
	uis := fonts.EmojiUIFonts()
	if len(uis) != 1 {
		t.Fatalf("EmojiUIFonts returned %d fonts, want 1", len(uis))
	}
	if uis[0].Path != want {
		t.Errorf("EmojiUIFonts[0] path = %q, want %q", uis[0].Path, want)
	}
}

func TestEmojiUIFontsBrokenCandidateFirst(t *testing.T) {
	dir := t.TempDir()
	copyFontToDir(t, "../../fonts/ipaexg.ttf", dir)
	// A broken file whose name sorts before the real emoji font: every
	// candidate must be returned, in search order, so the host can skip
	// the broken one and still reach the usable font.
	broken := filepath.Join(dir, "AAA-emoji.ttf")
	if err := os.WriteFile(broken, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := copyFontToDir(t, emojiFontSource, dir)
	fonts, err := LoadFontSet([]string{dir}, "", "", "", "")
	if err != nil {
		t.Fatalf("LoadFontSet: %v", err)
	}
	uis := fonts.EmojiUIFonts()
	if len(uis) != 2 {
		t.Fatalf("EmojiUIFonts returned %d fonts, want 2", len(uis))
	}
	if uis[0].Path != broken || uis[1].Path != want {
		t.Errorf("EmojiUIFonts = [%q %q], want [%q %q]", uis[0].Path, uis[1].Path, broken, want)
	}
}

func TestEmojiUIFontsAbsent(t *testing.T) {
	dir := t.TempDir()
	copyFontToDir(t, "../../fonts/ipaexg.ttf", dir)
	fonts, err := LoadFontSet([]string{dir}, "", "", "", "")
	if err != nil {
		t.Fatalf("LoadFontSet: %v", err)
	}
	if uis := fonts.EmojiUIFonts(); len(uis) != 0 {
		t.Errorf("EmojiUIFonts = %v, want none", uis)
	}
}
