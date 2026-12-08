package text

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"golang.org/x/image/font"
)

func testFace(t *testing.T) *Face {
	t.Helper()
	fonts, err := LoadFonts(nil)
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	return fonts.Regular
}

func TestMeasure(t *testing.T) {
	f := testFace(t)
	w10 := f.Measure("abc", 10)
	if w10 <= 0 {
		t.Fatalf("Measure(abc, 10) = %v, want > 0", w10)
	}
	w20 := f.Measure("abc", 20)
	if d := w20 - 2*w10; d > 1e-6 || d < -1e-6 {
		t.Errorf("Measure should scale linearly: 10pt=%v 20pt=%v", w10, w20)
	}
	if f.Ascent(10) <= 0 || f.Descent(10) <= 0 {
		t.Errorf("Ascent/Descent should be positive: %v %v", f.Ascent(10), f.Descent(10))
	}
}

func TestLineMetricsHhea(t *testing.T) {
	f := testFace(t)
	if f.LineAscent(100) <= 0 || f.LineDescent(100) < 0 {
		t.Fatalf("invalid line metrics: %v %v", f.LineAscent(100), f.LineDescent(100))
	}
	// The test face is chosen from system fonts; the check below only holds
	// for fonts without USE_TYPO_METRICS, so look at the bit first.
	if f.typo {
		t.Skip("test face uses typo metrics")
	}
	m, err := f.sf.Metrics(&f.buf, f.ppem, font.HintingNone)
	if err != nil {
		t.Skipf("no metrics: %v", err)
	}
	if got, want := f.lineAsc+f.lineDsc, float64(m.Height)/64; math.Abs(got-want) > 1e-6 {
		t.Errorf("line height = %v, want hhea Height %v", got, want)
	}
}

// os2Font builds a minimal sfnt table directory holding only an OS/2 table
// with the given fsSelection and typo ascender/descender/lineGap.
func os2Font(fsSelection uint16, asc, desc, gap int16) []byte {
	data := make([]byte, 12+16+78)
	data[5] = 1 // numTables
	copy(data[12:], "OS/2")
	data[12+8+3] = 28  // offset
	data[12+12+3] = 78 // length
	o := 28
	binary.BigEndian.PutUint16(data[o+62:], fsSelection)
	binary.BigEndian.PutUint16(data[o+68:], uint16(asc))
	binary.BigEndian.PutUint16(data[o+70:], uint16(desc))
	binary.BigEndian.PutUint16(data[o+72:], uint16(gap))
	return data
}

func TestTypoMetricsUseTypoBit(t *testing.T) {
	if _, _, _, ok := typoMetrics(os2Font(0x0040, 880, -120, 40), 0); ok {
		t.Error("typo metrics used without USE_TYPO_METRICS bit")
	}
	a, d, g, ok := typoMetrics(os2Font(0x0080|0x0040, 880, -120, 40), 0)
	if !ok || a != 880 || d != 120 || g != 40 {
		t.Errorf("typoMetrics with bit = %d, %d, %d, %v; want 880, 120, 40, true", a, d, g, ok)
	}
	if _, _, _, ok := typoMetrics(os2Font(0x0080, 0, 0, 0), 0); ok {
		t.Error("non-positive ascender should be rejected")
	}
}

func TestBreakLinesBasic(t *testing.T) {
	f := testFace(t)
	if got := BreakLines(f, "", 10, 100); len(got) != 0 {
		t.Errorf("empty string: got %q, want no lines", got)
	}
	if got := BreakLines(f, "abc def", 10, 0); len(got) != 1 || got[0] != "abc def" {
		t.Errorf("maxWidth<=0: got %q", got)
	}
	width := f.Measure("hello world", 10) + 0.01
	got := BreakLines(f, "hello world foo", 10, width)
	if len(got) != 2 || got[0] != "hello world" || got[1] != "foo" {
		t.Errorf("word wrap: got %q", got)
	}
}

func TestBreakLinesKinsoku(t *testing.T) {
	f := testFace(t)
	w := f.Advance('あ', 10)
	if w <= 0 {
		t.Skip("font has no usable width for 'あ'")
	}
	s := "あいう、えお「かき」くけこ"
	got := BreakLines(f, s, 10, 3*w+0.01)
	if strings.Join(got, "") != s {
		t.Fatalf("lines do not reassemble: %q", got)
	}
	if got[0] != "あいう、" {
		t.Errorf("first line = %q, want the comma to hang on it", got[0])
	}
	for i, l := range got {
		rs := []rune(l)
		if i > 0 && noStart(rs[0]) {
			t.Errorf("line %d %q starts with a prohibited character", i, l)
		}
		if i < len(got)-1 && noEnd(rs[len(rs)-1]) {
			t.Errorf("line %d %q ends with a prohibited character", i, l)
		}
	}
}

func TestOutlineYUp(t *testing.T) {
	f := testFace(t)
	if f.GlyphID('H') == 0 {
		t.Skip("font has no 'H' glyph")
	}
	segs := f.Outline('H')
	if len(segs) == 0 {
		t.Fatal("Outline('H') is empty")
	}
	minY, maxY := 1e9, -1e9
	for _, s := range segs {
		for _, p := range s.Points {
			minY = min(minY, p.Y)
			maxY = max(maxY, p.Y)
		}
	}
	if maxY <= 0 || minY < -0.05*f.UnitsPerEm() {
		t.Errorf("'H' should sit above the baseline (Y up): minY=%v maxY=%v", minY, maxY)
	}
}

// TestLineMetricsLineGap pins the hhea lineGap contribution with a real font
// that has one: Liberation Sans carries a positive lineGap, so its "normal"
// line height must exceed Ascent+Descent by exactly the gap. Expectations are
// derived from the font's own sfnt metrics, so a font revision with different
// values still tests the rule; a font without a gap skips.
func TestLineMetricsLineGap(t *testing.T) {
	f, err := loadFace("/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf")
	if err != nil {
		t.Skipf("Liberation Sans not available: %v", err)
	}
	if f.typo {
		t.Skip("font uses typo metrics")
	}
	m, err := f.sf.Metrics(&f.buf, f.ppem, font.HintingNone)
	if err != nil {
		t.Skipf("no metrics: %v", err)
	}
	gap := float64(m.Height-m.Ascent-m.Descent) / 64
	if gap <= 0 {
		t.Skipf("font has no positive lineGap (gap %v)", gap)
	}
	size := f.upem
	if got, want := f.LineAscent(size)+f.LineDescent(size), float64(m.Height)/64; math.Abs(got-want) > 1 {
		t.Errorf("line height at upem = %v, want hhea Height %v", got, want)
	}
	if f.LineAscent(size) <= f.Ascent(size) {
		t.Errorf("line gap should add above the ascent too: line %v, ascent %v",
			f.LineAscent(size), f.Ascent(size))
	}
}
