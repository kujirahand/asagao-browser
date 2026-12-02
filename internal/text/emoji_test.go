package text

import "testing"

func TestEmojiFontSbix(t *testing.T) {
	fs, err := LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skip("no fonts:", err)
	}
	e := fs.Emoji()
	if e == nil {
		t.Skip("no sbix emoji font installed")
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
