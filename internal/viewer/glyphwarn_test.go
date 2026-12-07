//go:build browser

package viewer

import (
	"bytes"
	"strings"
	"testing"
)

// Issue #434 / #491: when a page showed characters the font could
// not draw, the browser says so on the console after the window
// closes, naming which characters they were.
func TestReportMissingGlyphs(t *testing.T) {
	var buf bytes.Buffer
	reportMissingGlyphs(&buf, []rune{'あ', 'い'})
	out := buf.String()
	if !strings.Contains(out, "tofu") {
		t.Errorf("printed %q, want a notice mentioning tofu", out)
	}
	for _, want := range []string{"U+3042 'あ'", "U+3044 'い'"} {
		if !strings.Contains(out, want) {
			t.Errorf("printed %q, want it to contain %q", out, want)
		}
	}
	if strings.Contains(out, "more") {
		t.Errorf("printed %q, want no truncation note for 2 runes", out)
	}
	if n := strings.Count(out, "\n"); n != 1 {
		t.Errorf("notice spans %d lines, want exactly 1", n)
	}

	buf.Reset()
	reportMissingGlyphs(&buf, nil)
	if buf.Len() != 0 {
		t.Errorf("empty runes printed %q, want no output", buf.String())
	}
}

func TestReportMissingGlyphsTruncatesAfterTen(t *testing.T) {
	// 15 distinct runes: first 10 are listed, the rest are counted.
	runes := []rune("あいうえおかきくけこさしすせそ")
	var buf bytes.Buffer
	reportMissingGlyphs(&buf, runes)
	out := buf.String()
	if !strings.Contains(out, "U+3053 'こ'") {
		t.Errorf("printed %q, want the 10th rune U+3053 listed", out)
	}
	if strings.Contains(out, "U+3055") {
		t.Errorf("printed %q, want the 11th rune U+3055 omitted", out)
	}
	if !strings.Contains(out, "... and 5 more") {
		t.Errorf("printed %q, want %q", out, "... and 5 more")
	}
	if n := strings.Count(out, "\n"); n != 1 {
		t.Errorf("notice spans %d lines, want exactly 1", n)
	}

	// Exactly 10: no truncation note.
	buf.Reset()
	reportMissingGlyphs(&buf, runes[:10])
	if strings.Contains(buf.String(), "more") {
		t.Errorf("10 runes printed %q, want no truncation note", buf.String())
	}
}
