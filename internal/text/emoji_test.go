package text

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSegoeUIEmojiColors(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Segoe UI Emoji is a Windows system font")
	}
	path := filepath.Join(os.Getenv("SystemRoot"), "Fonts", "seguiemj.ttf")
	e, err := OpenEmojiFont(path)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	g := e.Glyph('\U0001F600')
	if g == nil {
		t.Fatal("no bitmap for grinning face")
	}
	bounds := g.Image.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, _, b, a := g.Image.At(x, y).RGBA()
			if a > 0 && r > b+0x4000 {
				return
			}
		}
	}
	t.Fatal("grinning face bitmap has no yellow or orange pixels")
}

func TestColorEmojiFont(t *testing.T) {
	fs, err := LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skip("no fonts:", err)
	}
	e := fs.Emoji()
	if e == nil {
		t.Skip("no supported color emoji font installed")
	}
	for _, r := range []rune{'🔗', '🔍', '😀', '🌙', '❤'} {
		g := e.Glyph(r)
		if g == nil || g.Image.Bounds().Dx() == 0 || g.PPEM <= 0 {
			t.Errorf("no bitmap for %U", r)
		}
		if a := e.Advance(r, 16); a <= 0 || a > 40 {
			t.Errorf("advance of %U = %v", r, a)
		}
	}
	if e.Has('A') && isEmojiRune('A') {
		t.Error("letters must not be treated as emoji")
	}
}

func TestNotoColorEmojiCBDT(t *testing.T) {
	var path string
	for _, d := range DefaultFontDirs() {
		for _, p := range emojiFontCandidates([]string{d}) {
			if filepath.Base(p) == "NotoColorEmoji.ttf" {
				path = p
			}
		}
	}
	if path == "" {
		t.Skip("Noto Color Emoji is not installed")
	}
	e, err := OpenEmojiFont(path)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	g := e.Glyph('\U0001F600')
	if g == nil || g.Image.Bounds().Dx() == 0 || g.PPEM <= 0 {
		t.Fatalf("no bitmap for grinning face: %+v", g)
	}
	if a := e.Advance('\U0001F600', 16); a <= 0 || a > 40 {
		t.Errorf("advance = %v", a)
	}
}

func TestEmojiJoiner(t *testing.T) {
	for _, r := range []rune{0xFE0F, 0x200D} {
		if !IsEmojiJoiner(r) {
			t.Errorf("%U should be a joiner", r)
		}
	}
	if IsEmojiJoiner('a') {
		t.Error("a is not a joiner")
	}
}
